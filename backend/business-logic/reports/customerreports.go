package reports

import (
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

// The customer, sales and salesperson reports of the main menu (Sales → Reports), next to 101,
// 104, 116 and 120 (custvendreports.go, customerstatement.go); they mirror the vendor reports
// (vendorreports.go) and share their period helpers:
//   - 103 Customer Register: per G/L register its customer ledger entries;
//   - 105 Customer - Summary Aging: per customer the open entries' remaining amount (LCY) by due
//     date — not due on the starting date, three periods of the period length before it, older;
//   - 107 Customer - Order Summary: per customer the outstanding sales order amount (LCY) by
//     shipment date — before the starting date, three periods from it, after;
//   - 108 Customer - Order Detail: per customer its outstanding sales order lines;
//   - 110 Customer - Labels: the customers' addresses, three labels across an A4 page;
//   - 111 Customer - Top 10 List: the customers with the largest sales or balance (LCY);
//   - 112 Sales Statistics: per customer the sales, profit, invoice and payment discounts (LCY) in
//     five periods from the starting date;
//   - 113 Customer/Item Sales: per customer the items sold to it (item ledger entries of type
//     Sale) — invoiced quantity, amount, discount and profit;
//   - 114 Salesperson - Sales Statistics: per salesperson the sales, profit and discounts (LCY) of
//     the customer entries carrying the salesperson, in a period;
//   - 115 Salesperson - Commission: per salesperson the invoices and credit memos with their
//     sales and profit (LCY) and the commission at the salesperson's Commission %;
//   - 121 Customer - Balance to Date: per customer the entries open on a date, with their
//     remaining amount on that date (the application register's amounts before later applications);
//   - 129 Customer - Trial Balance: per customer the balance before the period, its debit and
//     credit amounts in the period and the balance at its end (LCY);
//   - 212 Customer - Payment Receipt: a payment and the entries it settled, for the customer.
const (
	CustomerRegisterID           = 103
	CustomerSummaryAgingID       = 105
	CustomerOrderSummaryID       = 107
	CustomerOrderDetailID        = 108
	CustomerLabelsID             = 110
	CustomerTop10ListID          = 111
	SalesStatisticsID            = 112
	CustomerItemSalesID          = 113
	SalespersonSalesStatisticsID = 114
	SalespersonCommissionID      = 115
	CustomerBalanceToDateID      = 121
	CustomerTrialBalanceID       = 129
	CustomerPaymentReceiptID     = 212
)

func init() {
	Register(CustomerRegisterID, "customer-register", func() Report { return &customerRegister{} })
	Register(CustomerSummaryAgingID, "customer-summary-aging", func() Report { return &customerSummaryAging{} })
	Register(CustomerOrderSummaryID, "customer-order-summary", func() Report { return &customerOrderSummary{} })
	Register(CustomerOrderDetailID, "customer-order-detail", func() Report { return &customerOrderDetail{} })
	Register(CustomerLabelsID, "customer-labels", func() Report { return &customerLabels{} })
	Register(CustomerTop10ListID, "customer-top-10-list", func() Report { return &customerTop10List{} })
	Register(SalesStatisticsID, "sales-statistics", func() Report { return &salesStatistics{} })
	Register(CustomerItemSalesID, "customer-item-sales", func() Report { return &customerItemSales{} })
	Register(SalespersonSalesStatisticsID, "salesperson-sales-statistics", func() Report { return &salespersonSalesStatistics{} })
	Register(SalespersonCommissionID, "salesperson-commission", func() Report { return &salespersonCommission{} })
	Register(CustomerBalanceToDateID, "customer-balance-to-date", func() Report { return &customerBalanceToDate{} })
	Register(CustomerTrialBalanceID, "customer-trial-balance", func() Report { return &customerTrialBalance{} })
	Register(CustomerPaymentReceiptID, "customer-payment-receipt", func() Report { return &customerPaymentReceipt{} })
}

// customerFilters are the request filters of the reports per customer
var customerFilters = []string{"no", "search_name", "customer_posting_group", "salesperson_code"}

// customerFiltersWithDates: the customer filters and the Date Filter
func customerFiltersWithDates() []string {
	return append(append([]string{}, customerFilters...), "date_filter")
}

// Report 103 Customer Register
type customerRegister struct {
	glRegister *gtables.GLRegister
	total      types.Decimal
}

func (r *customerRegister) Definition() *Definition {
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
				// registers without customer entries are left out
				custLedgEntry := gtables.NewCustomerLedgerEntry(run)
				custLedgEntry.SetRange("entry_no", rec.From_entry_no, rec.To_entry_no)
				if custLedgEntry.IsEmpty() {
					return Skip()
				}
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "CustLedgerEntry",
				Table: "Customer_ledger_entry",
				Key:   []string{"entry_no"},
				OnPreDataItem: Trigger(func(rec *gtables.CustomerLedgerEntry, run *Run) error {
					rec.SetRange("entry_no", r.glRegister.From_entry_no, r.glRegister.To_entry_no)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.CustomerLedgerEntry, run *Run) error {
					cust := gtables.NewCustomer(run)
					if !cust.Get(rec.Customer_no) {
						cust.Init()
					}
					run.SetValue("customer_name", cust.Name.String())
					r.total = r.total.Add(rec.Amount_lcy)
					run.SetValue("total", r.total)
					return nil
				}),
			}},
		}},
	}
}

// Report 105 Customer - Summary Aging: columns 0 balance, 1 not due, 2–4 the periods, 5 older
type customerSummaryAging struct {
	startingDate types.Date
	periodStarts [vendorReportPeriodCount + 1]types.Date // the due date each overdue column starts on
	total        []types.Decimal
}

func (r *customerSummaryAging) Definition() *Definition {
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
			Name:                "Customer",
			Table:               gtables.CustomerTableName,
			Key:                 []string{"no"},
			RequestFilterFields: customerFilters,
			OnPreDataItem:       headWithFilters[*gtables.Customer](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Customer, run *Run) error {
				columns := make([]types.Decimal, 6)
				custLedgEntry := gtables.NewCustomerLedgerEntry(run)
				custLedgEntry.SetRange("customer_no", rec.No)
				custLedgEntry.SetRange("open", true)
				custLedgEntry.SetRange("posting_date", types.Date{}, r.startingDate)
				found := false
				for more := custLedgEntry.FindSetBuffered(); more; more = custLedgEntry.Next() {
					found = true
					columns[0] = columns[0].Add(custLedgEntry.Remaining_amt_lcy)
					column := r.column(custLedgEntry.Due_date)
					columns[column] = columns[column].Add(custLedgEntry.Remaining_amt_lcy)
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
func (r *customerSummaryAging) column(dueDate types.Date) int {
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

// Report 107 Customer - Order Summary: columns 0 total, 1 before the starting date, 2–4 the
// periods, 5 after
type customerOrderSummary struct {
	starts []types.Date
	total  []types.Decimal
}

func (r *customerOrderSummary) Definition() *Definition {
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
			Name:                "Customer",
			Table:               gtables.CustomerTableName,
			Key:                 []string{"no"},
			RequestFilterFields: customerFilters,
			OnPreDataItem:       headWithFilters[*gtables.Customer](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Customer, run *Run) error {
				columns := make([]types.Decimal, 6)
				salesLine := gtables.NewSalesLine(run)
				salesLine.SetRange("document_type", gtables.SalesLine_Document_type.Order)
				salesLine.SetRange("sell_to_customer_no", rec.No)
				salesLine.SetFilter("outstanding_amount_lcy", "<>0")
				found := false
				for more := salesLine.FindSetBuffered(); more; more = salesLine.Next() {
					found = true
					columns[0] = columns[0].Add(salesLine.Outstanding_amount_lcy)
					column := r.column(salesLine.Shipment_date)
					columns[column] = columns[column].Add(salesLine.Outstanding_amount_lcy)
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

// column: 1 to ship before the starting date, 2–4 within a period, 5 after the last
func (r *customerOrderSummary) column(date types.Date) int {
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

// Report 108 Customer - Order Detail
type customerOrderDetail struct {
	customerTotal types.Decimal
	total         types.Decimal
}

// outstandingSalesOrderLines: a customer's sales order lines still to be shipped
func outstandingSalesOrderLines(rec interface {
	SetRange(field string, values ...interface{})
	SetFilter(field, expr string)
}) {
	rec.SetRange("document_type", gtables.SalesLine_Document_type.Order)
	rec.SetFilter("outstanding_quantity", "<>0")
}

func (r *customerOrderDetail) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Customer",
			Table:               gtables.CustomerTableName,
			Key:                 []string{"no"},
			RequestFilterFields: customerFilters,
			OnPreDataItem:       headWithFilters[*gtables.Customer](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Customer, run *Run) error {
				salesLine := gtables.NewSalesLine(run)
				outstandingSalesOrderLines(salesLine)
				salesLine.SetRange("sell_to_customer_no", rec.No)
				if salesLine.IsEmpty() {
					return Skip()
				}
				r.customerTotal = types.Decimal{}
				return nil
			}),
			DataItems: []*DataItem{{
				Name:                "SalesLine",
				Table:               gtables.SalesLineTableName,
				Key:                 []string{"document_type", "document_no", "line_no"},
				Link:                map[string]string{"sell_to_customer_no": "no"},
				RequestFilterFields: []string{"shipment_date", "type", "no"},
				OnPreDataItem: Trigger(func(rec *gtables.SalesLine, run *Run) error {
					outstandingSalesOrderLines(rec)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.SalesLine, run *Run) error {
					r.customerTotal = r.customerTotal.Add(rec.Outstanding_amount_lcy)
					r.total = r.total.Add(rec.Outstanding_amount_lcy)
					run.SetValue("customer_total", r.customerTotal)
					run.SetValue("total", r.total)
					return nil
				}),
			}},
		}},
	}
}

// Report 110 Customer - Labels: three labels a row; a row prints with its third customer, the
// last row (one or two labels) in the footer
type customerLabels struct {
	pending []formataddress.AddrArray
}

func (r *customerLabels) Definition() *Definition {
	return &Definition{
		DataItems: []*DataItem{{
			Name:                "Customer",
			Table:               gtables.CustomerTableName,
			Key:                 []string{"no"},
			RequestFilterFields: customerFilters,
			OnAfterGetRecord: Trigger(func(rec *gtables.Customer, run *Run) error {
				custAddr, err := formataddress.Customer(rec)
				if err != nil {
					return err
				}
				r.pending = append(r.pending, custAddr)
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

// Report 111 Customer - Top 10 List
type customerTop10List struct {
	customers   []top10Customer
	showBalance bool
	totalAll    types.Decimal
	totalTop    types.Decimal
}

type top10Customer struct {
	no      types.Code
	name    types.Text
	sales   types.Decimal
	balance types.Decimal
}

// ranked: the amount the list is sorted by
func (r *customerTop10List) ranked(c top10Customer) types.Decimal {
	if r.showBalance {
		return c.balance
	}
	return c.sales
}

func (r *customerTop10List) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options: []Option{
			{Name: "show", Type: "option", Options: []string{"SALES_LCY", "BALANCE_LCY"}, Default: "1"},
			{Name: "no_of_customers", Type: "number", Default: "10"},
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.showBalance = run.OptionInt("show") == 2
			run.SetValue("ranked_by", run.Text("SALES_LCY"))
			if r.showBalance {
				run.SetValue("ranked_by", run.Text("BALANCE_LCY"))
			}
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Customer",
			Table:               gtables.CustomerTableName,
			Key:                 []string{"no"},
			RequestFilterFields: customerFiltersWithDates(),
			OnPreDataItem: Trigger(func(rec *gtables.Customer, run *Run) error {
				setFilterText(run, rec)
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.Customer, run *Run) error {
				rec.CalcFields("sales_lcy", "balance_lcy")
				c := top10Customer{no: rec.No, name: rec.Name, sales: rec.Sales_lcy, balance: rec.Balance_lcy}
				if r.ranked(c).IsZero() {
					return nil
				}
				r.customers = append(r.customers, c)
				r.totalAll = r.totalAll.Add(r.ranked(c))
				return nil
			}),
		}, {
			Name:  "Ranking",
			Table: IntegerTable,
			OnPreDataItem: Trigger(func(rec *Integer, run *Run) error {
				sort.SliceStable(r.customers, func(i, j int) bool {
					return r.ranked(r.customers[i]).GreaterThan(r.ranked(r.customers[j]))
				})
				count := run.OptionInt("no_of_customers")
				if count <= 0 {
					count = 10
				}
				count = min(count, len(r.customers))
				for _, c := range r.customers[:count] {
					r.totalTop = r.totalTop.Add(r.ranked(c))
				}
				run.SetValue("total_all", r.totalAll)
				run.SetValue("total_top", r.totalTop)
				run.SetValue("total_top_pct", percentOf(r.totalTop, r.totalAll))
				rec.SetRange("number", 1, count)
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *Integer, run *Run) error {
				c := r.customers[rec.Number-1]
				run.SetValue("rank", rec.Number)
				run.SetValue("customer_no", c.no.String())
				run.SetValue("customer_name", c.name.String())
				run.SetValue("sales_lcy", c.sales)
				run.SetValue("balance_lcy", c.balance)
				run.SetValue("pct", percentOf(r.ranked(c), r.totalAll))
				return nil
			}),
		}},
	}
}

// Report 112 Sales Statistics: per customer four rows (sales, profit, invoice discounts, payment
// discounts) of five periods and their total
type salesStatistics struct {
	filters []string // the five periods' date filters
	total   [4][]types.Decimal
}

const salesStatisticsPeriods = 5

var salesStatisticsRows = []string{"sales", "profit", "inv_discounts", "pmt_discounts"}

func (r *salesStatistics) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        periodOptions("1M"),
		OnInitReport:   startingDateToday,
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			starts, err := periodStarts(run, salesStatisticsPeriods)
			if err != nil {
				return err
			}
			r.filters = nil
			for i := 0; i < salesStatisticsPeriods; i++ {
				r.filters = append(r.filters, starts[i].String()+".."+starts[i+1].AddDays(-1).String())
			}
			for row := range r.total {
				r.total[row] = make([]types.Decimal, salesStatisticsPeriods+1)
			}
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Customer",
			Table:               gtables.CustomerTableName,
			Key:                 []string{"no"},
			RequestFilterFields: customerFilters,
			OnPreDataItem:       headWithFilters[*gtables.Customer](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Customer, run *Run) error {
				var rows [4][]types.Decimal
				for row := range rows {
					rows[row] = make([]types.Decimal, salesStatisticsPeriods+1)
				}
				hasAmount := false
				for i, filter := range r.filters {
					cust := gtables.NewCustomer(run)
					cust.No = rec.No
					err := cust.SetFlowFilter("date_filter", filter)
					if err != nil {
						return err
					}
					cust.CalcFields("sales_lcy", "profit_lcy", "inv_discounts_lcy", "pmt_discounts_lcy")
					for row, amount := range []types.Decimal{cust.Sales_lcy, cust.Profit_lcy, cust.Inv_discounts_lcy, cust.Pmt_discounts_lcy} {
						rows[row][i] = amount
						rows[row][salesStatisticsPeriods] = rows[row][salesStatisticsPeriods].Add(amount)
						if !amount.IsZero() {
							hasAmount = true
						}
					}
				}
				if !hasAmount {
					return Skip()
				}
				for row, name := range salesStatisticsRows {
					addColumns(r.total[row], rows[row])
					setColumns(run, name, rows[row])
					setColumns(run, "total_"+name, r.total[row])
				}
				return nil
			}),
		}},
	}
}

// Report 113 Customer/Item Sales: per customer its sale item entries in the Date Filter, summed
// per item. A sale's item entry holds its amount and cost negative (out of inventory): the
// report shows them as sold.
type customerItemSales struct {
	items         []customerItemLine
	customerTotal [3]types.Decimal // amount, discount, profit
	total         [3]types.Decimal
}

type customerItemLine struct {
	itemNo      types.Code
	description types.Text
	quantity    types.Decimal
	amount      types.Decimal
	discount    types.Decimal
	profit      types.Decimal
}

func (r *customerItemSales) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Customer",
			Table:               gtables.CustomerTableName,
			Key:                 []string{"no"},
			RequestFilterFields: customerFiltersWithDates(),
			OnPreDataItem: headWithFilters[*gtables.Customer](func(rec *gtables.Customer) string {
				return rec.Date_filter
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.Customer, run *Run) error {
				r.items = nil
				r.customerTotal = [3]types.Decimal{}
				itemLedgEntry := gtables.NewItemLedgerEntry(run)
				itemLedgEntry.SetRange("entry_type", gtables.ItemLedgerEntry_Entry_type.Sale)
				itemLedgEntry.SetRange("source_type", gtables.ItemLedgerEntry_Source_type.Customer)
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
						r.items = append(r.items, customerItemLine{itemNo: itemLedgEntry.Item_no, description: item.Description})
					}
					line := &r.items[i]
					line.quantity = line.quantity.Sub(itemLedgEntry.Invoiced_quantity)
					line.amount = line.amount.Sub(itemLedgEntry.Amount)
					line.discount = line.discount.Sub(itemLedgEntry.Discount_amount)
					// the amount sold less its cost: both are negative on the entry
					line.profit = line.profit.Add(itemLedgEntry.Adjusted_cost_invoiced_qty.Sub(itemLedgEntry.Amount))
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
					run.SetValue("profit", line.profit)
					for i, amount := range []types.Decimal{line.amount, line.discount, line.profit} {
						r.customerTotal[i] = r.customerTotal[i].Add(amount)
						r.total[i] = r.total[i].Add(amount)
					}
					run.SetValue("customer_amount", r.customerTotal[0])
					run.SetValue("customer_discount", r.customerTotal[1])
					run.SetValue("customer_profit", r.customerTotal[2])
					run.SetValue("total_amount", r.total[0])
					run.SetValue("total_discount", r.total[1])
					run.SetValue("total_profit", r.total[2])
					return nil
				}),
			}},
		}},
	}
}

// salespersonEntries: the customer entries carrying the salesperson, posted in the report's
// period (the Starting/Ending Date options; blank: open-ended)
func salespersonEntries(run *Run, salespersonCode types.Code) *gtables.CustomerLedgerEntry {
	custLedgEntry := gtables.NewCustomerLedgerEntry(run)
	custLedgEntry.SetRange("salesperson_code", salespersonCode)
	startingDate := run.OptionDate("starting_date")
	endingDate := run.OptionDate("ending_date")
	if !startingDate.IsZero() || !endingDate.IsZero() {
		filter := ""
		if !startingDate.IsZero() {
			filter = startingDate.String()
		}
		filter += ".."
		if !endingDate.IsZero() {
			filter += endingDate.String()
		}
		custLedgEntry.SetFilter("posting_date", filter)
	}
	return custLedgEntry
}

// salespersonPeriodOptions: the period of the salesperson reports
var salespersonPeriodOptions = []Option{
	{Name: "starting_date", Type: "date"},
	{Name: "ending_date", Type: "date"},
}

// setSalespersonPeriod: the head's period line from the options
func setSalespersonPeriod(run *Run) {
	startingDate := run.OptionDate("starting_date")
	endingDate := run.OptionDate("ending_date")
	if !startingDate.IsZero() {
		run.SetValue("starting_date", startingDate)
	}
	if !endingDate.IsZero() {
		run.SetValue("ending_date", endingDate)
	}
	run.SetValue("has_period", !startingDate.IsZero() || !endingDate.IsZero())
}

// Report 114 Salesperson - Sales Statistics: a row per salesperson — sales, profit, profit %,
// invoice and payment discounts (LCY) of the customer entries carrying the salesperson
type salespersonSalesStatistics struct {
	total []types.Decimal // sales, profit, inv. discounts, pmt. discounts
}

func (r *salespersonSalesStatistics) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        salespersonPeriodOptions,
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			setSalespersonPeriod(run)
			r.total = make([]types.Decimal, 4)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Salesperson",
			Table:               gtables.SalespersonPurchaserTableName,
			Key:                 []string{"code"},
			RequestFilterFields: []string{"code"},
			OnPreDataItem:       headWithFilters[*gtables.SalespersonPurchaser](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.SalespersonPurchaser, run *Run) error {
				custLedgEntry := salespersonEntries(run, rec.Code)
				err := custLedgEntry.CalcSums("sales_lcy", "profit_lcy", "inv_discount_lcy", "pmt_disc_given_lcy")
				if err != nil {
					return err
				}
				columns := []types.Decimal{custLedgEntry.Sales_lcy, custLedgEntry.Profit_lcy, custLedgEntry.Inv_discount_lcy, custLedgEntry.Pmt_disc_given_lcy}
				if columns[0].IsZero() && columns[1].IsZero() && columns[2].IsZero() && columns[3].IsZero() {
					return Skip()
				}
				addColumns(r.total, columns)
				setColumns(run, "amount", columns)
				setColumns(run, "total", r.total)
				run.SetValue("profit_pct", percentOf(columns[1], columns[0]))
				run.SetValue("total_profit_pct", percentOf(r.total[1], r.total[0]))
				return nil
			}),
		}},
	}
}

// Report 115 Salesperson - Commission: per salesperson its invoices and credit memos with their
// sales and profit (LCY) and the commission on each at the salesperson's Commission %
type salespersonCommission struct {
	salesperson     *gtables.SalespersonPurchaser
	salespersonSums []types.Decimal // sales, profit, sales commission, profit commission
	total           []types.Decimal
}

// commission: the Commission % of an amount, rounded to the currency's precision
func commission(amount, pct types.Decimal) types.Decimal {
	return system.Round(amount.Mul(pct).Div(types.NewDecimalFromInt(100)), types.MustDecimal("0.01"), "=")
}

func (r *salespersonCommission) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        salespersonPeriodOptions,
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			setSalespersonPeriod(run)
			r.total = make([]types.Decimal, 4)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Salesperson",
			Table:               gtables.SalespersonPurchaserTableName,
			Key:                 []string{"code"},
			RequestFilterFields: []string{"code"},
			OnPreDataItem:       headWithFilters[*gtables.SalespersonPurchaser](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.SalespersonPurchaser, run *Run) error {
				custLedgEntry := salespersonEntries(run, rec.Code)
				r.documents(custLedgEntry)
				if custLedgEntry.IsEmpty() {
					return Skip()
				}
				r.salesperson = rec
				r.salespersonSums = make([]types.Decimal, 4)
				return nil
			}),
			DataItems: []*DataItem{{
				Name:                "CustLedgerEntry",
				Table:               "Customer_ledger_entry",
				Key:                 []string{"entry_no"},
				Link:                map[string]string{"salesperson_code": "code"},
				RequestFilterFields: []string{"customer_no"},
				OnPreDataItem: Trigger(func(rec *gtables.CustomerLedgerEntry, run *Run) error {
					period := salespersonEntries(run, r.salesperson.Code).GetFilter("posting_date")
					if period != "" {
						rec.SetFilter("posting_date", period)
					}
					r.documents(rec)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.CustomerLedgerEntry, run *Run) error {
					columns := []types.Decimal{
						rec.Sales_lcy,
						rec.Profit_lcy,
						commission(rec.Sales_lcy, r.salesperson.Commission_percent),
						commission(rec.Profit_lcy, r.salesperson.Commission_percent),
					}
					addColumns(r.salespersonSums, columns)
					addColumns(r.total, columns)
					setColumns(run, "amount", columns)
					setColumns(run, "salesperson_total", r.salespersonSums)
					setColumns(run, "total", r.total)
					return nil
				}),
			}},
		}},
	}
}

// documents: the invoices and credit memos — the entries commission is paid on
func (r *salespersonCommission) documents(rec interface {
	SetFilter(field, expr string)
}) {
	rec.SetFilter("document_type", strconv.Itoa(int(gtables.CustomerLedgerEntry_Document_type.Invoice))+"|"+
		strconv.Itoa(int(gtables.CustomerLedgerEntry_Document_type.CreditMemo)))
}

// Report 121 Customer - Balance to Date
type customerBalanceToDate struct {
	endingDate    types.Date
	customerTotal types.Decimal
	total         types.Decimal
}

// custRemainingAtDate: a customer entry's remaining amount (LCY) on the date — the amount the
// application register recorded before the entry's first application after it (an application
// not undone), else what remains now; an entry closed after the date by an application from
// before the register: its whole amount
func custRemainingAtDate(src ftables.Source, custLedgEntry *gtables.CustomerLedgerEntry, date types.Date) types.Decimal {
	entryApplication := gtables.NewEntryApplication(src)
	entryApplication.SetRange("account_type", gtables.EntryApplication_Account_type.Customer)
	entryApplication.SetRange("ledger_entry_no", custLedgEntry.Entry_no)
	entryApplication.SetRange("unapplied", false)
	entryApplication.SetFilter("posting_date", ">"+date.String())
	if entryApplication.FindFirst() {
		return entryApplication.Remaining_amt_lcy
	}
	if custLedgEntry.Open {
		return custLedgEntry.Remaining_amt_lcy
	}
	if custLedgEntry.Closed_at_date.After(date) {
		return custLedgEntry.Amount_lcy
	}
	return types.Decimal{}
}

// postedUpToDate: the entries posted up to the ending date
func (r *customerBalanceToDate) postedUpToDate(rec interface {
	SetRange(field string, values ...interface{})
}) {
	rec.SetRange("posting_date", types.Date{}, r.endingDate)
}

func (r *customerBalanceToDate) Definition() *Definition {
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
			Name:                "Customer",
			Table:               gtables.CustomerTableName,
			Key:                 []string{"no"},
			RequestFilterFields: customerFilters,
			OnPreDataItem:       headWithFilters[*gtables.Customer](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Customer, run *Run) error {
				custLedgEntry := gtables.NewCustomerLedgerEntry(run)
				custLedgEntry.SetRange("customer_no", rec.No)
				r.postedUpToDate(custLedgEntry)
				balance := types.Decimal{}
				hasOpenEntries := false
				for found := custLedgEntry.FindSetBuffered(); found; found = custLedgEntry.Next() {
					remaining := custRemainingAtDate(run, custLedgEntry, r.endingDate)
					if !remaining.IsZero() {
						hasOpenEntries = true
					}
					balance = balance.Add(remaining)
				}
				if !hasOpenEntries {
					return Skip()
				}
				r.customerTotal = balance
				r.total = r.total.Add(balance)
				run.SetValue("customer_total", r.customerTotal)
				run.SetValue("total", r.total)
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "CustLedgerEntry",
				Table: "Customer_ledger_entry",
				Key:   []string{"customer_no", "posting_date"},
				Link:  map[string]string{"customer_no": "no"},
				OnPreDataItem: Trigger(func(rec *gtables.CustomerLedgerEntry, run *Run) error {
					r.postedUpToDate(rec)
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *gtables.CustomerLedgerEntry, run *Run) error {
					remaining := custRemainingAtDate(run, rec, r.endingDate)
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

// Report 129 Customer - Trial Balance: the balance before the period, the period's debit
// (invoices) and credit (payments, credit memos) amounts and the balance at its end
type customerTrialBalance struct {
	dateFilter string
	total      []types.Decimal // beginning, debit, credit, ending
}

func (r *customerTrialBalance) Definition() *Definition {
	return &Definition{
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.total = make([]types.Decimal, 4)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Customer",
			Table:               gtables.CustomerTableName,
			Key:                 []string{"no"},
			RequestFilterFields: customerFiltersWithDates(),
			OnPreDataItem: Trigger(func(rec *gtables.Customer, run *Run) error {
				setFilterText(run, rec)
				setPeriodText(run, rec.Date_filter)
				r.dateFilter = rec.Date_filter
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.Customer, run *Run) error {
				columns := make([]types.Decimal, 4)
				before := beforeFilter(r.dateFilter)
				if before != "" {
					cust := gtables.NewCustomer(run)
					cust.No = rec.No
					err := cust.SetFlowFilter("date_filter", before)
					if err != nil {
						return err
					}
					cust.CalcFields("net_change_lcy")
					columns[0] = cust.Net_change_lcy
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

// Report 212 Customer - Payment Receipt: one page per payment — the customer's address, the
// payment and the entries it settled. Run from Customer Ledger Entries it prints the entry under
// the cursor.
type customerPaymentReceipt struct {
	payment       *gtables.CustomerLedgerEntry
	appliedFilter string // the entry numbers the payment settled (or was settled by)
}

func (r *customerPaymentReceipt) Definition() *Definition {
	return &Definition{
		ContextTable: "Customer_ledger_entry",
		OnInitReport: func(run *Run) error {
			custLedgEntry, ok := run.Context().(*gtables.CustomerLedgerEntry)
			if ok && custLedgEntry.Entry_no != 0 {
				run.SetRequestFilter("CustLedgerEntry", "entry_no", strconv.Itoa(custLedgEntry.Entry_no))
			}
			return nil
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			return setCompanyValues(run)
		},
		DataItems: []*DataItem{{
			Name:                "CustLedgerEntry",
			Table:               "Customer_ledger_entry",
			Key:                 []string{"entry_no"},
			TableView:           []ftables.FieldFilter{{Field: "document_type", Expression: strconv.Itoa(int(gtables.CustomerLedgerEntry_Document_type.Payment))}},
			RequestFilterFields: []string{"entry_no", "customer_no", "posting_date", "document_no"},
			OnAfterGetRecord: Trigger(func(rec *gtables.CustomerLedgerEntry, run *Run) error {
				run.NewPage()
				cust := gtables.NewCustomer(run)
				if !cust.Get(rec.Customer_no) {
					cust.Init()
					cust.No = rec.Customer_no
				}
				custAddr, err := formataddress.Customer(cust)
				if err != nil {
					return err
				}
				run.SetValue("customer_address", custAddr)
				// the amount the customer paid: a payment is negative on its entry
				run.SetValue("payment_amount", rec.Amount.Neg())
				run.SetValue("currency", rec.Currency_code.String())
				applied, err := tables.AppliedCustEntries(rec)
				if err != nil {
					return err
				}
				r.payment = rec
				r.appliedFilter = applied.GetFilter("entry_no")
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "AppliedEntry",
				Table: "Customer_ledger_entry",
				Key:   []string{"entry_no"},
				OnPreDataItem: Trigger(func(rec *gtables.CustomerLedgerEntry, run *Run) error {
					rec.SetFilter("entry_no", r.appliedFilter)
					rec.SetRange("customer_no", r.payment.Customer_no)
					return nil
				}),
			}},
		}},
	}
}
