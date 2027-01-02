package salesposting_test

import (
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/projectjnl"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/salesposting"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

const usageID = types.Code("USAGE+")

// projectUsage: 4 hours of R0010 on a demo project, marked with the Applies-to ID of the line
// that is to invoice them (as Get Project Usage does)
func projectUsage(t *testing.T, src ftables.Source) *gtables.Project {
	t.Helper()
	project := gtables.NewProject(src)
	project.SetRange("status", gtables.Project_Status.Order)
	if !project.FindFirst() {
		t.Fatal("no demo project on Order")
	}
	line := gtables.NewProjectJournalLine(src)
	line.InitRecord()
	line.Journal_template_name, line.Journal_batch_name = "PROJECT", "DEFAULT"
	line.Posting_date = system.WorkDate()
	line.Document_no = "USAGE"
	line.Source_code = "PROJJNL"
	must(t, line.Validate("project_no", project.No))
	must(t, line.Validate("no", types.Code("R0010")))
	must(t, line.Validate("quantity", dec("4")))
	must(t, projectjnl.NewProjectJnlPostLine(src).Run(line))
	usage := gtables.NewProjectLedgerEntry(src)
	usage.SetRange("document_no", "USAGE")
	if !usage.FindFirst() || !usage.Open {
		t.Fatal("no open usage entry")
	}
	usage.Applies_to_id = usageID
	must(t, usage.ModifyOrError(false))
	return project
}

// addUsageLine: a line that invoices the usage
func addUsageLine(t *testing.T, salesHeader *gtables.SalesHeader, project *gtables.Project, lineNo int) {
	t.Helper()
	salesLine := addLine(t, salesHeader, lineNo, gtables.SalesLine_Type.Resource, "R0010", "4")
	salesLine.Project_no = project.No
	salesLine.Project_applies_to_id = usageID
	must(t, salesLine.ModifyOrError(true))
}

// postedEntries: how many G/L, customer and project entries and posted invoices there are
func postedEntries(src ftables.Source) [4]int {
	return [4]int{gtables.NewGLEntry(src).Count(), gtables.NewCustomerLedgerEntry(src).Count(),
		gtables.NewProjectLedgerEntry(src).Count(), gtables.NewSalesInvoiceHeader(src).Count()}
}

func wantRefused(t *testing.T, src ftables.Source, salesHeader *gtables.SalesHeader, want string) {
	t.Helper()
	before := postedEntries(src)
	err := salesposting.NewSalesPost(src).Run(salesHeader)
	if err == nil || err.Error() != want {
		t.Errorf("posting: %v, want %q", err, want)
	}
	if after := postedEntries(src); after != before {
		t.Errorf("G/L, customer, project entries and invoices %v, want %v as before", after, before)
	}
}

// An invoice line whose project usage is invoiced already is refused, before anything is posted
func TestPostRefusesProjectUsageInvoicedBefore(t *testing.T) {
	src := demoCompany(t)
	project := projectUsage(t, src)
	customer := project.Bill_to_customer_no.String()
	first := newDocument(t, src, gtables.SalesHeader_Document_type.Invoice, customer)
	addUsageLine(t, first, project, 10000)
	second := newDocument(t, src, gtables.SalesHeader_Document_type.Invoice, customer)
	addLine(t, second, 10000, gtables.SalesLine_Type.Resource, "R0010", "1")
	addUsageLine(t, second, project, 20000)

	post(t, first, true, true)
	usage := gtables.NewProjectLedgerEntry(src)
	usage.SetRange("document_no", "USAGE")
	if !usage.FindFirst() || usage.Open {
		t.Fatalf("the first invoice did not close the usage: remaining %s", usage.Remaining_amount)
	}
	wantRefused(t, src, second, "Sales Line 20000 of Invoice "+second.No.String()+
		": the project usage it invoices (Applies-to ID USAGE+) is already invoiced or no longer open.")
}

// Two lines of an invoice for the same project usage: the second is refused
func TestPostRefusesProjectUsageTwiceOnADocument(t *testing.T) {
	src := demoCompany(t)
	project := projectUsage(t, src)
	invoice := newDocument(t, src, gtables.SalesHeader_Document_type.Invoice, project.Bill_to_customer_no.String())
	addUsageLine(t, invoice, project, 10000)
	addUsageLine(t, invoice, project, 20000)
	wantRefused(t, src, invoice, "Sales Line 20000 of Invoice "+invoice.No.String()+
		": the project usage it invoices (Applies-to ID USAGE+) is already invoiced or no longer open.")
}

// A project line without a Project Applies-to ID (entered by hand) is posted without usage
func TestPostProjectLineWithoutAppliesToID(t *testing.T) {
	src := demoCompany(t)
	project := projectUsage(t, src)
	invoice := newDocument(t, src, gtables.SalesHeader_Document_type.Invoice, project.Bill_to_customer_no.String())
	salesLine := addLine(t, invoice, 10000, gtables.SalesLine_Type.Resource, "R0010", "1")
	salesLine.Project_no = project.No
	must(t, salesLine.ModifyOrError(true))
	if post(t, invoice, true, true).InvoiceNo == "" {
		t.Error("the invoice was not posted")
	}
}
