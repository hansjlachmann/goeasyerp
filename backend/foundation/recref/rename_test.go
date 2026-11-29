package recref_test

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recref"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// renameDB is a database of the rename tests: companies alpha and beta, vendors V1 and V2 in
// alpha, the language EN, and a test table with a RecordID field in each company and a global
// one — registered only while the test runs (no production table has a RecordID field yet)
type renameDB struct {
	db     *sql.DB
	dbType database.DBType
}

var (
	companyRefs = recordid.Field{Table: "RecordID_Test", Column: "ref"}
	globalRefs  = recordid.Field{Table: "RecordID_Global_Test", Column: "ref", Global: true}
)

func renameDatabases(t *testing.T) []renameDB {
	t.Helper()
	out := []renameDB{{testDB(t, "beta"), database.DBTypeSQLite}}
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn != "" {
		admin, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatal(err)
		}
		schema := fmt.Sprintf("recref_test_%d", time.Now().UnixNano())
		if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
			t.Fatal(err)
		}
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		pg, err := sql.Open("postgres", dsn+sep+"search_path="+schema)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = pg.Close()
			_, _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
			_ = admin.Close()
		})
		for _, tbl := range []interface {
			CreateTableWithDBType(database.Executor, string, database.DBType) error
		}{&gtables.Company{}, &gtables.Language{}, &gtables.User{}} {
			if err := tbl.CreateTableWithDBType(pg, "", database.DBTypePostgres); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range []string{"alpha", "beta"} {
			if err := tables.CreateCompanyTables(pg, c, database.DBTypePostgres); err != nil {
				t.Fatal(err)
			}
			if _, err := pg.Exec(`INSERT INTO "Company" (name, display_name) VALUES ($1, $2)`, c, c); err != nil {
				t.Fatal(err)
			}
		}
		out = append(out, renameDB{pg, database.DBTypePostgres})
	}
	recordid.RegisterField(companyRefs)
	recordid.RegisterField(globalRefs)
	t.Cleanup(func() {
		recordid.UnregisterField(companyRefs)
		recordid.UnregisterField(globalRefs)
	})
	for _, d := range out {
		exec := func(query string, args ...any) {
			t.Helper()
			if _, err := d.db.Exec(query, args...); err != nil {
				t.Fatalf("%s: %s: %v", d.dbType, query, err)
			}
		}
		for _, table := range []string{"alpha$RecordID_Test", "beta$RecordID_Test", "RecordID_Global_Test"} {
			exec(`CREATE TABLE "` + table + `" (id INTEGER PRIMARY KEY, ref VARCHAR(500))`)
		}
		for _, v := range []string{"V1", "V2"} {
			vendor := gtables.NewVendor(ftables.DBSource(d.db, "alpha", d.dbType))
			vendor.No = types.NewCode(v)
			if !vendor.Insert(false) {
				t.Fatal(vendor.TriggerError())
			}
		}
		lang := gtables.NewLanguage(ftables.DBSource(d.db, "", d.dbType))
		lang.Code, lang.Name = "EN", "English"
		if !lang.Insert(false) {
			t.Fatal(lang.TriggerError())
		}
		exec(`INSERT INTO "alpha$RecordID_Test" (id, ref) VALUES (1, '23:V1'), (2, '23:V2'), (3, '8:EN'), (4, '23:V10')`)
		exec(`INSERT INTO "beta$RecordID_Test" (id, ref) VALUES (1, '23:V1'), (2, '8:EN')`)
		exec(`INSERT INTO "RecordID_Global_Test" (id, ref) VALUES (1, '23:V1'), (2, '8:EN')`)
	}
	return out
}

// refs are the stored RecordIDs of a test table by row
func refs(t *testing.T, db *sql.DB, table string) string {
	t.Helper()
	rows, err := db.Query(`SELECT ref FROM "` + table + `" ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var ref string
		if err := rows.Scan(&ref); err != nil {
			t.Fatal(err)
		}
		out = append(out, ref)
	}
	return strings.Join(out, " ")
}

// A rename gives the stored RecordIDs of the record its new RecordID: through RecordRef's
// Rename and through a changed key and Modify; only exact matches (V10 is not V1), only the
// record's company (beta keeps its V1), never a global table's RecordIDs of company records;
// a global record's rename (a language) changes every company's and the global tables. First:
// a temporary record and a failing rename (checkTemporaryAndFailure)
func TestRenameUpdatesRecordIDs(t *testing.T) {
	for _, d := range renameDatabases(t) {
		t.Run(string(d.dbType), func(t *testing.T) {
			checkTemporaryAndFailure(t, d)
			r, err := recordRefOn(d, gtables.VendorTableID)
			if err != nil {
				t.Fatal(err)
			}
			if !r.GetByKey("V1") || !r.Rename("V9") {
				t.Fatalf("RecordRef rename: %v", r.TriggerError())
			}
			if got := refs(t, d.db, "alpha$RecordID_Test"); got != "23:V9 23:V2 8:EN 23:V10" {
				t.Errorf("alpha after V1 → V9: %s", got)
			}
			if got := refs(t, d.db, "beta$RecordID_Test") + " / " + refs(t, d.db, "RecordID_Global_Test"); got != "23:V1 8:EN / 23:V1 8:EN" {
				t.Errorf("beta and global after a company rename: %s", got)
			}

			// a changed key and Modify, without triggers, in the caller's transaction
			tx, err := ftables.BeginTransaction(d.db)
			if err != nil {
				t.Fatal(err)
			}
			vendor := gtables.NewVendor(ftables.DBSource(tx, "alpha", d.dbType))
			if !vendor.Get(types.NewCode("V2")) {
				t.Fatal("V2")
			}
			vendor.No = "v2-new"
			if !vendor.Modify(false) {
				t.Fatal(vendor.TriggerError())
			}
			if err := ftables.Commit(tx); err != nil {
				t.Fatal(err)
			}
			if got := refs(t, d.db, "alpha$RecordID_Test"); got != "23:V9 23:V2-NEW 8:EN 23:V10" {
				t.Errorf("alpha after V2 → V2-NEW: %s", got)
			}

			// a global table's record: every company and the global tables
			lang := gtables.NewLanguage(ftables.DBSource(d.db, "", d.dbType))
			if !lang.Get(types.NewCode("EN")) || !lang.Rename(types.NewCode("EN-GB")) {
				t.Fatalf("language rename: %v", lang.TriggerError())
			}
			want := "23:V9 23:V2-NEW 8:EN-GB 23:V10 / 23:V1 8:EN-GB / 23:V1 8:EN-GB"
			if got := refs(t, d.db, "alpha$RecordID_Test") + " / " + refs(t, d.db, "beta$RecordID_Test") + " / " + refs(t, d.db, "RecordID_Global_Test"); got != want {
				t.Errorf("after EN → EN-GB: %s, want %s", got, want)
			}
		})
	}
}

// A temporary record's rename changes no stored RecordID; a reference that cannot follow
// (its column is missing) makes the rename fail and roll back (before the renames above)
func checkTemporaryAndFailure(t *testing.T, d renameDB) {
	temp := gtables.NewVendor(ftables.DBSource(d.db, "alpha", d.dbType))
	if err := temp.InitTemporary(d.db, "alpha", d.dbType); err != nil {
		t.Fatal(err)
	}
	temp.No = "V1"
	if !temp.Insert(false) || !temp.Get(types.NewCode("V1")) || !temp.Rename(types.NewCode("V7")) {
		t.Fatalf("temporary rename: %v", temp.TriggerError())
	}
	if got := refs(t, d.db, "alpha$RecordID_Test"); got != "23:V1 23:V2 8:EN 23:V10" {
		t.Errorf("a temporary rename changed references: %s", got)
	}

	// a table of the field without its column: the update fails (a missing table is skipped —
	// it holds no references)
	if _, err := d.db.Exec(`CREATE TABLE "alpha$Broken_Ref_Test" (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	missing := recordid.Field{Table: "Broken_Ref_Test", Column: "ref"}
	recordid.RegisterField(missing)
	defer recordid.UnregisterField(missing)
	r, err := recordRefOn(d, gtables.VendorTableID)
	if err != nil {
		t.Fatal(err)
	}
	if !r.GetByKey("V1") || r.Rename("V8") {
		t.Fatal("a rename whose references cannot follow succeeded")
	}
	check, _ := recordRefOn(d, gtables.VendorTableID)
	if !check.GetByKey("V1") || check.GetByKey("V8") {
		t.Error("the failed rename was not rolled back")
	}
	if got := refs(t, d.db, "alpha$RecordID_Test"); got != "23:V1 23:V2 8:EN 23:V10" {
		t.Errorf("references after the failed rename: %s", got)
	}
}

func recordRefOn(d renameDB, tableID int) (*recref.RecordRef, error) {
	return recref.Open(d.db, d.dbType, "alpha", tableID)
}
