package handlers

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/demodata"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// newReminderTestApp: the table API's insert on the demo company
func newReminderTestApp(t *testing.T) (*fiber.App, ftables.Source) {
	t.Helper()
	db, err := sql.Open("sqlite3", "file:"+t.Name()+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if err := tables.CreateCompanyTables(db, "TEST", database.DBTypeSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := demodata.Create(db, "TEST", database.DBTypeSQLite, demodata.Options{Today: time.Date(2026, 10, 6, 0, 0, 0, 0, time.Local)}); err != nil {
		t.Fatal(err)
	}
	h := NewTablesHandler(db)
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("session", &session.Session{IsSuper: true, HasRoles: true, Company: "TEST", Language: "en-US"})
		return c.Next()
	})
	app.Post("/api/tables/:table/insert", h.InsertRecord)
	return app, ftables.DBSource(db, "TEST", database.DBTypeSQLite)
}

// A reminder or finance charge memo inserted without No. gets the next number of its series in
// Sales & Receivables Setup
func TestInsertReminderAndFinanceChargeMemoWithoutNo(t *testing.T) {
	app, _ := newReminderTestApp(t)
	for _, tc := range []struct{ table, noSeries, first, second string }{
		{"Reminder_Header", "S-REM", "SR000001", "SR000002"},
		{"Finance_Charge_Memo_Header", "S-FIN", "SF000001", "SF000002"},
	} {
		for _, want := range []string{tc.first, tc.second} {
			status, out := sendJSON(t, app, "POST", "/api/tables/"+tc.table+"/insert", `{}`)
			if status != 200 {
				t.Errorf("%s without No.: %d %v", tc.table, status, out["error"])
				continue
			}
			data, _ := out["data"].(map[string]interface{})
			if data["no"] != want || data["no_series"] != tc.noSeries {
				t.Errorf("%s: No. %v of series %v, want %s of %s", tc.table, data["no"], data["no_series"], want, tc.noSeries)
			}
		}
	}
}

// Without the number series in the setup the insert is refused with the setup field that is
// required (TestField in OnInsert), not with the API's error for a blank key
func TestInsertReminderWithoutNoSeriesInSetup(t *testing.T) {
	app, src := newReminderTestApp(t)
	salesSetup := gtables.GetSalesReceivablesSetup(src)
	salesSetup.Reminder_nos = ""
	salesSetup.Fin_chrg_memo_nos = ""
	if err := salesSetup.ModifyOrError(false); err != nil {
		t.Fatal(err)
	}
	for table, field := range map[string]string{"Reminder_Header": "Reminder Nos.", "Finance_Charge_Memo_Header": "Fin. Chrg. Memo Nos."} {
		status, out := sendJSON(t, app, "POST", "/api/tables/"+table+"/insert", `{}`)
		msg, _ := out["error"].(string)
		if status != 400 || !strings.Contains(msg, field) || !strings.Contains(msg, "is required") {
			t.Errorf("%s without a series: %d %q, want 400 with %s is required", table, status, msg, field)
		}
	}
}
