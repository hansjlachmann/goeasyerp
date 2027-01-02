package handlers

import (
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/demodata"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// A reminder line inserted with its key and type in one request: the trigger of Type reads the
// reminder by the line's key, so the key is set first
func TestInsertReminderLineWithType(t *testing.T) {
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
	src := ftables.DBSource(db, "TEST", database.DBTypeSQLite)
	cust := gtables.NewCustomer(src)
	cust.SetRange("customer_posting_group", types.Code("DOMESTIC"))
	if !cust.FindFirst() {
		t.Fatal("no domestic customer in the demo data")
	}
	// the customer gives the reminder its posting group and terms, OnInsert its document date
	reminder := gtables.NewReminderHeader(src)
	if err := reminder.InsertOrError(true); err != nil {
		t.Fatal(err)
	}
	if err := reminder.Validate("customer_no", cust.No); err != nil {
		t.Fatal(err)
	}
	if err := reminder.ModifyOrError(true); err != nil {
		t.Fatal(err)
	}

	h := NewTablesHandler(db)
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("session", &session.Session{IsSuper: true, HasRoles: true, Company: "TEST", Language: "en-US"})
		return c.Next()
	})
	app.Post("/api/tables/:table/insert", h.InsertRecord)

	for i, lineType := range []gtables.ReminderLineType{
		gtables.ReminderLine_Type.Blank,
		gtables.ReminderLine_Type.GLAccount,
		gtables.ReminderLine_Type.CustomerLedgerEntry,
	} {
		lineNo := (i + 1) * 10000
		body := fmt.Sprintf(`{"reminder_no":%q,"line_no":%d,"type":%d}`, reminder.No, lineNo, int(lineType))
		status, out := sendJSON(t, app, "POST", "/api/tables/Reminder_Line/insert", body)
		if status != 200 {
			t.Errorf("insert a line of type %d: %d %v", int(lineType), status, out["error"])
			continue
		}
		line := gtables.NewReminderLine(src)
		if !line.Get(map[string]interface{}{"reminder_no": reminder.No, "line_no": lineNo}) || line.Type != lineType {
			t.Errorf("line %d under reminder %s: type %d, want %d", lineNo, reminder.No, int(line.Type), int(lineType))
		}
	}
}
