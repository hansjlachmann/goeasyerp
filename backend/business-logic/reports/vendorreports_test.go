package reports_test

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/demodata"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/itemjnl"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/purchposting"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

const vendorReportsToday = "2026-10-06"

// purchaseCompany: the demo data with its purchases posted (orders open, receipts and invoices
// posted from the vendors) and a cash purchase invoice paid when posted, in a transaction
func purchaseCompany(t *testing.T) (ftables.Source, *purchposting.PurchPost) {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	mustOK(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	mustOK(t, tables.CreateCompanyTables(db, "demo", database.DBTypeSQLite))
	_, err = demodata.Create(db, "demo", database.DBTypeSQLite, demodata.Options{
		Today:           time.Date(2026, 10, 6, 0, 0, 0, 0, time.Local),
		ItemJnlPostLine: func(src ftables.Source) demodata.ItemJnlPoster { return itemjnl.NewItemJnlPostLine(src) },
		PurchPost:       func(src ftables.Source) demodata.PurchPoster { return purchposting.NewPurchPost(src) },
	})
	mustOK(t, err)
	tx, err := ftables.BeginTransaction(db)
	mustOK(t, err)
	t.Cleanup(func() { _ = ftables.Rollback(tx) })
	src := ftables.DBSource(tx, "demo", database.DBTypeSQLite)

	// a cash purchase: the invoice and its payment from the cash account
	purchHeader := gtables.NewPurchaseHeader(src)
	purchHeader.Document_type = gtables.PurchaseHeader_Document_type.Invoice
	mustOK(t, purchHeader.InsertOrError(true))
	mustOK(t, purchHeader.Validate("buy_from_vendor_no", types.Code("V00010")))
	mustOK(t, purchHeader.Validate("posting_date", types.NewDate(2026, 10, 5)))
	mustOK(t, purchHeader.Validate("payment_method_code", types.Code("CASH")))
	mustOK(t, purchHeader.Validate("vendor_invoice_no", types.Code("CASH-REPORTS")))
	mustOK(t, purchHeader.ModifyOrError(true))
	purchLine := gtables.NewPurchaseLine(src)
	purchLine.Document_type = gtables.PurchaseLine_Document_type.Invoice
	purchLine.Document_no = purchHeader.No
	purchLine.Line_no = 10000
	mustOK(t, purchLine.Validate("type", gtables.PurchaseLine_Type.GLAccount))
	mustOK(t, purchLine.Validate("no", types.Code("4130")))
	mustOK(t, purchLine.Validate("quantity", types.NewDecimalFromInt(1)))
	mustOK(t, purchLine.Validate("direct_unit_cost", types.NewDecimalFromInt(400)))
	mustOK(t, purchLine.InsertOrError(true))
	mustOK(t, purchHeader.GetOrError(map[string]interface{}{"document_type": int(purchHeader.Document_type), "no": purchHeader.No}))
	purchHeader.Invoice = true
	purchPost := purchposting.NewPurchPost(src)
	mustOK(t, purchPost.Run(purchHeader))
	return src, purchPost
}

// openVendorRemaining: the open vendor entries' remaining amount (LCY) posted up to the date
func openVendorRemaining(t *testing.T, src ftables.Source, date types.Date) types.Decimal {
	t.Helper()
	vendLedgEntry := gtables.NewVendorLedgerEntry(src)
	vendLedgEntry.SetRange("open", true)
	vendLedgEntry.SetRange("posting_date", types.Date{}, date)
	mustOK(t, vendLedgEntry.CalcSums("remaining_amt_lcy"))
	return vendLedgEntry.Remaining_amt_lcy
}

func wantVendorPrinted(t *testing.T, id int, texts string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(texts, w) {
			t.Errorf("report %d does not print %q", id, w)
		}
	}
}

// The vendor and purchase reports print from the demo data with its purchases; their totals
// agree with the ledgers and the open orders
func TestVendorReports(t *testing.T) {
	src, cashPurchase := purchaseCompany(t)
	today := types.NewDate(2026, 10, 6)
	open := openVendorRemaining(t, src, today)

	// 305: the total balance is the open entries' remaining amount
	texts := runList(t, src, reports.VendorSummaryAgingID, map[string]string{"starting_date": vendorReportsToday, "period_length": "30D"})
	wantVendorPrinted(t, reports.VendorSummaryAgingID, texts, "V00010", amountText(open))

	// 307 and 308: the open orders' outstanding amount
	purchLine := gtables.NewPurchaseLine(src)
	purchLine.SetRange("document_type", gtables.PurchaseLine_Document_type.Order)
	mustOK(t, purchLine.CalcSums("outstanding_amount_lcy"))
	outstanding := purchLine.Outstanding_amount_lcy
	if outstanding.IsZero() {
		t.Fatal("the demo has no open purchase orders")
	}
	texts = runList(t, src, reports.VendorOrderSummaryID, map[string]string{"starting_date": vendorReportsToday, "period_length": "1M"})
	wantVendorPrinted(t, reports.VendorOrderSummaryID, texts, amountText(outstanding))
	purchLine.SetFilter("outstanding_quantity", "<>0")
	if !purchLine.FindFirst() {
		t.Fatal("no outstanding order line")
	}
	texts = runList(t, src, reports.VendorOrderDetailID, nil)
	wantVendorPrinted(t, reports.VendorOrderDetailID, texts, purchLine.Document_no.String(), amountText(outstanding))

	// 310: every vendor's name, also on the last, partly filled row
	vend := gtables.NewVendor(src)
	names := []string{}
	for found := vend.FindSetBuffered(); found; found = vend.Next() {
		names = append(names, vend.Name.String())
	}
	texts = runList(t, src, reports.VendorLabelsID, nil)
	wantVendorPrinted(t, reports.VendorLabelsID, texts, names[0], names[len(names)-1])

	// 311: the vendor with the largest purchases first; the total of all vendors
	var topName string
	var topPurchases, allPurchases types.Decimal
	for found := vend.FindSetBuffered(); found; found = vend.Next() {
		vend.CalcFields("purchases_lcy")
		allPurchases = allPurchases.Add(vend.Purchases_lcy)
		if vend.Purchases_lcy.GreaterThan(topPurchases) {
			topPurchases, topName = vend.Purchases_lcy, vend.Name.String()
		}
	}
	texts = runList(t, src, reports.VendorTop10ListID, map[string]string{"show": "1", "no_of_vendors": "3"})
	wantVendorPrinted(t, reports.VendorTop10ListID, texts, "|1|", topName, amountText(topPurchases), amountText(allPurchases))
	if strings.Index(texts, topName) > strings.Index(texts, "|2|") {
		t.Errorf("top 10: %s is not first: %s", topName, texts)
	}

	// 312, 313, 317, 320: the demo vendor's purchases, items, entries and catalog
	texts = runList(t, src, reports.PurchaseStatisticsID, map[string]string{"starting_date": "2026-07-01", "period_length": "1M"})
	wantVendorPrinted(t, reports.PurchaseStatisticsID, texts, "V00010")
	texts = runList(t, src, reports.VendorItemPurchasesID, nil)
	wantVendorPrinted(t, reports.VendorItemPurchasesID, texts, "V00010", "1000")
	texts = runList(t, src, reports.VendorRegisterID, nil)
	wantVendorPrinted(t, reports.VendorRegisterID, texts, "V00010", cashPurchase.InvoiceNo.String())
	texts = runList(t, src, reports.VendorItemCatalogID, nil)
	wantVendorPrinted(t, reports.VendorItemCatalogID, texts, "V00010", "NP-A4-80")

	// 321: on today the balance is what is open; the cash invoice, paid when posted, is not in it
	texts = runList(t, src, reports.VendorBalanceToDateID, map[string]string{"ending_date": vendorReportsToday})
	wantVendorPrinted(t, reports.VendorBalanceToDateID, texts, amountText(open))
	if strings.Contains(texts, cashPurchase.InvoiceNo.String()) {
		t.Errorf("balance to date lists the paid cash invoice %s", cashPurchase.InvoiceNo)
	}

	// 329: without a period the ending balances are the vendors' balances
	var balance types.Decimal
	for found := vend.FindSetBuffered(); found; found = vend.Next() {
		vend.CalcFields("balance_lcy")
		balance = balance.Add(vend.Balance_lcy)
	}
	texts = runList(t, src, reports.VendorTrialBalanceID, nil)
	wantVendorPrinted(t, reports.VendorTrialBalanceID, texts, amountText(balance))

	// 411: the cash payment and the invoice it settled
	payment := gtables.NewVendorLedgerEntry(src)
	payment.SetRange("document_no", cashPurchase.InvoiceNo)
	payment.SetRange("document_type", gtables.VendorLedgerEntry_Document_type.Payment)
	if !payment.FindFirst() {
		t.Fatal("no payment of the cash invoice")
	}
	result, err := reports.Execute(reports.VendorPaymentReceiptID, src.GetDB(), src.GetCompany(), src.GetDBType(),
		reports.RunOptions{Output: reports.OutputPDF, Context: payment})
	mustOK(t, err)
	texts = printedTexts(result, 0)
	wantVendorPrinted(t, reports.VendorPaymentReceiptID, texts, cashPurchase.InvoiceNo.String(), "CASH-REPORTS", amountText(payment.Amount))
	if result.Pages != 1 {
		t.Errorf("payment receipt: %d pages, want 1 (the payment under the cursor)", result.Pages)
	}
}

// 321 counts back through the application register: an invoice paid later is open on a date
// before its payment, with its amount
func TestVendorBalanceToDateBeforePayment(t *testing.T) {
	src, cashPurchase := purchaseCompany(t)
	invoice := gtables.NewVendorLedgerEntry(src)
	invoice.SetRange("document_no", cashPurchase.InvoiceNo)
	invoice.SetRange("document_type", gtables.VendorLedgerEntry_Document_type.Invoice)
	if !invoice.FindFirst() || invoice.Open {
		t.Fatal("the cash invoice is not posted and closed")
	}
	// the payment's application moved a day later: on the invoice's date it was still open
	entryApplication := gtables.NewEntryApplication(src)
	entryApplication.SetRange("ledger_entry_no", invoice.Entry_no)
	if !entryApplication.FindFirst() {
		t.Fatal("the cash invoice's application is not in the register")
	}
	entryApplication.Posting_date = types.NewDate(2026, 10, 6)
	mustOK(t, entryApplication.ModifyOrError(false))
	texts := runList(t, src, reports.VendorBalanceToDateID, map[string]string{"ending_date": "2026-10-05"})
	wantVendorPrinted(t, reports.VendorBalanceToDateID, texts, cashPurchase.InvoiceNo.String(), amountText(invoice.Amount_lcy))
}
