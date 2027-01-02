package reports_test

import (
	"strings"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/accsched"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// testPeriod: the work date's fiscal year up to the work date, as the account schedules show
// by default; in the first days of a fiscal year, until it has sales, the fiscal year before it
// up to its last day
func testPeriod(src ftables.Source) string {
	endDate := system.WorkDate()
	startDate := accsched.FindFiscalYear(src, endDate)
	sales := gtables.NewGLEntry(src)
	sales.SetFilter("gl_account_no", "3100..3199")
	sales.SetRange("posting_date", startDate, endDate)
	if sales.IsEmpty() {
		endDate = startDate.AddDays(-1)
		startDate = accsched.FindFiscalYear(src, endDate)
	}
	return startDate.String() + ".." + endDate.String()
}

// The demo account schedules on the demo ledger: the income statement's Net Income is the
// income statement accounts' net change (reversed), the balance sheet balances, the overview and
// the printout show them
func TestAccountSchedules(t *testing.T) {
	src := listCompany(t)
	period := testPeriod(src)

	// the expected net income: -(net change of 3000..6999)
	glAcc := gtables.NewGLAccount(src)
	glAcc.Account_type = gtables.GLAccount_Account_type.Total
	glAcc.Totaling = "3000..6999"
	mustOK(t, glAcc.SetFlowFilter("date_filter", period))
	glAcc.CalcFields("net_change")
	netIncome := glAcc.Net_change.Neg()

	line := func(schedule, rowNo string) *gtables.AccScheduleLine {
		l := gtables.NewAccScheduleLine(src)
		l.SetRange("schedule_name", types.Code(schedule))
		l.SetRange("row_no", types.Code(rowNo))
		if !l.FindFirst() {
			t.Fatalf("%s %s: no line", schedule, rowNo)
		}
		return l
	}
	column := func(layout, colNo string) *gtables.AccSchedColumn {
		c := gtables.NewAccSchedColumn(src)
		c.SetRange("column_layout_name", types.Code(layout))
		c.SetRange("column_no", types.Code(colNo))
		if !c.FindFirst() {
			t.Fatalf("%s %s: no column", layout, colNo)
		}
		return c
	}
	m := accsched.New(src)
	filters := accsched.Filters{DateFilter: period}
	got, err := m.CalcCell(filters, line("INCOME", "R120"), column("ACTUAL", "A"))
	mustOK(t, err)
	if !got.Round(2).Equal(netIncome.Round(2)) || netIncome.IsZero() {
		t.Errorf("net income %s, want %s", got, netIncome)
	}
	assets, err := m.CalcCell(filters, line("BALANCE", "B50"), column("BALANCE", "A"))
	mustOK(t, err)
	liabilities, err := m.CalcCell(filters, line("BALANCE", "B90"), column("BALANCE", "A"))
	mustOK(t, err)
	if assets.IsZero() || !assets.Round(2).Equal(liabilities.Round(2)) {
		t.Errorf("balance sheet: assets %s, liabilities and equity %s", assets, liabilities)
	}

	// the overview: the layout's five columns, the net income in the first
	name := gtables.NewAccScheduleName(src)
	name.Get(types.Code("INCOME"))
	lines := gtables.NewAccScheduleLine(src)
	lines.SetRange("schedule_name", types.Code("INCOME"))
	mustOK(t, lines.SetFlowFilter("date_filter", period))
	columns, values, err := accsched.Overview(name, lines)
	mustOK(t, err)
	if len(columns) != 5 || columns[3].Percent != true {
		t.Fatalf("overview columns: %+v", columns)
	}
	netIncomeLine := line("INCOME", "R120")
	cell := values["INCOME,"+itoa(netIncomeLine.Line_no)][0]
	if v, _ := types.NewDecimalFromString(cell); !v.Round(2).Equal(netIncome.Round(2)) {
		t.Errorf("overview net income %q, want %s", cell, netIncome)
	}

	// the printout from the schedule: its lines and the net income
	result, err := reports.Execute(reports.AccountScheduleID, src.GetDB(), src.GetCompany(), src.GetDBType(),
		reports.RunOptions{Output: reports.OutputPDF, Context: name,
			Filters: map[string][]ftables.FieldFilter{"AccScheduleLine": {{Field: "date_filter", Expression: period}}}})
	mustOK(t, err)
	texts := printedTexts(result, 0)
	for _, want := range []string{"Income Statement", "Actual against Budget", "Gross Profit", "Net Income", "% of Budget", amountText(netIncome)} {
		if !strings.Contains(texts, want) {
			t.Errorf("account schedule does not print %q", want)
		}
	}
}

// Insert Accounts puts the G/L accounts of the filter before the current line; the lines from
// there on move down
func TestAccSchedInsertAccounts(t *testing.T) {
	src := listCompany(t)
	current := gtables.NewAccScheduleLine(src)
	current.SetRange("schedule_name", types.Code("INCOME"))
	current.SetRange("row_no", types.Code("R40"))
	if !current.FindFirst() {
		t.Fatal("no line R40")
	}
	before := gtables.NewAccScheduleLine(src)
	before.SetRange("schedule_name", types.Code("INCOME"))
	count := before.Count()
	accounts := gtables.NewGLAccount(src)
	accounts.SetFilter("no", "5110..5130")
	_, err := reports.Execute(reports.AccSchedInsertAccID, src.GetDB(), src.GetCompany(), src.GetDBType(),
		reports.RunOptions{Context: current, Record: accounts})
	mustOK(t, err)
	if n := before.Count(); n != count+3 {
		t.Fatalf("%d lines, want %d", n, count+3)
	}
	inserted := gtables.NewAccScheduleLine(src)
	mustOK(t, inserted.GetOrError(map[string]interface{}{"schedule_name": "INCOME", "line_no": current.Line_no}))
	if inserted.Row_no != "5110" || inserted.Totaling != "5110" || inserted.Totaling_type != gtables.AccScheduleLine_Totaling_type.PostingAccounts {
		t.Errorf("inserted line: %s %s %v", inserted.Row_no, inserted.Totaling, inserted.Totaling_type)
	}
	moved := gtables.NewAccScheduleLine(src)
	moved.SetRange("schedule_name", types.Code("INCOME"))
	moved.SetRange("row_no", types.Code("R40"))
	if !moved.FindFirst() || moved.Line_no != current.Line_no+30000 {
		t.Errorf("line R40 at %d, want %d", moved.Line_no, current.Line_no+30000)
	}
}

func itoa(i int) string { return types.NewDecimalFromInt(int64(i)).String() }

// A cell of the overview opens the entries behind it: a line of posting accounts in the actual
// column the G/L entries of its Totaling in the period (they add up to the cell), in the budget
// column the budget entries; a formula line nothing
func TestAccSchedCellDrilldown(t *testing.T) {
	src := listCompany(t)
	period := testPeriod(src)
	name := gtables.NewAccScheduleName(src)
	mustOK(t, name.GetOrError(types.Code("INCOME")))
	line := gtables.NewAccScheduleLine(src)
	line.SetRange("schedule_name", types.Code("INCOME"))
	line.SetRange("totaling_type", gtables.AccScheduleLine_Totaling_type.PostingAccounts)
	mustOK(t, line.SetFlowFilter("date_filter", period))
	if !line.FindFirst() {
		t.Fatal("INCOME has no line of posting accounts")
	}

	drilldown, err := accsched.CellDrilldown(name, line, 0)
	mustOK(t, err)
	if drilldown == nil || drilldown.PageID != accsched.GLEntriesPageID {
		t.Fatalf("actual column: %+v", drilldown)
	}
	glEntry := gtables.NewGLEntry(src)
	for _, f := range drilldown.Filters {
		glEntry.SetFilter(f.Field, f.Expression)
	}
	mustOK(t, glEntry.CalcSums("amount"))
	column := gtables.NewAccSchedColumn(src)
	column.SetRange("column_layout_name", name.Default_column_layout)
	column.FindFirst()
	cell, err := accsched.New(src).CalcCell(accsched.LineFilters(line), line, column)
	mustOK(t, err)
	if line.Sign_control == gtables.AccScheduleLine_Sign_control.Reverse {
		cell = cell.Neg()
	}
	if glEntry.Amount.IsZero() || !glEntry.Amount.Round(2).Equal(cell.Round(2)) {
		t.Errorf("the entries of %s add up to %s, the cell is %s (filters %+v)", line.Row_no, glEntry.Amount, cell, drilldown.Filters)
	}

	// the budget column: the budget entries
	drilldown, err = accsched.CellDrilldown(name, line, 1)
	mustOK(t, err)
	if drilldown == nil || drilldown.PageID != accsched.GLBudgetEntriesPageID {
		t.Errorf("budget column: %+v", drilldown)
	}

	// a formula line: nothing
	formula := gtables.NewAccScheduleLine(src)
	formula.SetRange("schedule_name", types.Code("INCOME"))
	formula.SetRange("totaling_type", gtables.AccScheduleLine_Totaling_type.Formula)
	mustOK(t, formula.SetFlowFilter("date_filter", period))
	if formula.FindFirst() {
		drilldown, err = accsched.CellDrilldown(name, formula, 0)
		mustOK(t, err)
		if drilldown != nil {
			t.Errorf("formula line %s opens %+v", formula.Row_no, drilldown)
		}
	}
}
