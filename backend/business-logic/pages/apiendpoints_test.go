package pages

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/pages"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Page 919 API Endpoints: the base URL starts as the browser's address; a table's number or
// name gives its addresses only, and the attachment addresses name it; a table that does not
// exist is refused; without a table every table is listed — a posted table without insert or
// delete, a setup table without key
func TestAPIEndpointsPage(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	open, err := pages.RunOpenPageFrom(apiEndpointsPageID, &gtables.APIEndpoint{}, map[string]string{"table": "23"}, "https://erp.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if open.Param("base_url") != "https://erp.example.com" || open.Param("table") != "23" {
		t.Errorf("open: %v", open.Params())
	}
	open, err = pages.RunOpenPageFrom(apiEndpointsPageID, &gtables.APIEndpoint{}, map[string]string{"base_url": "http://other:8080", "table": "999999"}, "https://erp.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if open.Param("base_url") != "http://other:8080" || open.Param("table") != "" {
		t.Errorf("typed base URL kept, unknown table refused: %v", open.Params())
	}

	load := func(params map[string]string) map[string]string {
		t.Helper()
		rec := &gtables.APIEndpoint{}
		if err := rec.InitTemporary(db, "demo", database.DBTypeSQLite); err != nil {
			t.Fatal(err)
		}
		if err := pages.RunFindRecords(apiEndpointsPageID, rec, params); err != nil {
			t.Fatal(err)
		}
		rows := map[string]string{}
		for found := rec.FindSet(); found; found = rec.Next() {
			rows[string(rec.Method)+" "+string(rec.Url)] = rec.Permission.String()
		}
		return rows
	}

	vendor := load(map[string]string{"base_url": "http://erp:8080/", "table": "Vendor"})
	for _, want := range []string{
		"GET http://erp:8080/api/tables/Vendor/list",
		"GET http://erp:8080/api/tables/Vendor/card/<key>",
		"POST http://erp:8080/api/tables/Vendor/insert",
		"PUT http://erp:8080/api/tables/Vendor/modify/<key>",
		"DELETE http://erp:8080/api/tables/Vendor/delete/<key>",
		"GET http://erp:8080/api/attachments?table=Vendor&key=<key>",
		"GET http://erp:8080/api/attachments?record_id=23:<key>",
		"POST http://erp:8080/api/attachments",
		"GET http://erp:8080/api/attachments/<entry_no>/download",
		"GET http://erp:8080/api/attachments/<entry_no>/preview",
		"DELETE http://erp:8080/api/attachments/<entry_no>",
	} {
		if _, ok := vendor[want]; !ok {
			t.Errorf("Vendor: missing %s (%v)", want, vendor)
		}
	}
	if len(vendor) != 11 {
		t.Errorf("Vendor: %d addresses, want 11: %v", len(vendor), vendor)
	}
	if vendor["DELETE http://erp:8080/api/tables/Vendor/delete/<key>"] != "Delete" {
		t.Errorf("delete permission: %v", vendor)
	}

	all := load(map[string]string{})
	if _, ok := all["GET /api/attachments?table=<table>&key=<key>"]; !ok {
		t.Error("all tables: the attachment address without a table is missing")
	}
	if _, ok := all["POST /api/tables/G_L_Entry/insert"]; ok {
		t.Error("a posted table is listed with insert")
	}
	if _, ok := all["GET /api/tables/General_Ledger_Setup/card"]; !ok {
		t.Error("a setup table's card without key is missing")
	}
	customers := 0
	for row := range all {
		if strings.Contains(row, "/api/tables/Customer/") {
			customers++
		}
	}
	if customers != 5 {
		t.Errorf("Customer: %d addresses, want 5", customers)
	}
}
