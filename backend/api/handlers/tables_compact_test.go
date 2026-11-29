package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// compactDB: company TEST with vendors V1 (a ledger entry of -150) and V2, and user HANS with
// a password hash (a sensitive field)
func compactDB(t *testing.T, db *sql.DB, dbType database.DBType) {
	t.Helper()
	if err := (&gtables.User{}).CreateTableWithDBType(db, "", dbType); err != nil {
		t.Fatal(err)
	}
	for _, tbl := range []interface {
		CreateTableWithDBType(database.Executor, string, database.DBType) error
	}{&gtables.Vendor{}, &gtables.VendorLedgerEntry{}} {
		if err := tbl.CreateTableWithDBType(db, "TEST", dbType); err != nil {
			t.Fatal(err)
		}
	}
	for _, no := range []string{"V1", "V2"} {
		vendor := gtables.NewVendor(ftables.DBSource(db, "TEST", dbType))
		vendor.No = types.NewCode(no)
		vendor.Name = types.Text("Vendor " + no)
		vendor.City = "Oslo"
		if !vendor.Insert(false) {
			t.Fatal(vendor.TriggerError())
		}
	}
	entry := gtables.NewVendorLedgerEntry(ftables.DBSource(db, "TEST", dbType))
	entry.Entry_no = 1
	entry.Vendor_no = types.NewCode("V1")
	entry.Amount_lcy = types.MustDecimal("-150")
	if !entry.Insert(false) {
		t.Fatal(entry.TriggerError())
	}
	user := gtables.NewUser(ftables.DBSource(db, "", dbType))
	user.User_id = types.NewCode("HANS")
	user.Password_hash = "$2a$10$hash"
	if !user.Insert(false) {
		t.Fatal(user.TriggerError())
	}
}

func compactDatabases(t *testing.T) []renameDB {
	t.Helper()
	db, err := sql.Open("sqlite3", "file:"+t.Name()+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	compactDB(t, db, database.DBTypeSQLite)
	out := []renameDB{{db, database.DBTypeSQLite}}
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		return out
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("compact_test_%d", time.Now().UnixNano())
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
	compactDB(t, pg, database.DBTypePostgres)
	return append(out, renameDB{pg, database.DBTypePostgres})
}

// compact=true (integrations): no captions, the records cut to the fields asked for and their
// key, FlowFields among them calculated, unknown and sensitive fields refused; without it the
// answer is the pages' one
func TestCompactAnswers(t *testing.T) {
	for _, d := range compactDatabases(t) {
		t.Run(string(d.dbType), func(t *testing.T) {
			h := NewTablesHandlerWithDBType(d.db, d.dbType)
			app := fiber.New()
			app.Use(func(c *fiber.Ctx) error {
				c.Locals("session", &session.Session{IsSuper: true, HasRoles: true, Company: "TEST", Language: "en-US"})
				return c.Next()
			})
			app.Get("/api/tables/:table/list", h.ListRecords)
			app.Get("/api/tables/:table/card/:id", h.GetRecord)
			fields := func(names ...string) string {
				raw, _ := json.Marshal(names)
				return url.QueryEscape(string(raw))
			}
			keysOf := func(record any) string {
				m, _ := record.(map[string]any)
				var keys []string
				for _, f := range []string{"no", "name", "city", "balance_lcy", "search_name", "user_id", "password_hash"} {
					if _, ok := m[f]; ok {
						keys = append(keys, f)
					}
				}
				return strings.Join(keys, ",") + fmt.Sprintf(" (%d)", len(m))
			}

			// list: the fields asked for plus the key, the FlowField calculated
			status, out := getJSON(t, app, "/api/tables/Vendor/list?compact=true&fields="+fields("name", "balance_lcy"))
			if status != 200 || out["success"] != true {
				t.Fatalf("compact list: %d %v", status, out)
			}
			if _, ok := out["captions"]; ok {
				t.Error("compact list has captions")
			}
			data := out["data"].(map[string]any)
			records := data["records"].([]any)
			if len(records) != 2 || data["total"] != float64(2) {
				t.Fatalf("compact list records: %v", data)
			}
			if got := keysOf(records[0]); got != "no,name,balance_lcy (3)" {
				t.Errorf("compact record fields: %s", got)
			}
			if v1 := records[0].(map[string]any); v1["no"] != "V1" || v1["balance_lcy"] != "150" {
				t.Errorf("compact V1: %v", v1)
			}

			// without fields: every field, still no captions
			_, out = getJSON(t, app, "/api/tables/Vendor/list?compact=true")
			if _, ok := out["captions"]; ok {
				t.Error("compact list without fields has captions")
			}
			if rec := out["data"].(map[string]any)["records"].([]any)[0].(map[string]any); rec["city"] != "Oslo" || rec["search_name"] == nil {
				t.Errorf("compact list without fields: %v", rec)
			}

			// card
			status, out = getJSON(t, app, "/api/tables/Vendor/card/V1?compact=true&fields="+fields("city", "balance_lcy"))
			if status != 200 || out["captions"] != nil {
				t.Fatalf("compact card: %d %v", status, out)
			}
			if got := keysOf(out["data"]); got != "no,city,balance_lcy (3)" {
				t.Errorf("compact card fields: %s", got)
			}
			if out["data"].(map[string]any)["balance_lcy"] != "150" {
				t.Errorf("compact card balance: %v", out["data"])
			}

			// unknown and sensitive fields are refused, naming the field
			for _, target := range []string{
				"/api/tables/Vendor/list?compact=true&fields=" + fields("name", "nmae"),
				"/api/tables/Vendor/card/V1?compact=true&fields=" + fields("nmae"),
				"/api/tables/User/list?compact=true&fields=" + fields("password_hash"),
			} {
				status, out := getJSON(t, app, target)
				msg, _ := out["error"].(string)
				if status != 400 || !strings.Contains(msg, "does not exist") {
					t.Errorf("%s: %d %v — want 400 naming the field", target, status, out)
				}
			}
			_, out = getJSON(t, app, "/api/tables/User/list?compact=true")
			if raw, _ := json.Marshal(out); strings.Contains(string(raw), "password_hash") || strings.Contains(string(raw), "$2a$") {
				t.Errorf("compact user list shows the hash: %s", raw)
			}

			// without compact: the pages' answer, every field and the captions
			_, out = getJSON(t, app, "/api/tables/Vendor/list?fields="+fields("name"))
			if out["captions"] == nil {
				t.Error("list without compact has no captions")
			}
			if rec := out["data"].(map[string]any)["records"].([]any)[0].(map[string]any); rec["city"] != "Oslo" {
				t.Errorf("list without compact lost fields: %v", rec)
			}
			_, out = getJSON(t, app, "/api/tables/Vendor/list?fields="+fields("nmae"))
			if out["success"] != true {
				t.Errorf("list without compact refuses an unknown field: %v", out)
			}
		})
	}
}
