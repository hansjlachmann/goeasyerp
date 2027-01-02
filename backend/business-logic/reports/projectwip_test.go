package reports_test

import (
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/projectjnl"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// A project's usage at cost: Calculate Project WIP Value (1295) sets the amount to post, Post
// Project WIP Value to G/L (1214) moves it from the cost adjustment account to WIP Costs;
// Calculate Project Recognition (1294) and Post Project Recognition to G/L (1213) move it on
// from WIP Costs to the posting group's Cost Account; a second run posts nothing
func TestProjectWIPAndRecognition(t *testing.T) {
	src := listCompany(t)
	project := gtables.NewProject(src)
	project.SetRange("status", gtables.Project_Status.Order)
	if !project.FindFirst() {
		t.Fatal("no demo project on Order")
	}
	project.Project_usage_posting = gtables.Project_Project_usage_posting.Costs
	mustOK(t, project.ModifyOrError(false))

	genPostingSetup := gtables.NewGeneralPostingSetup(src)
	if !genPostingSetup.Get(map[string]interface{}{"gen_bus_posting_group": types.Code(""), "gen_prod_posting_group": types.Code("SERVICES")}) {
		genPostingSetup.Gen_prod_posting_group = "SERVICES"
		mustOK(t, genPostingSetup.InsertOrError(false))
	}
	genPostingSetup.Project_cost_adjmt_account = "4140"
	genPostingSetup.Project_sales_adjmt_account = "3150"
	mustOK(t, genPostingSetup.ModifyOrError(false))

	line := gtables.NewProjectJournalLine(src)
	line.InitRecord()
	line.Journal_template_name, line.Journal_batch_name = "PROJECT", "DEFAULT"
	line.Posting_date = system.WorkDate()
	line.Document_no = "WIPTEST"
	line.Source_code = "PROJJNL"
	mustOK(t, line.Validate("project_no", project.No))
	mustOK(t, line.Validate("no", types.Code("R0010")))
	mustOK(t, line.Validate("quantity", types.NewDecimalFromInt(4)))
	mustOK(t, projectjnl.NewProjectJnlPostLine(src).Run(line))
	cost := line.Total_cost

	run := func(id int, options map[string]string) {
		t.Helper()
		_, err := reports.Execute(id, src.GetDB(), src.GetCompany(), src.GetDBType(), reports.RunOptions{Options: options})
		mustOK(t, err)
	}
	postOptions := func(docNo string) map[string]string {
		return map[string]string{"posting_method": "2", "document_no": docNo, "posting_date": system.WorkDate().String(), "posting_description": "%1 %2"}
	}
	glAmount := func(docNo, accNo string) types.Decimal {
		t.Helper()
		glEntry := gtables.NewGLEntry(src)
		glEntry.SetRange("document_no", types.Code(docNo))
		glEntry.SetRange("gl_account_no", types.Code(accNo))
		mustOK(t, glEntry.CalcSums("amount"))
		return glEntry.Amount
	}
	entry := gtables.NewProjectLedgerEntry(src)
	entry.SetRange("document_no", "WIPTEST")

	run(reports.CalculateProjectWIPValueID, nil)
	if !entry.FindFirst() || !entry.Amt_to_post_to_g_l.Equal(cost) {
		t.Fatalf("amount to post %s, want the cost %s", entry.Amt_to_post_to_g_l, cost)
	}
	run(reports.PostProjectWIPValueToGLID, postOptions("WIP1"))
	if a := glAmount("WIP1", "1340"); !a.Equal(cost) {
		t.Errorf("WIP costs %s, want %s", a, cost)
	}
	if a := glAmount("WIP1", "4140"); !a.Equal(cost.Neg()) {
		t.Errorf("cost adjustment %s, want %s", a, cost.Neg())
	}
	mustOK(t, entry.GetOrError(entry.Entry_no))
	if !entry.Amt_posted_to_g_l.Equal(cost) {
		t.Errorf("amount posted %s", entry.Amt_posted_to_g_l)
	}

	run(reports.CalculateProjectRecognitionID, nil)
	run(reports.PostProjectRecognitionToGLID, postOptions("REC1"))
	if a := glAmount("REC1", "1340"); !a.Equal(cost.Neg()) {
		t.Errorf("WIP costs recognized %s, want %s", a, cost.Neg())
	}
	if a := glAmount("REC1", "4150"); !a.Equal(cost) {
		t.Errorf("project costs %s, want %s", a, cost)
	}

	// nothing changed: nothing posted
	run(reports.PostProjectWIPValueToGLID, postOptions("WIP2"))
	glEntry := gtables.NewGLEntry(src)
	glEntry.SetRange("document_no", "WIP2")
	if !glEntry.IsEmpty() {
		t.Error("a second WIP posting posted again")
	}
	mustOK(t, project.GetOrError(project.No))
	if project.Project_posting_date != system.WorkDate() || project.Recognition_date != system.WorkDate() {
		t.Errorf("project dates: %s %s", project.Project_posting_date, project.Recognition_date)
	}
}

// wipProject is a demo project with one usage entry (document no. WIPTEST) and the jobs 1295 and
// 1214 run on it
type wipProject struct {
	t       *testing.T
	src     ftables.Source
	project *gtables.Project
	cost    types.Decimal
	price   types.Decimal
}

func newWIPProject(t *testing.T) *wipProject {
	t.Helper()
	src := listCompany(t)
	project := gtables.NewProject(src)
	project.SetRange("status", gtables.Project_Status.Order)
	if !project.FindFirst() {
		t.Fatal("no demo project on Order")
	}

	genPostingSetup := gtables.NewGeneralPostingSetup(src)
	if !genPostingSetup.Get(map[string]interface{}{"gen_bus_posting_group": types.Code(""), "gen_prod_posting_group": types.Code("SERVICES")}) {
		genPostingSetup.Gen_prod_posting_group = "SERVICES"
		mustOK(t, genPostingSetup.InsertOrError(false))
	}
	genPostingSetup.Project_cost_adjmt_account = "4140"
	genPostingSetup.Project_sales_adjmt_account = "3150"
	mustOK(t, genPostingSetup.ModifyOrError(false))

	line := gtables.NewProjectJournalLine(src)
	line.InitRecord()
	line.Journal_template_name, line.Journal_batch_name = "PROJECT", "DEFAULT"
	line.Posting_date = system.WorkDate()
	line.Document_no = "WIPTEST"
	line.Source_code = "PROJJNL"
	mustOK(t, line.Validate("project_no", project.No))
	mustOK(t, line.Validate("no", types.Code("R0010")))
	mustOK(t, line.Validate("quantity", types.NewDecimalFromInt(4)))
	mustOK(t, projectjnl.NewProjectJnlPostLine(src).Run(line))
	if line.Total_cost.IsZero() || line.Total_price.Equal(line.Total_cost) {
		t.Fatalf("the usage needs a cost, and a price that differs from it: cost %s, price %s", line.Total_cost, line.Total_price)
	}
	return &wipProject{t: t, src: src, project: project, cost: line.Total_cost, price: line.Total_price}
}

// calculate sets the project's Project Usage Posting and runs 1295; the usage entry after it
func (w *wipProject) calculate(usagePosting gtables.ProjectProject_usage_posting) *gtables.ProjectLedgerEntry {
	w.t.Helper()
	mustOK(w.t, w.project.GetOrError(w.project.No)) // 1214 changes the project
	w.project.Project_usage_posting = usagePosting
	mustOK(w.t, w.project.ModifyOrError(false))
	w.run(reports.CalculateProjectWIPValueID, nil)
	return w.entry()
}

// post runs 1214 with the document no.; the number of G/L entries it posted
func (w *wipProject) post(docNo string) int {
	w.t.Helper()
	w.run(reports.PostProjectWIPValueToGLID, map[string]string{"posting_method": "2", "document_no": docNo,
		"posting_date": system.WorkDate().String(), "posting_description": "%1 %2"})
	glEntry := gtables.NewGLEntry(w.src)
	glEntry.SetRange("document_no", types.Code(docNo))
	return glEntry.Count()
}

func (w *wipProject) run(id int, options map[string]string) {
	w.t.Helper()
	_, err := reports.Execute(id, w.src.GetDB(), w.src.GetCompany(), w.src.GetDBType(), reports.RunOptions{Options: options})
	mustOK(w.t, err)
}

func (w *wipProject) entry() *gtables.ProjectLedgerEntry {
	w.t.Helper()
	entry := gtables.NewProjectLedgerEntry(w.src)
	entry.SetRange("document_no", "WIPTEST")
	if !entry.FindFirst() {
		w.t.Fatal("no usage entry")
	}
	return entry
}

// An amount that was calculated but never posted goes when Project Usage Posting is set to None
// and Calculate Project WIP Value (1295) runs again: 1214 then posts nothing
func TestProjectWIPCalculatedAgainWithoutUsagePosting(t *testing.T) {
	w := newWIPProject(t)
	entry := w.calculate(gtables.Project_Project_usage_posting.Costs)
	if !entry.Amt_to_post_to_g_l.Equal(w.cost) {
		t.Fatalf("amount to post %s, want the cost %s", entry.Amt_to_post_to_g_l, w.cost)
	}
	// the demo company has no additional currency: an amount of an earlier calculation
	entry.Add_curr_amt_to_post_to_g_l = w.cost
	mustOK(t, entry.ModifyOrError(false))

	w.calculate(gtables.Project_Project_usage_posting.None)
	entries := gtables.NewProjectLedgerEntry(w.src)
	entries.SetRange("project_no", w.project.No)
	for found := entries.FindSetBuffered(); found; found = entries.Next() {
		if !entries.Amt_to_post_to_g_l.IsZero() || !entries.Add_curr_amt_to_post_to_g_l.IsZero() {
			t.Errorf("entry %d: amount to post %s, additional currency %s, want 0", entries.Entry_no, entries.Amt_to_post_to_g_l, entries.Add_curr_amt_to_post_to_g_l)
		}
	}
	if n := w.post("WIP1"); n != 0 {
		t.Errorf("1214 posted %d G/L entries, want none", n)
	}
}

// A calculation that comes back to the amount posted replaces the one in between that was not
// posted: 1214 then posts nothing
func TestProjectWIPCalculatedBackToThePostedAmount(t *testing.T) {
	w := newWIPProject(t)
	w.calculate(gtables.Project_Project_usage_posting.Costs)
	if n := w.post("WIP1"); n == 0 {
		t.Fatal("1214 did not post the cost")
	}
	entry := w.calculate(gtables.Project_Project_usage_posting.Prices)
	if !entry.Amt_to_post_to_g_l.Equal(w.price) {
		t.Fatalf("amount to post %s, want the price %s", entry.Amt_to_post_to_g_l, w.price)
	}

	entry = w.calculate(gtables.Project_Project_usage_posting.Costs)
	if !entry.Amt_to_post_to_g_l.Equal(w.cost) || !entry.Amt_to_post_to_g_l.Equal(entry.Amt_posted_to_g_l) {
		t.Errorf("amount to post %s, posted %s, want both the cost %s", entry.Amt_to_post_to_g_l, entry.Amt_posted_to_g_l, w.cost)
	}
	if n := w.post("WIP2"); n != 0 {
		t.Errorf("1214 posted %d G/L entries, want none", n)
	}
}

// Copy Project Budget (1296) copies one project's budget lines with their quantities to
// another project a month on; Date Compr. Project Budget Entries (1297) makes one entry per line
// and month
func TestCopyAndCompressProjectBudget(t *testing.T) {
	src := listCompany(t)
	from := gtables.NewProject(src)
	from.SetRange("status", gtables.Project_Status.Order)
	if !from.FindFirst() {
		t.Fatal("no demo project on Order")
	}
	to := gtables.NewProject(src)
	to.SetRange("status", gtables.Project_Status.Planning)
	if !to.FindFirst() {
		t.Fatal("no demo project on Planning")
	}
	fromLines := gtables.NewProjectBudgetLine(src)
	fromLines.SetRange("project_no", from.No)
	n := fromLines.Count()
	fromEntries := gtables.NewProjectBudgetEntry(src)
	fromEntries.SetRange("project_no", from.No)
	mustOK(t, fromEntries.CalcSums("total_cost"))
	fromCost := fromEntries.Total_cost

	_, err := reports.Execute(reports.CopyProjectBudgetID, src.GetDB(), src.GetCompany(), src.GetDBType(), reports.RunOptions{
		Options: map[string]string{"project_no": to.No.String(), "date_change_formula": "1M", "copy_qty_alloc": "true"},
		Record:  fromLines,
	})
	mustOK(t, err)
	toLines := gtables.NewProjectBudgetLine(src)
	toLines.SetRange("project_no", to.No)
	toEntries := gtables.NewProjectBudgetEntry(src)
	toEntries.SetRange("project_no", to.No)
	toEntries.SetFilter("no", "R0010|R0040|R0070|1300|1310")
	mustOK(t, toEntries.CalcSums("total_cost"))
	if toLines.Count() < n || !toEntries.Total_cost.Equal(fromCost) {
		t.Errorf("copied %d lines (from %d), cost %s (from %s)", toLines.Count(), n, toEntries.Total_cost, fromCost)
	}
	toEntries.SetRange("project_status", gtables.ProjectBudgetEntry_Project_status.Planning)
	if toEntries.IsEmpty() {
		t.Error("the copied entries do not take the project's status")
	}

	// compressing by year: one entry per budget line of the project on Order (one year's months)
	before := fromEntries.Count()
	_, err = reports.Execute(reports.DateComprProjectBudgetEntriesID, src.GetDB(), src.GetCompany(), src.GetDBType(), reports.RunOptions{
		Options: map[string]string{"starting_date": "2020-01-01", "ending_date": "2030-12-31", "period_length": "4"},
		Record:  fromEntries,
	})
	mustOK(t, err)
	after := fromEntries.Count()
	mustOK(t, fromEntries.CalcSums("total_cost"))
	if after >= before || !fromEntries.Total_cost.Equal(fromCost) {
		t.Errorf("compressed %d entries to %d, cost %s (was %s)", before, after, fromEntries.Total_cost, fromCost)
	}
}
