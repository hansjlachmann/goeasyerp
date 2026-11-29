package recref_test

import (
	"database/sql"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recref"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

const sqlite = database.DBTypeSQLite

// testDB: company tables of "alpha" (and "beta" when asked), the global Company and Language
// tables, and the companies' rows
func testDB(t *testing.T, companies ...string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", "file:"+strings.ReplaceAll(t.Name(), "/", "_")+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, tbl := range []interface {
		CreateTableWithDBType(database.Executor, string, database.DBType) error
	}{&gtables.Company{}, &gtables.Language{}, &gtables.User{}} {
		if err := tbl.CreateTableWithDBType(db, "", sqlite); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range append([]string{"alpha"}, companies...) {
		if err := tables.CreateCompanyTables(db, c, sqlite); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO "Company" (name, display_name) VALUES (?, ?)`, c, c); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func mustOpen(t *testing.T, db database.Executor, company string, tableID int) *recref.RecordRef {
	t.Helper()
	r, err := recref.Open(db, sqlite, company, tableID)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func setField(t *testing.T, r *recref.RecordRef, no int, value any) {
	t.Helper()
	if err := r.Field(no).SetValue(value); err != nil {
		t.Fatal(err)
	}
}

// RecordRef and FieldRef on a table with one key field (Vendor): insert, get by key and by
// RecordID, Validate running OnValidate, filters, FindSet/Next, Count, CalcField, Modify,
// Delete; SetValue refuses a value of another type
func TestRecordRefVendor(t *testing.T) {
	db := testDB(t)
	r := mustOpen(t, db, "alpha", gtables.VendorTableID)
	if r.Number() != 23 || r.Name() != gtables.VendorTableName || r.Caption() != "Vendor" {
		t.Fatalf("table: %d %q %q", r.Number(), r.Name(), r.Caption())
	}
	byName, err := recref.OpenByName(db, sqlite, "alpha", "Vendor")
	if err != nil || byName.Number() != 23 {
		t.Fatalf("OpenByName: %v", err)
	}
	if _, err := recref.Open(db, sqlite, "alpha", 999999); err == nil {
		t.Error("an unknown table opened")
	}
	if keys := r.KeyFields(); len(keys) != 1 || keys[0] != 1 {
		t.Fatalf("key fields %v", keys)
	}
	no, name, searchName := r.Field(1), r.FieldByName("name"), r.FieldByName("search_name")
	if no == nil || name == nil || searchName == nil || !no.IsKey() || name.IsKey() || name.Number() != 2 {
		t.Fatal("fields by number and name")
	}
	if name.Type() != ftables.FieldTypeText || name.Length() == 0 || name.Class() != recref.Normal || name.Caption() != "Name" {
		t.Errorf("name field: %s %d %s %q", name.Type(), name.Length(), name.Class(), name.Caption())
	}

	for i, vendor := range []string{"V1", "V2", "V3"} {
		r.Init()
		setField(t, r, 1, vendor)
		if err := r.FieldByName("name").Validate("Vendor " + string(rune('A'+i))); err != nil {
			t.Fatal(err)
		}
		if !r.Insert(false) {
			t.Fatalf("insert %s: %v", vendor, r.TriggerError())
		}
	}
	// Validate ran OnValidate_Name: the search name follows the name
	if !r.GetByKey("V2") || searchName.Value() != types.Code("VENDOR B") {
		t.Fatalf("Validate did not run OnValidate: search name %v", searchName.Value())
	}
	id, err := r.RecordID()
	if err != nil || id.String() != "23:V2" {
		t.Fatalf("RecordID %q %v", id, err)
	}
	other := mustOpen(t, db, "alpha", gtables.VendorTableID)
	if !other.Get(id) || other.Field(2).Value() != types.Text("Vendor B") {
		t.Fatal("Get by RecordID")
	}
	invoiceID, _ := recordid.Parse("38:2|1023")
	if other.Get(invoiceID) {
		t.Error("Get took another table's RecordID")
	}

	// filters, FindSet/Next, Count
	if err := r.SetRange(1, "V2", "V3"); err != nil {
		t.Fatal(err)
	}
	var seen []string
	for found := r.FindSet(); found; found = r.Next() {
		seen = append(seen, string(r.Field(1).Value().(types.Code)))
	}
	if strings.Join(seen, ",") != "V2,V3" || r.Count() != 2 {
		t.Errorf("SetRange V2..V3: %v, count %d", seen, r.Count())
	}
	r.Reset()
	if err := r.SetFilter(2, "*C"); err != nil {
		t.Fatal(err)
	}
	if !r.FindFirst() || r.Field(1).Value() != types.Code("V3") || r.Count() != 1 || r.IsEmpty() {
		t.Error("SetFilter *C")
	}
	r.Reset()
	if r.Count() != 3 {
		t.Error("Reset")
	}

	// CalcField: the balance from a vendor ledger entry
	entry := gtables.NewVendorLedgerEntry(ftables.DBSource(db, "alpha", sqlite))
	entry.Entry_no, entry.Vendor_no, entry.Amount_lcy = 1, "V2", types.MustDecimal("-125.50")
	if !entry.Insert(false) {
		t.Fatal(entry.TriggerError())
	}
	r.GetByKey("V2")
	balance := r.FieldByName("balance_lcy")
	if balance.Class() != recref.FlowField || balance.SetValue(types.MustDecimal("1")) == nil {
		t.Fatal("a FlowField took a value")
	}
	if err := balance.CalcField(); err != nil {
		t.Fatal(err)
	}
	if v, ok := balance.Value().(types.Decimal); !ok || v.String() != "125.5" {
		t.Errorf("balance %v", balance.Value())
	}
	dateFilter := r.FieldByName("date_filter")
	if dateFilter == nil || dateFilter.Class() != recref.FlowFilter || dateFilter.SetValue("2026-01-01..2026-12-31") != nil ||
		dateFilter.Value() != "2026-01-01..2026-12-31" {
		t.Error("FlowFilter field")
	}

	// SetValue: the wrong type is an error, nothing is set
	if err := name.SetValue(42); err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("an int into a text: %v", err)
	}
	if err := r.Field(1).SetValue(types.MustDecimal("1")); err == nil {
		t.Error("a decimal into a code")
	}
	if name.Value() != types.Text("Vendor B") {
		t.Error("a refused value changed the field")
	}

	// Modify and Delete
	setField(t, r, 2, "Renamed B")
	if !r.Modify(false) {
		t.Fatal(r.TriggerError())
	}
	if !other.GetByKey("V2") || other.Field(2).Value() != types.Text("Renamed B") {
		t.Error("Modify")
	}
	if !r.Delete(false) || other.GetByKey("V2") {
		t.Error("Delete")
	}

	// FieldCount and FieldIndex: every field, FlowFields and FlowFilters too, by number
	if r.FieldCount() < 50 || r.FieldIndex(1).Number() != 1 || r.FieldIndex(0) != nil || r.FieldIndex(r.FieldCount()+1) != nil {
		t.Fatalf("FieldCount %d", r.FieldCount())
	}
	last := 0
	for i := 1; i <= r.FieldCount(); i++ {
		f := r.FieldIndex(i)
		if f.Number() <= last {
			t.Fatalf("FieldIndex(%d) = %d after %d", i, f.Number(), last)
		}
		last = f.Number()
	}
	if r.FieldExists(99999) || r.Field(99999) != nil || r.FieldByName("nonsense") != nil {
		t.Error("an unknown field")
	}
	if rel := r.FieldByName("payment_terms_code").Relation(); rel != gtables.PaymentTermsTableID {
		t.Errorf("relation of payment_terms_code: %d", rel)
	}
	if name.Relation() != 0 {
		t.Error("relation of name")
	}
}

// RecordRef on a table with a composite key and an option key field (Purchase Header)
func TestRecordRefPurchaseHeader(t *testing.T) {
	db := testDB(t)
	r := mustOpen(t, db, "alpha", gtables.PurchaseHeaderTableID)
	if keys := r.KeyFields(); len(keys) != 2 || keys[0] != 1 || keys[1] != 3 {
		t.Fatalf("key fields %v", keys)
	}
	docType := r.Field(1)
	if members := docType.OptionMembers(); len(members) != 5 || members[2] != "Invoice" {
		t.Fatalf("options %v", members)
	}
	for _, doc := range []struct {
		typ any
		no  string
	}{{2, "1023"}, {"Invoice", "1024"}, {1, "1023"}} {
		r.Init()
		setField(t, r, 1, doc.typ)
		setField(t, r, 3, doc.no)
		if !r.Insert(false) {
			t.Fatalf("insert %v %s: %v", doc.typ, doc.no, r.TriggerError())
		}
	}
	if err := docType.SetValue(9); err == nil {
		t.Error("an option number out of range")
	}
	if err := docType.SetValue("Nonsense"); err == nil {
		t.Error("an unknown option")
	}
	if !r.GetByKey(2, "1023") {
		t.Fatal("GetByKey invoice 1023")
	}
	id, _ := r.RecordID()
	if id.String() != "38:2|1023" || id.Display("en-US") != "Purchase Header: Invoice, 1023" {
		t.Fatalf("RecordID %q %q", id, id.Display("en-US"))
	}
	other := mustOpen(t, db, "alpha", gtables.PurchaseHeaderTableID)
	if !other.Get(id) || other.Field(3).Value() != types.Code("1023") {
		t.Fatal("Get by RecordID")
	}
	order, _ := recordid.Parse("38:1|1023")
	if !other.Get(order) || other.Field(1).Value() != gtables.PurchaseHeaderDocument_type(1) {
		t.Fatal("the order with the same number")
	}
	if err := other.SetRange(1, 2); err != nil {
		t.Fatal(err)
	}
	if other.Count() != 2 {
		t.Errorf("invoices: %d", other.Count())
	}
}

// Every table can be opened as a RecordRef (the generated records have what it needs) and its
// key fits a RecordID field
func TestEveryTableOpens(t *testing.T) {
	for id := range gtables.NewRecords() {
		r, err := recref.Open(nil, sqlite, "alpha", id)
		if err != nil {
			t.Errorf("table %d: %v", id, err)
			continue
		}
		longest := len("2000000000:")
		for _, no := range r.KeyFields() {
			f := r.Field(no)
			switch f.Type() {
			case ftables.FieldTypeCode, ftables.FieldTypeText:
				longest += f.Length() + 1
			default:
				longest += 25
			}
		}
		if longest > recordid.MaxLength {
			t.Errorf("table %s: a key of up to %d characters does not fit a RecordID field", r.Name(), longest)
		}
		if got, ok := gtables.TableIDByName(r.Name()); !ok || got != id {
			t.Errorf("TableIDByName(%q) = %d", r.Name(), got)
		}
	}
}
