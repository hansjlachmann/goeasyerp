package handlers

import (
	"bytes"
	"database/sql"
	"mime/multipart"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/hansjlachmann/goeasyerp/backend/api/middleware"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/codeunits"
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/pages"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// uploadToPosted attaches a file to the posted document with the number and posting date
func (c attachmentClient) uploadToPosted(documentNo, postingDate, fileName string, data []byte) attachmentAnswer {
	c.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("document_no", documentNo)
	_ = w.WriteField("posting_date", postingDate)
	part, err := w.CreateFormFile("file", fileName)
	if err != nil {
		c.t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = w.Close()
	return c.do("POST", "/api/attachments", &buf, w.FormDataContentType())
}

// Navigate's Add Attachment: a file that arrives after the posting goes to the Posted Document of
// the Document No. and Posting Date, made with the first file
func TestAddAttachmentAfterPosting(t *testing.T) {
	for _, d := range attachmentDatabases(t) {
		t.Run(string(d.dbType), func(t *testing.T) { addAttachmentAfterPosting(t, d.db, d.dbType) })
	}
}

func addAttachmentAfterPosting(t *testing.T, db *sql.DB, dbType database.DBType) {
	logins = newLoginGuard()
	t.Cleanup(func() { logins = newLoginGuard() })
	src := ftables.DBSource(db, "alpha", dbType)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	glEntry := gtables.NewGLEntry(src)
	glEntry.Entry_no, glEntry.Document_no, glEntry.Posting_date = 1, "R1", types.MustDate("2026-10-15")
	glEntry.Description, glEntry.Source_code = "Office supplies", "GENJNL"
	ok(glEntry.InsertOrError(false))

	grant := func(role, table string, modify bool) {
		p := gtables.NewPermission(ftables.DBSource(db, "", dbType))
		p.Role_id, p.Table_name = types.NewCode(role), types.NewCode(table)
		p.Can_read, p.Can_modify = true, modify
		ok(p.InsertOrError(false))
	}
	grant("N8N", "Posted_Document", true)
	grant("N8N", "G_L_Entry", false)
	grant("VIEWER", "Posted_Document", false)
	grant("VIEWER", "G_L_Entry", false)
	grant("OTHER", "Posted_Document", true) // may attach, but sees no entries

	fcodeunits.SetCurrentContext("ADMIN", "Admin", "alpha", "en-US")
	fcodeunits.SetCurrentAccess(&session.Session{UserID: "ADMIN", HasRoles: true, IsSuper: true})
	tokens := map[string]string{}
	for _, user := range []string{"N8N", "VIEWER", "OTHER"} {
		token, err := codeunits.NewAPITokens(db, "alpha", dbType).(*codeunits.APITokens).CreateToken(user, "alpha", "test", time.Now().AddDate(0, 1, 0).Format("2006-01-02"))
		ok(err)
		tokens[user] = token
	}
	fcodeunits.ClearCurrentContext()

	config := middleware.JWTConfig{SecretKey: []byte("test-secret"), CookieName: "openerp_session", TokenExpiry: time.Hour}
	cache := middleware.NewSessionCache()
	defer cache.Stop()
	app := fiber.New()
	app.Use(middleware.AuthMiddleware(config, db, dbType, cache, NewPermissionLoader(db, dbType), NewCompanyAccess(db, dbType), NewAPITokens(db, dbType)))
	NewAttachmentsHandler(db, dbType).Register(app.Group("/api", middleware.UserContext()))
	n8n := attachmentClient{t, app, tokens["N8N"]}
	viewer := attachmentClient{t, app, tokens["VIEWER"]}
	other := attachmentClient{t, app, tokens["OTHER"]}
	check := func(c attachmentClient, documentNo, postingDate string) attachmentAnswer {
		return c.do("GET", "/api/attachments/posted-document?document_no="+url.QueryEscape(documentNo)+"&posting_date="+url.QueryEscape(postingDate), nil, "")
	}
	documents := func() int { return gtables.NewPostedDocument(src).Count() }

	pdf := func(text string) []byte { return []byte("%PDF-1.4 " + text) }
	for _, refused := range []struct{ name, documentNo, postingDate, message string }{
		{"no document no.", "", "2026-10-15", "Fill in both Document No. and Posting Date"},
		{"no posting date", "R1", "", "Fill in both Document No. and Posting Date"},
		{"a range of documents", "R1..R9", "2026-10-15", "Document No. must be one value"},
		{"a list of documents", "R1|R2", "2026-10-15", "Document No. must be one value"},
		{"a wildcard", "R*", "2026-10-15", "Document No. must be one value"},
		{"an open range of documents", "R1..", "2026-10-15", "Document No. must be one value"},
		{"a comparison", "<>R2", "2026-10-15", "Document No. must be one value"},
		{"the blank value", "''", "2026-10-15", "Document No. must be one value"},
		{"a range of dates", "R1", "2026-10-01..2026-10-31", "Posting Date must be one value"},
		{"an open range of dates", "R1", "2026-10-01..", "Posting Date must be one value"},
		{"a list of dates", "R1", "2026-10-15|2026-10-16", "Posting Date must be one value"},
		{"another date", "R1", "2026-10-16", "Nothing is posted"},
		{"another document", "R2", "2026-10-15", "Nothing is posted"},
	} {
		for what, a := range map[string]attachmentAnswer{
			"check":  check(n8n, refused.documentNo, refused.postingDate),
			"upload": n8n.uploadToPosted(refused.documentNo, refused.postingDate, "late.pdf", pdf("late")),
		} {
			if a.status != 400 || !strings.Contains(string(a.body), refused.message) {
				t.Errorf("%s, %s: %d %s, want 400 %q", refused.name, what, a.status, a.body, refused.message)
			}
		}
	}
	// without Modify on Posted Document; without a line of the document the user may see
	if a := check(viewer, "R1", "2026-10-15"); a.status != 403 {
		t.Errorf("a user without Modify, check: %d %s", a.status, a.body)
	}
	if a := viewer.uploadToPosted("R1", "2026-10-15", "late.pdf", pdf("late")); a.status != 403 {
		t.Errorf("a user without Modify, upload: %d %s", a.status, a.body)
	}
	if a := check(other, "R1", "2026-10-15"); a.status != 400 || !strings.Contains(string(a.body), "Nothing is posted") {
		t.Errorf("a user who sees no entries: %d %s", a.status, a.body)
	}
	// one line of the result is enough; the check makes no record, nor does a refused file
	if a := check(n8n, "r1", "2026-10-15"); a.status != 200 {
		t.Errorf("check: %d %s", a.status, a.body)
	}
	if a := n8n.uploadToPosted("R1", "2026-10-15", "empty.pdf", nil); a.status != 400 {
		t.Errorf("an empty file: %d %s", a.status, a.body)
	}
	if n := documents(); n != 0 {
		t.Fatalf("%d posted documents before the first file, want 0", n)
	}

	// several files, one of them twice: the refused one is named and the others are attached
	var record string
	for _, file := range []struct {
		name, text string
		status     int
	}{{"a.pdf", "a", 201}, {"again.pdf", "a", 400}, {"b.pdf", "b", 201}} {
		a := n8n.uploadToPosted("R1", "2026-10-15", file.name, pdf(file.text))
		if a.status != file.status {
			t.Fatalf("%s: %d %s, want %d", file.name, a.status, a.body, file.status)
		}
		if file.status != 201 {
			if !strings.Contains(string(a.body), file.name) {
				t.Errorf("%s is refused without its name: %s", file.name, a.body)
			}
			continue
		}
		entry := a.entry(t)
		if record == "" {
			record, _ = entry["record_id"].(string)
		}
		if entry["record_id"] != record || entry["attached_by"] != "N8N" || entry["attached_at"] == "" {
			t.Errorf("%s: %v, want record %s attached by N8N", file.name, entry, record)
		}
	}
	// a later one goes to the same record
	if a := n8n.uploadToPosted("R1", "2026-10-15", "c.pdf", pdf("c")); a.status != 201 || a.entry(t)["record_id"] != record {
		t.Errorf("a later file: %d %s, want record %s", a.status, a.body, record)
	}
	postedDoc := gtables.NewPostedDocument(src)
	if documents() != 1 || !postedDoc.FindFirst() || postedDoc.Document_no != "R1" || postedDoc.Posting_date.String() != "2026-10-15" || postedDoc.Created_by != "N8N" ||
		postedDoc.Description != "Office supplies" || postedDoc.Source_code != "GENJNL" {
		t.Errorf("%d posted documents, %s %s by %s: %s, %s", documents(), postedDoc.Document_no, postedDoc.Posting_date, postedDoc.Created_by, postedDoc.Description, postedDoc.Source_code)
	}
	attachment := gtables.NewDocumentAttachment(src)
	attachment.SetRange("record_id", types.Text(record))
	if n := attachment.Count(); n != 3 {
		t.Errorf("%d attachments, want 3", n)
	}
}

// Navigate has the Add Attachment action, on a key no other page action uses; it is denied to a
// user who may not attach files to a Posted Document
func TestNavigateAddAttachmentAction(t *testing.T) {
	registry := pages.GetRegistry()
	if err := registry.LoadPages(); err != nil {
		t.Fatal(err)
	}
	var key string
	uses := map[string]int{}
	var count func(actions []pages.Action)
	count = func(actions []pages.Action) {
		for _, a := range actions {
			if a.AddAttachments {
				key = a.Shortcut
			}
			if a.Shortcut != "" {
				uses[a.Shortcut]++
			}
			count(a.Items)
		}
	}
	for _, page := range registry.GetAllPages() {
		count(page.Page.Actions)
	}
	if key == "" || uses[key] != 1 {
		t.Errorf("Add Attachment has the key %q, used %d times", key, uses[key])
	}
	insert, modify := session.TablePermission{Insert: true}, session.TablePermission{Modify: true}
	for name, c := range map[string]struct {
		permissions map[string]session.TablePermission
		denied      bool
	}{
		"both":                     {map[string]session.TablePermission{"DOCUMENT_ATTACHMENT": insert, "POSTED_DOCUMENT": modify}, false},
		"only Document Attachment": {map[string]session.TablePermission{"DOCUMENT_ATTACHMENT": insert}, true},
		"only Posted Document":     {map[string]session.TablePermission{"POSTED_DOCUMENT": modify}, true},
	} {
		actions := []pages.Action{{Name: "Add Attachment", AddAttachments: true}}
		markDeniedActions(&session.Session{HasRoles: true, Permissions: c.permissions}, actions, "Document_Entry")
		if actions[0].Denied != c.denied {
			t.Errorf("%s: denied %v, want %v", name, actions[0].Denied, c.denied)
		}
	}
}
