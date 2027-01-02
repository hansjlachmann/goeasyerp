package navigate_test

import (
	"database/sql"
	"fmt"
	"slices"
	"testing"

	_ "github.com/mattn/go-sqlite3"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/navigate"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func company(t *testing.T) ftables.Source {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	must(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	must(t, tables.CreateCompanyTables(db, "TEST", database.DBTypeSQLite))
	return ftables.DBSource(db, "TEST", database.DBTypeSQLite)
}

func as(t *testing.T, access *session.Session) {
	t.Helper()
	access.Company, access.Language, access.HasRoles = "TEST", "en-US", true
	fcodeunits.SetCurrentContext("U", "U", "TEST", "en-US")
	fcodeunits.SetCurrentAccess(access)
	t.Cleanup(fcodeunits.ClearCurrentContext)
}

func attach(t *testing.T, src ftables.Source, rec recordid.Described, fileName string) int {
	t.Helper()
	id, err := recordid.Format(rec)
	must(t, err)
	attachment := gtables.NewDocumentAttachment(src)
	attachment.Record_id = types.Text(id.String())
	attachment.File_name = types.Text(fileName)
	attachment.Content = []byte(fileName)
	must(t, attachment.InsertOrError(true))
	return attachment.Entry_no
}

func postedDoc(t *testing.T, src ftables.Source, no, date string) *gtables.PostedDocument {
	t.Helper()
	doc := gtables.NewPostedDocument(src)
	doc.Document_no, doc.Posting_date = types.Code(no), types.MustDate(date)
	must(t, doc.InsertOrError(true))
	return doc
}

// attachmentLines: what the Document Attachment lines count, and the entry numbers of the
// attachments their filter opens
func attachmentLines(t *testing.T, src ftables.Source, docNoFilter, dateFilter string) (count int, opened []int, lines int) {
	t.Helper()
	docEntry := gtables.NewDocumentEntry(src)
	must(t, docEntry.InitTemporary(src.GetDB(), src.GetCompany(), src.GetDBType()))
	must(t, navigate.FindRecords(docEntry, docNoFilter, dateFilter))
	for found := docEntry.FindSet(); found; found = docEntry.Next() {
		if docEntry.Table_id != gtables.DocumentAttachmentTableID {
			if docEntry.Attachment_filter != "" {
				t.Errorf("%s has an attachment filter", docEntry.Table_name)
			}
			continue
		}
		lines++
		count += docEntry.No_of_records
		if docEntry.Page_id != 1173 || docEntry.Table_name != "Document Attachment" || docEntry.Attachment_filter == "" ||
			docEntry.Document_no_filter != "" || docEntry.No_filter != "" || docEntry.Posting_date_filter != "" {
			t.Errorf("line: page %d, %q, filter %q", docEntry.Page_id, docEntry.Table_name, docEntry.Attachment_filter)
		}
		attachment := gtables.NewDocumentAttachment(src)
		attachment.SetFilter("entry_no", docEntry.Attachment_filter.String())
		for ok := attachment.FindSet(); ok; ok = attachment.Next() {
			opened = append(opened, attachment.Entry_no)
		}
	}
	return count, opened, lines
}

// Navigate counts the attachments of the documents found — on the Posted Document and on the
// posted invoice and credit memo headers — and its filter opens exactly those
func TestNavigateAttachments(t *testing.T) {
	src := company(t)
	as(t, &session.Session{IsSuper: true})
	d1 := postedDoc(t, src, "D1", "2026-01-15")
	later := postedDoc(t, src, "D1", "2026-02-01")
	other := postedDoc(t, src, "D2", "2026-01-15")
	salesInvHeader := gtables.NewSalesInvoiceHeader(src)
	salesInvHeader.No, salesInvHeader.Posting_date = "D1", types.MustDate("2026-01-15")
	must(t, salesInvHeader.InsertOrError(false))
	salesCrMemoHeader := gtables.NewSalesCrMemoHeader(src)
	salesCrMemoHeader.No, salesCrMemoHeader.Posting_date = "D1", types.MustDate("2026-01-15")
	must(t, salesCrMemoHeader.InsertOrError(false))
	purchInvHeader := gtables.NewPurchInvHeader(src)
	purchInvHeader.No, purchInvHeader.Posting_date = "D1", types.MustDate("2026-01-15")
	must(t, purchInvHeader.InsertOrError(false))
	purchCrMemoHdr := gtables.NewPurchCrMemoHdr(src)
	purchCrMemoHdr.No, purchCrMemoHdr.Posting_date = "D1", types.MustDate("2026-01-15")
	must(t, purchCrMemoHdr.InsertOrError(false))
	vendor := gtables.NewVendor(src)
	vendor.No = "D1"
	must(t, vendor.InsertOrError(false))

	if count, _, lines := attachmentLines(t, src, "D1", ""); count != 0 || lines != 0 {
		t.Errorf("without attachments: %d lines, count %d", lines, count)
	}

	want := []int{attach(t, src, d1, "a"), attach(t, src, d1, "b")}
	attach(t, src, other, "not D1")
	want = append(want, attach(t, src, salesInvHeader, "c"), attach(t, src, salesCrMemoHeader, "d"))
	attach(t, src, vendor, "not a posted document")
	want = append(want, attach(t, src, purchInvHeader, "e"), attach(t, src, purchCrMemoHdr, "f"))
	lateEntry := attach(t, src, later, "another date")

	if count, opened, lines := attachmentLines(t, src, "D1", "2026-01-15"); lines != 1 || count != len(want) || !slices.Equal(opened, want) {
		t.Errorf("D1 on 15 January: %d lines, count %d, opens %v, want %v", lines, count, opened, want)
	}
	if count, opened, _ := attachmentLines(t, src, "D1", ""); count != len(want)+1 || !slices.Equal(opened, append(want, lateEntry)) {
		t.Errorf("D1 on any date: count %d, opens %v", count, opened)
	}
	if count, opened, _ := attachmentLines(t, src, "", "2026-02-01.."); count != 1 || !slices.Equal(opened, []int{lateEntry}) {
		t.Errorf("February: count %d, opens %v", count, opened)
	}
	if _, _, lines := attachmentLines(t, src, "", ""); lines != 0 {
		t.Errorf("no filters: %d lines", lines)
	}
}

// The attachments of a header are counted only when Navigate finds the header (Read on its
// table), and the line needs Read on Document Attachment
func TestNavigateAttachmentsPermissions(t *testing.T) {
	src := company(t)
	as(t, &session.Session{IsSuper: true})
	onDocument := attach(t, src, postedDoc(t, src, "D1", "2026-01-15"), "a")
	purchInvHeader := gtables.NewPurchInvHeader(src)
	purchInvHeader.No, purchInvHeader.Posting_date = "D1", types.MustDate("2026-01-15")
	must(t, purchInvHeader.InsertOrError(false))
	attach(t, src, purchInvHeader, "b")

	read := session.TablePermission{Read: true}
	as(t, &session.Session{Permissions: map[string]session.TablePermission{"DOCUMENT_ATTACHMENT": read, "POSTED_DOCUMENT": read}})
	if count, opened, _ := attachmentLines(t, src, "D1", ""); count != 1 || !slices.Equal(opened, []int{onDocument}) {
		t.Errorf("without Read on Purch. Inv. Header: count %d, opens %v", count, opened)
	}
	as(t, &session.Session{Permissions: map[string]session.TablePermission{"PURCH_INV_HEADER": read, "POSTED_DOCUMENT": read}})
	if _, _, lines := attachmentLines(t, src, "D1", ""); lines != 0 {
		t.Errorf("without Read on Document Attachment: %d lines", lines)
	}
}

// More attachments than one filter holds are more lines, each opening the attachments it counts
func TestNavigateManyAttachments(t *testing.T) {
	src := company(t)
	as(t, &session.Session{IsSuper: true})
	doc, other := postedDoc(t, src, "D1", "2026-01-15"), postedDoc(t, src, "D2", "2026-01-15")
	var want []int
	for i := range 700 { // every second one: no ranges
		want = append(want, attach(t, src, doc, fmt.Sprintf("f%d", i)))
		attach(t, src, other, fmt.Sprintf("f%d", i))
	}
	count, opened, lines := attachmentLines(t, src, "D1", "")
	if lines < 2 || count != len(want) || !slices.Equal(opened, want) {
		t.Errorf("%d lines, count %d, %d opened, want %d", lines, count, len(opened), len(want))
	}
}
