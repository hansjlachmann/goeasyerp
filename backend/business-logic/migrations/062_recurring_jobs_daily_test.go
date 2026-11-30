package migrations

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	fmigrations "github.com/hansjlachmann/goeasyerp/backend/foundation/migrations"
)

// A job marked Recurring Job with Recurrence Once gets Recurrence Daily; the other jobs keep
// theirs, and a company without the table is left alone
func TestRecurringJobsDaily(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE "c1$Job_Queue" (no VARCHAR(20) PRIMARY KEY, recurring_job BOOLEAN, recurrence INTEGER)`); err != nil {
		t.Fatal(err)
	}
	rows := `INSERT INTO "c1$Job_Queue" (no, recurring_job, recurrence) VALUES
		('ONCE-RECURRING', TRUE, 0), ('ONCE', FALSE, 0), ('HOURLY', TRUE, 2)`
	if _, err := db.Exec(rows); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	ctx := &fmigrations.Context{DB: db, DBType: database.DBTypeSQLite, Companies: []string{"c1", "c2"}}
	ctx.SetTx(tx)
	if err := (&Migration062RecurringJobsDaily{}).Up(ctx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ONCE-RECURRING": recurrenceDaily, "ONCE": recurrenceOnce, "HOURLY": 2}
	for no, recurrence := range want {
		var got int
		if err := db.QueryRow(`SELECT recurrence FROM "c1$Job_Queue" WHERE no = ?`, no).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != recurrence {
			t.Errorf("%s: recurrence %d, want %d", no, got, recurrence)
		}
	}
}
