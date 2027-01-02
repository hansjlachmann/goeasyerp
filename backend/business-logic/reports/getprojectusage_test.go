package reports_test

import (
	"strconv"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/salesposting"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Report 294 on an invoice of the project's customer: the project's open usage becomes invoice
// lines per resource/item, priced at the usage's remaining amount, with the project, its phase,
// task and step and a Project Applies-to ID the entries are marked with; posting the invoice
// closes the usage
func TestGetProjectUsage(t *testing.T) {
	src := projectCompany(t)
	project := gtables.NewProject(src)
	project.SetRange("status", gtables.Project_Status.Order)
	if !project.FindFirst() {
		t.Fatal("no demo project on Order")
	}
	usage := gtables.NewProjectLedgerEntry(src)
	usage.SetRange("project_no", project.No)
	usage.SetRange("entry_type", gtables.ProjectLedgerEntry_Entry_type.Usage)
	usage.SetRange("open", true)
	openUsage := usage.Count()
	mustOK(t, usage.CalcSums("remaining_amount"))
	remaining := usage.Remaining_amount
	if openUsage == 0 || remaining.IsZero() {
		t.Fatalf("no open usage: %d entries, %s", openUsage, remaining)
	}

	invoice := gtables.NewSalesHeader(src)
	invoice.Document_type = gtables.SalesHeader_Document_type.Invoice
	mustOK(t, invoice.InsertOrError(true))
	mustOK(t, invoice.Validate("sell_to_customer_no", project.Bill_to_customer_no))
	mustOK(t, invoice.Validate("project_no", project.No))
	mustOK(t, invoice.ModifyOrError(true))

	_, err := reports.Execute(reports.GetProjectUsageID, src.GetDB(), src.GetCompany(), src.GetDBType(), reports.RunOptions{Context: invoice})
	mustOK(t, err)

	line := gtables.NewSalesLine(src)
	line.SetRange("document_type", gtables.SalesLine_Document_type.Invoice)
	line.SetRange("document_no", invoice.No)
	if line.Count() == 0 {
		t.Fatal("no invoice lines")
	}
	var total types.Decimal
	for found := line.FindSetBuffered(); found; found = line.Next() {
		if line.Project_no != project.No || line.Project_applies_to_id == "" || line.Quantity.IsZero() {
			t.Errorf("line %d: %+v", line.Line_no, line.ToMap())
		}
		total = total.Add(line.Unit_price.Mul(line.Quantity))
		marked := gtables.NewProjectLedgerEntry(src)
		marked.SetRange("applies_to_id", line.Project_applies_to_id)
		if marked.Count() == 0 {
			t.Errorf("line %d: no entries marked %s", line.Line_no, line.Project_applies_to_id)
		}
	}
	if total.Sub(remaining).Abs().GreaterThan(types.MustDecimal("0.10")) {
		t.Errorf("the lines amount to %s, the open usage to %s", total, remaining)
	}

	mustOK(t, invoice.GetOrError(map[string]interface{}{"document_type": invoice.Document_type, "no": invoice.No}))
	invoice.Ship, invoice.Invoice = true, true
	// posted in a transaction of its own, as Post does
	tx, err := ftables.BeginTransaction(src.GetDB())
	mustOK(t, err)
	txSrc := ftables.DBSource(tx, src.GetCompany(), src.GetDBType())
	txInvoice := gtables.NewSalesHeader(txSrc)
	txInvoice.Copy(invoice)
	err = salesposting.NewSalesPost(txSrc).Run(txInvoice)
	if err != nil {
		_ = ftables.Rollback(tx)
		t.Fatal(err)
	}
	mustOK(t, ftables.Commit(tx))
	// the resources' usage is closed; an item's is applied less the customer's line discount
	// (validating the item gives the line its discount, as in the classic report)
	usage.SetRange("open")
	for found := usage.FindSetBuffered(); found; found = usage.Next() {
		if usage.Type == gtables.ProjectLedgerEntry_Type.Resource && usage.Open {
			t.Errorf("resource usage %d still open (remaining %s)", usage.Entry_no, usage.Remaining_amount)
		}
		if usage.Open && !usage.Remaining_amount.LessThan(usage.Total_price) {
			t.Errorf("usage %d not applied: remaining %s of %s", usage.Entry_no, usage.Remaining_amount, usage.Total_price)
		}
	}
}

// usageProject: the demo company with its first project on Order, which has open usage
func usageProject(t *testing.T) (ftables.Source, *gtables.Project) {
	t.Helper()
	src := projectCompany(t)
	project := gtables.NewProject(src)
	project.SetRange("status", gtables.Project_Status.Order)
	if !project.FindFirst() {
		t.Fatal("no demo project on Order")
	}
	if openUsageAmount(t, src, project).IsZero() {
		t.Fatal("the demo project has no open usage")
	}
	return src, project
}

// openUsageAmount: the remaining amount of the project's open usage
func openUsageAmount(t *testing.T, src ftables.Source, project *gtables.Project) types.Decimal {
	t.Helper()
	usage := gtables.NewProjectLedgerEntry(src)
	usage.SetRange("project_no", project.No)
	usage.SetRange("entry_type", gtables.ProjectLedgerEntry_Entry_type.Usage)
	usage.SetRange("open", true)
	mustOK(t, usage.CalcSums("remaining_amount"))
	return usage.Remaining_amount
}

// projectInvoice: an invoice of the project to its customer, without lines
func projectInvoice(t *testing.T, src ftables.Source, project *gtables.Project) *gtables.SalesHeader {
	t.Helper()
	invoice := gtables.NewSalesHeader(src)
	invoice.Document_type = gtables.SalesHeader_Document_type.Invoice
	mustOK(t, invoice.InsertOrError(true))
	mustOK(t, invoice.Validate("sell_to_customer_no", project.Bill_to_customer_no))
	mustOK(t, invoice.Validate("project_no", project.No))
	mustOK(t, invoice.ModifyOrError(true))
	return invoice
}

// getUsage runs 294 on the invoice; the invoice's number of lines and their amount after it
func getUsage(t *testing.T, src ftables.Source, invoice *gtables.SalesHeader) (int, types.Decimal) {
	t.Helper()
	_, err := reports.Execute(reports.GetProjectUsageID, src.GetDB(), src.GetCompany(), src.GetDBType(), reports.RunOptions{Context: invoice})
	mustOK(t, err)
	line := invoiceLines(src, invoice)
	var total types.Decimal
	for found := line.FindSetBuffered(); found; found = line.Next() {
		total = total.Add(line.Unit_price.Mul(line.Quantity))
	}
	return line.Count(), total
}

func invoiceLines(src ftables.Source, invoice *gtables.SalesHeader) *gtables.SalesLine {
	line := gtables.NewSalesLine(src)
	line.SetRange("document_type", gtables.SalesLine_Document_type.Invoice)
	line.SetRange("document_no", invoice.No)
	return line
}

// reread: the invoice as it is stored now
func reread(src ftables.Source, invoice *gtables.SalesHeader) (*gtables.SalesHeader, error) {
	salesHeader := gtables.NewSalesHeader(src)
	err := salesHeader.GetOrError(map[string]interface{}{"document_type": invoice.Document_type, "no": invoice.No})
	return salesHeader, err
}

// nearly: the amounts agree but for the rounding of the unit prices
func nearly(a, b types.Decimal) bool {
	return !a.Sub(b).Abs().GreaterThan(types.MustDecimal("0.10"))
}

// Usage that is on an unposted invoice is not offered again: not on the same invoice, not on
// another one, and its mark stays
func TestGetProjectUsageSkipsUsageOnAnUnpostedInvoice(t *testing.T) {
	src, project := usageProject(t)
	invoice := projectInvoice(t, src, project)
	lines, total := getUsage(t, src, invoice)
	if lines == 0 || !nearly(total, openUsageAmount(t, src, project)) {
		t.Fatalf("%d lines of %s, want the open usage %s", lines, total, openUsageAmount(t, src, project))
	}

	linesAgain, totalAgain := getUsage(t, src, invoice)
	if linesAgain != lines || !totalAgain.Equal(total) {
		t.Errorf("a second run on the invoice: %d lines of %s, want %d of %s", linesAgain, totalAgain, lines, total)
	}
	other := projectInvoice(t, src, project)
	otherLines, otherTotal := getUsage(t, src, other)
	if otherLines != 0 {
		t.Errorf("another invoice got %d lines of %s, want none", otherLines, otherTotal)
	}

	line := invoiceLines(src, invoice)
	for found := line.FindSetBuffered(); found; found = line.Next() {
		marked := gtables.NewProjectLedgerEntry(src)
		marked.SetRange("applies_to_id", line.Project_applies_to_id)
		if marked.IsEmpty() {
			t.Errorf("line %d: the entries lost their mark %s", line.Line_no, line.Project_applies_to_id)
		}
	}
}

// The usage of an invoice deleted without posting is free again
func TestGetProjectUsageAfterTheInvoiceIsDeleted(t *testing.T) {
	src, project := usageProject(t)
	invoice := projectInvoice(t, src, project)
	lines, total := getUsage(t, src, invoice)
	mustOK(t, inTransaction(t, src, func(txSrc ftables.Source) error {
		txInvoice, err := reread(txSrc, invoice)
		if err != nil {
			return err
		}
		return txInvoice.DeleteOrError(true)
	}))

	other := projectInvoice(t, src, project)
	otherLines, otherTotal := getUsage(t, src, other)
	if lines == 0 || otherLines != lines || !otherTotal.Equal(total) {
		t.Errorf("the new invoice has %d lines of %s, want the deleted one's %d of %s", otherLines, otherTotal, lines, total)
	}
}

// Usage invoiced in part: the rest of it is offered on the next invoice
func TestGetProjectUsageInvoicedInPart(t *testing.T) {
	src, project := usageProject(t)
	before := openUsageAmount(t, src, project)
	invoice := projectInvoice(t, src, project)
	getUsage(t, src, invoice)
	// half of a resource's hours are invoiced, nothing else
	var half types.Decimal
	mustOK(t, inTransaction(t, src, func(txSrc ftables.Source) error {
		line := invoiceLines(txSrc, invoice)
		line.SetRange("type", gtables.SalesLine_Type.Resource)
		if !line.FindFirst() {
			t.Fatal("no resource usage on the invoice")
		}
		others := invoiceLines(txSrc, invoice)
		others.SetFilter("line_no", "<>"+strconv.Itoa(line.Line_no))
		others.DeleteAll()
		err := line.Validate("quantity", line.Quantity.Div(types.NewDecimalFromInt(2)))
		if err != nil {
			return err
		}
		half = line.Amount
		err = line.ModifyOrError(true)
		if err != nil {
			return err
		}
		txInvoice, err := reread(txSrc, invoice)
		if err != nil {
			return err
		}
		return salesposting.NewSalesPost(txSrc).Run(txInvoice)
	}))

	_, rest := getUsage(t, src, projectInvoice(t, src, project))
	if half.IsZero() || !nearly(rest, before.Sub(half)) {
		t.Errorf("the next invoice amounts to %s, want the rest %s (%s less %s)", rest, before.Sub(half), before, half)
	}
}
