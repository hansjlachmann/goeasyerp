package tables

import (
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The value of an item on a date is the sum of its value entries up to that date: a purchase
// invoiced at another price in January, and the sale's adjustment it causes, leave the value of
// 31 December as it was
func TestValueEntryValueOnDate(t *testing.T) {
	db := newTestDB(t)
	createTables(t, db, &gtables.ValueEntry{})
	src := ftables.DBSource(db, "c1", database.DBTypeSQLite)
	day := types.NewDate
	insert := func(no, itemLedgEntryNo int, date, valuationDate types.Date, location, expected, actual string, adjustment bool) {
		t.Helper()
		e := gtables.NewValueEntry(src)
		e.InitRecord()
		e.Entry_no, e.Item_ledger_entry_no, e.Item_no, e.Location_code = no, itemLedgEntryNo, "1000", types.Code(location)
		e.Inventory_posting_group = "RESALE"
		e.Posting_date, e.Valuation_date, e.Adjustment = date, valuationDate, adjustment
		e.Expected_cost, e.Actual_cost = types.MustDecimal(expected), types.MustDecimal(actual)
		must(t, e.InsertOrError(false))
	}
	value := func(filter func(e *gtables.ValueEntry)) string {
		t.Helper()
		e := gtables.NewValueEntry(src)
		filter(e)
		must(t, e.CalcSums("expected_cost", "actual_cost"))
		return e.Expected_cost.Add(e.Actual_cost).String()
	}
	upTo := func(date types.Date) func(*gtables.ValueEntry) {
		return func(e *gtables.ValueEntry) {
			e.SetCurrentKey("item_no", "variant_code", "location_code", "posting_date")
			e.SetRange("item_no", types.Code("1000"))
			e.SetFilter("posting_date", ".."+date.String())
		}
	}
	yearEnd := day(2026, 12, 31)

	insert(1, 11, day(2026, 12, 20), day(2026, 12, 20), "MAIN", "1000", "0", false) // 10 received at 100
	insert(2, 12, day(2026, 12, 28), day(2026, 12, 28), "MAIN", "0", "-400", false) // 4 sold
	if got := value(upTo(yearEnd)); got != "600" {
		t.Fatalf("value on 31 December %s, want 600", got)
	}
	insert(3, 11, day(2027, 1, 10), day(2026, 12, 20), "MAIN", "-1000", "1500", false) // invoiced at 150
	insert(4, 12, day(2027, 1, 10), day(2026, 12, 28), "MAIN", "0", "-200", true)      // the sale follows
	insert(5, 13, day(2027, 1, 12), day(2027, 1, 12), "SOUTH", "0", "50", false)

	for _, c := range []struct {
		name, want string
		filter     func(*gtables.ValueEntry)
	}{
		{"31 December", "600", upTo(yearEnd)},
		{"10 January", "900", upTo(day(2027, 1, 10))},
		{"all locations", "950", upTo(day(2027, 1, 31))},
		{"one location", "900", func(e *gtables.ValueEntry) {
			upTo(day(2027, 1, 31))(e)
			e.SetRange("location_code", types.Code("MAIN"))
		}},
		{"the posting group on 31 December", "600", func(e *gtables.ValueEntry) {
			e.SetCurrentKey("inventory_posting_group", "posting_date")
			e.SetRange("inventory_posting_group", types.Code("RESALE"))
			e.SetFilter("posting_date", ".."+yearEnd.String())
		}},
		{"the sale", "-600", func(e *gtables.ValueEntry) {
			e.SetCurrentKey("item_ledger_entry_no", "entry_type")
			e.SetRange("item_ledger_entry_no", 12)
		}},
	} {
		if got := value(c.filter); got != c.want {
			t.Errorf("value of %s %s, want %s", c.name, got, c.want)
		}
	}
}

// The value entries of a deleted item stay, without its number, as its item ledger entries do
func TestValueEntryItemDeleted(t *testing.T) {
	db := newTestDB(t)
	createTables(t, db, &gtables.Item{}, &gtables.ItemLedgerEntry{}, &gtables.ValueEntry{}, &gtables.AccountingPeriod{})
	src := ftables.DBSource(db, "c1", database.DBTypeSQLite)
	for i, no := range []types.Code{"OLD", "OTHER"} {
		e := gtables.NewValueEntry(src)
		e.InitRecord()
		e.Entry_no, e.Item_no, e.Actual_cost = i+1, no, types.MustDecimal("10")
		must(t, e.InsertOrError(false))
	}
	item := gtables.NewItem(src)
	item.InitRecord()
	item.No = "OLD"
	must(t, moveItemEntries(item))
	e := gtables.NewValueEntry(src)
	must(t, e.GetOrError(1))
	if e.Item_no != "" || !e.Actual_cost.Equal(types.MustDecimal("10")) {
		t.Errorf("value entry of the deleted item: item %q, cost %s", e.Item_no, e.Actual_cost)
	}
	must(t, e.GetOrError(2))
	if e.Item_no != "OTHER" {
		t.Errorf("value entry of another item: item %q", e.Item_no)
	}
}
