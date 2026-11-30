package reports

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/formataddress"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The vendor and purchase reports of the main menu (Purchases → Reports), next to 301, 304 and
// 322 (custvendreports.go):
//   - 305 Vendor - Summary Aging: per vendor the open entries' remaining amount (LCY) by due date
//     — not due on the starting date, then three periods of the period length before it, older;
//   - 307 Vendor - Order Summary: per vendor the outstanding purchase order amount (LCY) by
//     expected receipt date — before the starting date, three periods from it, after;
//   - 308 Vendor - Order Detail: per vendor its outstanding purchase order lines;
//   - 310 Vendor - Labels: the vendors' addresses, three labels across an A4 page;
//   - 311 Vendor - Top 10 List: the vendors with the largest purchases or balance (LCY);
//   - 312 Purchase Statistics: per vendor the purchases, invoice and payment discounts (LCY) in
//     five periods from the starting date;
//   - 313 Vendor/Item Purchases: per vendor the items bought from it (item ledger entries of type
//     Purchase) — invoiced quantity, amount and discount;
//   - 317 Vendor Register: per G/L register its vendor ledger entries;
//   - 320 Vendor Item Catalog: per vendor its items (Item Vendor) with the vendor's item number,
//     cost and lead time;
//   - 321 Vendor - Balance to Date: per vendor the entries open on a date, with their remaining
//     amount on that date (the application register's amounts before each later application);
//   - 329 Vendor - Trial Balance: per vendor the balance before the period, its debit and credit
//     amounts in the period and the balance at its end (LCY);
//   - 411 Vendor - Payment Receipt: a payment and the entries it settled, for the vendor.
const (
	VendorSummaryAgingID    = 305
	VendorOrderSummaryID    = 307
	VendorOrderDetailID     = 308
	VendorLabelsID          = 310
	VendorTop10ListID       = 311
	PurchaseStatisticsID    = 312
	VendorItemPurchasesID   = 313
	VendorRegisterID        = 317
	VendorItemCatalogID     = 320
	VendorBalanceToDateID   = 321
	VendorTrialBalanceID    = 329
	VendorPaymentReceiptID  = 411
	vendorReportPeriodCount = 3
)

func init() {
	Register(VendorSummaryAgingID, "vendor-summary-aging", func() Report { return &vendorSummaryAging{} })
	Register(VendorOrderSummaryID, "vendor-order-summary", func() Report { return &vendorOrderSummary{} })
	Register(VendorOrderDetailID, "vendor-order-detail", func() Report { return &vendorOrderDetail{} })
	Register(VendorLabelsID, "vendor-labels", func() Report { return &vendorLabels{} })
	Register(VendorTop10ListID, "vendor-top-10-list", func() Report { return &vendorTop10List{} })
	Register(PurchaseStatisticsID, "purchase-statistics", func() Report { return &purchaseStatistics{} })
	Register(VendorItemPurchasesID, "vendor-item-purchases", func() Report { return &vendorItemPurchases{} })
	Register(VendorRegisterID, "vendor-register", func() Report { return &vendorRegister{} })
	Register(VendorItemCatalogID, "vendor-item-catalog", func() Report { return &vendorItemCatalog{} })
	Register(VendorBalanceToDateID, "vendor-balance-to-date", func() Report { return &vendorBalanceToDate{} })
	Register(VendorTrialBalanceID, "vendor-trial-balance", func() Report { return &vendorTrialBalance{} })
	Register(VendorPaymentReceiptID, "vendor-payment-receipt", func() Report { return &vendorPaymentReceipt{} })
}

// vendorFilters are the request filters of the reports per vendor
var vendorFilters = []string{"no", "search_name", "vendor_posting_group", "purchaser_code"}

// periodOptions: the starting date (the work date) and the period length of the period reports
func periodOptions(defaultLength string) []Option {
	return []Option{
		{Name: "starting_date", Type: "date", Required: true},
		{Name: "period_length", Type: "text", Default: defaultLength, Required: true},
	}
}

func startingDateToday(run *Run) error {
	run.SetOption("starting_date", system.WorkDate().String())
	return nil
}

// periodStarts: the starting date and the dates count periods of the period length after it
// (count+1 dates: the last one ends the last period); the starting dates are report values
// period_start_1… and the day before the last as period_end
func periodStarts(run *Run, count int) ([]types.Date, error) {
	startingDate := run.OptionDate("starting_date")
	if startingDate.IsZero() {
		return nil, system.Error(run.Text("ENTER_STARTING_DATE"))
	}
	periodLength := strings.TrimSpace(run.Option("period_length"))
	if periodLength == "" {
		return nil, system.Error(run.Text("ENTER_PERIOD_LENGTH"))
	}
	starts := []types.Date{startingDate}
	for i := 1; i <= count; i++ {
		next, err := system.CalcDate(periodLength, starts[i-1])
		if err != nil {
			return nil, err
		}
		if !next.After(starts[i-1]) {
			return nil, system.Error(run.Text("PERIOD_LENGTH_POSITIVE"))
		}
		starts = append(starts, next)
	}
	for i, start := range starts[:count] {
		run.SetValue("period_start_"+strconv.Itoa(i+1), start)
	}
	run.SetValue("period_end", starts[count].AddDays(-1))
	run.SetValue("starting_date", startingDate)
	run.SetValue("period_length", periodLength)
	return starts, nil
}

// periodLengthTerm: a period length aging can count back by — one positive term (30D, 1M)
var periodLengthTerm = regexp.MustCompile(`^(?i)[1-9][0-9]*[DWMQY]$`)

// setColumns: the report values <prefix>_0… of a row of amounts
func setColumns(run *Run, prefix string, columns []types.Decimal) {
	for i, amount := range columns {
		run.SetValue(prefix+"_"+strconv.Itoa(i), amount)
	}
}

// addColumns adds a row of amounts to another
func addColumns(to, from []types.Decimal) {
	for i := range from {
		to[i] = to[i].Add(from[i])
	}
}

// Report 305 Vendor - Summary Aging: columns 0 balance, 1 not due, 2–4 the periods, 5 older
type vendorSummaryAging struct {
	startingDate types.Date
	periodStarts [vendorReportPeriodCount + 1]types.Date // the due date each overdue column starts on
	total        []types.Decimal
}

func (r *vendorSummaryAging) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        periodOptions("30D"),
		OnInitReport:   startingDateToday,
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.startingDate = run.OptionDate("starting_date")
			if r.startingDate.IsZero() {
				return system.Error(run.Text("ENTER_STARTING_DATE"))
			}
			periodLength := strings.TrimSpace(run.Option("period_length"))
			if !periodLengthTerm.MatchString(periodLength) {
				return system.Error(run.Text("PERIOD_LENGTH_TERM"))
			}
			// the overdue columns count back from the starting date
			r.periodStarts[0] = r.startingDate
			for i := 1; i <= vendorReportPeriodCount; i++ {
				start, err := system.CalcDate("-"+periodLength, r.periodStarts[i-1])
				if err != nil {
					return err
				}
				r.periodStarts[i] = start
				run.SetValue("overdue_from_"+strconv.Itoa(i), start)
			}
			run.SetValue("starting_date", r.startingDate)
			r.total = make([]types.Decimal, 6)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Vendor",
			Table:               gtables.VendorTableName,
			Key:                 []string{"no"},
			RequestFilterFields: vendorFilters,
			OnPreDataItem:       headWithFilters[*gtables.Vendor](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Vendor, run *Run) error {
				columns := make([]types.Decimal, 6)
				vendLedgEntry := gtables.NewVendorLedgerEntry(run)
				vendLedgEntry.SetRange("vendor_no", rec.No)
				vendLedgEntry.SetRange("open", true)
				vendLedgEntry.SetRange("posting_date", types.Date{}, r.startingDate)
				found := false
				for more := vendLedgEntry.FindSetBuffered(); more; more = vendLedgEntry.Next() {
					found = true
					columns[0] = columns[0].Add(vendLedgEntry.Remaining_amt_lcy)
					column := r.column(vendLedgEntry.Due_date)
					columns[column] = columns[column].Add(vendLedgEntry.Remaining_amt_lcy)
				}
				if !found {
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

// column: 1 not due on the starting date, 2–4 overdue since a period's start, 5 older
func (r *vendorSummaryAging) column(dueDate types.Date) int {
	if dueDate.IsZero() || !dueDate.Before(r.startingDate) {
		return 1
	}
	for i := 1; i <= vendorReportPeriodCount; i++ {
		if !dueDate.Before(r.periodStarts[i]) {
			return 1 + i
		}
	}
	return 5
}

// Report 307 Vendor - Order Summary: columns 0 total, 1 before the starting date, 2–4 the periods,
// 5 after
type vendorOrderSummary struct {
	starts []types.Date
	total  []types.Decimal
}

func (r *vendorOrderSummary) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        periodOptions("1M"),
		OnInitReport:   startingDateToday,
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			starts, err := periodStarts(run, vendorReportPeriodCount)
			if err != nil {
				return err
			}
			r.starts = starts
			run.SetValue("after_date", starts[vendorReportPeriodCount])
			r.total = make([]types.Decimal, 6)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Vendor",
			Table:               gtables.VendorTableName,
			Key:                 []string{"no"},
			RequestFilterFields: vendorFilters,
			OnPreDataItem:       headWithFilters[*gtables.Vendor](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Vendor, run *Run) error {
				columns := make([]types.Decimal, 6)
				purchLine := gtables.NewPurchaseLine(run)
				purchLine.SetRange("document_type", gtables.PurchaseLine_Document_type.Order)
				purchLine.SetRange("buy_from_vendor_no", rec.No)
				purchLine.SetFilter("outstanding_amount_lcy", "<>0")
				found := false
				for more := purchLine.FindSetBuffered(); more; more = purchLine.Next() {
					found = true
					columns[0] = columns[0].Add(purchLine.Outstanding_amount_lcy)
					column := r.column(purchLine.Expected_receipt_date)
					columns[column] = columns[column].Add(purchLine.Outstanding_amount_lcy)
				}
				if !found {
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

// column: 1 expected before the starting date, 2–4 within a period, 5 after the last
func (r *vendorOrderSummary) column(date types.Date) int {
	if date.Before(r.starts[0]) {
		return 1
	}
	for i := 1; i <= vendorReportPeriodCount; i++ {
		if date.Before(r.starts[i]) {
			return 1 + i
		}
	}
	return 5
}

// Report 308 Vendor - Order Detail
type vendorOrderDetail struct {
	vendorTotal types.Decimal
	total       types.Decimal
}

// outstandingOrderLines: a vendor's purchase order lines still to be received
func outstandingOrderLines(rec interface {
	SetRange(field string, values ...interface{})
	SetFilter(field, expr string)
}) {
	rec.SetRange("document_type", gtables.PurchaseLine_Document_type.Order)
	rec.SetFilter("outstanding_quantity", "<>0")
}

func (r *vendorOrderDetail) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Vendor",
			Table:               gtables.VendorTableName,
			Key:                 []string{"no"},
			RequestFilterFields: vendorFilters,
			OnPreDataItem:       headWithFilters[*gtables.Vendor](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Vendor, run *Run) error {
				purchLine := gtables.NewPurchaseLine(run)
				outstandingOrderLines(purchLine)
				purchLine.SetRange("buy_from_vendor_no", rec.No)
				if purchLine.IsEmpty() {
					return Skip()
				}
				r.vendorTotal = types.Decimal{}
				return nil
			}),
			DataItems: []*DataItem{{
				Name:                "PurchaseLine",
				Table:               gtables.PurchaseLineTableName,
				Key:                 []string{"document_type", "document_no", "line_no"},
				Link:                map[string]string{"buy_from_vendor_no": "no"},
				RequestFilterFields: []string{"expected_receipt_date", "type", "no"},
				OnPreDataItem: Trigger(func(rec *gtables.PurchaseLine, run *Run) error {
					outstandingOrderLines(rec)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.PurchaseLine, run *Run) error {
					r.vendorTotal = r.vendorTotal.Add(rec.Outstanding_amount_lcy)
					r.total = r.total.Add(rec.Outstanding_amount_lcy)
					run.SetValue("vendor_total", r.vendorTotal)
					run.SetValue("total", r.total)
					return nil
				}),
			}},
		}},
	}
}

// Report 310 Vendor - Labels: three labels a row; a row prints with its third vendor, the last
// row (one or two labels) in the footer
type vendorLabels struct {
	pending []formataddress.AddrArray
}

func (r *vendorLabels) Definition() *Definition {
	return &Definition{
		DataItems: []*DataItem{{
			Name:                "Vendor",
			Table:               gtables.VendorTableName,
			Key:                 []string{"no"},
			RequestFilterFields: vendorFilters,
			OnAfterGetRecord: Trigger(func(rec *gtables.Vendor, run *Run) error {
				vendAddr, err := formataddress.Vendor(rec)
				if err != nil {
					return err
				}
				r.pending = append(r.pending, vendAddr)
				for i := 0; i < 3; i++ {
					label := formataddress.AddrArray{}
					if i < len(r.pending) {
						label = r.pending[i]
					}
					run.SetValue("label_"+strconv.Itoa(i+1), label)
				}
				full := len(r.pending) == 3
				run.SetValue("row_full", full)
				if full {
					r.pending = nil
				}
				run.SetValue("last_row", len(r.pending) > 0)
				return nil
			}),
		}},
	}
}

// Report 311 Vendor - Top 10 List
type vendorTop10List struct {
	vendors     []top10Vendor
	showBalance bool
	totalAll    types.Decimal
	totalTop    types.Decimal
}

type top10Vendor struct {
	no        types.Code
	name      types.Text
	purchases types.Decimal
	balance   types.Decimal
}

// ranked: the amount the list is sorted by
func (r *vendorTop10List) ranked(v top10Vendor) types.Decimal {
	if r.showBalance {
		return v.balance
	}
	return v.purchases
}

func (r *vendorTop10List) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options: []Option{
			{Name: "show", Type: "option", Options: []string{"PURCHASES_LCY", "BALANCE_LCY"}, Default: "1"},
			{Name: "no_of_vendors", Type: "number", Default: "10"},
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.showBalance = run.OptionInt("show") == 2
			run.SetValue("ranked_by", run.Text("PURCHASES_LCY"))
			if r.showBalance {
				run.SetValue("ranked_by", run.Text("BALANCE_LCY"))
			}
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Vendor",
			Table:               gtables.VendorTableName,
			Key:                 []string{"no"},
			RequestFilterFields: append(append([]string{}, vendorFilters...), "date_filter"),
			OnPreDataItem: Trigger(func(rec *gtables.Vendor, run *Run) error {
				setFilterText(run, rec)
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.Vendor, run *Run) error {
				rec.CalcFields("purchases_lcy", "balance_lcy")
				v := top10Vendor{no: rec.No, name: rec.Name, purchases: rec.Purchases_lcy, balance: rec.Balance_lcy}
				if r.ranked(v).IsZero() {
					return nil
				}
				r.vendors = append(r.vendors, v)
				r.totalAll = r.totalAll.Add(r.ranked(v))
				return nil
			}),
		}, {
			Name:  "Ranking",
			Table: IntegerTable,
			OnPreDataItem: Trigger(func(rec *Integer, run *Run) error {
				sort.SliceStable(r.vendors, func(i, j int) bool {
					return r.ranked(r.vendors[i]).GreaterThan(r.ranked(r.vendors[j]))
				})
				count := run.OptionInt("no_of_vendors")
				if count <= 0 {
					count = 10
				}
				count = min(count, len(r.vendors))
				for _, v := range r.vendors[:count] {
					r.totalTop = r.totalTop.Add(r.ranked(v))
				}
				run.SetValue("total_all", r.totalAll)
				run.SetValue("total_top", r.totalTop)
				run.SetValue("total_top_pct", percentOf(r.totalTop, r.totalAll))
				run.SetValue("no_of_vendors", count)
				rec.SetRange("number", 1, count)
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *Integer, run *Run) error {
				v := r.vendors[rec.Number-1]
				run.SetValue("rank", rec.Number)
				run.SetValue("vendor_no", v.no.String())
				run.SetValue("vendor_name", v.name.String())
				run.SetValue("purchases_lcy", v.purchases)
				run.SetValue("balance_lcy", v.balance)
				run.SetValue("pct", percentOf(r.ranked(v), r.totalAll))
				return nil
			}),
		}},
	}
}

// Report 312 Purchase Statistics: per vendor three rows (purchases, invoice discounts, payment
// discounts) of five periods and their total
type purchaseStatistics struct {
	filters []string // the five periods' date filters
	total   [3][]types.Decimal
}

const purchaseStatisticsPeriods = 5

var purchaseStatisticsRows = []string{"purchases", "inv_discounts", "pmt_discounts"}

func (r *purchaseStatistics) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        periodOptions("1M"),
		OnInitReport:   startingDateToday,
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			starts, err := periodStarts(run, purchaseStatisticsPeriods)
			if err != nil {
				return err
			}
			r.filters = nil
			for i := 0; i < purchaseStatisticsPeriods; i++ {
				r.filters = append(r.filters, starts[i].String()+".."+starts[i+1].AddDays(-1).String())
			}
			for row := range r.total {
				r.total[row] = make([]types.Decimal, purchaseStatisticsPeriods+1)
			}
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Vendor",
			Table:               gtables.VendorTableName,
			Key:                 []string{"no"},
			RequestFilterFields: vendorFilters,
			OnPreDataItem:       headWithFilters[*gtables.Vendor](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Vendor, run *Run) error {
				var rows [3][]types.Decimal
				for row := range rows {
					rows[row] = make([]types.Decimal, purchaseStatisticsPeriods+1)
				}
				hasAmount := false
				for i, filter := range r.filters {
					vend := gtables.NewVendor(run)
					vend.No = rec.No
					err := vend.SetFlowFilter("date_filter", filter)
					if err != nil {
						return err
					}
					vend.CalcFields("purchases_lcy", "inv_discounts_lcy", "pmt_discounts_lcy")
					for row, amount := range []types.Decimal{vend.Purchases_lcy, vend.Inv_discounts_lcy, vend.Pmt_discounts_lcy} {
						rows[row][i] = amount
						rows[row][purchaseStatisticsPeriods] = rows[row][purchaseStatisticsPeriods].Add(amount)
						if !amount.IsZero() {
							hasAmount = true
						}
					}
				}
				if !hasAmount {
					return Skip()
				}
				for row, name := range purchaseStatisticsRows {
					addColumns(r.total[row], rows[row])
					setColumns(run, name, rows[row])
					setColumns(run, "total_"+name, r.total[row])
				}
				return nil
			}),
		}},
	}
}

// Report 313 Vendor/Item Purchases: per vendor its purchase item entries in the Date Filter,
// summed per item
type vendorItemPurchases struct {
	items       []vendorItemLine
	vendorTotal [2]types.Decimal // amount, discount
	total       [2]types.Decimal
}

type vendorItemLine struct {
	itemNo      types.Code
	description types.Text
	quantity    types.Decimal
	amount      types.Decimal
	discount    types.Decimal
}

func (r *vendorItemPurchases) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Vendor",
			Table:               gtables.VendorTableName,
			Key:                 []string{"no"},
			RequestFilterFields: append(append([]string{}, vendorFilters...), "date_filter"),
			OnPreDataItem: headWithFilters[*gtables.Vendor](func(rec *gtables.Vendor) string {
				return rec.Date_filter
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.Vendor, run *Run) error {
				r.items = nil
				r.vendorTotal = [2]types.Decimal{}
				itemLedgEntry := gtables.NewItemLedgerEntry(run)
				itemLedgEntry.SetRange("entry_type", gtables.ItemLedgerEntry_Entry_type.Purchase)
				itemLedgEntry.SetRange("source_type", gtables.ItemLedgerEntry_Source_type.Vendor)
				itemLedgEntry.SetRange("source_no", rec.No)
				if rec.Date_filter != "" {
					itemLedgEntry.SetFilter("posting_date", rec.Date_filter)
				}
				itemLedgEntry.SetCurrentKey("item_no")
				index := map[types.Code]int{}
				for found := itemLedgEntry.FindSetBuffered(); found; found = itemLedgEntry.Next() {
					i, ok := index[itemLedgEntry.Item_no]
					if !ok {
						item := gtables.NewItem(run)
						if !item.Get(itemLedgEntry.Item_no) {
							item.Init()
						}
						i = len(r.items)
						index[itemLedgEntry.Item_no] = i
						r.items = append(r.items, vendorItemLine{itemNo: itemLedgEntry.Item_no, description: item.Description})
					}
					line := &r.items[i]
					line.quantity = line.quantity.Add(itemLedgEntry.Invoiced_quantity)
					line.amount = line.amount.Add(itemLedgEntry.Amount)
					line.discount = line.discount.Add(itemLedgEntry.Discount_amount)
				}
				if len(r.items) == 0 {
					return Skip()
				}
				sort.SliceStable(r.items, func(i, j int) bool { return r.items[i].itemNo < r.items[j].itemNo })
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "ItemLine",
				Table: IntegerTable,
				OnPreDataItem: Trigger(func(rec *Integer, run *Run) error {
					rec.SetRange("number", 1, len(r.items))
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *Integer, run *Run) error {
					line := r.items[rec.Number-1]
					run.SetValue("item_no", line.itemNo.String())
					run.SetValue("description", line.description.String())
					run.SetValue("quantity", line.quantity)
					run.SetValue("amount", line.amount)
					run.SetValue("discount", line.discount)
					r.vendorTotal[0] = r.vendorTotal[0].Add(line.amount)
					r.vendorTotal[1] = r.vendorTotal[1].Add(line.discount)
					r.total[0] = r.total[0].Add(line.amount)
					r.total[1] = r.total[1].Add(line.discount)
					run.SetValue("vendor_amount", r.vendorTotal[0])
					run.SetValue("vendor_discount", r.vendorTotal[1])
					run.SetValue("total_amount", r.total[0])
					run.SetValue("total_discount", r.total[1])
					return nil
				}),
			}},
		}},
	}
}

// Report 317 Vendor Register
type vendorRegister struct {
	glRegister *gtables.GLRegister
	total      types.Decimal
}

func (r *vendorRegister) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "GLRegister",
			Table:               gtables.GLRegisterTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "creation_date", "source_code"},
			OnPreDataItem:       headWithFilters[*gtables.GLRegister](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.GLRegister, run *Run) error {
				r.glRegister = rec
				// registers without vendor entries are left out
				vendLedgEntry := gtables.NewVendorLedgerEntry(run)
				vendLedgEntry.SetRange("entry_no", rec.From_entry_no, rec.To_entry_no)
				if vendLedgEntry.IsEmpty() {
					return Skip()
				}
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "VendorLedgerEntry",
				Table: "Vendor_ledger_entry",
				Key:   []string{"entry_no"},
				OnPreDataItem: Trigger(func(rec *gtables.VendorLedgerEntry, run *Run) error {
					rec.SetRange("entry_no", r.glRegister.From_entry_no, r.glRegister.To_entry_no)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.VendorLedgerEntry, run *Run) error {
					vend := gtables.NewVendor(run)
					if !vend.Get(rec.Vendor_no) {
						vend.Init()
					}
					run.SetValue("vendor_name", vend.Name.String())
					r.total = r.total.Add(rec.Amount_lcy)
					run.SetValue("total", r.total)
					return nil
				}),
			}},
		}},
	}
}

// Report 320 Vendor Item Catalog
type vendorItemCatalog struct{}

func (r *vendorItemCatalog) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Vendor",
			Table:               gtables.VendorTableName,
			Key:                 []string{"no"},
			RequestFilterFields: vendorFilters,
			OnPreDataItem:       headWithFilters[*gtables.Vendor](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Vendor, run *Run) error {
				itemVend := gtables.NewItemVendor(run)
				itemVend.SetRange("vendor_no", rec.No)
				if itemVend.IsEmpty() {
					return Skip()
				}
				return nil
			}),
			DataItems: []*DataItem{{
				Name:                "ItemVendor",
				Table:               gtables.ItemVendorTableName,
				Key:                 []string{"vendor_no", "item_no"},
				Link:                map[string]string{"vendor_no": "no"},
				RequestFilterFields: []string{"item_no"},
				OnAfterGetRecord: Trigger(func(rec *gtables.ItemVendor, run *Run) error {
					item := gtables.NewItem(run)
					if !item.Get(rec.Item_no) {
						item.Init()
					}
					run.SetValue("item_description", item.Description.String())
					run.SetValue("last_direct_cost", item.Last_direct_cost)
					return nil
				}),
			}},
		}},
	}
}

// Report 321 Vendor - Balance to Date
type vendorBalanceToDate struct {
	endingDate  types.Date
	vendorTotal types.Decimal
	total       types.Decimal
}

// remainingAtDate: an entry's remaining amount (LCY) on the date — the amount the application
// register recorded before the entry's first application after it (an application not undone),
// else what remains now; an entry closed after the date by an application from before the
// register: its whole amount
func remainingAtDate(src ftables.Source, vendLedgEntry *gtables.VendorLedgerEntry, date types.Date) types.Decimal {
	entryApplication := gtables.NewEntryApplication(src)
	entryApplication.SetRange("account_type", gtables.EntryApplication_Account_type.Vendor)
	entryApplication.SetRange("ledger_entry_no", vendLedgEntry.Entry_no)
	entryApplication.SetRange("unapplied", false)
	entryApplication.SetFilter("posting_date", ">"+date.String())
	if entryApplication.FindFirst() {
		return entryApplication.Remaining_amt_lcy
	}
	if vendLedgEntry.Open {
		return vendLedgEntry.Remaining_amt_lcy
	}
	if vendLedgEntry.Closed_at_date.After(date) {
		return vendLedgEntry.Amount_lcy
	}
	return types.Decimal{}
}

// openAtDate: a vendor's entries posted up to the date
func (r *vendorBalanceToDate) openAtDate(rec interface {
	SetRange(field string, values ...interface{})
}) {
	rec.SetRange("posting_date", types.Date{}, r.endingDate)
}

func (r *vendorBalanceToDate) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        []Option{{Name: "ending_date", Type: "date", Required: true}},
		OnInitReport: func(run *Run) error {
			run.SetOption("ending_date", system.WorkDate().String())
			return nil
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.endingDate = run.OptionDate("ending_date")
			if r.endingDate.IsZero() {
				return system.Error(run.Text("ENTER_ENDING_DATE"))
			}
			run.SetValue("ending_date", r.endingDate)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Vendor",
			Table:               gtables.VendorTableName,
			Key:                 []string{"no"},
			RequestFilterFields: vendorFilters,
			OnPreDataItem:       headWithFilters[*gtables.Vendor](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Vendor, run *Run) error {
				vendLedgEntry := gtables.NewVendorLedgerEntry(run)
				vendLedgEntry.SetRange("vendor_no", rec.No)
				r.openAtDate(vendLedgEntry)
				balance := types.Decimal{}
				for found := vendLedgEntry.FindSetBuffered(); found; found = vendLedgEntry.Next() {
					balance = balance.Add(remainingAtDate(run, vendLedgEntry, r.endingDate))
				}
				if balance.IsZero() && !r.hasOpenEntries(run, rec.No) {
					return Skip()
				}
				r.vendorTotal = balance
				r.total = r.total.Add(balance)
				run.SetValue("vendor_total", r.vendorTotal)
				run.SetValue("total", r.total)
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "VendorLedgerEntry",
				Table: "Vendor_ledger_entry",
				Key:   []string{"vendor_no", "posting_date"},
				Link:  map[string]string{"vendor_no": "no"},
				OnPreDataItem: Trigger(func(rec *gtables.VendorLedgerEntry, run *Run) error {
					r.openAtDate(rec)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.VendorLedgerEntry, run *Run) error {
					remaining := remainingAtDate(run, rec, r.endingDate)
					if remaining.IsZero() {
						return Skip()
					}
					run.SetValue("remaining_at_date", remaining)
					return nil
				}),
			}},
		}},
	}
}

// hasOpenEntries: the vendor had an entry with a remaining amount on the ending date
func (r *vendorBalanceToDate) hasOpenEntries(src ftables.Source, vendorNo types.Code) bool {
	vendLedgEntry := gtables.NewVendorLedgerEntry(src)
	vendLedgEntry.SetRange("vendor_no", vendorNo)
	r.openAtDate(vendLedgEntry)
	for found := vendLedgEntry.FindSetBuffered(); found; found = vendLedgEntry.Next() {
		if !remainingAtDate(src, vendLedgEntry, r.endingDate).IsZero() {
			return true
		}
	}
	return false
}

// Report 329 Vendor - Trial Balance: the balance owed before the period, the period's debit
// (payments, credit memos) and credit (invoices) amounts and the balance owed at its end
type vendorTrialBalance struct {
	dateFilter string
	total      []types.Decimal // beginning, debit, credit, ending
}

func (r *vendorTrialBalance) Definition() *Definition {
	return &Definition{
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.total = make([]types.Decimal, 4)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Vendor",
			Table:               gtables.VendorTableName,
			Key:                 []string{"no"},
			RequestFilterFields: append(append([]string{}, vendorFilters...), "date_filter"),
			OnPreDataItem: Trigger(func(rec *gtables.Vendor, run *Run) error {
				setFilterText(run, rec)
				setPeriodText(run, rec.Date_filter)
				r.dateFilter = rec.Date_filter
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.Vendor, run *Run) error {
				columns := make([]types.Decimal, 4)
				before := beforeFilter(r.dateFilter)
				if before != "" {
					vend := gtables.NewVendor(run)
					vend.No = rec.No
					err := vend.SetFlowFilter("date_filter", before)
					if err != nil {
						return err
					}
					vend.CalcFields("net_change_lcy")
					columns[0] = vend.Net_change_lcy
				}
				rec.CalcFields("debit_amount_lcy", "credit_amount_lcy", "net_change_lcy")
				columns[1] = rec.Debit_amount_lcy
				columns[2] = rec.Credit_amount_lcy
				columns[3] = columns[0].Add(rec.Net_change_lcy)
				if columns[0].IsZero() && columns[1].IsZero() && columns[2].IsZero() {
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

// Report 411 Vendor - Payment Receipt: one page per payment — the vendor's address, the payment
// and the entries it settled. Run from Vendor Ledger Entries it prints the entry under the cursor.
type vendorPaymentReceipt struct {
	payment       *gtables.VendorLedgerEntry
	appliedFilter string // the entry numbers the payment settled (or was settled by)
}

func (r *vendorPaymentReceipt) Definition() *Definition {
	return &Definition{
		ContextTable: "Vendor_ledger_entry",
		OnInitReport: func(run *Run) error {
			vendLedgEntry, ok := run.Context().(*gtables.VendorLedgerEntry)
			if ok && vendLedgEntry.Entry_no != 0 {
				run.SetRequestFilter("VendorLedgerEntry", "entry_no", strconv.Itoa(vendLedgEntry.Entry_no))
			}
			return nil
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			return setCompanyValues(run)
		},
		DataItems: []*DataItem{{
			Name:                "VendorLedgerEntry",
			Table:               "Vendor_ledger_entry",
			Key:                 []string{"entry_no"},
			TableView:           []ftables.FieldFilter{{Field: "document_type", Expression: strconv.Itoa(int(gtables.VendorLedgerEntry_Document_type.Payment))}},
			RequestFilterFields: []string{"entry_no", "vendor_no", "posting_date", "document_no"},
			OnAfterGetRecord: Trigger(func(rec *gtables.VendorLedgerEntry, run *Run) error {
				run.NewPage()
				vend := gtables.NewVendor(run)
				if !vend.Get(rec.Vendor_no) {
					vend.Init()
					vend.No = rec.Vendor_no
				}
				vendAddr, err := formataddress.Vendor(vend)
				if err != nil {
					return err
				}
				run.SetValue("vendor_address", vendAddr)
				run.SetValue("payment_amount", rec.Amount)
				run.SetValue("currency", rec.Currency_code.String())
				applied, err := tables.AppliedVendEntries(rec)
				if err != nil {
					return err
				}
				r.payment = rec
				r.appliedFilter = applied.GetFilter("entry_no")
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "AppliedEntry",
				Table: "Vendor_ledger_entry",
				Key:   []string{"entry_no"},
				OnPreDataItem: Trigger(func(rec *gtables.VendorLedgerEntry, run *Run) error {
					rec.SetFilter("entry_no", r.appliedFilter)
					rec.SetRange("vendor_no", r.payment.Vendor_no)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.VendorLedgerEntry, run *Run) error {
					// the vendor's documents as the vendor sees them: an invoice positive
					run.SetValue("applied_amount", rec.Amount.Neg())
					run.SetValue("applied_remaining", rec.Remaining_amount.Neg())
					return nil
				}),
			}},
		}},
	}
}
