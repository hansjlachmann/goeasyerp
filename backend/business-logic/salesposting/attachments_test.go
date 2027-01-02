package salesposting_test

import (
	"slices"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

func attachPDF(t *testing.T, src ftables.Source, rec recordid.Described, fileName string) {
	t.Helper()
	id, err := recordid.Format(rec)
	must(t, err)
	attachment := gtables.NewDocumentAttachment(src)
	attachment.Record_id = types.Text(id.String())
	attachment.File_name = types.Text(fileName)
	attachment.Content = []byte("%PDF-1.4 " + fileName)
	must(t, attachment.InsertOrError(true))
}

func wantAttached(t *testing.T, src ftables.Source, rec recordid.Described, want ...string) {
	t.Helper()
	id, err := recordid.Format(rec)
	must(t, err)
	attachment := gtables.NewDocumentAttachment(src)
	attachment.SetRange("record_id", types.Text(id.String()))
	got := []string{}
	for found := attachment.FindSet(); found; found = attachment.Next() {
		if attachment.Table_id != id.TableID() {
			t.Errorf("%s on %s: table %d", attachment.File_name, id, attachment.Table_id)
		}
		got = append(got, attachment.File_name.String())
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s has %v, want %v", id, got, want)
	}
}

// Posting an invoice or a credit memo moves the header's attachments to the posted document
func TestPostMovesAttachments(t *testing.T) {
	src := demoCompany(t)
	invoice := newDocument(t, src, gtables.SalesHeader_Document_type.Invoice, "C00010")
	addLine(t, invoice, 10000, gtables.SalesLine_Type.Item, "1000", "1")
	attachPDF(t, src, invoice, "order from customer.pdf")
	invoicePost := post(t, invoice, true, true)
	salesInvHeader := gtables.NewSalesInvoiceHeader(src)
	must(t, salesInvHeader.GetOrError(invoicePost.InvoiceNo))
	wantAttached(t, src, salesInvHeader, "order from customer.pdf")
	wantAttached(t, src, invoice)

	crMemo := newDocument(t, src, gtables.SalesHeader_Document_type.CreditMemo, "C00010")
	addLine(t, crMemo, 10000, gtables.SalesLine_Type.Item, "1000", "1")
	attachPDF(t, src, crMemo, "complaint.pdf")
	crMemoPost := post(t, crMemo, true, true)
	salesCrMemoHeader := gtables.NewSalesCrMemoHeader(src)
	must(t, salesCrMemoHeader.GetOrError(crMemoPost.CrMemoNo))
	wantAttached(t, src, salesCrMemoHeader, "complaint.pdf")
	wantAttached(t, src, crMemo)
}

// An order keeps its attachments until it is deleted: the posting that invoices the rest moves
// them to its invoice, not to the shipment
func TestPostOrderMovesAttachmentsWhenDeleted(t *testing.T) {
	src := demoCompany(t)
	order := newDocument(t, src, gtables.SalesHeader_Document_type.Order, "C00010")
	line := addLine(t, order, 10000, gtables.SalesLine_Type.Item, "1000", "2")
	attachPDF(t, src, order, "order.pdf")
	must(t, line.Validate("qty_to_ship", dec("1")))
	must(t, line.ModifyOrError(true))
	post(t, order, true, true)
	wantAttached(t, src, order, "order.pdf")

	if !reread(t, order) {
		t.Fatal("the order is gone after a partial posting")
	}
	rest := post(t, order, true, true)
	if !rest.Deleted {
		t.Fatal("the order is still there")
	}
	salesInvHeader := gtables.NewSalesInvoiceHeader(src)
	must(t, salesInvHeader.GetOrError(rest.InvoiceNo))
	wantAttached(t, src, salesInvHeader, "order.pdf")
	wantAttached(t, src, order)
}
