package reports_test

import (
	"database/sql"
	"testing"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/demodata"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// reminderCompany: the demo data (its customers have reminder and finance charge terms), not in
// a transaction — the reminder reports make one per customer or document — and a domestic
// customer with an overdue invoice
func reminderCompany(t *testing.T) (ftables.Source, *gtables.Customer) {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	mustOK(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	mustOK(t, tables.CreateCompanyTables(db, "demo", database.DBTypeSQLite))
	_, err = demodata.Create(db, "demo", database.DBTypeSQLite, demodata.Options{Today: time.Date(2026, 10, 6, 0, 0, 0, 0, time.Local)})
	mustOK(t, err)
	src := ftables.DBSource(db, "demo", database.DBTypeSQLite)

	entry := gtables.NewCustomerLedgerEntry(src)
	entry.SetRange("open", true)
	entry.SetRange("document_type", gtables.CustomerLedgerEntry_Document_type.Invoice)
	entry.SetRange("customer_posting_group", types.Code("DOMESTIC"))
	entry.SetFilter("due_date", "<2026-09-01")
	if !entry.FindFirst() {
		t.Fatal("no overdue domestic invoice in the demo data")
	}
	cust := gtables.NewCustomer(src)
	mustOK(t, cust.GetOrError(entry.Customer_no))
	return src, cust
}

func runReminderReport(t *testing.T, src ftables.Source, id int, options reports.RunOptions) {
	t.Helper()
	_, err := reports.Execute(id, src.GetDB(), src.GetCompany(), src.GetDBType(), options)
	mustOK(t, err)
}

// customerFilter: the request page's filter on the customer
func customerFilter(cust *gtables.Customer) map[string][]ftables.FieldFilter {
	return map[string][]ftables.FieldFilter{"Customer": {{Field: "no", Expression: cust.No.String()}}}
}

func reminderEntryLines(src ftables.Source, reminderNo types.Code) int {
	line := gtables.NewReminderLine(src)
	line.SetRange("reminder_no", reminderNo)
	line.SetRange("type", gtables.ReminderLine_Type.CustomerLedgerEntry)
	return line.Count()
}

func finChrgMemoEntryLines(src ftables.Source, memoNo types.Code) int {
	line := gtables.NewFinanceChargeMemoLine(src)
	line.SetRange("finance_charge_memo_no", memoNo)
	line.SetRange("type", gtables.FinanceChargeMemoLine_Type.CustomerLedgerEntry)
	return line.Count()
}

// Create Reminders (188) makes a reminder with lines for an overdue customer's entries; Suggest
// Reminder Lines (189) adds them to a reminder made by hand
func TestCreateRemindersAndSuggestLines(t *testing.T) {
	src, cust := reminderCompany(t)
	runReminderReport(t, src, reports.CreateRemindersID, reports.RunOptions{
		Options: map[string]string{"posting_date": "2026-10-06", "document_date": "2026-10-06", "only_overdue_entries": "true"},
		Filters: customerFilter(cust),
	})
	created := gtables.NewReminderHeader(src)
	if created.Count() != 1 || !created.FindFirst() || created.Customer_no != cust.No {
		t.Fatalf("%d reminders, the first for %q, want one for %s", created.Count(), created.Customer_no, cust.No)
	}
	lines := reminderEntryLines(src, created.No)
	if lines == 0 {
		t.Fatal("the reminder has no lines for the overdue entries")
	}

	header := gtables.NewReminderHeader(src)
	mustOK(t, header.InsertOrError(true))
	mustOK(t, header.Validate("customer_no", cust.No))
	mustOK(t, header.Validate("document_date", types.NewDate(2026, 10, 6)))
	mustOK(t, header.ModifyOrError(true))
	runReminderReport(t, src, reports.SuggestReminderLinesID, reports.RunOptions{
		Options: map[string]string{"only_overdue_entries": "true"},
		Context: header,
	})
	if n := reminderEntryLines(src, header.No); n != lines {
		t.Errorf("189 suggested %d entry lines, want the %d of the created reminder", n, lines)
	}
}

// Create Finance Charge Memos (191) makes a memo with lines for an overdue customer's entries;
// Suggest Fin. Charge Memo Lines (192) adds them to a memo made by hand
func TestCreateFinanceChargeMemosAndSuggestLines(t *testing.T) {
	src, cust := reminderCompany(t)
	runReminderReport(t, src, reports.CreateFinanceChargeMemosID, reports.RunOptions{
		Options: map[string]string{"posting_date": "2026-10-06", "document_date": "2026-10-06"},
		Filters: customerFilter(cust),
	})
	created := gtables.NewFinanceChargeMemoHeader(src)
	if created.Count() != 1 || !created.FindFirst() || created.Customer_no != cust.No {
		t.Fatalf("%d finance charge memos, the first for %q, want one for %s", created.Count(), created.Customer_no, cust.No)
	}
	lines := finChrgMemoEntryLines(src, created.No)
	if lines == 0 {
		t.Fatal("the finance charge memo has no lines for the overdue entries")
	}

	header := gtables.NewFinanceChargeMemoHeader(src)
	mustOK(t, header.InsertOrError(true))
	mustOK(t, header.Validate("customer_no", cust.No))
	mustOK(t, header.Validate("document_date", types.NewDate(2026, 10, 6)))
	mustOK(t, header.ModifyOrError(true))
	runReminderReport(t, src, reports.SuggestFinChrgMemoLinesID, reports.RunOptions{Context: header})
	if n := finChrgMemoEntryLines(src, header.No); n != lines {
		t.Errorf("192 suggested %d entry lines, want the %d of the created memo", n, lines)
	}
}
