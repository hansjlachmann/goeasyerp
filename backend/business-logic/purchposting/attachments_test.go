package purchposting_test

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

// Posting an invoice, a credit memo or an order moves the header's attachments — the vendor's
// PDF — to the posted document
func TestPostMovesAttachments(t *testing.T) {
	src := demoCompany(t)
	invoice := newDocument(t, src, gtables.PurchaseHeader_Document_type.Invoice, "V00010")
	invoice.Vendor_invoice_no = "ATT-1"
	addLine(t, invoice, 10000, gtables.PurchaseLine_Type.Item, "1000", "1")
	attachPDF(t, src, invoice, "vendor invoice.pdf")
	invoicePost := post(t, invoice, true, true)
	purchInvHeader := gtables.NewPurchInvHeader(src)
	must(t, purchInvHeader.GetOrError(invoicePost.InvoiceNo))
	wantAttached(t, src, purchInvHeader, "vendor invoice.pdf")
	wantAttached(t, src, invoice)

	crMemo := newDocument(t, src, gtables.PurchaseHeader_Document_type.CreditMemo, "V00010")
	crMemo.Vendor_cr_memo_no = "ATT-2"
	addLine(t, crMemo, 10000, gtables.PurchaseLine_Type.Item, "1000", "1")
	attachPDF(t, src, crMemo, "vendor credit memo.pdf")
	crMemoPost := post(t, crMemo, true, true)
	purchCrMemoHdr := gtables.NewPurchCrMemoHdr(src)
	must(t, purchCrMemoHdr.GetOrError(crMemoPost.CrMemoNo))
	wantAttached(t, src, purchCrMemoHdr, "vendor credit memo.pdf")
	wantAttached(t, src, crMemo)

	order := newDocument(t, src, gtables.PurchaseHeader_Document_type.Order, "V00010")
	order.Vendor_invoice_no = "ATT-3"
	addLine(t, order, 10000, gtables.PurchaseLine_Type.Item, "1000", "1")
	attachPDF(t, src, order, "order confirmation.pdf")
	orderPost := post(t, order, true, true)
	must(t, purchInvHeader.GetOrError(orderPost.InvoiceNo))
	wantAttached(t, src, purchInvHeader, "order confirmation.pdf")
	wantAttached(t, src, order)
}
