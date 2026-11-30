package reports

import (
	"sort"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/itemprice"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The inventory reports of the main menu (Items & Inventory → Item Reports), next to 701, 703,
// 1001 (itemresreports.go, registerreports.go) and the serial number reports 704/705:
//   - 706 Inventory - Transaction Detail: per item its ledger entries in the Date Filter, with
//     the inventory before the period and a running inventory;
//   - 707 Inventory - Availability Plan: per item the inventory, the sales orders' gross
//     requirement and the purchase orders' scheduled receipts by date — before the starting
//     date, five periods of the period length, after — and the projected available balance;
//   - 708 Inventory Order Details: per item its outstanding sales order lines;
//   - 709 Inventory Purchase Orders: per item its outstanding purchase order lines;
//   - 711 Inventory - Top 10 List: the items with the largest sales (LCY) or inventory;
//   - 712 Inventory - Sales Statistics: per item the quantity sold, sales, cost of goods sold
//     and profit (LCY) in the Date Filter;
//   - 713 Inventory - Customer Sales: per item the customers it was sold to (sale item entries:
//     invoiced quantity, amount, discount, profit);
//   - 714 Inventory - Vendor Purchases: per item the vendors it was bought from (purchase item
//     entries: invoiced quantity, amount);
//   - 715 Price List: the items' unit price for a customer or price group, currency and date
//     (codeunit 52), with the quantity discounts and the price after each;
//   - 716 Inventory - Cost and Price List: the items' costs, unit price and profit %;
//   - 717 Inventory - Reorders: the items whose available inventory (on hand + purchase orders −
//     sales orders) is below the reorder point, with the quantity to order (codeunit 5400);
//   - 718 Inventory - Sales Back Orders: per item its sales order lines past their shipment
//     date and not shipped;
//   - 722 Phys. Inventory List: a phys. inventory journal batch as a counting sheet (the
//     calculated quantity when asked, an empty column for the quantity counted);
//   - 724 Item Age Composition: per item the remaining quantity — or its value — of the open
//     inbound entries by age on the ending date: up to 30, 31–60, 61–90 and over 90 days.
const (
	InventoryTransactionDetailID = 706
	InventoryAvailabilityPlanID  = 707
	InventoryOrderDetailsID      = 708
	InventoryPurchaseOrdersID    = 709
	InventoryTop10ListID         = 711
	InventorySalesStatisticsID   = 712
	InventoryCustomerSalesID     = 713
	InventoryVendorPurchasesID   = 714
	PriceListID                  = 715
	InventoryCostAndPriceListID  = 716
	InventoryReordersID          = 717
	InventorySalesBackOrdersID   = 718
	PhysInventoryListID          = 722
	ItemAgeCompositionID         = 724

	// availabilityPlanPeriods: the periods of 707 between "before" and "after"
	availabilityPlanPeriods = 5
)

func init() {
	Register(InventoryTransactionDetailID, "inventory-transaction-detail", func() Report { return &inventoryTransactionDetail{} })
	Register(InventoryAvailabilityPlanID, "inventory-availability-plan", func() Report { return &inventoryAvailabilityPlan{} })
	Register(InventoryOrderDetailsID, "inventory-order-details", func() Report { return &inventoryOrderDetails{} })
	Register(InventoryPurchaseOrdersID, "inventory-purchase-orders", func() Report { return &inventoryPurchaseOrders{} })
	Register(InventoryTop10ListID, "inventory-top-10-list", func() Report { return &inventoryTop10List{} })
	Register(InventorySalesStatisticsID, "inventory-sales-statistics", func() Report { return &inventorySalesStatistics{} })
	Register(InventoryCustomerSalesID, "inventory-customer-sales", func() Report { return &inventoryCustomerSales{} })
	Register(InventoryVendorPurchasesID, "inventory-vendor-purchases", func() Report { return &inventoryVendorPurchases{} })
	Register(PriceListID, "price-list", func() Report { return &priceList{} })
	Register(InventoryCostAndPriceListID, "inventory-cost-and-price-list", func() Report { return &inventoryCostAndPriceList{} })
	Register(InventoryReordersID, "inventory-reorders", func() Report { return &inventoryReorders{} })
	Register(InventorySalesBackOrdersID, "inventory-sales-back-orders", func() Report { return &inventorySalesBackOrders{} })
	Register(PhysInventoryListID, "phys-inventory-list", func() Report { return &physInventoryList{} })
	Register(ItemAgeCompositionID, "item-age-composition", func() Report { return &itemAgeComposition{} })
}

// itemFilters are the request filters of the reports per item
var itemFilters = []string{"no", "search_description", "inventory_posting_group", "vendor_no"}

// itemFiltersWith: the item filters and some FlowFilters (date_filter, location_filter)
func itemFiltersWith(flowFilters ...string) []string {
	return append(append([]string{}, itemFilters...), flowFilters...)
}

// itemOrderLines: an item's outstanding sales or purchase order lines (at the item's Location
// Filter)
func itemOrderLines(rec interface {
	SetRange(field string, values ...interface{})
	SetFilter(field, expr string)
}, item *gtables.Item, documentType, lineType any) {
	rec.SetRange("document_type", documentType)
	rec.SetRange("type", lineType)
	rec.SetRange("no", item.No)
	rec.SetFilter("outstanding_quantity", "<>0")
	if item.Location_filter != "" {
		rec.SetFilter("location_code", item.Location_filter)
	}
}

// itemEntries: an item's ledger entries in the item's Date and Location Filters
func itemEntries(run *Run, item *gtables.Item) *gtables.ItemLedgerEntry {
	itemLedgEntry := gtables.NewItemLedgerEntry(run)
	itemLedgEntry.SetCurrentKey("item_no", "posting_date")
	itemLedgEntry.SetRange("item_no", item.No)
	if item.Date_filter != "" {
		itemLedgEntry.SetFilter("posting_date", item.Date_filter)
	}
	if item.Location_filter != "" {
		itemLedgEntry.SetFilter("location_code", item.Location_filter)
	}
	return itemLedgEntry
}

// Report 706 Inventory - Transaction Detail
type inventoryTransactionDetail struct {
	item    *gtables.Item
	running types.Decimal
}

func (r *inventoryTransactionDetail) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFiltersWith("date_filter", "location_filter"),
			OnPreDataItem: headWithFilters[*gtables.Item](func(rec *gtables.Item) string {
				return rec.Date_filter
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				r.item = rec
				if itemEntries(run, rec).IsEmpty() {
					return Skip()
				}
				// the inventory before the period
				r.running = types.Decimal{}
				from, _ := dateFilterRange(rec.Date_filter)
				if !from.IsZero() {
					before := gtables.NewItemLedgerEntry(run)
					before.SetRange("item_no", rec.No)
					before.SetRange("posting_date", types.Date{}, from.AddDays(-1))
					if rec.Location_filter != "" {
						before.SetFilter("location_code", rec.Location_filter)
					}
					err := before.CalcSums("quantity")
					if err != nil {
						return err
					}
					r.running = before.Quantity
				}
				run.SetValue("start_inventory", r.running)
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "ItemLedgerEntry",
				Table: gtables.ItemLedgerEntryTableName,
				Key:   []string{"item_no", "posting_date"},
				Link:  map[string]string{"item_no": "no"},
				OnPreDataItem: Trigger(func(rec *gtables.ItemLedgerEntry, run *Run) error {
					if r.item.Date_filter != "" {
						rec.SetFilter("posting_date", r.item.Date_filter)
					}
					if r.item.Location_filter != "" {
						rec.SetFilter("location_code", r.item.Location_filter)
					}
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.ItemLedgerEntry, run *Run) error {
					r.running = r.running.Add(rec.Quantity)
					run.SetValue("inventory", r.running)
					return nil
				}),
			}},
		}},
	}
}

// Report 707 Inventory - Availability Plan: columns 0 before the starting date, 1–5 the
// periods, 6 after
type inventoryAvailabilityPlan struct {
	starts []types.Date
}

func (r *inventoryAvailabilityPlan) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        periodOptions("1M"),
		OnInitReport:   startingDateToday,
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			starts, err := periodStarts(run, availabilityPlanPeriods)
			if err != nil {
				return err
			}
			r.starts = starts
			run.SetValue("after_date", starts[availabilityPlanPeriods])
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFiltersWith("location_filter"),
			OnPreDataItem:       headWithFilters[*gtables.Item](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				rec.CalcFields("quantity_on_hand")
				gross := make([]types.Decimal, availabilityPlanPeriods+2)
				receipts := make([]types.Decimal, availabilityPlanPeriods+2)
				salesLine := gtables.NewSalesLine(run)
				itemOrderLines(salesLine, rec, gtables.SalesLine_Document_type.Order, gtables.SalesLine_Type.Item)
				found := false
				for more := salesLine.FindSetBuffered(); more; more = salesLine.Next() {
					found = true
					column := r.column(salesLine.Shipment_date)
					gross[column] = gross[column].Add(salesLine.Outstanding_qty_base)
				}
				purchLine := gtables.NewPurchaseLine(run)
				itemOrderLines(purchLine, rec, gtables.PurchaseLine_Document_type.Order, gtables.PurchaseLine_Type.Item)
				for more := purchLine.FindSetBuffered(); more; more = purchLine.Next() {
					found = true
					column := r.column(purchLine.Expected_receipt_date)
					receipts[column] = receipts[column].Add(purchLine.Outstanding_qty_base)
				}
				if !found && rec.Quantity_on_hand.IsZero() {
					return Skip()
				}
				projected := make([]types.Decimal, availabilityPlanPeriods+2)
				balance := rec.Quantity_on_hand
				for i := range projected {
					balance = balance.Add(receipts[i]).Sub(gross[i])
					projected[i] = balance
				}
				setColumns(run, "gross", gross)
				setColumns(run, "receipt", receipts)
				setColumns(run, "projected", projected)
				return nil
			}),
		}},
	}
}

// column: 0 before the starting date (or no date), 1–5 within a period, 6 after the last
func (r *inventoryAvailabilityPlan) column(date types.Date) int {
	if date.IsZero() || date.Before(r.starts[0]) {
		return 0
	}
	for i := 1; i <= availabilityPlanPeriods; i++ {
		if date.Before(r.starts[i]) {
			return i
		}
	}
	return availabilityPlanPeriods + 1
}

// Report 708 Inventory Order Details
type inventoryOrderDetails struct {
	item      *gtables.Item
	itemTotal types.Decimal
	total     types.Decimal
}

func (r *inventoryOrderDetails) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFiltersWith("location_filter"),
			OnPreDataItem:       headWithFilters[*gtables.Item](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				r.item = rec
				salesLine := gtables.NewSalesLine(run)
				itemOrderLines(salesLine, rec, gtables.SalesLine_Document_type.Order, gtables.SalesLine_Type.Item)
				if salesLine.IsEmpty() {
					return Skip()
				}
				r.itemTotal = types.Decimal{}
				return nil
			}),
			DataItems: []*DataItem{{
				Name:                "SalesLine",
				Table:               gtables.SalesLineTableName,
				Key:                 []string{"document_type", "document_no", "line_no"},
				RequestFilterFields: []string{"shipment_date", "sell_to_customer_no"},
				OnPreDataItem: Trigger(func(rec *gtables.SalesLine, run *Run) error {
					itemOrderLines(rec, r.item, gtables.SalesLine_Document_type.Order, gtables.SalesLine_Type.Item)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.SalesLine, run *Run) error {
					r.itemTotal = r.itemTotal.Add(rec.Outstanding_amount_lcy)
					r.total = r.total.Add(rec.Outstanding_amount_lcy)
					run.SetValue("item_total", r.itemTotal)
					run.SetValue("total", r.total)
					return nil
				}),
			}},
		}},
	}
}

// Report 709 Inventory Purchase Orders
type inventoryPurchaseOrders struct {
	item      *gtables.Item
	itemTotal types.Decimal
	total     types.Decimal
}

func (r *inventoryPurchaseOrders) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFiltersWith("location_filter"),
			OnPreDataItem:       headWithFilters[*gtables.Item](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				r.item = rec
				purchLine := gtables.NewPurchaseLine(run)
				itemOrderLines(purchLine, rec, gtables.PurchaseLine_Document_type.Order, gtables.PurchaseLine_Type.Item)
				if purchLine.IsEmpty() {
					return Skip()
				}
				r.itemTotal = types.Decimal{}
				return nil
			}),
			DataItems: []*DataItem{{
				Name:                "PurchaseLine",
				Table:               gtables.PurchaseLineTableName,
				Key:                 []string{"document_type", "document_no", "line_no"},
				RequestFilterFields: []string{"expected_receipt_date", "buy_from_vendor_no"},
				OnPreDataItem: Trigger(func(rec *gtables.PurchaseLine, run *Run) error {
					itemOrderLines(rec, r.item, gtables.PurchaseLine_Document_type.Order, gtables.PurchaseLine_Type.Item)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.PurchaseLine, run *Run) error {
					r.itemTotal = r.itemTotal.Add(rec.Outstanding_amount_lcy)
					r.total = r.total.Add(rec.Outstanding_amount_lcy)
					run.SetValue("item_total", r.itemTotal)
					run.SetValue("total", r.total)
					return nil
				}),
			}},
		}},
	}
}

// Report 711 Inventory - Top 10 List
type inventoryTop10List struct {
	items         []top10Item
	showInventory bool
	totalAll      types.Decimal
	totalTop      types.Decimal
}

type top10Item struct {
	no          types.Code
	description types.Text
	sales       types.Decimal
	inventory   types.Decimal
}

// ranked: the amount the list is sorted by
func (r *inventoryTop10List) ranked(i top10Item) types.Decimal {
	if r.showInventory {
		return i.inventory
	}
	return i.sales
}

func (r *inventoryTop10List) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options: []Option{
			{Name: "show", Type: "option", Options: []string{"SALES_LCY", "INVENTORY"}, Default: "1"},
			{Name: "no_of_items", Type: "number", Default: "10"},
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.showInventory = run.OptionInt("show") == 2
			run.SetValue("ranked_by", run.Text("SALES_LCY"))
			if r.showInventory {
				run.SetValue("ranked_by", run.Text("INVENTORY"))
			}
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFiltersWith("date_filter", "location_filter"),
			OnPreDataItem: Trigger(func(rec *gtables.Item, run *Run) error {
				setFilterText(run, rec)
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				rec.CalcFields("sales_lcy", "quantity_on_hand")
				i := top10Item{no: rec.No, description: rec.Description, sales: rec.Sales_lcy, inventory: rec.Quantity_on_hand}
				if r.ranked(i).IsZero() {
					return nil
				}
				r.items = append(r.items, i)
				r.totalAll = r.totalAll.Add(r.ranked(i))
				return nil
			}),
		}, {
			Name:  "Ranking",
			Table: IntegerTable,
			OnPreDataItem: Trigger(func(rec *Integer, run *Run) error {
				sort.SliceStable(r.items, func(i, j int) bool {
					return r.ranked(r.items[i]).GreaterThan(r.ranked(r.items[j]))
				})
				count := run.OptionInt("no_of_items")
				if count <= 0 {
					count = 10
				}
				count = min(count, len(r.items))
				for _, i := range r.items[:count] {
					r.totalTop = r.totalTop.Add(r.ranked(i))
				}
				run.SetValue("total_all", r.totalAll)
				run.SetValue("total_top", r.totalTop)
				run.SetValue("total_top_pct", percentOf(r.totalTop, r.totalAll))
				rec.SetRange("number", 1, count)
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *Integer, run *Run) error {
				i := r.items[rec.Number-1]
				run.SetValue("rank", rec.Number)
				run.SetValue("item_no", i.no.String())
				run.SetValue("description", i.description.String())
				run.SetValue("sales_lcy", i.sales)
				run.SetValue("inventory", i.inventory)
				run.SetValue("pct", percentOf(r.ranked(i), r.totalAll))
				return nil
			}),
		}},
	}
}

// Report 712 Inventory - Sales Statistics
type inventorySalesStatistics struct {
	totalSales  types.Decimal
	totalProfit types.Decimal
}

func (r *inventorySalesStatistics) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFiltersWith("date_filter", "location_filter"),
			OnPreDataItem: headWithFilters[*gtables.Item](func(rec *gtables.Item) string {
				return rec.Date_filter
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				rec.CalcFields("sales_qty", "sales_lcy", "cogs_lcy")
				if rec.Sales_qty.IsZero() && rec.Sales_lcy.IsZero() {
					return Skip()
				}
				profit := rec.Sales_lcy.Sub(rec.Cogs_lcy)
				r.totalSales = r.totalSales.Add(rec.Sales_lcy)
				r.totalProfit = r.totalProfit.Add(profit)
				run.SetValue("profit", profit)
				run.SetValue("profit_pct", percentOf(profit, rec.Sales_lcy))
				run.SetValue("total_sales", r.totalSales)
				run.SetValue("total_profit", r.totalProfit)
				run.SetValue("total_profit_pct", percentOf(r.totalProfit, r.totalSales))
				return nil
			}),
		}},
	}
}

// itemPartnerLine: an item's sales to one customer or purchases from one vendor (713, 714)
type itemPartnerLine struct {
	no       types.Code
	name     types.Text
	quantity types.Decimal
	amount   types.Decimal
	discount types.Decimal
	profit   types.Decimal
}

// itemPartnerLines: an item's sale (or purchase) entries in its Date Filter summed per customer
// (or vendor), by number. A sale's entry holds its quantity, amount and cost negative: they are
// turned round, so the lines show what was sold.
func itemPartnerLines(run *Run, item *gtables.Item, sales bool) []itemPartnerLine {
	itemLedgEntry := itemEntries(run, item)
	if sales {
		itemLedgEntry.SetRange("entry_type", gtables.ItemLedgerEntry_Entry_type.Sale)
		itemLedgEntry.SetRange("source_type", gtables.ItemLedgerEntry_Source_type.Customer)
	} else {
		itemLedgEntry.SetRange("entry_type", gtables.ItemLedgerEntry_Entry_type.Purchase)
		itemLedgEntry.SetRange("source_type", gtables.ItemLedgerEntry_Source_type.Vendor)
	}
	var lines []itemPartnerLine
	index := map[types.Code]int{}
	for found := itemLedgEntry.FindSetBuffered(); found; found = itemLedgEntry.Next() {
		i, ok := index[itemLedgEntry.Source_no]
		if !ok {
			i = len(lines)
			index[itemLedgEntry.Source_no] = i
			lines = append(lines, itemPartnerLine{no: itemLedgEntry.Source_no, name: partnerName(run, itemLedgEntry.Source_no, sales)})
		}
		line := &lines[i]
		if sales {
			line.quantity = line.quantity.Sub(itemLedgEntry.Invoiced_quantity)
			line.amount = line.amount.Sub(itemLedgEntry.Amount)
			line.discount = line.discount.Sub(itemLedgEntry.Discount_amount)
			line.profit = line.profit.Add(itemLedgEntry.Adjusted_cost_invoiced_qty.Sub(itemLedgEntry.Amount))
		} else {
			line.quantity = line.quantity.Add(itemLedgEntry.Invoiced_quantity)
			line.amount = line.amount.Add(itemLedgEntry.Amount)
			line.discount = line.discount.Add(itemLedgEntry.Discount_amount)
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].no < lines[j].no })
	return lines
}

// partnerName: a customer's (sales) or vendor's name
func partnerName(run *Run, no types.Code, customer bool) types.Text {
	if customer {
		cust := gtables.NewCustomer(run)
		if cust.Get(no) {
			return cust.Name
		}
		return ""
	}
	vend := gtables.NewVendor(run)
	if vend.Get(no) {
		return vend.Name
	}
	return ""
}

// itemPartnerReport: 713 (sales: per customer) and 714 (purchases: per vendor)
type itemPartnerReport struct {
	sales     bool
	lines     []itemPartnerLine
	itemTotal [4]types.Decimal // quantity is not totalled across items: amount, discount, profit
	total     [4]types.Decimal
}

func (r *itemPartnerReport) definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFiltersWith("date_filter", "location_filter"),
			OnPreDataItem: headWithFilters[*gtables.Item](func(rec *gtables.Item) string {
				return rec.Date_filter
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				r.lines = itemPartnerLines(run, rec, r.sales)
				if len(r.lines) == 0 {
					return Skip()
				}
				r.itemTotal = [4]types.Decimal{}
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "PartnerLine",
				Table: IntegerTable,
				OnPreDataItem: Trigger(func(rec *Integer, run *Run) error {
					rec.SetRange("number", 1, len(r.lines))
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *Integer, run *Run) error {
					line := r.lines[rec.Number-1]
					run.SetValue("partner_no", line.no.String())
					run.SetValue("partner_name", line.name.String())
					run.SetValue("quantity", line.quantity)
					run.SetValue("amount", line.amount)
					run.SetValue("discount", line.discount)
					run.SetValue("profit", line.profit)
					for i, amount := range []types.Decimal{line.quantity, line.amount, line.discount, line.profit} {
						r.itemTotal[i] = r.itemTotal[i].Add(amount)
						r.total[i] = r.total[i].Add(amount)
					}
					run.SetValue("item_quantity", r.itemTotal[0])
					run.SetValue("item_amount", r.itemTotal[1])
					run.SetValue("item_discount", r.itemTotal[2])
					run.SetValue("item_profit", r.itemTotal[3])
					run.SetValue("total_amount", r.total[1])
					run.SetValue("total_discount", r.total[2])
					run.SetValue("total_profit", r.total[3])
					return nil
				}),
			}},
		}},
	}
}

// Report 713 Inventory - Customer Sales
type inventoryCustomerSales struct{ itemPartnerReport }

func (r *inventoryCustomerSales) Definition() *Definition {
	r.sales = true
	return r.definition()
}

// Report 714 Inventory - Vendor Purchases
type inventoryVendorPurchases struct{ itemPartnerReport }

func (r *inventoryVendorPurchases) Definition() *Definition {
	return r.definition()
}

// Report 715 Price List
type priceList struct {
	date           types.Date
	priceGroupCode types.Code
	currencyCode   types.Code
	item           *gtables.Item
	price          types.Decimal
	allowQtyDisc   bool
}

func (r *priceList) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options: []Option{
			{Name: "date", Type: "date", Required: true},
			{Name: "customer_no", Type: "text", Relation: &OptionRelation{Table: gtables.CustomerTableName, Columns: []string{"no", "name"}}},
			{Name: "price_group_code", Type: "text", Relation: &OptionRelation{Table: gtables.PriceGroupTableName, Columns: []string{"code", "description"}}},
			{Name: "currency_code", Type: "text", Relation: &OptionRelation{Table: gtables.CurrencyTableName, Columns: []string{"code", "description"}}},
		},
		OnInitReport: func(run *Run) error {
			run.SetOption("date", system.WorkDate().String())
			return nil
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.date = run.OptionDate("date")
			if r.date.IsZero() {
				r.date = system.WorkDate()
			}
			r.priceGroupCode = types.NewCode(run.Option("price_group_code"))
			r.currencyCode = types.NewCode(run.Option("currency_code"))
			customerNo := types.NewCode(run.Option("customer_no"))
			if customerNo != "" {
				cust := gtables.NewCustomer(run)
				err := cust.GetOrError(customerNo)
				if err != nil {
					return err
				}
				if r.priceGroupCode == "" {
					r.priceGroupCode = cust.Price_group_code
				}
				if r.currencyCode == "" {
					r.currencyCode = cust.Currency_code
				}
				run.SetValue("customer_no", cust.No.String())
				run.SetValue("customer_name", cust.Name.String())
			}
			run.SetValue("price_date", r.date)
			run.SetValue("price_group_code", r.priceGroupCode.String())
			run.SetValue("currency_code", r.currencyCode.String())
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "search_description", "inventory_posting_group", "item_cust_disc_gr"},
			OnPreDataItem:       headWithFilters[*gtables.Item](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				r.item = rec
				itemPrice := gtables.NewItemPrice(run)
				itemPrice.Item_no = rec.No
				itemPrice.Price_group_code = r.priceGroupCode
				itemPrice.Currency_code = r.currencyCode
				itemPrice.Unit_of_measure_code = rec.Base_unit_of_measure
				itemPrice.Starting_date = r.date
				err := itemprice.FindPrice(itemPrice)
				if err != nil {
					return err
				}
				r.price = itemPrice.Unit_price
				r.allowQtyDisc = itemPrice.Allow_quantity_disc
				run.SetValue("unit_price", r.price)
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "QtyDiscount",
				Table: gtables.ItemSalesQtyDiscTableName,
				Key:   []string{"code", "minimum_quantity"},
				OnPreDataItem: Trigger(func(rec *gtables.ItemSalesQtyDisc, run *Run) error {
					if r.item.Sales_qty_disc_code == "" || !r.allowQtyDisc {
						return Break()
					}
					rec.SetRange("code", r.item.Sales_qty_disc_code)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.ItemSalesQtyDisc, run *Run) error {
					discount := r.price.Mul(rec.Discount_percent).Div(types.NewDecimalFromInt(100))
					run.SetValue("discounted_price", r.price.Sub(discount).Round(2))
					return nil
				}),
			}},
		}},
	}
}

// Report 716 Inventory - Cost and Price List
type inventoryCostAndPriceList struct{}

func (r *inventoryCostAndPriceList) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFilters,
			OnPreDataItem:       headWithFilters[*gtables.Item](nil),
		}},
	}
}

// Report 717 Inventory - Reorders
type inventoryReorders struct{}

func (r *inventoryReorders) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFiltersWith("location_filter"),
			OnPreDataItem:       headWithFilters[*gtables.Item](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				if rec.Reorder_point.IsZero() && rec.Maximum_inventory.IsZero() {
					return Skip()
				}
				rec.CalcFields("quantity_on_hand", "qty_on_purch_order", "qty_on_sales_order")
				available := rec.Quantity_on_hand.Add(rec.Qty_on_purch_order).Sub(rec.Qty_on_sales_order)
				if !available.LessThan(rec.Reorder_point) {
					return Skip()
				}
				run.SetValue("available", available)
				run.SetValue("reorder_qty", reorderQuantity(rec, available))
				return nil
			}),
		}},
	}
}

// reorderQuantity: what to order to bring an item's available inventory up (classic codeunit
// 5400 GetItemReorderQty): its Reorder Quantity as often as needed to pass the reorder point, or
// up to its Maximum Inventory, rounded up to the Order Multiple
func reorderQuantity(item *gtables.Item, available types.Decimal) types.Decimal {
	var quantity types.Decimal
	switch {
	case item.Reorder_quantity.GreaterThan(types.Decimal{}):
		for !available.Add(quantity).GreaterThan(item.Reorder_point) {
			quantity = quantity.Add(item.Reorder_quantity)
		}
	case item.Maximum_inventory.GreaterThan(available):
		quantity = item.Maximum_inventory.Sub(available)
	default:
		quantity = item.Reorder_point.Sub(available)
	}
	if item.Order_multiple.GreaterThan(types.Decimal{}) {
		quantity = system.Round(quantity, item.Order_multiple, ">")
	}
	return quantity
}

// Report 718 Inventory - Sales Back Orders
type inventorySalesBackOrders struct {
	item  *gtables.Item
	today types.Date
}

// backOrderLines: an item's sales order lines whose shipment date has passed and that are not
// shipped
func (r *inventorySalesBackOrders) backOrderLines(rec *gtables.SalesLine, item *gtables.Item) {
	itemOrderLines(rec, item, gtables.SalesLine_Document_type.Order, gtables.SalesLine_Type.Item)
	rec.SetRange("shipment_date", types.Date{}, r.today.AddDays(-1))
}

func (r *inventorySalesBackOrders) Definition() *Definition {
	return &Definition{
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.today = system.WorkDate()
			run.SetValue("work_date", r.today)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFiltersWith("location_filter"),
			OnPreDataItem:       headWithFilters[*gtables.Item](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				r.item = rec
				salesLine := gtables.NewSalesLine(run)
				r.backOrderLines(salesLine, rec)
				if salesLine.IsEmpty() {
					return Skip()
				}
				rec.CalcFields("quantity_on_hand")
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "SalesLine",
				Table: gtables.SalesLineTableName,
				Key:   []string{"document_type", "document_no", "line_no"},
				OnPreDataItem: Trigger(func(rec *gtables.SalesLine, run *Run) error {
					r.backOrderLines(rec, r.item)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.SalesLine, run *Run) error {
					cust := gtables.NewCustomer(run)
					if !cust.Get(rec.Sell_to_customer_no) {
						cust.Init()
					}
					run.SetValue("customer_name", cust.Name.String())
					run.SetValue("days_late", rec.Shipment_date.DaysBetween(r.today))
					return nil
				}),
			}},
		}},
	}
}

// Report 722 Phys. Inventory List: run from a phys. inventory journal, its batch
type physInventoryList struct{}

func (r *physInventoryList) Definition() *Definition {
	return &Definition{
		ContextTable:   gtables.ItemJournalLineTableName,
		OptionsCaption: "OPTIONS",
		Options:        []Option{{Name: "show_calculated_qty", Type: "bool", Default: "false"}},
		OnInitReport: func(run *Run) error {
			line, ok := run.Context().(*gtables.ItemJournalLine)
			if ok {
				run.SetRequestFilter("ItemJournalLine", "journal_template_name", line.Journal_template_name.String())
				run.SetRequestFilter("ItemJournalLine", "journal_batch_name", line.Journal_batch_name.String())
			}
			return nil
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			run.SetValue("show_calculated_qty", run.OptionBool("show_calculated_qty"))
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "ItemJournalLine",
			Table:               gtables.ItemJournalLineTableName,
			Key:                 []string{"journal_template_name", "journal_batch_name", "line_no"},
			RequestFilterFields: []string{"journal_template_name", "journal_batch_name", "location_code", "item_no"},
			OnPreDataItem:       headWithFilters[*gtables.ItemJournalLine](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.ItemJournalLine, run *Run) error {
				item := gtables.NewItem(run)
				if !item.Get(rec.Item_no) {
					item.Init()
				}
				run.SetValue("shelf_bin_no", item.Shelf_bin_no.String())
				run.SetValue("unit_of_measure", item.Base_unit_of_measure.String())
				return nil
			}),
		}},
	}
}

// Report 724 Item Age Composition: columns 0 total, 1 up to 30 days, 2 31–60, 3 61–90, 4 older
type itemAgeComposition struct {
	endingDate types.Date
	showValue  bool
	total      []types.Decimal
}

const itemAgeColumns = 5

func (r *itemAgeComposition) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options: []Option{
			{Name: "ending_date", Type: "date", Required: true},
			{Name: "show", Type: "option", Options: []string{"QUANTITY", "VALUE"}, Default: "1"},
		},
		OnInitReport: func(run *Run) error {
			run.SetOption("ending_date", system.WorkDate().String())
			return nil
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.endingDate = run.OptionDate("ending_date")
			if r.endingDate.IsZero() {
				r.endingDate = system.WorkDate()
			}
			r.showValue = run.OptionInt("show") == 2
			run.SetValue("ending_date", r.endingDate)
			run.SetValue("shown_as", run.Text("QUANTITY"))
			run.SetValue("age_decimals", "0:5")
			if r.showValue {
				run.SetValue("shown_as", run.Text("VALUE"))
				run.SetValue("age_decimals", "2:2")
			}
			r.total = make([]types.Decimal, itemAgeColumns)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: itemFiltersWith("location_filter"),
			OnPreDataItem:       headWithFilters[*gtables.Item](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				columns := make([]types.Decimal, itemAgeColumns)
				entries := gtables.NewItemLedgerEntry(run)
				entries.SetRange("item_no", rec.No)
				entries.SetRange("open", true)
				entries.SetRange("positive", true)
				entries.SetRange("posting_date", types.Date{}, r.endingDate)
				if rec.Location_filter != "" {
					entries.SetFilter("location_code", rec.Location_filter)
				}
				valuation := inventoryValuation{item: rec}
				for found := entries.FindSetBuffered(); found; found = entries.Next() {
					amount := entries.Remaining_quantity
					if r.showValue {
						_, amount = valuation.entryValue(entries)
					}
					column := r.column(entries.Posting_date)
					columns[column] = columns[column].Add(amount)
					columns[0] = columns[0].Add(amount)
				}
				if columns[0].IsZero() {
					return Skip()
				}
				addColumns(r.total, columns)
				setColumns(run, "amount", columns)
				setColumns(run, "total", r.total)
				return nil
			}),
		}},
	}
}

// column: the age of an entry posted on date, on the ending date
func (r *itemAgeComposition) column(date types.Date) int {
	days := date.DaysBetween(r.endingDate)
	switch {
	case days <= 30:
		return 1
	case days <= 60:
		return 2
	case days <= 90:
		return 3
	}
	return 4
}
