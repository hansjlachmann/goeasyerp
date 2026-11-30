package accsched

import (
	"strings"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/pages"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Page numbers of the account schedules
const (
	ScheduleNamesPageID     = 103 // Account Schedule Names
	SchedulePageID          = 104 // Account Schedule (the lines)
	ColumnLayoutNamesPageID = 488 // Acc. Sched. Column Layout Names
	ColumnLayoutPageID      = 489 // Account Schedule Column Layout
	OverviewPageID          = 490 // Acc. Schedule Overview
	GLEntriesPageID         = 20  // General Ledger Entries
	GLBudgetEntriesPageID   = 120 // G/L Budget Entries
	AccountScheduleReportID = 25  // Account Schedule (the printout)
)

// OpenSchedulePage is page 104's OnOpenPage (classic OpenSchedule): the schedule of the page
// parameter "schedule" — or the first one, DEFAULT created when there is none — filters the
// lines
func OpenSchedulePage(rec *gtables.AccScheduleLine, page *pages.Open) error {
	currentSchedName, err := OpenSchedule(rec, types.Code(page.Param("schedule")))
	if err != nil {
		return err
	}
	page.SetParam("schedule", currentSchedName.String())
	page.SetFilter("schedule_name", currentSchedName.String())
	return nil
}

// OpenColumnsPage is page 489's OnOpenPage (classic OpenColumns): the column layout of the page
// parameter "layout" — or the first one, DEFAULT created when there is none — filters the
// columns
func OpenColumnsPage(rec *gtables.AccSchedColumn, page *pages.Open) error {
	currentColumnName, err := OpenColumns(rec, types.Code(page.Param("layout")))
	if err != nil {
		return err
	}
	page.SetParam("layout", currentColumnName.String())
	page.SetFilter("column_layout_name", currentColumnName.String())
	return nil
}

// UseAddRptCurrFilter: the overview's Use Add. Reporting Currency, a Yes/No FlowFilter (Yes:
// the amounts in the additional reporting currency)
func UseAddRptCurrFilter(expression string) bool {
	switch system.UpperCase(system.DelChr(expression, "<>", " ")) {
	case "YES", "TRUE", "1":
		return true
	}
	return false
}

// Overview calculates the overview of a schedule (page 490): its column layout's columns (those
// not Never shown) and every line's cells for the line record's filters (the period, the
// dimensions, the budget); a column formula with a percent shows a percent, a division by zero
// and a line without totaling nothing, an underline a line
func Overview(accSchedName *gtables.AccScheduleName, accSchedLine *gtables.AccScheduleLine) ([]pages.MatrixColumn, map[string][]string, error) {
	columns, err := overviewColumns(accSchedName, accSchedLine)
	if err != nil {
		return nil, nil, err
	}
	var headers []pages.MatrixColumn
	for _, column := range columns {
		headers = append(headers, pages.MatrixColumn{Name: column.Column_header.String(),
			DecimalPlaces: DecimalPlaces(column), Percent: IsPercentColumn(column)})
	}
	filters := LineFilters(accSchedLine)
	values := map[string][]string{}
	if len(columns) == 0 {
		return headers, values, nil
	}
	accSchedManagement := New(accSchedLine)
	accSchedManagement.SetParameters(UseAddRptCurrFilter(accSchedLine.Use_add_rpt_curr))
	line := gtables.NewAccScheduleLine(accSchedLine)
	line.Copy(accSchedLine)
	for found := line.FindSetBuffered(); found; found = line.Next() {
		row := make([]string, len(columns))
		for i, column := range columns {
			text, err := CellText(accSchedManagement, filters, line, column)
			if err != nil {
				return nil, nil, err
			}
			row[i] = text
		}
		values[ftables.KeyString(line)] = row
	}
	return headers, values, nil
}

// overviewColumns: the columns of the overview — the column layout's columns not Never shown
func overviewColumns(accSchedName *gtables.AccScheduleName, accSchedLine *gtables.AccScheduleLine) ([]*gtables.AccSchedColumn, error) {
	currentColumnName, err := OpenColumns(accSchedLine, accSchedName.Default_column_layout)
	if err != nil {
		return nil, err
	}
	var columns []*gtables.AccSchedColumn
	accSchedColumn := gtables.NewAccSchedColumn(accSchedLine)
	accSchedColumn.SetRange("column_layout_name", currentColumnName)
	for found := accSchedColumn.FindSetBuffered(); found; found = accSchedColumn.Next() {
		if accSchedColumn.Show == gtables.AccSchedColumn_Show.Never {
			continue
		}
		column := gtables.NewAccSchedColumn(accSchedLine)
		column.Copy(accSchedColumn)
		columns = append(columns, column)
	}
	return columns, nil
}

// CellDrilldown: the entries behind a cell of the overview (page 490) — the G/L entries (page
// 20), or the budget entries (page 120) of a budget column, of the line's accounts in the
// column's period and dimension filters (and the budget filter). A line of posting accounts
// filters the entries on its Totaling, a line of total accounts on their totalings. A formula
// line or column, an underline and a line without totaling have no entries (nil).
func CellDrilldown(accSchedName *gtables.AccScheduleName, line *gtables.AccScheduleLine, columnIndex int) (*pages.MatrixDrilldown, error) {
	if line.Totaling == "" {
		return nil, nil
	}
	totalingType := gtables.AccScheduleLine_Totaling_type
	if line.Totaling_type != totalingType.PostingAccounts && line.Totaling_type != totalingType.TotalAccounts {
		return nil, nil
	}
	columns, err := overviewColumns(accSchedName, line)
	if err != nil {
		return nil, err
	}
	if columnIndex < 0 || columnIndex >= len(columns) {
		return nil, nil
	}
	column := columns[columnIndex]
	if column.Column_type == gtables.AccSchedColumn_Column_type.Formula {
		return nil, nil
	}
	// the cell's period and filters as the calculation sets them
	m := New(line)
	_, err = m.CalcCell(LineFilters(line), line, column)
	if err != nil {
		return nil, err
	}
	glAcc := gtables.NewGLAccount(line)
	err = m.SetGLAccRowFilters(glAcc, line)
	if err != nil {
		return nil, err
	}
	zero, err := m.SetGLAccColumnFilters(glAcc, line.Calculate, column)
	if err != nil || zero {
		return nil, err
	}
	accountFilter := line.Totaling.String()
	if line.Totaling_type == totalingType.TotalAccounts {
		var totalings []string
		for found := glAcc.FindSetBuffered(); found; found = glAcc.Next() {
			if glAcc.Totaling != "" {
				totalings = append(totalings, glAcc.Totaling.String())
			}
		}
		if len(totalings) == 0 {
			return nil, nil
		}
		accountFilter = strings.Join(totalings, "|")
	}
	drilldown := &pages.MatrixDrilldown{PageID: GLEntriesPageID}
	dateField := "posting_date"
	if column.Ledger_entry_type == gtables.AccSchedColumn_Ledger_entry_type.GLBudgetEntries {
		drilldown.PageID = GLBudgetEntriesPageID
		dateField = "date"
		if glAcc.Budget_filter != "" {
			drilldown.Filters = append(drilldown.Filters, pages.MatrixFilter{Field: "budget_name", Expression: glAcc.Budget_filter})
		}
	}
	drilldown.Filters = append(drilldown.Filters,
		pages.MatrixFilter{Field: "gl_account_no", Expression: accountFilter},
		pages.MatrixFilter{Field: dateField, Expression: glAcc.Date_filter})
	if glAcc.Dimension_1_filter != "" {
		drilldown.Filters = append(drilldown.Filters, pages.MatrixFilter{Field: "dimension_1_code", Expression: glAcc.Dimension_1_filter})
	}
	if glAcc.Dimension_2_filter != "" {
		drilldown.Filters = append(drilldown.Filters, pages.MatrixFilter{Field: "dimension_2_code", Expression: glAcc.Dimension_2_filter})
	}
	return drilldown, nil
}

// CellText: a line's cell in a column as shown — the value rounded by the column's Rounding
// Factor, blank for zero, a division by zero and a line without totaling; an underline line a
// line of dashes
func CellText(m *AccSchedManagement, filters Filters, line *gtables.AccScheduleLine, column *gtables.AccSchedColumn) (string, error) {
	switch line.Totaling_type {
	case gtables.AccScheduleLine_Totaling_type.Underline:
		return "────────────", nil
	case gtables.AccScheduleLine_Totaling_type.DoubleUnderline:
		return "════════════", nil
	}
	if line.Totaling == "" {
		return "", nil
	}
	value, err := m.CalcCell(filters, line, column)
	if err != nil {
		return "", err
	}
	if m.GetDivisionError() {
		return "", nil
	}
	value = RoundCell(column, value)
	if value.IsZero() {
		return "", nil
	}
	return value.String(), nil
}

// DecimalPlaces: how a column's values show (by its Rounding Factor)
func DecimalPlaces(column *gtables.AccSchedColumn) string {
	switch column.Rounding_factor {
	case gtables.AccSchedColumn_Rounding_factor.N1:
		return "0:0"
	case gtables.AccSchedColumn_Rounding_factor.N1000, gtables.AccSchedColumn_Rounding_factor.N1000000:
		return "1:1"
	}
	return "2:2"
}
