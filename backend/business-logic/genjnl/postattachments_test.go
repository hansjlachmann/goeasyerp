package genjnl

import (
	"slices"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

func attach(t *testing.T, rec recordid.Described, src ftables.Source, fileName, content string) {
	t.Helper()
	id, err := recordid.Format(rec)
	must(t, err)
	attachment := gtables.NewDocumentAttachment(src)
	attachment.Record_id = types.Text(id.String())
	attachment.File_name = types.Text(fileName)
	attachment.Content = []byte(content)
	must(t, attachment.InsertOrError(true))
}

// attachedTo: the names of the files on a record, by entry number
func attachedTo(t *testing.T, src ftables.Source, rec recordid.Described) []string {
	t.Helper()
	id, err := recordid.Format(rec)
	must(t, err)
	attachment := gtables.NewDocumentAttachment(src)
	attachment.SetRange("record_id", types.Text(id.String()))
	names := []string{}
	for found := attachment.FindSet(); found; found = attachment.Next() {
		if attachment.Table_id != id.TableID() {
			t.Errorf("%s on %s: table %d", attachment.File_name, id, attachment.Table_id)
		}
		names = append(names, attachment.File_name.String())
	}
	return names
}

func wantAttached(t *testing.T, src ftables.Source, rec recordid.Described, want ...string) {
	t.Helper()
	if got := attachedTo(t, src, rec); !slices.Equal(got, want) {
		id, _ := recordid.Format(rec)
		t.Errorf("%s has %v, want %v", id, got, want)
	}
}

// onJournalLines: the attachments whose Record ID is a general journal line
func onJournalLines(src ftables.Source) int {
	attachment := gtables.NewDocumentAttachment(src)
	attachment.SetRange("table_id", gtables.GenJournalLineTableID)
	return attachment.Count()
}

func postedDocument(t *testing.T, src ftables.Source, documentNo string, postingDate types.Date) *gtables.PostedDocument {
	t.Helper()
	postedDoc := gtables.NewPostedDocument(src)
	must(t, postedDoc.GetOrError(map[string]interface{}{"document_no": types.Code(documentNo), "posting_date": postingDate}))
	return postedDoc
}

func attachmentBatch(t *testing.T, src ftables.Source) {
	t.Helper()
	batch := gtables.NewGenJournalBatch(src)
	batch.Journal_template_name, batch.Name = "GENERAL", "RECEIPTS"
	must(t, batch.InsertOrError(true))
}

// Posting moves the lines' attachments to one Posted Document per document; the same file on two
// lines of a document is kept once; no attachment is left for a new line to show
func TestPostMovesAttachments(t *testing.T) { postMovesAttachments(t, demoCompany(t)) }

func TestPostMovesAttachmentsPostgres(t *testing.T) { postMovesAttachments(t, demoCompanyPostgres(t)) }

func postMovesAttachments(t *testing.T, src ftables.Source) {
	attachmentBatch(t, src)
	first := addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 10000, docNo: "R1", accNo: "1210", amount: "100"})
	second := addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 20000, docNo: "R1", accNo: "1230", amount: "-100"})
	third := addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 30000, docNo: "R2", accNo: "1210", amount: "50", balNo: "1230"})
	addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 40000, docNo: "R3", accNo: "1210", amount: "10", balNo: "1230"})
	first.Description = "Taxi and train"
	must(t, first.ModifyOrError(true))
	attach(t, first, src, "taxi.pdf", "%PDF-1.4 taxi")
	attach(t, second, src, "train.pdf", "%PDF-1.4 train")
	attach(t, second, src, "taxi copy.pdf", "%PDF-1.4 taxi")
	attach(t, third, src, "hotel.pdf", "%PDF-1.4 hotel")

	_, err := postBatch(t, src, "GENERAL", "RECEIPTS")
	must(t, err)

	r1 := postedDocument(t, src, "R1", first.Posting_date)
	wantAttached(t, src, r1, "taxi.pdf", "train.pdf")
	wantAttached(t, src, postedDocument(t, src, "R2", third.Posting_date), "hotel.pdf")
	if r1.Description != "Taxi and train" || r1.Source_code != first.Source_code || r1.Created_at.IsZero() {
		t.Errorf("posted document: description %q, source code %q, created at %s", r1.Description, r1.Source_code, r1.Created_at)
	}
	r1.CalcFields("no_of_attachments")
	if r1.No_of_attachments != 2 {
		t.Errorf("No. of Attachments %d, want 2", r1.No_of_attachments)
	}
	// R3 has no attachment: no record
	if n := gtables.NewPostedDocument(src).Count(); n != 2 {
		t.Errorf("%d posted documents, want 2", n)
	}
	if n := onJournalLines(src); n != 0 {
		t.Errorf("%d attachments left on journal lines", n)
	}
	newLine := gtables.NewGenJournalLine(src)
	newLine.SetRange("journal_batch_name", types.Code("RECEIPTS"))
	if !newLine.FindFirst() || newLine.Line_no != first.Line_no {
		t.Fatalf("no new line %d", first.Line_no)
	}
	wantAttached(t, src, newLine)
}

// Two postings with the same Document No. and Posting Date share the Posted Document
func TestPostAttachmentsSameDocumentTwice(t *testing.T) {
	src := demoCompany(t)
	attachmentBatch(t, src)
	var line *gtables.GenJournalLine
	for _, file := range []string{"one.pdf", "two.pdf"} {
		line = addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 50000, docNo: "R1", accNo: "1210", amount: "100", balNo: "1230"})
		attach(t, line, src, file, "%PDF-1.4 "+file)
		_, err := postBatch(t, src, "GENERAL", "RECEIPTS")
		must(t, err)
	}
	wantAttached(t, src, postedDocument(t, src, "R1", line.Posting_date), "one.pdf", "two.pdf")
}

// With a posting number series the document is posted under another number than the line's: the
// Posted Document has the number Navigate finds the entries by
func TestPostAttachmentsPostingNoSeries(t *testing.T) {
	src := demoCompany(t)
	attachmentBatch(t, src)
	line := addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 10000, docNo: "X1", accNo: "1210", amount: "10", balNo: "1230"})
	line.Posting_no_series = "GJNL-SALES"
	must(t, line.ModifyOrError(true))
	attach(t, line, src, "receipt.pdf", "%PDF-1.4 receipt")
	_, err := postBatch(t, src, "GENERAL", "RECEIPTS")
	must(t, err)
	wantAttached(t, src, postedDocument(t, src, "GS00001", line.Posting_date), "receipt.pdf")
}

// An empty line (no account, no amount) is not posted but deleted with the batch: its file goes
// to the document of the line before it, or of the first line posted when it is above them
func TestPostAttachmentOnEmptyLine(t *testing.T) {
	src := demoCompany(t)
	attachmentBatch(t, src)
	line := addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 10000, docNo: "R1", accNo: "1210", amount: "10", balNo: "1230"})
	addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 20000, docNo: "R2", accNo: "1210", amount: "10", balNo: "1230"})
	addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 30000, docNo: "R3", accNo: "1210", amount: "10", balNo: "1230"})
	for lineNo, file := range map[int]string{5000: "above.pdf", 25000: "between.pdf"} {
		empty := newJnlLine(src, "GENERAL", "RECEIPTS", lineNo)
		must(t, empty.InsertOrError(true))
		attach(t, empty, src, file, "%PDF-1.4 "+file)
	}
	_, err := postBatch(t, src, "GENERAL", "RECEIPTS")
	must(t, err)
	wantAttached(t, src, postedDocument(t, src, "R1", line.Posting_date), "above.pdf")
	wantAttached(t, src, postedDocument(t, src, "R2", line.Posting_date), "between.pdf")
	if n := onJournalLines(src); n != 0 {
		t.Errorf("%d attachments left on journal lines", n)
	}
}

// A refused posting and Preview Posting leave the attachments on the lines
func TestPostRefusedOrPreviewedKeepsAttachments(t *testing.T) {
	refusedOrPreviewed(t, demoCompany(t))
}

func TestPostRefusedOrPreviewedKeepsAttachmentsPostgres(t *testing.T) {
	refusedOrPreviewed(t, demoCompanyPostgres(t))
}

func refusedOrPreviewed(t *testing.T, src ftables.Source) {
	attachmentBatch(t, src)
	line := addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 10000, docNo: "R1", accNo: "1210", amount: "100", balNo: "1230"})
	attach(t, line, src, "taxi.pdf", "%PDF-1.4 taxi")
	_, err := GenJnlPostPreview(line)
	must(t, err)
	wantAttached(t, src, line, "taxi.pdf")

	addLine(t, src, "GENERAL", "RECEIPTS", lineSpec{lineNo: 20000, docNo: "R2", accNo: "1210", amount: "50"})
	if _, err := postBatch(t, src, "GENERAL", "RECEIPTS"); err == nil {
		t.Fatal("an unbalanced batch was posted")
	}
	wantAttached(t, src, line, "taxi.pdf")
	if n := gtables.NewPostedDocument(src).Count(); n != 0 {
		t.Errorf("%d posted documents", n)
	}
}

// A recurring journal keeps its lines, and their attachments stay on them
func TestPostRecurringKeepsAttachments(t *testing.T) {
	src := demoCompany(t)
	recurringJournal(t, src)
	line := recurringLine(t, src, 10000, gtables.GenJournalLine_Recurring_method.FFixed, "1210", "100")
	recurringLine(t, src, 20000, gtables.GenJournalLine_Recurring_method.FFixed, "1230", "-100")
	attach(t, line, src, "contract.pdf", "%PDF-1.4 contract")
	result, err := postBatch(t, src, "RECURRING", "DEFAULT")
	must(t, err)
	if result.RegisterNo == 0 {
		t.Fatal("nothing posted")
	}
	wantAttached(t, src, line, "contract.pdf")
	if n := gtables.NewPostedDocument(src).Count(); n != 0 {
		t.Errorf("%d posted documents", n)
	}
}
