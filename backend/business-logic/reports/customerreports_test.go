package reports_test

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/demodata"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/itemjnl"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/salesposting"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// salesCompany: the demo data with its sales posted (orders open, shipments and invoices posted
// to the customers, the cash sale paid when posted); returns the cash sale's posted invoice
func salesCompany(t *testing.T) (ftables.Source, *gtables.SalesInvoiceHeader) {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	mustOK(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	mustOK(t, tables.CreateCompanyTables(db, "demo", database.DBTypeSQLite))
	_, err = demodata.Create(db, "demo", database.DBTypeSQLite, demodata.Options{
		Today:           time.Date(2026, 10, 6, 0, 0, 0, 0, time.Local),
		ItemJnlPostLine: func(src ftables.Source) demodata.ItemJnlPoster { return itemjnl.NewItemJnlPostLine(src) },
		SalesPost:       func(src ftables.Source) demodata.SalesPoster { return salesposting.NewSalesPost(src) },
	})
	mustOK(t, err)
	src := ftables.DBSource(db, "demo", database.DBTypeSQLite)
	cashInvoice := gtables.NewSalesInvoiceHeader(src)
	cashInvoice.SetRange("payment_method_code", types.Code("CASH"))
	if !cashInvoice.FindLast() {
		t.Fatal("the demo has no cash sale")
	}
	return src, cashInvoice
}

// The customer, sales and salesperson reports print from the demo data with its sales; their
// totals agree with the ledgers and the open orders
func TestCustomerReports(t *testing.T) {
	src, cashInvoice := salesCompany(t)
	today := types.NewDate(2026, 10, 6)
	custLedgEntry := gtables.NewCustomerLedgerEntry(src)
	custLedgEntry.SetRange("open", true)
	custLedgEntry.SetRange("posting_date", types.Date{}, today)
	mustOK(t, custLedgEntry.CalcSums("remaining_amt_lcy"))
	open := custLedgEntry.Remaining_amt_lcy

	// 105: the total balance is the open entries' remaining amount
	texts := runList(t, src, reports.CustomerSummaryAgingID, map[string]string{"starting_date": "2026-10-06", "period_length": "30D"})
	wantVendorPrinted(t, reports.CustomerSummaryAgingID, texts, "C00010", amountText(open))

	// 107 and 108: the open orders' outstanding amount
	salesLine := gtables.NewSalesLine(src)
	salesLine.SetRange("document_type", gtables.SalesLine_Document_type.Order)
	mustOK(t, salesLine.CalcSums("outstanding_amount_lcy"))
	outstanding := salesLine.Outstanding_amount_lcy
	if outstanding.IsZero() {
		t.Fatal("the demo has no open sales orders")
	}
	texts = runList(t, src, reports.CustomerOrderSummaryID, map[string]string{"starting_date": "2026-10-06", "period_length": "1M"})
	wantVendorPrinted(t, reports.CustomerOrderSummaryID, texts, amountText(outstanding))
	salesLine.SetFilter("outstanding_quantity", "<>0")
	if !salesLine.FindFirst() {
		t.Fatal("no outstanding order line")
	}
	texts = runList(t, src, reports.CustomerOrderDetailID, nil)
	wantVendorPrinted(t, reports.CustomerOrderDetailID, texts, salesLine.Document_no.String(), amountText(outstanding))

	// 110: every customer's name, also on the last, partly filled row
	cust := gtables.NewCustomer(src)
	names := []string{}
	for found := cust.FindSetBuffered(); found; found = cust.Next() {
		names = append(names, cust.Name.String())
	}
	texts = runList(t, src, reports.CustomerLabelsID, nil)
	wantVendorPrinted(t, reports.CustomerLabelsID, texts, names[0], names[len(names)-1])

	// 111: the customer with the largest sales first; the total of all customers
	var topName string
	var topSales, allSales, balance types.Decimal
	for found := cust.FindSetBuffered(); found; found = cust.Next() {
		cust.CalcFields("sales_lcy", "balance_lcy")
		allSales = allSales.Add(cust.Sales_lcy)
		balance = balance.Add(cust.Balance_lcy)
		if cust.Sales_lcy.GreaterThan(topSales) {
			topSales, topName = cust.Sales_lcy, cust.Name.String()
		}
	}
	texts = runList(t, src, reports.CustomerTop10ListID, map[string]string{"show": "1", "no_of_customers": "3"})
	wantVendorPrinted(t, reports.CustomerTop10ListID, texts, "|1|", topName, amountText(topSales), amountText(allSales))
	if strings.Index(texts, topName) > strings.Index(texts, "|2|") {
		t.Errorf("top 10: %s is not first: %s", topName, texts)
	}

	// 112, 113, 103: the demo customer's sales, items and entries
	texts = runList(t, src, reports.SalesStatisticsID, map[string]string{"starting_date": "2026-07-01", "period_length": "1M"})
	wantVendorPrinted(t, reports.SalesStatisticsID, texts, "C00010")
	texts = runList(t, src, reports.CustomerItemSalesID, nil)
	wantVendorPrinted(t, reports.CustomerItemSalesID, texts, cashInvoice.Sell_to_customer_no.String())
	texts = runList(t, src, reports.CustomerRegisterID, nil)
	wantVendorPrinted(t, reports.CustomerRegisterID, texts, cashInvoice.Sell_to_customer_no.String(), cashInvoice.No.String())

	// 114 and 115: a salesperson's sales are the sales of the entries carrying them; the
	// commission is the salesperson's Commission % of them
	salesperson := gtables.NewSalespersonPurchaser(src)
	mustOK(t, salesperson.GetOrError(types.Code("JB")))
	custLedgEntry.Reset()
	custLedgEntry.SetRange("salesperson_code", salesperson.Code)
	mustOK(t, custLedgEntry.CalcSums("sales_lcy", "profit_lcy"))
	if custLedgEntry.Sales_lcy.IsZero() {
		t.Fatal("the demo has no sales of salesperson JB")
	}
	texts = runList(t, src, reports.SalespersonSalesStatisticsID, nil)
	wantVendorPrinted(t, reports.SalespersonSalesStatisticsID, texts, "JB", amountText(custLedgEntry.Sales_lcy), amountText(custLedgEntry.Profit_lcy))
	custLedgEntry.SetFilter("document_type", "2|3")
	mustOK(t, custLedgEntry.CalcSums("sales_lcy"))
	texts = runFiltered(t, src, reports.SalespersonCommissionID, map[string][]ftables.FieldFilter{
		"Salesperson": {{Field: "code", Expression: "JB"}}})
	wantVendorPrinted(t, reports.SalespersonCommissionID, texts, amountText(custLedgEntry.Sales_lcy))

	// 121: on today the balance is what is open; the cash invoice, paid when posted, is not in it
	texts = runList(t, src, reports.CustomerBalanceToDateID, map[string]string{"ending_date": "2026-10-06"})
	wantVendorPrinted(t, reports.CustomerBalanceToDateID, texts, amountText(open))
	if strings.Contains(texts, "|"+cashInvoice.No.String()+"|") {
		t.Errorf("balance to date lists the paid cash invoice %s", cashInvoice.No)
	}

	// 129: without a period the ending balances are the customers' balances
	texts = runList(t, src, reports.CustomerTrialBalanceID, nil)
	wantVendorPrinted(t, reports.CustomerTrialBalanceID, texts, amountText(balance))

	// 212: the cash payment and the invoice it settled
	payment := gtables.NewCustomerLedgerEntry(src)
	payment.SetRange("document_no", cashInvoice.No)
	payment.SetRange("document_type", gtables.CustomerLedgerEntry_Document_type.Payment)
	if !payment.FindFirst() {
		t.Fatal("no payment of the cash invoice")
	}
	result, err := reports.Execute(reports.CustomerPaymentReceiptID, src.GetDB(), src.GetCompany(), src.GetDBType(),
		reports.RunOptions{Output: reports.OutputPDF, Context: payment})
	mustOK(t, err)
	texts = printedTexts(result, 0)
	wantVendorPrinted(t, reports.CustomerPaymentReceiptID, texts, cashInvoice.No.String(), amountText(payment.Amount.Neg()))
	if result.Pages != 1 {
		t.Errorf("payment receipt: %d pages, want 1 (the payment under the cursor)", result.Pages)
	}
}

// 113: the amount and profit of the items sold to a customer agree with its customer entries
// (sales of items only: the cash sale's customer bought one item line)
func TestCustomerItemSalesSigns(t *testing.T) {
	src, cashInvoice := salesCompany(t)
	line := gtables.NewSalesInvoiceLine(src)
	line.SetRange("document_no", cashInvoice.No)
	if !line.FindFirst() {
		t.Fatal("the cash invoice has no line")
	}
	texts := runFiltered(t, src, reports.CustomerItemSalesID, map[string][]ftables.FieldFilter{"Customer": {
		{Field: "no", Expression: cashInvoice.Sell_to_customer_no.String()},
		{Field: "date_filter", Expression: cashInvoice.Posting_date.String()}}})
	wantVendorPrinted(t, reports.CustomerItemSalesID, texts, line.No.String(), "2", amountText(line.Amount))
	if strings.Contains(texts, "-"+amountText(line.Amount)) {
		t.Errorf("customer/item sales prints the sale negative: %s", texts)
	}
}

// runFiltered: a printed report run with request filters per data item
func runFiltered(t *testing.T, src ftables.Source, id int, filters map[string][]ftables.FieldFilter) string {
	t.Helper()
	result, err := reports.Execute(id, src.GetDB(), src.GetCompany(), src.GetDBType(), reports.RunOptions{Output: reports.OutputPDF, Filters: filters})
	mustOK(t, err)
	if result.Pages == 0 {
		t.Fatalf("report %d: no printout", id)
	}
	return printedTexts(result, 0)
}
