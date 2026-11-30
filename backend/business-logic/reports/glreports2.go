package reports

import (
	"strconv"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/formataddress"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// More general ledger and bank reports (main menu General Ledger → Reports):
//   - 5 Receivables-Payables: the customers' and vendors' open balances (LCY) by due date — before
//     the starting date, in each period, after the last — their difference and its running total
//     (the printout of page 159);
//   - 8 Budget: each G/L account's budget (Budget Filter) in twelve periods and in total;
//   - 10 Closing Trial Balance: for a fiscal year each account's balance before the closing
//     entries — the year's net change for an income statement account, the balance for a balance
//     sheet account —, the closing entries on the year's closing date and the balance after them;
//   - 36 Fiscal Year Balance: each account's balance before the period, its debit and credit in
//     the period, the net change from the start of the fiscal year and the balance at the end;
//   - 37 Balance Comp. - Prev. Year: the period's net change and the balance at its end against
//     the same period a year earlier, as the difference and in percent;
//   - 503 Foreign Currency Balance: per currency the bank accounts' balance and the customers' and
//     vendors' open amounts in the currency, their LCY value as posted and at the valuation
//     date's exchange rate, and the difference (the gain or loss not yet adjusted);
//   - 1405 Bank Account - Labels: the bank accounts' addresses, three across;
//   - 1406 Bank Account - Check Details: per bank account its checks (check ledger entries) with
//     their status, and the total of the checks not voided.
const (
	ReceivablesPayablesID     = 5
	BudgetReportID            = 8
	ClosingTrialBalanceID     = 10
	FiscalYearBalanceID       = 36
	BalanceCompPrevYearID     = 37
	ForeignCurrencyBalanceID  = 503
	BankAccountLabelsID       = 1405
	BankAccountCheckDetailsID = 1406

	receivablesPayablesPeriods = 12
	budgetReportPeriods        = 12
)

func init() {
	Register(ReceivablesPayablesID, "receivables-payables", func() Report { return &receivablesPayables{} })
	Register(BudgetReportID, "budget", func() Report { return &budgetReport{} })
	Register(ClosingTrialBalanceID, "closing-trial-balance", func() Report { return &closingTrialBalance{} })
	Register(FiscalYearBalanceID, "fiscal-year-balance", func() Report { return &fiscalYearBalance{} })
	Register(BalanceCompPrevYearID, "balance-comp-prev-year", func() Report { return &balanceCompPrevYear{} })
	Register(ForeignCurrencyBalanceID, "foreign-currency-balance", func() Report { return &foreignCurrencyBalance{} })
	Register(BankAccountLabelsID, "bank-account-labels", func() Report { return &bankAccountLabels{} })
	Register(BankAccountCheckDetailsID, "bank-account-check-details", func() Report { return &bankAccountCheckDetails{} })
}

// glAccountFilters are the request filters of the reports per G/L account
var glAccountFilters = []string{"no", "account_type", "date_filter", "dimension_1_filter", "dimension_2_filter"}

// glAccountWith: a copy of the account (its number, type, totaling and dimension filters) with
// another date filter — for amounts of another period than the request's
func glAccountWith(run *Run, rec *gtables.GLAccount, dateFilter string) (*gtables.GLAccount, error) {
	acc := gtables.NewGLAccount(run)
	acc.No = rec.No
	acc.Account_type, acc.Totaling = rec.Account_type, rec.Totaling
	acc.Dimension_1_filter, acc.Dimension_2_filter = rec.Dimension_1_filter, rec.Dimension_2_filter
	acc.Budget_filter = rec.Budget_filter
	err := acc.SetFlowFilter("date_filter", dateFilter)
	if err != nil {
		return nil, err
	}
	return acc, nil
}

// fiscalYearStart: the first day of the fiscal year the date is in (the accounting period that
// starts a fiscal year; without accounting periods 1 January)
func fiscalYearStart(run *Run, date types.Date) types.Date {
	accountingPeriod := gtables.NewAccountingPeriod(run)
	accountingPeriod.SetRange("new_fiscal_year", true)
	accountingPeriod.Starting_date = date
	if accountingPeriod.Find("=<") {
		return accountingPeriod.Starting_date
	}
	return types.NewDate(date.Year(), 1, 1)
}

// fiscalYearEnd: the last day of the fiscal year starting on the date (the day before the next
// fiscal year's start; without one a year later)
func fiscalYearEnd(run *Run, start types.Date) types.Date {
	accountingPeriod := gtables.NewAccountingPeriod(run)
	accountingPeriod.SetRange("new_fiscal_year", true)
	accountingPeriod.SetFilter("starting_date", ">"+start.String())
	if accountingPeriod.FindFirst() {
		return accountingPeriod.Starting_date.AddDays(-1)
	}
	return start.AddYears(1).AddDays(-1)
}

// Report 5 Receivables-Payables: row 0 is due before the starting date, rows 1–12 the periods,
// row 13 due after the last
type receivablesPayables struct {
	starts     []types.Date
	cumulative types.Decimal
	totals     []types.Decimal // customers, vendors, difference
}

func (r *receivablesPayables) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        periodOptions("1M"),
		OnInitReport:   startingDateToday,
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			starts, err := periodStarts(run, receivablesPayablesPeriods)
			if err != nil {
				return err
			}
			r.starts = starts
			r.totals = make([]types.Decimal, 3)
			return nil
		},
		DataItems: []*DataItem{{
			Name:  "Period",
			Table: IntegerTable,
			OnPreDataItem: Trigger(func(rec *Integer, run *Run) error {
				rec.SetRange("number", 0, receivablesPayablesPeriods+1)
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *Integer, run *Run) error {
				filter := ""
				var from, to types.Date
				switch {
				case rec.Number == 0:
					to = r.starts[0].AddDays(-1)
					filter = ".." + to.String()
				case rec.Number > receivablesPayablesPeriods:
					from = r.starts[receivablesPayablesPeriods]
					filter = from.String() + ".."
				default:
					from, to = r.starts[rec.Number-1], r.starts[rec.Number].AddDays(-1)
					filter = from.String() + ".." + to.String()
				}
				glSetup := gtables.GetGeneralLedgerSetup(run)
				err := glSetup.SetFlowFilter("date_filter", filter)
				if err != nil {
					return err
				}
				glSetup.CalcFields("cust_balances_due", "vendor_balances_due")
				difference := glSetup.Cust_balances_due.Sub(glSetup.Vendor_balances_due)
				r.cumulative = r.cumulative.Add(difference)
				columns := []types.Decimal{glSetup.Cust_balances_due, glSetup.Vendor_balances_due, difference}
				addColumns(r.totals, columns)
				run.SetValue("period_from", from)
				run.SetValue("period_to", to)
				run.SetValue("is_before", rec.Number == 0)
				run.SetValue("is_after", rec.Number > receivablesPayablesPeriods)
				run.SetValue("is_period", rec.Number > 0 && rec.Number <= receivablesPayablesPeriods)
				setColumns(run, "amount", columns)
				run.SetValue("cumulative", r.cumulative)
				setColumns(run, "total", r.totals)
				return nil
			}),
		}},
	}
}

// Report 8 Budget: twelve periods of the G/L accounts' budget (columns 0–11) and their total
// (column 12), heading and total accounts in bold
type budgetReport struct {
	filters []string
}

func (r *budgetReport) Definition() *Definition {
	return &Definition{
		ContextTable:   gtables.GLBudgetNameTableName,
		OptionsCaption: "OPTIONS",
		Options:        periodOptions("1M"),
		OnInitReport: func(run *Run) error {
			glBudget, ok := run.Context().(*gtables.GLBudgetName)
			if ok && glBudget.Name != "" {
				run.SetRequestFilter("GLAccount", "budget_filter", glBudget.Name.String())
			}
			run.SetOption("starting_date", fiscalYearStart(run, system.WorkDate()).String())
			return nil
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			starts, err := periodStarts(run, budgetReportPeriods)
			if err != nil {
				return err
			}
			r.filters = nil
			for i := 0; i < budgetReportPeriods; i++ {
				r.filters = append(r.filters, starts[i].String()+".."+starts[i+1].AddDays(-1).String())
			}
			r.filters = append(r.filters, starts[0].String()+".."+starts[budgetReportPeriods].AddDays(-1).String())
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "GLAccount",
			Table:               gtables.GLAccountTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "account_type", "budget_filter", "income_balance", "dimension_1_filter", "dimension_2_filter"},
			OnPreDataItem: Trigger(func(rec *gtables.GLAccount, run *Run) error {
				setFilterText(run, rec)
				run.SetValue("budget_filter_text", rec.Budget_filter)
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.GLAccount, run *Run) error {
				columns := make([]types.Decimal, len(r.filters))
				for i, filter := range r.filters {
					acc, err := glAccountWith(run, rec, filter)
					if err != nil {
						return err
					}
					acc.CalcFields("budgeted_amount")
					columns[i] = acc.Budgeted_amount
				}
				run.SetValue("name", indentedName(rec))
				run.SetValue("is_total", isTotalAccount(rec))
				setColumns(run, "amount", columns)
				return nil
			}),
		}},
	}
}

// Report 10 Closing Trial Balance
type closingTrialBalance struct {
	startDate, endDate types.Date
	totals             []types.Decimal // before closing, closing entries, after closing
}

func (r *closingTrialBalance) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        []Option{{Name: "fiscal_year_starting_date", Type: "date", Required: true}},
		OnInitReport: func(run *Run) error {
			// the fiscal year before the work date's: the one closed last
			currentStart := fiscalYearStart(run, system.WorkDate())
			run.SetOption("fiscal_year_starting_date", fiscalYearStart(run, currentStart.AddDays(-1)).String())
			return nil
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			start := run.OptionDate("fiscal_year_starting_date")
			if start.IsZero() {
				return system.Error(run.Text("ENTER_STARTING_DATE"))
			}
			r.startDate = fiscalYearStart(run, start)
			r.endDate = fiscalYearEnd(run, r.startDate)
			run.SetValue("fiscal_year_start", r.startDate)
			run.SetValue("fiscal_year_end", r.endDate)
			r.totals = make([]types.Decimal, 3)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "GLAccount",
			Table:               gtables.GLAccountTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "account_type", "income_balance", "dimension_1_filter", "dimension_2_filter"},
			OnPreDataItem:       headWithFilters[*gtables.GLAccount](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.GLAccount, run *Run) error {
				// before closing: up to the year's last day, its closing date left out
				beforeFilter := ".." + r.endDate.String()
				if rec.Income_balance == gtables.GLAccount_Income_balance.IncomeStatement {
					beforeFilter = r.startDate.String() + ".." + r.endDate.String()
				}
				before, err := glAccountWith(run, rec, beforeFilter)
				if err != nil {
					return err
				}
				before.CalcFields("net_change")
				closingDate := r.endDate.Closing().String()
				closing, err := glAccountWith(run, rec, closingDate+".."+closingDate)
				if err != nil {
					return err
				}
				closing.CalcFields("net_change")
				columns := []types.Decimal{before.Net_change, closing.Net_change, before.Net_change.Add(closing.Net_change)}
				if rec.Account_type == gtables.GLAccount_Account_type.Posting {
					addColumns(r.totals, columns)
				}
				run.SetValue("name", indentedName(rec))
				run.SetValue("is_total", isTotalAccount(rec))
				setColumns(run, "amount", columns)
				setColumns(run, "total", r.totals)
				return nil
			}),
		}},
	}
}

// Report 36 Fiscal Year Balance: columns 0 balance before the period, 1 debit, 2 credit in the
// period, 3 net change from the fiscal year's start to the period's end, 4 balance at the end
type fiscalYearBalance struct {
	dateFilter string
	ytdFilter  string
	totals     []types.Decimal
}

func (r *fiscalYearBalance) Definition() *Definition {
	return &Definition{
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.totals = make([]types.Decimal, 5)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "GLAccount",
			Table:               gtables.GLAccountTableName,
			Key:                 []string{"no"},
			RequestFilterFields: glAccountFilters,
			OnPreDataItem: Trigger(func(rec *gtables.GLAccount, run *Run) error {
				// without a period: the work date's fiscal year up to the work date
				if rec.Date_filter == "" {
					dateFilter, _ := createFiscalYearToDate(run, system.WorkDate())
					err := rec.SetFlowFilter("date_filter", dateFilter)
					if err != nil {
						return err
					}
				}
				setFilterText(run, rec)
				setPeriodText(run, rec.Date_filter)
				r.dateFilter = rec.Date_filter
				from, to := dateFilterRange(rec.Date_filter)
				if from.IsZero() {
					from = system.WorkDate()
				}
				r.ytdFilter = fiscalYearStart(run, from).String() + ".."
				if !to.IsZero() {
					r.ytdFilter += to.String()
				}
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.GLAccount, run *Run) error {
				columns := make([]types.Decimal, 5)
				before := beforeFilter(r.dateFilter)
				if before != "" {
					acc, err := glAccountWith(run, rec, before)
					if err != nil {
						return err
					}
					acc.CalcFields("net_change")
					columns[0] = acc.Net_change
				}
				rec.CalcFields("debit_amount", "credit_amount", "net_change")
				columns[1] = rec.Debit_amount
				columns[2] = rec.Credit_amount
				ytd, err := glAccountWith(run, rec, r.ytdFilter)
				if err != nil {
					return err
				}
				ytd.CalcFields("net_change")
				columns[3] = ytd.Net_change
				columns[4] = columns[0].Add(rec.Net_change)
				if rec.Account_type == gtables.GLAccount_Account_type.Posting {
					addColumns(r.totals, columns)
				}
				run.SetValue("name", indentedName(rec))
				run.SetValue("is_total", isTotalAccount(rec))
				setColumns(run, "amount", columns)
				setColumns(run, "total", r.totals)
				return nil
			}),
		}},
	}
}

// Report 37 Balance Comp. - Prev. Year: columns 0–3 the net change this year, last year, the
// difference and in percent; 4–7 the same for the balance at the period's end
type balanceCompPrevYear struct {
	prevYearFilter string
}

func (r *balanceCompPrevYear) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "GLAccount",
			Table:               gtables.GLAccountTableName,
			Key:                 []string{"no"},
			RequestFilterFields: glAccountFilters,
			OnPreDataItem: Trigger(func(rec *gtables.GLAccount, run *Run) error {
				if rec.Date_filter == "" {
					dateFilter, _ := createFiscalYearToDate(run, system.WorkDate())
					err := rec.SetFlowFilter("date_filter", dateFilter)
					if err != nil {
						return err
					}
				}
				setFilterText(run, rec)
				setPeriodText(run, rec.Date_filter)
				r.prevYearFilter = previousYearFilter(rec.Date_filter)
				run.SetValue("prev_period_text", r.prevYearFilter)
				return nil
			}),
			OnAfterGetRecord: Trigger(func(rec *gtables.GLAccount, run *Run) error {
				rec.CalcFields("net_change", "balance_at_date")
				prev, err := glAccountWith(run, rec, r.prevYearFilter)
				if err != nil {
					return err
				}
				prev.CalcFields("net_change", "balance_at_date")
				run.SetValue("name", indentedName(rec))
				run.SetValue("is_total", isTotalAccount(rec))
				setColumns(run, "amount", []types.Decimal{
					rec.Net_change, prev.Net_change, rec.Net_change.Sub(prev.Net_change), changePercent(rec.Net_change, prev.Net_change),
					rec.Balance_at_date, prev.Balance_at_date, rec.Balance_at_date.Sub(prev.Balance_at_date), changePercent(rec.Balance_at_date, prev.Balance_at_date),
				})
				return nil
			}),
		}},
	}
}

// Report 503 Foreign Currency Balance: columns 0 bank accounts, 1 receivables, 2 payables (owed,
// positive), 3 the net balance in the currency, 4 its LCY value as posted, 5 at the valuation
// date's rate, 6 the difference
type foreignCurrencyBalance struct {
	valuationDate types.Date
	totals        []types.Decimal // LCY columns 4–6
}

func (r *foreignCurrencyBalance) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        []Option{{Name: "valuation_date", Type: "date", Required: true}},
		OnInitReport: func(run *Run) error {
			run.SetOption("valuation_date", system.WorkDate().String())
			return nil
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.valuationDate = run.OptionDate("valuation_date")
			if r.valuationDate.IsZero() {
				return system.Error(run.Text("ENTER_VALUATION_DATE"))
			}
			run.SetValue("valuation_date", r.valuationDate)
			r.totals = make([]types.Decimal, 3)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Currency",
			Table:               gtables.CurrencyTableName,
			Key:                 []string{"code"},
			RequestFilterFields: []string{"code"},
			OnPreDataItem:       headWithFilters[*gtables.Currency](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Currency, run *Run) error {
				columns := make([]types.Decimal, 7)
				var postedLCY types.Decimal
				bankAcc := gtables.NewBankAccount(run)
				bankAcc.SetRange("currency_code", rec.Code)
				for found := bankAcc.FindSetBuffered(); found; found = bankAcc.Next() {
					bankAcc.CalcFields("balance", "balance_lcy")
					columns[0] = columns[0].Add(bankAcc.Balance)
					postedLCY = postedLCY.Add(bankAcc.Balance_lcy)
				}
				custLedgEntry := gtables.NewCustomerLedgerEntry(run)
				custLedgEntry.SetRange("currency_code", rec.Code)
				custLedgEntry.SetRange("open", true)
				err := custLedgEntry.CalcSums("remaining_amount", "remaining_amt_lcy")
				if err != nil {
					return err
				}
				columns[1] = custLedgEntry.Remaining_amount
				postedLCY = postedLCY.Add(custLedgEntry.Remaining_amt_lcy)
				vendLedgEntry := gtables.NewVendorLedgerEntry(run)
				vendLedgEntry.SetRange("currency_code", rec.Code)
				vendLedgEntry.SetRange("open", true)
				err = vendLedgEntry.CalcSums("remaining_amount", "remaining_amt_lcy")
				if err != nil {
					return err
				}
				columns[2] = vendLedgEntry.Remaining_amount.Neg()
				postedLCY = postedLCY.Add(vendLedgEntry.Remaining_amt_lcy)
				columns[3] = columns[0].Add(columns[1]).Sub(columns[2])
				if columns[0].IsZero() && columns[1].IsZero() && columns[2].IsZero() {
					return Skip()
				}
				currExchRate := tables.ExchangeRates(run)
				factor, err := currExchRate.ExchangeRate(r.valuationDate, rec.Code)
				if err != nil {
					return err
				}
				atRate, err := currExchRate.ExchangeAmtFCYToLCY(r.valuationDate, rec.Code, columns[3], factor)
				if err != nil {
					return err
				}
				columns[4] = postedLCY
				columns[5] = system.Round(atRate)
				columns[6] = columns[5].Sub(columns[4])
				addColumns(r.totals, columns[4:])
				setColumns(run, "amount", columns)
				setColumns(run, "total", r.totals)
				return nil
			}),
		}},
	}
}

// Report 1405 Bank Account - Labels: three labels a row; a row prints with its third bank
// account, the last row (one or two labels) in the footer
type bankAccountLabels struct {
	pending []formataddress.AddrArray
}

func (r *bankAccountLabels) Definition() *Definition {
	return &Definition{
		DataItems: []*DataItem{{
			Name:                "BankAccount",
			Table:               gtables.BankAccountTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "search_name", "bank_acc_posting_group", "currency_code"},
			OnAfterGetRecord: Trigger(func(rec *gtables.BankAccount, run *Run) error {
				bankAddr, err := formataddress.BankAcc(rec)
				if err != nil {
					return err
				}
				r.pending = append(r.pending, bankAddr)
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

// Report 1406 Bank Account - Check Details
type bankAccountCheckDetails struct {
	bankTotal types.Decimal
	total     types.Decimal
}

// checkCounts: a check that was voided (or financially voided) does not count in the totals
func checkCounts(rec *gtables.CheckLedgerEntry) bool {
	return rec.Entry_status != gtables.CheckLedgerEntry_Entry_status.Voided &&
		rec.Entry_status != gtables.CheckLedgerEntry_Entry_status.FinanciallyVoided &&
		rec.Entry_status != gtables.CheckLedgerEntry_Entry_status.TestPrint
}

func (r *bankAccountCheckDetails) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "BankAccount",
			Table:               gtables.BankAccountTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "search_name", "bank_acc_posting_group", "currency_code"},
			OnPreDataItem:       headWithFilters[*gtables.BankAccount](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.BankAccount, run *Run) error {
				checkLedgEntry := gtables.NewCheckLedgerEntry(run)
				checkLedgEntry.SetRange("bank_account_no", rec.No)
				if checkLedgEntry.IsEmpty() {
					return Skip()
				}
				r.bankTotal = types.Decimal{}
				run.SetValue("bank_total", r.bankTotal)
				return nil
			}),
			DataItems: []*DataItem{{
				Name:                "CheckLedgerEntry",
				Table:               gtables.CheckLedgerEntryTableName,
				Key:                 []string{"bank_account_no", "check_date"},
				Link:                map[string]string{"bank_account_no": "no"},
				RequestFilterFields: []string{"check_date", "check_no", "entry_status"},
				OnAfterGetRecord: Trigger(func(rec *gtables.CheckLedgerEntry, run *Run) error {
					if checkCounts(rec) {
						r.bankTotal = r.bankTotal.Add(rec.Amount)
						r.total = r.total.Add(rec.Amount)
					}
					run.SetValue("bank_total", r.bankTotal)
					run.SetValue("total", r.total)
					return nil
				}),
			}},
		}},
	}
}
