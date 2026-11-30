package reports_test

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/demodata"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/itemjnl"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/itemprice"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/purchposting"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/salesposting"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/format"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// itemCompany: the demo data with its sales and purchases posted (open orders of both)
func itemCompany(t *testing.T) ftables.Source {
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
		PurchPost:       func(src ftables.Source) demodata.PurchPoster { return purchposting.NewPurchPost(src) },
	})
	mustOK(t, err)
	tx, err := ftables.BeginTransaction(db)
	mustOK(t, err)
	t.Cleanup(func() { _ = ftables.Rollback(tx) })
	return ftables.DBSource(tx, "demo", database.DBTypeSQLite)
}

func qtyText(d types.Decimal) string { return format.Decimal(d, "0:5", "en-US") }

// runItemReport: a printed report run with options and request filters
func runItemReport(t *testing.T, src ftables.Source, id int, options map[string]string, filters map[string][]ftables.FieldFilter) string {
	t.Helper()
	result, err := reports.Execute(id, src.GetDB(), src.GetCompany(), src.GetDBType(),
		reports.RunOptions{Output: reports.OutputPDF, Options: options, Filters: filters})
	mustOK(t, err)
	if result.Pages == 0 {
		t.Fatalf("report %d: no printout", id)
	}
	return printedTexts(result, 0)
}

// The inventory reports print from the demo data; their quantities and totals agree with the
// item ledger, the open order lines and the item prices
func TestItemReports(t *testing.T) {
	src := itemCompany(t)
	period := "2026-01-01..2026-10-06"

	// an item sold this year (its sale entries name the customer)
	sale := gtables.NewItemLedgerEntry(src)
	sale.SetRange("entry_type", gtables.ItemLedgerEntry_Entry_type.Sale)
	sale.SetRange("source_type", gtables.ItemLedgerEntry_Source_type.Customer)
	sale.SetRange("posting_date", types.NewDate(2026, 1, 1), types.NewDate(2026, 10, 6))
	if !sale.FindLast() {
		t.Fatal("the demo has no sales this year")
	}
	itemNo := sale.Item_no.String()
	oneItem := func(extra ...ftables.FieldFilter) map[string][]ftables.FieldFilter {
		return map[string][]ftables.FieldFilter{"Item": append([]ftables.FieldFilter{{Field: "no", Expression: itemNo}}, extra...)}
	}
	item := gtables.NewItem(src)
	mustOK(t, item.GetOrError(types.Code(itemNo)))
	mustOK(t, item.SetFlowFilter("date_filter", "..2026-10-06"))
	item.CalcFields("quantity_on_hand", "net_change")

	// 706: the running inventory ends at the inventory on the period's last day
	texts := runItemReport(t, src, reports.InventoryTransactionDetailID, nil, oneItem(ftables.FieldFilter{Field: "date_filter", Expression: period}))
	wantVendorPrinted(t, reports.InventoryTransactionDetailID, texts, itemNo, qtyText(item.Net_change))

	// 712 and 713: the item's sales; the customer it was sold to
	stats := gtables.NewItem(src)
	mustOK(t, stats.GetOrError(types.Code(itemNo)))
	mustOK(t, stats.SetFlowFilter("date_filter", period))
	stats.CalcFields("sales_lcy", "cogs_lcy")
	texts = runItemReport(t, src, reports.InventorySalesStatisticsID, nil, oneItem(ftables.FieldFilter{Field: "date_filter", Expression: period}))
	wantVendorPrinted(t, reports.InventorySalesStatisticsID, texts, amountText(stats.Sales_lcy), amountText(stats.Sales_lcy.Sub(stats.Cogs_lcy)))
	// 713 lists the sales to customers (not those posted in the item journal without one)
	custSales := gtables.NewItemLedgerEntry(src)
	custSales.SetRange("item_no", types.Code(itemNo))
	custSales.SetRange("entry_type", gtables.ItemLedgerEntry_Entry_type.Sale)
	custSales.SetRange("source_type", gtables.ItemLedgerEntry_Source_type.Customer)
	custSales.SetRange("posting_date", types.NewDate(2026, 1, 1), types.NewDate(2026, 10, 6))
	mustOK(t, custSales.CalcSums("amount"))
	soldToCustomers := custSales.Amount.Neg()
	texts = runItemReport(t, src, reports.InventoryCustomerSalesID, nil, oneItem(ftables.FieldFilter{Field: "date_filter", Expression: period}))
	wantVendorPrinted(t, reports.InventoryCustomerSalesID, texts, sale.Source_no.String(), amountText(soldToCustomers))
	if strings.Contains(texts, "-"+amountText(soldToCustomers)) {
		t.Errorf("customer sales prints the sale negative: %s", texts)
	}

	// 714: a vendor the item was bought from
	purchase := gtables.NewItemLedgerEntry(src)
	purchase.SetRange("entry_type", gtables.ItemLedgerEntry_Entry_type.Purchase)
	purchase.SetRange("source_type", gtables.ItemLedgerEntry_Source_type.Vendor)
	if !purchase.FindFirst() {
		t.Fatal("the demo has no purchases from vendors")
	}
	texts = runItemReport(t, src, reports.InventoryVendorPurchasesID, nil, map[string][]ftables.FieldFilter{"Item": {{Field: "no", Expression: purchase.Item_no.String()}}})
	wantVendorPrinted(t, reports.InventoryVendorPurchasesID, texts, purchase.Source_no.String())

	// 711: the item with the largest sales first
	all := gtables.NewItem(src)
	var topNo string
	var topSales types.Decimal
	for found := all.FindSetBuffered(); found; found = all.Next() {
		all.CalcFields("sales_lcy")
		if all.Sales_lcy.GreaterThan(topSales) {
			topSales, topNo = all.Sales_lcy, all.No.String()
		}
	}
	texts = runList(t, src, reports.InventoryTop10ListID, map[string]string{"show": "1", "no_of_items": "3"})
	wantVendorPrinted(t, reports.InventoryTop10ListID, texts, "|1|", topNo, amountText(topSales))
	if strings.Index(texts, topNo) > strings.Index(texts, "|2|") {
		t.Errorf("top 10: %s is not first: %s", topNo, texts)
	}

	// 708 and 709: the open order lines' outstanding amount
	salesLine := gtables.NewSalesLine(src)
	salesLine.SetRange("document_type", gtables.SalesLine_Document_type.Order)
	salesLine.SetRange("type", gtables.SalesLine_Type.Item)
	salesLine.SetFilter("outstanding_quantity", "<>0")
	mustOK(t, salesLine.CalcSums("outstanding_amount_lcy"))
	if salesLine.Outstanding_amount_lcy.IsZero() || !salesLine.FindFirst() {
		t.Fatal("the demo has no open sales order lines")
	}
	texts = runList(t, src, reports.InventoryOrderDetailsID, nil)
	wantVendorPrinted(t, reports.InventoryOrderDetailsID, texts, salesLine.Document_no.String(), amountText(salesLine.Outstanding_amount_lcy))
	purchLine := gtables.NewPurchaseLine(src)
	purchLine.SetRange("document_type", gtables.PurchaseLine_Document_type.Order)
	purchLine.SetRange("type", gtables.PurchaseLine_Type.Item)
	purchLine.SetFilter("outstanding_quantity", "<>0")
	mustOK(t, purchLine.CalcSums("outstanding_amount_lcy"))
	if purchLine.Outstanding_amount_lcy.IsZero() || !purchLine.FindFirst() {
		t.Fatal("the demo has no open purchase order lines")
	}
	texts = runList(t, src, reports.InventoryPurchaseOrdersID, nil)
	wantVendorPrinted(t, reports.InventoryPurchaseOrdersID, texts, purchLine.Document_no.String(), amountText(purchLine.Outstanding_amount_lcy))

	// 707: the projected balance after all periods is the inventory plus purchase orders less
	// sales orders
	planItem := gtables.NewItem(src)
	mustOK(t, planItem.GetOrError(salesLine.No))
	planItem.CalcFields("quantity_on_hand", "qty_on_purch_order", "qty_on_sales_order")
	projected := planItem.Quantity_on_hand.Add(planItem.Qty_on_purch_order).Sub(planItem.Qty_on_sales_order)
	texts = runItemReport(t, src, reports.InventoryAvailabilityPlanID, map[string]string{"starting_date": "2026-10-01", "period_length": "1M"},
		map[string][]ftables.FieldFilter{"Item": {{Field: "no", Expression: salesLine.No.String()}}})
	wantVendorPrinted(t, reports.InventoryAvailabilityPlanID, texts, qtyText(planItem.Qty_on_sales_order), qtyText(projected))

	// 718: an open order line past its shipment date
	backOrder := gtables.NewSalesLine(src)
	mustOK(t, backOrder.GetOrError(map[string]interface{}{"document_type": salesLine.Document_type, "document_no": salesLine.Document_no, "line_no": salesLine.Line_no}))
	backOrder.Shipment_date = types.NewDate(2026, 9, 1)
	mustOK(t, backOrder.ModifyOrError(false))
	texts = runList(t, src, reports.InventorySalesBackOrdersID, nil)
	wantVendorPrinted(t, reports.InventorySalesBackOrdersID, texts, backOrder.Document_no.String(), salesLine.No.String())

	// 717: an item whose reorder point is above what will be available, ordered in multiples
	reorder := gtables.NewItem(src)
	mustOK(t, reorder.GetOrError(types.Code(itemNo)))
	reorder.CalcFields("quantity_on_hand", "qty_on_purch_order", "qty_on_sales_order")
	available := reorder.Quantity_on_hand.Add(reorder.Qty_on_purch_order).Sub(reorder.Qty_on_sales_order)
	reorder.Reorder_point = available.Add(types.NewDecimalFromInt(5))
	reorder.Reorder_quantity = types.NewDecimalFromInt(4)
	mustOK(t, reorder.ModifyOrError(false))
	texts = runList(t, src, reports.InventoryReordersID, nil)
	wantVendorPrinted(t, reports.InventoryReordersID, texts, itemNo, qtyText(available), qtyText(types.NewDecimalFromInt(8)))

	// 715: the item's price as the sales lines find it; 716: its costs
	itemPrice := gtables.NewItemPrice(src)
	itemPrice.Item_no = types.Code(itemNo)
	itemPrice.Unit_of_measure_code = item.Base_unit_of_measure
	itemPrice.Starting_date = types.NewDate(2026, 10, 6)
	mustOK(t, itemprice.FindPrice(itemPrice))
	texts = runItemReport(t, src, reports.PriceListID, map[string]string{"date": "2026-10-06"}, oneItem())
	wantVendorPrinted(t, reports.PriceListID, texts, itemNo, amountText(itemPrice.Unit_price))
	texts = runItemReport(t, src, reports.InventoryCostAndPriceListID, nil, oneItem())
	wantVendorPrinted(t, reports.InventoryCostAndPriceListID, texts, itemNo, amountText(item.Last_direct_cost))

	// 724: the open inbound entries' remaining quantity is the inventory
	texts = runItemReport(t, src, reports.ItemAgeCompositionID, map[string]string{"ending_date": "2026-10-06", "show": "1"}, oneItem())
	wantVendorPrinted(t, reports.ItemAgeCompositionID, texts, itemNo, qtyText(item.Quantity_on_hand))

	// 722: a counting sheet of a batch, the calculated quantity only when asked
	line := gtables.NewItemJournalLine(src)
	line.Journal_template_name = "PHYS"
	line.Journal_batch_name = "COUNT"
	line.Line_no = 10000
	line.Item_no = types.Code(itemNo)
	line.Description = item.Description
	line.Qty_calculated = types.NewDecimalFromInt(4321)
	line.Phys_inventory = true
	mustOK(t, line.InsertOrError(false))
	batch := map[string][]ftables.FieldFilter{"ItemJournalLine": {{Field: "journal_batch_name", Expression: "COUNT"}}}
	texts = runItemReport(t, src, reports.PhysInventoryListID, map[string]string{"show_calculated_qty": "true"}, batch)
	wantVendorPrinted(t, reports.PhysInventoryListID, texts, itemNo, "4,321")
	texts = runItemReport(t, src, reports.PhysInventoryListID, nil, batch)
	if strings.Contains(texts, "4,321") {
		t.Errorf("phys. inventory list prints the calculated quantity without being asked: %s", texts)
	}
}
