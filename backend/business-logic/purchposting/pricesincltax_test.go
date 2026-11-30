package purchposting_test

import (
	"strings"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// A purchase invoice with Prices Including Tax: the direct unit cost includes the VAT, the line's
// amount and its discount are without it; posting credits the vendor with the cost as entered,
// the expense and the purchase VAT apart
func TestPostPurchasePricesIncludingVAT(t *testing.T) {
	src := vatCompany(t)
	invoice := newDocument(t, src, gtables.PurchaseHeader_Document_type.Invoice, "V00010")
	must(t, invoice.Validate("prices_including_tax", true))
	must(t, invoice.Validate("vendor_invoice_no", types.Code("V-INCL")))
	must(t, invoice.ModifyOrError(true))
	line := addLine(t, invoice, 10000, gtables.PurchaseLine_Type.GLAccount, "4130", "2")
	must(t, line.Validate("direct_unit_cost", dec("125")))
	must(t, line.Validate("line_discount_percent", dec("10")))
	must(t, line.ModifyOrError(true))
	line = getLine(t, invoice, 10000)
	wantDec(t, "line discount amount", line.Line_discount_amount, dec("20"))
	wantDec(t, "amount", line.Amount, dec("180"))
	wantDec(t, "amount including VAT", line.Amount_including_tax, dec("225"))
	wantDec(t, "unit cost", line.Unit_cost, dec("90"))

	reread(t, invoice)
	purchPost := post(t, invoice, false, false)
	glBalance(t, src, purchPost.InvoiceNo)
	wantDec(t, "expense", glAmount(t, src, purchPost.InvoiceNo, "4130"), dec("180"))
	wantDec(t, "purchase VAT", glAmount(t, src, purchPost.InvoiceNo, "1440"), dec("45"))
	wantDec(t, "vendor entry", vendEntry(t, src, purchPost.InvoiceNo).Amount, dec("-225"))
	posted := gtables.NewPurchInvHeader(src)
	must(t, posted.GetOrError(purchPost.InvoiceNo))
	if !posted.Prices_including_tax {
		t.Error("the posted invoice does not say its prices include the tax")
	}
	// the printout shows the cost without the VAT, matching the line amount and the totals
	text := printTexts(t, src, 406, posted)
	if !strings.Contains(text, "|100.00|") || strings.Contains(text, "|125.00|") {
		t.Errorf("posted invoice printout: %s", text)
	}
}

// Switching Prices Including Tax on a document converts its lines' costs, so their amounts stay;
// an item's cost from the vendor includes the tax on such a document, its unit cost does not;
// a vendor's Prices Including Tax goes onto its documents
func TestPurchasePricesIncludingTaxSwitch(t *testing.T) {
	src := vatCompany(t)
	order := newDocument(t, src, gtables.PurchaseHeader_Document_type.Order, "V00010")
	addLine(t, order, 10000, gtables.PurchaseLine_Type.GLAccount, "4130", "1")
	line := getLine(t, order, 10000)
	must(t, line.Validate("direct_unit_cost", dec("100")))
	must(t, line.ModifyOrError(true))
	addLine(t, order, 20000, gtables.PurchaseLine_Type.Item, "1000", "1")
	itemLine := getLine(t, order, 20000)
	exclCost, exclUnitCost := itemLine.Direct_unit_cost, itemLine.Unit_cost

	reread(t, order)
	must(t, order.Validate("prices_including_tax", true))
	must(t, order.ModifyOrError(true))
	line = getLine(t, order, 10000)
	wantDec(t, "cost including VAT", line.Direct_unit_cost, dec("125"))
	wantDec(t, "amount", line.Amount, dec("100"))
	wantDec(t, "amount including VAT", line.Amount_including_tax, dec("125"))

	// a new item line takes the vendor's cost with the VAT
	addLine(t, order, 30000, gtables.PurchaseLine_Type.Item, "1000", "1")
	itemLine = getLine(t, order, 30000)
	wantDec(t, "item cost including VAT", itemLine.Direct_unit_cost, exclCost.Mul(dec("1.25")))
	wantDec(t, "item unit cost", itemLine.Unit_cost, exclUnitCost)

	reread(t, order)
	must(t, order.Validate("prices_including_tax", false))
	must(t, order.ModifyOrError(true))
	line = getLine(t, order, 10000)
	wantDec(t, "cost without VAT again", line.Direct_unit_cost, dec("100"))
	wantDec(t, "amount", line.Amount, dec("100"))

	vend := gtables.NewVendor(src)
	must(t, vend.GetOrError(types.Code("V00010")))
	vend.Prices_including_tax = true
	must(t, vend.ModifyOrError(false))
	invoice := newDocument(t, src, gtables.PurchaseHeader_Document_type.Invoice, "V00010")
	if !invoice.Prices_including_tax {
		t.Error("the vendor's Prices Including Tax is not on its new invoice")
	}
}
