package handlers

import (
	"database/sql"
	"fmt"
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
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/securitylog"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// An attachment of a posted document — a Posted Document, a posted sales or purchase invoice or
// credit memo — is deleted only by SUPER, as a security event; others are refused, whatever
// their permissions
func TestDeletePostedAttachment(t *testing.T) {
	for _, d := range attachmentDatabases(t) {
		t.Run(string(d.dbType), func(t *testing.T) { deletePostedAttachment(t, d.db, d.dbType) })
	}
}

func deletePostedAttachment(t *testing.T, db *sql.DB, dbType database.DBType) {
	events := captureSecurityEvents(t)
	logins = newLoginGuard()
	t.Cleanup(func() { logins = newLoginGuard() })
	src := ftables.DBSource(db, "alpha", dbType)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	postedDoc := gtables.NewPostedDocument(src)
	postedDoc.Document_no, postedDoc.Posting_date = "R1", types.MustDate("2026-10-15")
	ok(postedDoc.InsertOrError(true))
	salesInvHeader := gtables.NewSalesInvoiceHeader(src)
	salesInvHeader.No = "SI1"
	ok(salesInvHeader.InsertOrError(false))
	salesCrMemoHeader := gtables.NewSalesCrMemoHeader(src)
	salesCrMemoHeader.No = "SC1"
	ok(salesCrMemoHeader.InsertOrError(false))
	purchInvHeader := gtables.NewPurchInvHeader(src)
	purchInvHeader.No = "PI1"
	ok(purchInvHeader.InsertOrError(false))
	purchCrMemoHdr := gtables.NewPurchCrMemoHdr(src)
	purchCrMemoHdr.No = "PC1"
	ok(purchCrMemoHdr.InsertOrError(false))

	for _, table := range []string{"Posted_Document", "Sales_Invoice_Header", "Sales_Cr_Memo_Header", "Purch_Inv_Header", "Purch_Cr_Memo_Hdr"} {
		p := gtables.NewPermission(ftables.DBSource(db, "", dbType))
		p.Role_id, p.Table_name = "N8N", types.NewCode(table)
		p.Can_read, p.Can_insert, p.Can_modify, p.Can_delete = true, true, true, true
		ok(p.InsertOrError(false))
	}
	fcodeunits.SetCurrentContext("ADMIN", "Admin", "alpha", "en-US")
	fcodeunits.SetCurrentAccess(&session.Session{UserID: "ADMIN", HasRoles: true, IsSuper: true})
	token, err := codeunits.NewAPITokens(db, "alpha", dbType).(*codeunits.APITokens).CreateToken("N8N", "alpha", "test", time.Now().AddDate(0, 1, 0).Format("2006-01-02"))
	fcodeunits.ClearCurrentContext()
	ok(err)

	config := middleware.JWTConfig{SecretKey: []byte("test-secret"), CookieName: "openerp_session", TokenExpiry: time.Hour}
	cache := middleware.NewSessionCache()
	defer cache.Stop()
	app := fiber.New()
	app.Use(middleware.AuthMiddleware(config, db, dbType, cache, NewPermissionLoader(db, dbType), NewCompanyAccess(db, dbType), NewAPITokens(db, dbType)))
	NewAttachmentsHandler(db, dbType).Register(app.Group("/api", middleware.UserContext()))
	n8n := attachmentClient{t, app, token}

	// SUPER has no API token: the same endpoint with SUPER's session
	superApp := fiber.New()
	superApp.Use(func(c *fiber.Ctx) error {
		c.Locals("session", &session.Session{UserID: "ADMIN", HasRoles: true, IsSuper: true, Company: "alpha", Language: "en-US"})
		return c.Next()
	})
	NewAttachmentsHandler(db, dbType).Register(superApp.Group("/api", middleware.UserContext()))
	super := attachmentClient{t, superApp, ""}

	posted := func() (list []securitylog.Event) {
		for _, e := range events() {
			if e.Kind.String() == "Posted Attachment Deleted" {
				list = append(list, e)
			}
		}
		return list
	}
	for i, rec := range []recordid.Described{postedDoc, salesInvHeader, salesCrMemoHeader, purchInvHeader, purchCrMemoHdr} {
		id, err := recordid.Format(rec)
		ok(err)
		attachment := gtables.NewDocumentAttachment(src)
		attachment.Record_id, attachment.File_name, attachment.Content = types.Text(id.String()), "receipt.pdf", []byte("%PDF-1.4 receipt")
		ok(attachment.InsertOrError(true))
		path := fmt.Sprintf("/api/attachments/%d", attachment.Entry_no)

		if a := n8n.do("DELETE", path, nil, ""); a.status != 400 || !strings.Contains(string(a.body), "Only a user with the SUPER role") {
			t.Errorf("%s: a user without SUPER: %d %s", id, a.status, a.body)
		}
		if n := len(posted()); n != i {
			t.Errorf("%s: a refused delete is an event (%d)", id, n)
		}
		if !attachment.Get(attachment.Entry_no) {
			t.Fatalf("%s: the attachment is gone", id)
		}
		if a := super.do("DELETE", path, nil, ""); a.status != 200 {
			t.Errorf("%s: SUPER: %d %s", id, a.status, a.body)
		}
		if attachment.Get(attachment.Entry_no) {
			t.Errorf("%s: the attachment is still there", id)
		}
		list := posted()
		if len(list) != i+1 {
			t.Errorf("%s: %d events, want %d", id, len(list), i+1)
		} else if e := list[i]; e.UserID != "ADMIN" || e.Company != "alpha" || !strings.Contains(e.Details, "receipt.pdf") || !strings.Contains(e.Details, id.String()) {
			t.Errorf("%s: event %+v", id, e)
		}
	}

	// a file on a record that is not posted: deleted as before, no event
	if a := n8n.upload("23:V1", "terms.pdf", []byte("%PDF-1.4 terms")); a.status != 201 {
		t.Fatalf("upload: %d %s", a.status, a.body)
	} else if a := n8n.do("DELETE", fmt.Sprintf("/api/attachments/%d", int(a.entry(t)["entry_no"].(float64))), nil, ""); a.status != 200 {
		t.Errorf("delete on a vendor: %d %s", a.status, a.body)
	}
	if n := len(posted()); n != 5 {
		t.Errorf("%d events after a delete on a vendor, want 5", n)
	}
}

// Page 933 Posted Documents: each record has the entry numbers of its attachments, which its
// Attachments action filters page 1173 with
func TestPostedDocumentsPage(t *testing.T) {
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ok(pages.GetRegistry().LoadPages())
	db := attachmentDatabases(t)[0].db
	src := ftables.DBSource(db, "alpha", database.DBTypeSQLite)
	var last int
	for _, no := range []types.Code{"R1", "R2", "R3"} {
		postedDoc := gtables.NewPostedDocument(src)
		postedDoc.Document_no, postedDoc.Posting_date = no, types.MustDate("2026-10-15")
		ok(postedDoc.InsertOrError(true))
		if no == "R3" { // its attachments were deleted by SUPER
			continue
		}
		id, err := recordid.Format(postedDoc)
		ok(err)
		for _, file := range []string{"a.pdf", "b.pdf"} {
			attachment := gtables.NewDocumentAttachment(src)
			attachment.Record_id, attachment.File_name, attachment.Content = types.Text(id.String()), types.Text(file), []byte(file)
			ok(attachment.InsertOrError(true))
			last = attachment.Entry_no
		}
	}
	h := NewTablesHandler(db)
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("session", &session.Session{IsSuper: true, HasRoles: true, Company: "alpha", Language: "en-US"})
		return c.Next()
	})
	app.Get("/api/tables/:table/list", h.ListRecords)
	status, out := getJSON(t, app, "/api/tables/Posted_Document/list?page_id=933")
	data, _ := out["data"].(map[string]interface{})
	rows, _ := data["records"].([]interface{})
	if status != 200 || len(rows) != 3 {
		t.Fatalf("list: %d %v", status, out)
	}
	want := []string{fmt.Sprintf("%d..%d", last-3, last-2), fmt.Sprintf("%d..%d", last-1, last), "0"}
	for i, r := range rows {
		row := r.(map[string]interface{})
		if row["attachment_filter"] != want[i] {
			t.Errorf("%v: attachment filter %v, want %q", row["document_no"], row["attachment_filter"], want[i])
		}
	}
	if n := rows[0].(map[string]interface{})["no_of_attachments"]; n != float64(2) {
		t.Errorf("No. of Attachments %v, want 2", n)
	}

	// the filter opens page 1173 with these attachments (Navigate's line has the same kind)
	for filter, want := range map[string]int{want[0]: 2, fmt.Sprintf("%d..%d|%d", last-3, last-2, last): 3, "0": 0} {
		filters := url.QueryEscape(fmt.Sprintf(`[{"field":"entry_no","expression":%q}]`, filter))
		status, out := getJSON(t, app, "/api/tables/Document_Attachment/list?page_id=1173&filters="+filters)
		data, _ := out["data"].(map[string]interface{})
		records, _ := data["records"].([]interface{})
		if status != 200 || len(records) != want {
			t.Errorf("Document Attachments filtered with %q: %d, %d records, want %d", filter, status, len(records), want)
		}
	}
}
