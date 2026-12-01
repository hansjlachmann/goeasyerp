package objects

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
)

// A text column is widened to the definition's length (data kept), never narrowed, becomes TEXT
// when the definition has no length, and a second sync changes nothing (PostgreSQL)
func TestWidenColumnsPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN not set")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("widen_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatal(err)
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	db, err := sql.Open("postgres", dsn+sep+"search_path="+schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		_, _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		_ = admin.Close()
	})

	table := "co$Widen"
	if _, err := db.Exec(`CREATE TABLE "co$Widen" (
		no VARCHAR(10) PRIMARY KEY,
		name VARCHAR(20),
		code VARCHAR(30),
		note VARCHAR(40),
		qty INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO "co$Widen" (no, name, code, note, qty) VALUES ('A1', 'Twenty characters ok', 'C', 'N', 1)`); err != nil {
		t.Fatal(err)
	}
	schemaColumns := parseSchemaColumns(`
		no VARCHAR(20) PRIMARY KEY,
		name VARCHAR(50),
		code VARCHAR(10),
		note TEXT,
		qty INTEGER`)

	for run := 1; run <= 2; run++ {
		if err := widenColumns(db, table, schemaColumns, database.DBTypePostgres); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		lengths, err := varcharLengths(db, table)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]int{"no": 20, "name": 50, "code": 30}
		if len(lengths) != len(want) {
			t.Errorf("run %d: VARCHAR columns %v, want %v", run, lengths, want)
		}
		for c, n := range want {
			if lengths[c] != n {
				t.Errorf("run %d: %s is VARCHAR(%d), want %d", run, c, lengths[c], n)
			}
		}
		var noteType string
		if err := db.QueryRow(`SELECT data_type FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND column_name = 'note'`, table).Scan(&noteType); err != nil {
			t.Fatal(err)
		}
		if noteType != "text" {
			t.Errorf("run %d: note is %s, want text", run, noteType)
		}
	}

	long := strings.Repeat("x", 50)
	if _, err := db.Exec(`INSERT INTO "co$Widen" (no, name) VALUES ($1, $2)`, strings.Repeat("k", 20), long); err != nil {
		t.Fatalf("a value of the new length: %v", err)
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM "co$Widen" WHERE no = 'A1'`).Scan(&name); err != nil || name != "Twenty characters ok" {
		t.Errorf("stored value %q, %v", name, err)
	}
}

// SQLite stores text without a length: nothing to do
func TestWidenColumnsSQLiteNoop(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := widenColumns(db, "t", map[string]string{"name": "name VARCHAR(50)"}, database.DBTypeSQLite); err != nil {
		t.Fatal(err)
	}
}
