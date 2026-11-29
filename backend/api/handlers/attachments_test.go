package handlers

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/hansjlachmann/goeasyerp/backend/api/middleware"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// attachmentDB: company alpha with all its tables and vendors V1–V3; users N8N (vendors read and
// modify, attachments all), VIEWER (vendors read, attachments all), OTHER (attachments all, no
// vendors) and ADMIN (SUPER, makes the tokens)
func attachmentDB(t *testing.T, db *sql.DB, dbType database.DBType) {
	t.Helper()
	for _, tbl := range []interface {
		CreateTableWithDBType(database.Executor, string, database.DBType) error
	}{&gtables.Company{}, &gtables.User{}, &gtables.UserMember{}, &gtables.UserRole{}, &gtables.Permission{}, &gtables.APIToken{}, &gtables.Language{}} {
		if err := tbl.CreateTableWithDBType(db, "", dbType); err != nil {
			t.Fatal(err)
		}
	}
	if err := tables.CreateCompanyTables(db, "alpha", dbType); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO "Company" (name, display_name) VALUES ('alpha', 'Alpha')`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"N8N", "VIEWER", "OTHER", "ADMIN"} {
		var u gtables.User
		u.InitWithDBType(db, "", dbType)
		u.User_id = types.NewCode(id)
		u.Active = true
		u.Api_only = id != "ADMIN"
		if err := tables.SetPassword(&u, "long-secret-1"); err != nil {
			t.Fatal(err)
		}
		if !u.Insert(false) {
			t.Fatal(u.TriggerError())
		}
		role := id
		company := "alpha"
		if id == "ADMIN" {
			role, company = "SUPER", ""
		}
		member := gtables.NewUserMember(ftables.DBSource(db, "", dbType))
		member.User_id, member.Role_id, member.Company = types.NewCode(id), types.NewCode(role), types.Text(company)
		if !member.Insert(false) {
			t.Fatal(member.TriggerError())
		}
	}
	grant := func(role, table string, read, insert, modify, delete bool) {
		p := gtables.NewPermission(ftables.DBSource(db, "", dbType))
		p.Role_id, p.Table_name = types.NewCode(role), types.NewCode(table)
		p.Can_read, p.Can_insert, p.Can_modify, p.Can_delete = read, insert, modify, delete
		if !p.Insert(false) {
			t.Fatal(p.TriggerError())
		}
	}
	for _, role := range []string{"N8N", "VIEWER", "OTHER"} {
		grant(role, gtables.DocumentAttachmentTableName, true, true, true, true)
	}
	grant("N8N", "Vendor", true, false, true, false)
	grant("VIEWER", "Vendor", true, false, false, false)
	for _, no := range []string{"V1", "V2", "V3"} {
		vendor := gtables.NewVendor(ftables.DBSource(db, "alpha", dbType))
		vendor.No = types.NewCode(no)
		if !vendor.Insert(false) {
			t.Fatal(vendor.TriggerError())
		}
	}
}

func attachmentDatabases(t *testing.T) []renameDB {
	t.Helper()
	db, err := sql.Open("sqlite3", "file:"+t.Name()+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	attachmentDB(t, db, database.DBTypeSQLite)
	out := []renameDB{{db, database.DBTypeSQLite}}
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		return out
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("attachment_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatal(err)
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	pg, err := sql.Open("postgres", dsn+sep+"search_path="+schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = pg.Close()
		_, _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		_ = admin.Close()
	})
	attachmentDB(t, pg, database.DBTypePostgres)
	return append(out, renameDB{pg, database.DBTypePostgres})
}

// attachmentClient calls the attachment endpoints with a user's API token
type attachmentClient struct {
	t     *testing.T
	app   *fiber.App
	token string
}

type attachmentAnswer struct {
	status  int
	body    []byte
	headers map[string]string
}

func (a attachmentAnswer) entry(t *testing.T) map[string]any {
	t.Helper()
	var out struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(a.body, &out); err != nil {
		t.Fatalf("%d %s: %v", a.status, a.body, err)
	}
	return out.Data
}

func (c attachmentClient) do(method, path string, body io.Reader, contentType string) attachmentAnswer {
	c.t.Helper()
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Authorization", "Bearer "+c.token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.app.Test(req, -1)
	if err != nil {
		c.t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	headers := map[string]string{}
	for k := range resp.Header {
		headers[k] = resp.Header.Get(k)
	}
	return attachmentAnswer{resp.StatusCode, data, headers}
}

func (c attachmentClient) upload(recordID, fileName string, data []byte) attachmentAnswer {
	c.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("record_id", recordID)
	_ = w.WriteField("description", "from "+fileName)
	if fileName != "" {
		part, err := w.CreateFormFile("file", fileName)
		if err != nil {
			c.t.Fatal(err)
		}
		_, _ = part.Write(data)
	}
	_ = w.Close()
	return c.do("POST", "/api/attachments", &buf, w.FormDataContentType())
}

func attachmentZip(t *testing.T, files ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte("<x>" + name + "</x>"))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The attachment endpoints with API tokens: files of any type stored and returned byte for
// byte; the download and preview headers; empty, too large and duplicate files refused; link;
// the permissions of the record's table; a renamed vendor keeps its files, a deleted one takes
// them along (a delete without triggers — posting — leaves them), a failing delete of the files
// rolls the vendor's delete back
func TestAttachments(t *testing.T) {
	for _, d := range attachmentDatabases(t) {
		t.Run(string(d.dbType), func(t *testing.T) { attachments(t, d.db, d.dbType) })
	}
}

func attachments(t *testing.T, db *sql.DB, dbType database.DBType) {
	_ = captureSecurityEvents(t)
	logins = newLoginGuard()
	t.Cleanup(func() { logins = newLoginGuard() })

	// tokens made by routine 910
	fcodeunits.SetCurrentContext("ADMIN", "Admin", "alpha", "en-US")
	fcodeunits.SetCurrentAccess(&session.Session{UserID: "ADMIN", HasRoles: true, IsSuper: true})
	routine := codeunits.NewAPITokens(db, "alpha", dbType).(*codeunits.APITokens)
	tokens := map[string]string{}
	for _, user := range []string{"N8N", "VIEWER", "OTHER"} {
		token, err := routine.CreateToken(user, "alpha", "test", time.Now().AddDate(0, 1, 0).Format("2006-01-02"))
		if err != nil {
			t.Fatal(err)
		}
		tokens[user] = token
	}
	fcodeunits.ClearCurrentContext()

	config := middleware.JWTConfig{SecretKey: []byte("test-secret"), CookieName: "openerp_session", TokenExpiry: time.Hour}
	cache := middleware.NewSessionCache()
	defer cache.Stop()
	app := fiber.New(fiber.Config{BodyLimit: 8 << 20})
	app.Use(middleware.AuthMiddleware(config, db, dbType, cache, NewPermissionLoader(db, dbType), NewCompanyAccess(db, dbType), NewAPITokens(db, dbType)))
	NewAttachmentsHandler(db, dbType).Register(app.Group("/api", middleware.UserContext()))
	n8n := attachmentClient{t, app, tokens["N8N"]}
	viewer := attachmentClient{t, app, tokens["VIEWER"]}
	other := attachmentClient{t, app, tokens["OTHER"]}

	// any file, byte for byte
	files := []struct {
		name, want string
		data       []byte
	}{
		{"Invoice 1023.pdf", "application/pdf", []byte("%PDF-1.4\n1 0 obj << >> endobj\n%%EOF\n")},
		{"order.json", "application/json", []byte(`{"order": "1023", "lines": [{"item": "1000", "qty": 2}]}`)},
		{"order.xml", "application/xml", []byte(`<?xml version="1.0"?><Order><ID>1023</ID></Order>`)},
		{"Contract.docx", "application/zip", attachmentZip(t, "[Content_Types].xml", "word/document.xml")},
		{"archive.zip", "application/zip", attachmentZip(t, "a.txt", "b.txt")},
		{"page.html", "text/html; charset=utf-8", []byte(`<!DOCTYPE html><html><body><script>alert(document.cookie)</script></body></html>`)},
		{"logo.svg", "application/xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)},
	}
	entries := map[string]int{}
	for _, f := range files {
		answer := n8n.upload("23:V1", f.name, f.data)
		if answer.status != 201 {
			t.Fatalf("upload %s: %d %s", f.name, answer.status, answer.body)
		}
		e := answer.entry(t)
		sum := sha256.Sum256(f.data)
		if e["content_type"] != f.want || e["file_hash"] != hex.EncodeToString(sum[:]) || int(e["file_size"].(float64)) != len(f.data) ||
			e["record_id"] != "23:V1" || e["file_name"] != f.name || e["attached_by"] != "N8N" {
			t.Fatalf("entry of %s: %v", f.name, e)
		}
		entries[f.name] = int(e["entry_no"].(float64))
	}
	for _, f := range files {
		answer := n8n.do("GET", fmt.Sprintf("/api/attachments/%d/download", entries[f.name]), nil, "")
		if answer.status != 200 || !bytes.Equal(answer.body, f.data) {
			t.Fatalf("download %s: %d, %d bytes", f.name, answer.status, len(answer.body))
		}
		h := answer.headers
		if h["X-Content-Type-Options"] != "nosniff" || !strings.HasPrefix(h["Content-Disposition"], "attachment;") ||
			!strings.Contains(h["Content-Disposition"], "filename*=UTF-8''"+url.PathEscape(f.name)) {
			t.Errorf("download headers of %s: %v", f.name, h)
		}
		want := f.want
		if f.name == "page.html" || f.name == "logo.svg" || f.name == "order.xml" {
			want = "application/octet-stream"
		}
		if h["Content-Type"] != want {
			t.Errorf("%s served as %q, want %q", f.name, h["Content-Type"], want)
		}
		preview := n8n.do("GET", fmt.Sprintf("/api/attachments/%d/preview", entries[f.name]), nil, "")
		if f.name == "Invoice 1023.pdf" {
			if preview.status != 200 || preview.headers["Content-Security-Policy"] != "sandbox" ||
				!strings.HasPrefix(preview.headers["Content-Disposition"], "inline;") || preview.headers["Content-Type"] != "application/pdf" {
				t.Errorf("preview of the PDF: %d %v", preview.status, preview.headers)
			}
		} else if preview.status != 415 {
			t.Errorf("preview of %s: %d, want 415", f.name, preview.status)
		}
	}

	// refused: empty, too large, no file, the same file twice on a record, a record that is not there
	if a := n8n.upload("23:V1", "empty.txt", nil); a.status != 400 || !strings.Contains(string(a.body), "empty") {
		t.Errorf("empty file: %d %s", a.status, a.body)
	}
	if a := n8n.upload("23:V1", "big.bin", bytes.Repeat([]byte{1}, 7_000_001)); a.status != 400 || !strings.Contains(string(a.body), "7 MB") {
		t.Errorf("too large: %d %s", a.status, a.body)
	}
	if a := n8n.upload("23:V1", "", nil); a.status != 400 {
		t.Errorf("no file: %d", a.status)
	}
	if a := n8n.upload("23:V1", "again.pdf", files[0].data); a.status != 400 || !strings.Contains(string(a.body), "already attached") {
		t.Errorf("same file twice on V1: %d %s", a.status, a.body)
	}
	if a := n8n.upload("23:V2", "copy.pdf", files[0].data); a.status != 201 {
		t.Errorf("the same file on V2: %d %s", a.status, a.body)
	}
	if a := n8n.upload("23:V77", "x.pdf", files[0].data); a.status != 400 || !strings.Contains(string(a.body), "does not exist") {
		t.Errorf("a vendor that is not there: %d %s", a.status, a.body)
	}
	if a := n8n.upload("nonsense", "x.pdf", files[0].data); a.status != 400 {
		t.Errorf("not a record ID: %d %s", a.status, a.body)
	}

	// link: the same file on another record (not twice)
	pdf := entries["Invoice 1023.pdf"]
	if a := n8n.do("POST", fmt.Sprintf("/api/attachments/%d/link", pdf), strings.NewReader(`{"record_id": "23:V3"}`), "application/json"); a.status != 201 || a.entry(t)["file_hash"] == "" {
		t.Errorf("link to V3: %d %s", a.status, a.body)
	}
	if a := n8n.do("POST", fmt.Sprintf("/api/attachments/%d/link", pdf), strings.NewReader(`{"record_id": "23:V3"}`), "application/json"); a.status != 400 {
		t.Errorf("link to V3 again: %d %s", a.status, a.body)
	}

	// list: by RecordID and by table and key (a card), metadata only
	list := n8n.do("GET", "/api/attachments?record_id=23:V1", nil, "")
	byKey := n8n.do("GET", "/api/attachments?table=Vendor&key=V1", nil, "")
	if list.status != 200 || byKey.status != 200 || !bytes.Equal(list.body, byKey.body) || strings.Contains(string(list.body), "PDF-1.4") {
		t.Fatalf("list: %d %d %s", list.status, byKey.status, list.body)
	}
	if n := len(list.entry(t)["attachments"].([]any)); n != len(files) {
		t.Errorf("V1 has %d attachments, want %d", n, len(files))
	}

	// permissions of the record's table: VIEWER reads vendors (list, download), may not attach or
	// delete; OTHER may not read vendors (nothing)
	if a := viewer.do("GET", "/api/attachments?record_id=23:V1", nil, ""); a.status != 200 {
		t.Errorf("viewer list: %d", a.status)
	}
	if a := viewer.do("GET", fmt.Sprintf("/api/attachments/%d/download", pdf), nil, ""); a.status != 200 {
		t.Errorf("viewer download: %d", a.status)
	}
	if a := viewer.upload("23:V1", "v.txt", []byte("viewer")); a.status != 403 {
		t.Errorf("viewer upload: %d", a.status)
	}
	if a := viewer.do("DELETE", fmt.Sprintf("/api/attachments/%d", pdf), nil, ""); a.status != 403 {
		t.Errorf("viewer delete: %d", a.status)
	}
	for _, path := range []string{"/api/attachments?record_id=23:V1", "/api/attachments?table=Vendor&key=V1", "/api/attachments?table=Vendor&key=NOPE",
		fmt.Sprintf("/api/attachments/%d/download", pdf), fmt.Sprintf("/api/attachments/%d/preview", pdf)} {
		if a := other.do("GET", path, nil, ""); a.status != 403 {
			t.Errorf("other %s: %d", path, a.status)
		}
	}
	if a := other.upload("23:V1", "o.txt", []byte("other")); a.status != 403 {
		t.Errorf("other upload: %d", a.status)
	}

	// delete
	xml := entries["order.xml"]
	if a := n8n.do("DELETE", fmt.Sprintf("/api/attachments/%d", xml), nil, ""); a.status != 200 {
		t.Errorf("delete: %d %s", a.status, a.body)
	}
	if a := n8n.do("GET", fmt.Sprintf("/api/attachments/%d/download", xml), nil, ""); a.status != 404 {
		t.Errorf("deleted attachment: %d", a.status)
	}

	count := func(recordID string) int {
		t.Helper()
		a := gtables.NewDocumentAttachment(ftables.DBSource(db, "alpha", dbType))
		a.SetRange("record_id", types.Text(recordID))
		return a.Count()
	}
	// a renamed vendor keeps its files
	vendor := gtables.NewVendor(ftables.DBSource(db, "alpha", dbType))
	if !vendor.Get(types.NewCode("V1")) || !vendor.Rename(types.NewCode("V9")) {
		t.Fatalf("rename: %v", vendor.TriggerError())
	}
	if count("23:V1") != 0 || count("23:V9") != len(files)-1 {
		t.Errorf("after the rename: V1 %d, V9 %d", count("23:V1"), count("23:V9"))
	}

	// a failing delete of the files fails the vendor's delete and rolls it back
	// (a row whose delete the database refuses: PostgreSQL a missing column; SQLite reads an
	// unknown quoted column as text, so a trigger refuses it there)
	brokenTable := []string{`CREATE TABLE "alpha$Broken_Owned_Test" (id INTEGER PRIMARY KEY)`}
	if dbType == database.DBTypeSQLite {
		brokenTable = []string{
			`CREATE TABLE "alpha$Broken_Owned_Test" (id INTEGER PRIMARY KEY, ref VARCHAR(500))`,
			`INSERT INTO "alpha$Broken_Owned_Test" (id, ref) VALUES (1, '23:V9')`,
			`CREATE TRIGGER broken_owned BEFORE DELETE ON "alpha$Broken_Owned_Test" BEGIN SELECT RAISE(ABORT, 'refused'); END`,
		}
	}
	for _, stmt := range brokenTable {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	missing := recordid.Field{Table: "Broken_Owned_Test", Column: "ref", DeleteWithOwner: true}
	recordid.RegisterField(missing)
	tx, err := ftables.BeginTransaction(db)
	if err != nil {
		t.Fatal(err)
	}
	vendor = gtables.NewVendor(ftables.DBSource(tx, "alpha", dbType))
	if !vendor.Get(types.NewCode("V9")) || vendor.Delete(true) {
		t.Fatal("a delete whose files cannot go succeeded")
	}
	_ = ftables.Rollback(tx)
	recordid.UnregisterField(missing)
	vendor = gtables.NewVendor(ftables.DBSource(db, "alpha", dbType))
	if !vendor.Get(types.NewCode("V9")) || count("23:V9") != len(files)-1 {
		t.Errorf("after the failed delete: vendor there %v, files %d", vendor.Get(types.NewCode("V9")), count("23:V9"))
	}

	// a deleted vendor takes its files along (with triggers); a delete without — a posting's —
	// leaves them
	if !vendor.Delete(true) {
		t.Fatalf("delete V9: %v", vendor.TriggerError())
	}
	if count("23:V9") != 0 || count("23:V2") != 1 {
		t.Errorf("after deleting V9: V9 %d, V2 %d", count("23:V9"), count("23:V2"))
	}
	vendor = gtables.NewVendor(ftables.DBSource(db, "alpha", dbType))
	if !vendor.Get(types.NewCode("V2")) || !vendor.Delete(false) || count("23:V2") != 1 {
		t.Errorf("a delete without triggers took the files: %d", count("23:V2"))
	}
	// a temporary vendor's delete touches no stored file
	temp := gtables.NewVendor(ftables.DBSource(db, "alpha", dbType))
	if err := temp.InitTemporary(db, "alpha", dbType); err != nil {
		t.Fatal(err)
	}
	temp.No = "V3"
	if !temp.Insert(false) || !temp.Delete(true) || count("23:V3") != 1 {
		t.Errorf("a temporary delete took the files: %d", count("23:V3"))
	}
}

// The table API: the content is never served by the generic BLOB route (sensitive), and the
// rows of the attachments list are those of the tables the user may read
func TestAttachmentRowRestriction(t *testing.T) {
	if _, ok := blobField(&gtables.DocumentAttachment{}, "content"); ok {
		t.Error("the generic BLOB route serves an attachment's content")
	}
	reader := &session.Session{UserID: "R", HasRoles: true, Permissions: map[string]session.TablePermission{
		"DOCUMENT_ATTACHMENT": {Read: true}, "VENDOR": {Read: true},
	}}
	field, allowed, restricted := rowRestriction(gtables.DocumentAttachmentTableName, reader)
	if !restricted || field != "table_id" || len(allowed) != 2 {
		t.Fatalf("restriction %q %v %v", field, allowed, restricted)
	}
	rec := &gtables.DocumentAttachment{Table_id: gtables.VendorTableID}
	if !rowAllowed(rec, gtables.DocumentAttachmentTableName, reader) {
		t.Error("a vendor's attachment hidden from a vendor reader")
	}
	rec.Table_id = gtables.CustomerTableID
	if rowAllowed(rec, gtables.DocumentAttachmentTableName, reader) {
		t.Error("a customer's attachment shown to a user who may not read customers")
	}
	if _, _, restricted := rowRestriction(gtables.DocumentAttachmentTableName, &session.Session{IsSuper: true}); restricted {
		t.Error("SUPER restricted")
	}
}
