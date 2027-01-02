package reports_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// adjustments lists the item's adjustment entries: type, item ledger entry, posting and valuation
// date, expected and actual cost, and the value entry that caused it
func adjustments(src ftables.Source, item string) []string {
	var list []string
	e := gtables.NewValueEntry(src)
	e.SetRange("item_no", types.Code(item))
	e.SetRange("adjustment", true)
	for found := e.FindSet(); found; found = e.Next() {
		list = append(list, fmt.Sprintf("%s of %d on %s for %s: %s %s, caused by %d", e.Entry_type, e.Item_ledger_entry_no,
			e.Posting_date, e.Valuation_date, e.Expected_cost, e.Actual_cost, e.Caused_by_entry_no))
	}
	return list
}

func valueOn(t *testing.T, src ftables.Source, item string, date types.Date) string {
	t.Helper()
	e := gtables.NewValueEntry(src)
	e.SetRange("item_no", types.Code(item))
	e.SetFilter("posting_date", ".."+date.String())
	mustOK(t, e.CalcSums("expected_cost", "actual_cost"))
	return e.Expected_cost.Add(e.Actual_cost).Round(2).String() // SQLite adds decimals up as floats
}

// lastValueEntry is the number of the last value entry of an item ledger entry
func lastValueEntry(src ftables.Source, entryNo int) int {
	e := gtables.NewValueEntry(src)
	e.SetRange("item_ledger_entry_no", entryNo)
	e.FindLast()
	return e.Entry_no
}

func allowPostingFrom(t *testing.T, src ftables.Source, date types.Date) {
	t.Helper()
	setup := gtables.GetGeneralLedgerSetup(src)
	setup.Allow_posting_from = date
	mustOK(t, setup.ModifyOrError(false))
}

func wantLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// An adjustment has the date of the change it follows, or the first open date when that is closed;
// the value on an earlier date stays as it was, and the cost of a sale goes to its invoice
func TestAdjustCostValueEntries(t *testing.T) {
	src := costCompany(t)
	day := func(n int) types.Date { return types.NewDate(2026, 9, n) }
	purchase, sale := entryTypes.Purchase, entryTypes.Sale
	sold := func(t *testing.T, item string) (receipt, shipment int) {
		t.Helper()
		costingItem(t, src, item, costingMethod.FIFO)
		receipt = postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 10, unitCost: "100", date: day(1)})
		shipment = postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 4, invoiced: 4, unitCost: "100", date: day(5)})
		adjustCost(t, src)
		if got := adjustments(src, item); len(got) != 0 {
			t.Errorf("adjustments without a change: %v", got)
		}
		postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 10, unitCost: "150", of: receipt, date: day(20)})
		return receipt, shipment
	}

	t.Run("date of the change", func(t *testing.T) {
		receipt, shipment := sold(t, "ADJ1")
		cause := lastValueEntry(src, receipt)
		adjustCost(t, src)
		want := fmt.Sprintf("Direct Cost of %d on 2026-09-20 for 2026-09-05: 0 -200, caused by %d", shipment, cause)
		wantLines(t, adjustments(src, "ADJ1"), want)
		wantLines(t, []string{valueOn(t, src, "ADJ1", day(19)), valueOn(t, src, "ADJ1", day(20))}, "600", "900")
		adjustCost(t, src)
		wantLines(t, adjustments(src, "ADJ1"), want)
	})

	t.Run("first open date", func(t *testing.T) {
		_, shipment := sold(t, "ADJ2")
		allowPostingFrom(t, src, types.NewDate(2026, 10, 1))
		defer allowPostingFrom(t, src, types.Date{})
		adjustCost(t, src)
		got := adjustments(src, "ADJ2")
		if len(got) != 1 || !strings.HasPrefix(got[0], fmt.Sprintf("Direct Cost of %d on 2026-10-01 for 2026-09-05: 0 -200,", shipment)) {
			t.Errorf("adjustments %v", got)
		}
		wantLines(t, []string{valueOn(t, src, "ADJ2", day(30)), valueOn(t, src, "ADJ2", types.NewDate(2026, 10, 1))}, "1100", "900")
	})

	t.Run("shipped, invoiced in part", func(t *testing.T) {
		costingItem(t, src, "ADJ3", costingMethod.FIFO)
		receipt := postCosting(t, src, costingLine{item: "ADJ3", entryType: purchase, quantity: 4, unitCost: "100", date: day(1)})
		shipment := postCosting(t, src, costingLine{item: "ADJ3", entryType: sale, quantity: 4, unitCost: "100", date: day(2)})
		postCosting(t, src, costingLine{item: "ADJ3", entryType: sale, invoiced: 1, unitCost: "100", of: shipment, date: day(3)})
		postCosting(t, src, costingLine{item: "ADJ3", entryType: purchase, invoiced: 4, unitCost: "150", of: receipt, date: day(4)})
		cause := lastValueEntry(src, receipt)
		adjustCost(t, src)
		wantLines(t, adjustments(src, "ADJ3"),
			fmt.Sprintf("Direct Cost of %d on 2026-09-04 for 2026-09-02: 0 -50, caused by %d", shipment, cause),
			fmt.Sprintf("Direct Cost of %d on 2026-09-04 for 2026-09-02: -150 0, caused by %d", shipment, cause))
	})

	// 100.00 for 3 pieces: 33.33 each, and the cent that is left with the last one
	t.Run("rounding entry", func(t *testing.T) {
		costingItem(t, src, "ADJ4", costingMethod.FIFO)
		receipt := postCosting(t, src, costingLine{item: "ADJ4", entryType: purchase, quantity: 3, invoiced: 3, unitCost: "33.33333", date: day(1)})
		var last int
		for i := 0; i < 3; i++ {
			last = postCosting(t, src, costingLine{item: "ADJ4", entryType: sale, quantity: 1, invoiced: 1, unitCost: "33.33", date: day(2 + i)})
		}
		adjustCost(t, src)
		wantLines(t, adjustments(src, "ADJ4"),
			fmt.Sprintf("Rounding of %d on 2026-09-04 for 2026-09-04: 0 -0.01, caused by %d", last, lastValueEntry(src, receipt)))
		wantLines(t, []string{valueOn(t, src, "ADJ4", day(4))}, "0")
	})
}

// An entry that cannot be adjusted — the receipt it was applied to is gone — is named in the
// message, and the others are adjusted
func TestAdjustCostSkipsEntry(t *testing.T) {
	src := costCompany(t)
	var shipments []int
	for _, item := range []string{"SKIP1", "SKIP2"} {
		costingItem(t, src, item, costingMethod.FIFO)
		receipt := postCosting(t, src, costingLine{item: item, entryType: entryTypes.Purchase, quantity: 1, invoiced: 1, unitCost: "150"})
		shipments = append(shipments, postCosting(t, src, costingLine{item: item, entryType: entryTypes.Sale, quantity: 1, invoiced: 1, unitCost: "100"}))
		if item == "SKIP1" {
			entry := gtables.NewItemLedgerEntry(src)
			mustOK(t, entry.GetOrError(receipt))
			mustOK(t, entry.DeleteOrError(false))
		}
	}
	result, err := reports.Execute(reports.AdjustCostItemEntriesID, src.GetDB(), src.GetCompany(), src.GetDBType(), reports.RunOptions{})
	mustOK(t, err)
	if !strings.Contains(result.Message, "1 item ledger entries were not adjusted") || !strings.Contains(result.Message, fmt.Sprintf("Entry %d, item SKIP1", shipments[0])) {
		t.Errorf("message %q", result.Message)
	}
	for i, want := range []string{"-100", "-150"} {
		entry := gtables.NewItemLedgerEntry(src)
		mustOK(t, entry.GetOrError(shipments[i]))
		if !entry.Adjusted_cost_qty.Equal(amount(want)) || entry.Cost_is_adjusted != (i == 1) {
			t.Errorf("shipment %d: cost %s, adjusted %v, want %s", i+1, entry.Adjusted_cost_qty, entry.Cost_is_adjusted, want)
		}
	}
}
