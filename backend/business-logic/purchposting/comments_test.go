package purchposting_test

import (
	"testing"

	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// purchComments: the number of comment lines of a document
func purchComments(t *testing.T, src ftables.Source, docType gtables.PurchCommentLineDocument_type, no types.Code) int {
	t.Helper()
	purchCommentLine := gtables.NewPurchCommentLine(src)
	purchCommentLine.SetRange("document_type", docType)
	purchCommentLine.SetRange("no", no)
	return purchCommentLine.Count()
}

func addPurchComment(t *testing.T, purchHeader *gtables.PurchaseHeader) {
	t.Helper()
	purchCommentLine := gtables.NewPurchCommentLine(purchHeader)
	purchCommentLine.Document_type = gtables.PurchCommentLineDocument_type(purchHeader.Document_type)
	purchCommentLine.No = purchHeader.No
	purchCommentLine.Line_no = 10000
	purchCommentLine.Comment = "Deliver to the back door"
	must(t, purchCommentLine.InsertOrError(true))
}

// An order's comments go to its receipt and invoice only with the setup's Copy Comments Order
// to Receipt / Order to Invoice; an invoice's comments always go to the posted invoice
func TestPostCopiesCommentsBySetup(t *testing.T) {
	src := demoCompany(t)

	purchSetup := gtables.GetPurchasesPayablesSetup(src)
	if !purchSetup.Copy_comments_order_to_receipt || !purchSetup.Copy_comments_order_to_invoice {
		t.Fatal("the demo setup copies the comments of orders")
	}

	// the setup's defaults: the order's comment on the receipt and the invoice
	order := newDocument(t, src, gtables.PurchaseHeader_Document_type.Order, "V00010")
	addLine(t, order, 10000, gtables.PurchaseLine_Type.Item, "1000", "1")
	addPurchComment(t, order)
	reread(t, order)
	order.Vendor_invoice_no = "COMMENTS-1"
	purchPost := post(t, order, true, true)
	if n := purchComments(t, src, gtables.PurchCommentLine_Document_type.Receipt, purchPost.ReceiptNo); n != 1 {
		t.Errorf("receipt comments = %d, want 1", n)
	}
	if n := purchComments(t, src, gtables.PurchCommentLine_Document_type.PostedInvoice, purchPost.InvoiceNo); n != 1 {
		t.Errorf("invoice comments = %d, want 1", n)
	}

	// switched off: none
	purchSetup.Copy_comments_order_to_receipt = false
	purchSetup.Copy_comments_order_to_invoice = false
	must(t, purchSetup.ModifyOrError(false))
	order = newDocument(t, src, gtables.PurchaseHeader_Document_type.Order, "V00010")
	addLine(t, order, 10000, gtables.PurchaseLine_Type.Item, "1000", "1")
	addPurchComment(t, order)
	reread(t, order)
	order.Vendor_invoice_no = "COMMENTS-2"
	purchPost = post(t, order, true, true)
	if n := purchComments(t, src, gtables.PurchCommentLine_Document_type.Receipt, purchPost.ReceiptNo); n != 0 {
		t.Errorf("receipt comments with the setup off = %d, want 0", n)
	}
	if n := purchComments(t, src, gtables.PurchCommentLine_Document_type.PostedInvoice, purchPost.InvoiceNo); n != 0 {
		t.Errorf("invoice comments with the setup off = %d, want 0", n)
	}

	// an invoice is not an order: its comments go to the posted invoice all the same
	invoice := newDocument(t, src, gtables.PurchaseHeader_Document_type.Invoice, "V00010")
	addLine(t, invoice, 10000, gtables.PurchaseLine_Type.Item, "1000", "1")
	addPurchComment(t, invoice)
	reread(t, invoice)
	invoice.Vendor_invoice_no = "COMMENTS-3"
	purchPost = post(t, invoice, true, true)
	if n := purchComments(t, src, gtables.PurchCommentLine_Document_type.PostedInvoice, purchPost.InvoiceNo); n != 1 {
		t.Errorf("posted invoice comments of an invoice = %d, want 1", n)
	}
}
