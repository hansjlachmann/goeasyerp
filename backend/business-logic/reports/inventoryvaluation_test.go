package reports_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/valueentries"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// itemValueOn is the value of an item in all places together
func itemValueOn(src ftables.Source, item string, date types.Date) valueentries.Value {
	var value valueentries.Value
	for _, place := range valueentries.ValueOnDate(src, types.Code(item), "", date) {
		value = value.Add(place.Value)
	}
	return value
}

func deleteValueEntries(t *testing.T, src ftables.Source, item string) {
	t.Helper()
	valueEntry := gtables.NewValueEntry(src)
	valueEntry.SetRange("item_no", types.Code(item))
	for found := valueEntry.FindSetBuffered(); found; found = valueEntry.Next() {
		old := gtables.NewValueEntry(src)
		old.Copy(valueEntry)
		mustOK(t, old.DeleteOrError(false))
	}
}

func october(day int) types.Date { return types.NewDate(2026, 10, day) }

// valuesOn: the quantity, actual and expected cost on each of the days
func valuesOn(src ftables.Source, item string, days ...int) string {
	var texts []string
	for _, day := range days {
		v := itemValueOn(src, item, october(day))
		texts = append(texts, fmt.Sprintf("%d: %s %s %s", day, v.Quantity, v.Actual, v.Expected))
	}
	return strings.Join(texts, ", ")
}

// The value on a date is what was posted up to it: a later invoice, sale or adjustment does not
// change it
func TestInventoryValueOnDate(t *testing.T) {
	src := costCompany(t)
	expect := func(item, want string, days ...int) {
		t.Helper()
		if got := valuesOn(src, item, days...); got != want {
			t.Errorf("%s: %s, want %s", item, got, want)
		}
	}

	t.Run("received, sold, invoiced higher, adjusted", func(t *testing.T) {
		costingItem(t, src, "VALUE1", costingMethod.FIFO)
		receipt := postCosting(t, src, costingLine{item: "VALUE1", entryType: entryTypes.Purchase, quantity: 2, unitCost: "100", date: october(1)})
		postCosting(t, src, costingLine{item: "VALUE1", entryType: entryTypes.Sale, quantity: 1, invoiced: 1, date: october(3)})
		earlier := "1: 2 0 200, 2: 2 0 200, 3: 1 -100 200, 9: 1 -100 200"
		expect("VALUE1", earlier, 1, 2, 3, 9)
		postCosting(t, src, costingLine{item: "VALUE1", entryType: entryTypes.Purchase, invoiced: 2, unitCost: "150", of: receipt, date: october(10)})
		adjustCost(t, src)
		expect("VALUE1", earlier+", 10: 1 150 0", 1, 2, 3, 9, 10)
		postCosting(t, src, costingLine{item: "VALUE1", entryType: entryTypes.Sale, quantity: 1, invoiced: 1, date: october(20)})
		adjustCost(t, src)
		expect("VALUE1", earlier+", 10: 1 150 0, 20: 0 0 0", 1, 2, 3, 9, 10, 20)
	})

	t.Run("below zero", func(t *testing.T) {
		costingItem(t, src, "VALUE2", costingMethod.FIFO)
		postCosting(t, src, costingLine{item: "VALUE2", entryType: entryTypes.Sale, quantity: 2, date: october(5)})
		expect("VALUE2", "4: 0 0 0, 5: -2 0 -200", 4, 5)
		postCosting(t, src, costingLine{item: "VALUE2", entryType: entryTypes.Purchase, quantity: 3, invoiced: 3, unitCost: "120", date: october(8)})
		adjustCost(t, src)
		expect("VALUE2", "5: -2 0 -200, 8: 1 360 -240", 5, 8)
	})

	t.Run("by location", func(t *testing.T) {
		second := secondLocation(t, src)
		costingItem(t, src, "VALUE3", costingMethod.FIFO)
		postCosting(t, src, costingLine{item: "VALUE3", entryType: entryTypes.Purchase, quantity: 5, invoiced: 5, unitCost: "10", date: october(1)})
		postCosting(t, src, costingLine{item: "VALUE3", entryType: entryTypes.Transfer, quantity: 2, invoiced: 2, newLocation: second, date: october(4)})
		places := func(filter string, day int) string {
			var texts []string
			for _, p := range valueentries.ValueOnDate(src, "VALUE3", filter, october(day)) {
				texts = append(texts, fmt.Sprintf("%s %s %s", p.Location, p.Quantity, p.Total()))
			}
			return strings.Join(texts, ", ")
		}
		for _, c := range []struct {
			filter string
			day    int
			want   []string
		}{
			{"", 3, []string{"MAIN 5 50"}},
			{"", 4, []string{"MAIN 3 30", second + " 2 20"}},
			{second, 4, []string{second + " 2 20"}},
			{second, 3, nil},
			{"<>" + second, 4, []string{"MAIN 3 30"}},
		} {
			got := places(c.filter, c.day)
			if len(got) != len(strings.Join(c.want, ", ")) {
				t.Errorf("filter %q on the %d.: %s, want %v", c.filter, c.day, got, c.want)
			}
			for _, want := range c.want {
				if !strings.Contains(got, want) {
					t.Errorf("filter %q on the %d.: %s, want %v", c.filter, c.day, got, c.want)
				}
			}
		}
	})
}

// Receipts and shipments from before there were value entries have the value of their cost fields,
// what is posted of them afterwards the value of its value entries
func TestInventoryValueOfEarlierEntries(t *testing.T) {
	src := costCompany(t)
	expect := func(item, want string, days ...int) {
		t.Helper()
		if got := valuesOn(src, item, days...); got != want {
			t.Errorf("%s: %s, want %s", item, got, want)
		}
	}
	costingItem(t, src, "EARLY", costingMethod.FIFO)
	receipt := postCosting(t, src, costingLine{item: "EARLY", entryType: entryTypes.Purchase, quantity: 4, unitCost: "100", date: october(1)})
	postCosting(t, src, costingLine{item: "EARLY", entryType: entryTypes.Purchase, invoiced: 1, unitCost: "110", of: receipt, date: october(5)})
	postCosting(t, src, costingLine{item: "EARLY", entryType: entryTypes.Sale, quantity: 1, invoiced: 1, date: october(6)})
	runReport(t, src, reports.AdjustCostItemEntriesID, nil)
	want := valuesOn(src, "EARLY", 5, 6)
	deleteValueEntries(t, src, "EARLY") // as if it was all posted before the update
	expect("EARLY", want, 5, 6)
	expect("EARLY", "1: 4 0 410", 1) // the cost it has now: that of then is not known

	// the rest is invoiced afterwards: with a value entry, the receipt has none
	postCostingEntry(t, src, costingLine{item: "EARLY", entryType: entryTypes.Purchase, invoiced: 3, unitCost: "130", of: receipt, date: october(12)})
	runReport(t, src, reports.AdjustCostItemEntriesID, nil)
	total := totalsOf(src, "EARLY")
	got := itemValueOn(src, "EARLY", october(31))
	if !got.Quantity.Equal(amount("3")) || !got.Actual.Equal(total.invoiced) || !got.Expected.IsZero() {
		t.Errorf("after the last invoice: %+v, want %+v", got, total)
	}
	before := itemValueOn(src, "EARLY", october(6))
	if !before.Quantity.Equal(amount("3")) || !before.Expected.Equal(amount("390")) {
		t.Errorf("before the last invoice: %+v, want the 3 not invoiced at 130", before)
	}
}

// Report 1001 prints the value on its date, per location when there are more
func TestInventoryValuation(t *testing.T) {
	src := costCompany(t)
	second := secondLocation(t, src)
	costingItem(t, src, "PRINT1", costingMethod.FIFO)
	postCosting(t, src, costingLine{item: "PRINT1", entryType: entryTypes.Purchase, quantity: 7, invoiced: 7, unitCost: "111", date: october(1)})
	postCosting(t, src, costingLine{item: "PRINT1", entryType: entryTypes.Transfer, quantity: 2, invoiced: 2, newLocation: second, date: october(4)})
	costingItem(t, src, "PRINT2", costingMethod.FIFO)
	postCosting(t, src, costingLine{item: "PRINT2", entryType: entryTypes.Sale, quantity: 3, unitCost: "113", date: october(4)})

	print := func(day int) string {
		return runList(t, src, reports.InventoryValuationID, map[string]string{"as_of_date": october(day).String()})
	}
	first := print(1)
	if !strings.Contains(first, "|777.00|") || strings.Contains(first, "|555.00|") || strings.Contains(first, "PRINT2") {
		t.Errorf("on the 1st: %.1500s", first)
	}
	fourth := print(4)
	for _, want := range []string{"|777.00|", "|555.00|", "|222.00|", "PRINT2", "|-339.00|"} {
		if !strings.Contains(fourth, want) {
			t.Errorf("on the 4th no %s: %.1500s", want, fourth)
		}
	}
	// the total is the value of all items
	var total valueentries.Value
	for _, item := range itemNumbers(src) {
		total = total.Add(itemValueOn(src, item, october(4)))
	}
	if !strings.HasSuffix(strings.TrimRight(fourth, "|"), "|"+amountText(total.Total())) {
		t.Errorf("no total %s", amountText(total.Total()))
	}
}
