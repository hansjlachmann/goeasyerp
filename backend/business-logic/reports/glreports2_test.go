package reports_test

import (
	"strings"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/format"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// glAccountAmount: a FlowField of a G/L account in a date filter (and budget filter)
func glAccountAmount(t *testing.T, src ftables.Source, no, dateFilter, budgetFilter, field string) types.Decimal {
	t.Helper()
	glAcc := gtables.NewGLAccount(src)
	mustOK(t, glAcc.GetOrError(types.Code(no)))
	mustOK(t, glAcc.SetFlowFilter("date_filter", dateFilter))
	if budgetFilter != "" {
		mustOK(t, glAcc.SetFlowFilter("budget_filter", budgetFilter))
	}
	glAcc.CalcFields(field)
	switch field {
	case "budgeted_amount":
		return glAcc.Budgeted_amount
	case "net_change":
		return glAcc.Net_change
	}
	return glAcc.Balance_at_date
}

// The general ledger and bank reports print from the demo data; their amounts agree with the
// ledgers, the budget and the customers' and vendors' open entries
func TestGLReports(t *testing.T) {
	src := listCompany(t)
	period := map[string][]ftables.FieldFilter{"GLAccount": {{Field: "date_filter", Expression: "2026-01-01..2026-10-06"}}}

	// 5: all open entries fall in a row (before, the periods, after)
	custLedgEntry := gtables.NewCustomerLedgerEntry(src)
	custLedgEntry.SetRange("open", true)
	mustOK(t, custLedgEntry.CalcSums("remaining_amt_lcy"))
	vendLedgEntry := gtables.NewVendorLedgerEntry(src)
	vendLedgEntry.SetRange("open", true)
	mustOK(t, vendLedgEntry.CalcSums("remaining_amt_lcy"))
	payables := vendLedgEntry.Remaining_amt_lcy.Neg()
	texts := runList(t, src, reports.ReceivablesPayablesID, map[string]string{"starting_date": "2026-10-01", "period_length": "1M"})
	wantVendorPrinted(t, reports.ReceivablesPayablesID, texts, amountText(custLedgEntry.Remaining_amt_lcy), amountText(payables),
		amountText(custLedgEntry.Remaining_amt_lcy.Sub(payables)))

	// 8: an account's budget for the twelve months, in whole amounts
	budgetEntry := gtables.NewGLBudgetEntry(src)
	if !budgetEntry.FindFirst() {
		t.Fatal("the demo has no budget")
	}
	start := types.NewDate(budgetEntry.Date.Year(), 1, 1)
	yearFilter := start.String() + ".." + start.AddYears(1).AddDays(-1).String()
	budgeted := glAccountAmount(t, src, budgetEntry.Gl_account_no.String(), yearFilter, budgetEntry.Budget_name.String(), "budgeted_amount")
	result, err := reports.Execute(reports.BudgetReportID, src.GetDB(), src.GetCompany(), src.GetDBType(), reports.RunOptions{
		Output:  reports.OutputPDF,
		Options: map[string]string{"starting_date": start.String(), "period_length": "1M"},
		Filters: map[string][]ftables.FieldFilter{"GLAccount": {
			{Field: "no", Expression: budgetEntry.Gl_account_no.String()},
			{Field: "budget_filter", Expression: budgetEntry.Budget_name.String()}}},
	})
	mustOK(t, err)
	texts = printedTexts(result, 0)
	wantVendorPrinted(t, reports.BudgetReportID, texts, format.Decimal(budgeted.Round(0), "0:0", "en-US"))

	// 36 and 37: the balance at the period's end; the posting accounts' totals balance
	texts = runFiltered(t, src, reports.FiscalYearBalanceID, period)
	balance := glAccountAmount(t, src, "1210", "..2026-10-06", "", "balance_at_date")
	wantVendorPrinted(t, reports.FiscalYearBalanceID, texts, amountText(balance))
	texts = runFiltered(t, src, reports.BalanceCompPrevYearID, period)
	prev := glAccountAmount(t, src, "1210", "..2025-10-06", "", "balance_at_date")
	wantVendorPrinted(t, reports.BalanceCompPrevYearID, texts, amountText(balance), amountText(balance.Sub(prev)))

	// 10: before closing, the year's result of an income statement account
	texts = runList(t, src, reports.ClosingTrialBalanceID, map[string]string{"fiscal_year_starting_date": "2026-01-01"})
	glAcc := gtables.NewGLAccount(src)
	glAcc.SetRange("income_balance", gtables.GLAccount_Income_balance.IncomeStatement)
	glAcc.SetRange("account_type", gtables.GLAccount_Account_type.Posting)
	var income types.Decimal
	var incomeNo string
	for found := glAcc.FindSet(); found && income.IsZero(); found = glAcc.Next() {
		incomeNo = glAcc.No.String()
		income = glAccountAmount(t, src, incomeNo, "2026-01-01..2026-12-31", "", "net_change")
	}
	wantVendorPrinted(t, reports.ClosingTrialBalanceID, texts, incomeNo, amountText(income))

	// 503: the pound account's balance in pounds
	bankAcc := gtables.NewBankAccount(src)
	mustOK(t, bankAcc.GetOrError(types.Code("B030")))
	bankAcc.CalcFields("balance")
	texts = runList(t, src, reports.ForeignCurrencyBalanceID, map[string]string{"valuation_date": "2026-10-06"})
	wantVendorPrinted(t, reports.ForeignCurrencyBalanceID, texts, "GBP", amountText(bankAcc.Balance))

	// 1405: every bank account's name
	texts = runList(t, src, reports.BankAccountLabelsID, nil)
	for found := bankAcc.FindSet(); found; found = bankAcc.Next() {
		wantVendorPrinted(t, reports.BankAccountLabelsID, texts, bankAcc.Name.String())
	}

	// 1406: a check and a voided one; the total leaves the voided check out
	for i, status := range []gtables.CheckLedgerEntryEntry_status{gtables.CheckLedgerEntry_Entry_status.Posted, gtables.CheckLedgerEntry_Entry_status.Voided} {
		check := gtables.NewCheckLedgerEntry(src)
		check.Entry_no = 900001 + i
		check.Bank_account_no = "B010"
		check.Check_date = types.NewDate(2026, 10, 1+i)
		check.Check_no = types.Code("CHK-T" + string(rune('1'+i)))
		check.Amount = types.NewDecimalFromInt(int64(100 * (i + 1)))
		check.Entry_status = status
		mustOK(t, check.InsertOrError(false))
	}
	texts = runList(t, src, reports.BankAccountCheckDetailsID, nil)
	wantVendorPrinted(t, reports.BankAccountCheckDetailsID, texts, "CHK-T1", "CHK-T2", amountText(types.NewDecimalFromInt(100)))
	if strings.Contains(texts, "|"+amountText(types.NewDecimalFromInt(300))+"|") {
		t.Errorf("check details: the voided check is in the total: %s", texts)
	}
}
