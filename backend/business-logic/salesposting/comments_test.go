package salesposting_test

import (
	"testing"

	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// salesComments: the number of comment lines of a document
func salesComments(t *testing.T, src ftables.Source, docType gtables.SalesCommentLineDocument_type, no types.Code) int {
	t.Helper()
	salesCommentLine := gtables.NewSalesCommentLine(src)
	salesCommentLine.SetRange("document_type", docType)
	salesCommentLine.SetRange("no", no)
	return salesCommentLine.Count()
}

func addSalesComment(t *testing.T, salesHeader *gtables.SalesHeader) {
	t.Helper()
	salesCommentLine := gtables.NewSalesCommentLine(salesHeader)
	salesCommentLine.Document_type = gtables.SalesCommentLineDocument_type(salesHeader.Document_type)
	salesCommentLine.No = salesHeader.No
	salesCommentLine.Line_no = 10000
	salesCommentLine.Comment = "Call before delivery"
	must(t, salesCommentLine.InsertOrError(true))
}

// An order's comments go to its shipment and invoice only with the setup's Copy Comments Order
// to Shpt. / Order to Invoice; an invoice's comments always go to the posted invoice
func TestPostCopiesCommentsBySetup(t *testing.T) {
	src := demoCompany(t)
	salesSetup := gtables.GetSalesReceivablesSetup(src)
	if !salesSetup.Copy_comments_order_to_shpt || !salesSetup.Copy_comments_order_to_invoice {
		t.Fatal("the demo setup copies the comments of orders")
	}
	postOrder := func() *gtables.SalesHeader {
		order := newDocument(t, src, gtables.SalesHeader_Document_type.Order, "C00010")
		addLine(t, order, 10000, gtables.SalesLine_Type.Item, "1000", "1")
		addSalesComment(t, order)
		reread(t, order)
		return order
	}

	// the setup's defaults: the order's comment on the shipment and the invoice
	salesPost := post(t, postOrder(), true, true)
	if n := salesComments(t, src, gtables.SalesCommentLine_Document_type.Shipment, salesPost.ShipmentNo); n != 1 {
		t.Errorf("shipment comments = %d, want 1", n)
	}
	if n := salesComments(t, src, gtables.SalesCommentLine_Document_type.PostedInvoice, salesPost.InvoiceNo); n != 1 {
		t.Errorf("invoice comments = %d, want 1", n)
	}

	// switched off: none
	salesSetup.Copy_comments_order_to_shpt = false
	salesSetup.Copy_comments_order_to_invoice = false
	must(t, salesSetup.ModifyOrError(false))
	salesPost = post(t, postOrder(), true, true)
	if n := salesComments(t, src, gtables.SalesCommentLine_Document_type.Shipment, salesPost.ShipmentNo); n != 0 {
		t.Errorf("shipment comments with the setup off = %d, want 0", n)
	}
	if n := salesComments(t, src, gtables.SalesCommentLine_Document_type.PostedInvoice, salesPost.InvoiceNo); n != 0 {
		t.Errorf("invoice comments with the setup off = %d, want 0", n)
	}

	// an invoice is not an order: its comments go to the posted invoice all the same
	invoice := newDocument(t, src, gtables.SalesHeader_Document_type.Invoice, "C00010")
	addLine(t, invoice, 10000, gtables.SalesLine_Type.Item, "1000", "1")
	addSalesComment(t, invoice)
	reread(t, invoice)
	salesPost = post(t, invoice, true, true)
	if n := salesComments(t, src, gtables.SalesCommentLine_Document_type.PostedInvoice, salesPost.InvoiceNo); n != 1 {
		t.Errorf("posted invoice comments of an invoice = %d, want 1", n)
	}
}
