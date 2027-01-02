package reports_test

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/bomjnl"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/itemjnl"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The costing scenarios of issue #440: what an item's entries must cost once everything is
// invoiced and Adjust Cost has run. A scenario that is still wrong names its finding (known): it
// is skipped while it fails and reported as soon as it passes, so that the mark is taken away
// with the fix.

var (
	costingMethod = gtables.Item_Costing_method
	entryTypes    = gtables.ItemJournalLine_Entry_type
)

func amount(s string) types.Decimal { return types.MustDecimal(s) }
func pieces(n int) types.Decimal    { return types.NewDecimalFromInt(int64(n)) }

// costingItem inserts a copy of T1 with the unit cost 100
func costingItem(t *testing.T, src ftables.Source, no string, method gtables.ItemCosting_method) {
	t.Helper()
	t1 := gtables.NewItem(src)
	mustOK(t, t1.GetOrError(types.Code("T1")))
	item := gtables.NewItem(src)
	item.TransferFields(t1)
	item.No, item.Costing_method = types.Code(no), method
	item.Unit_cost, item.Average_cost, item.Last_direct_cost = amount("100"), amount("100"), amount("100")
	mustOK(t, item.InsertOrError(false))
	uom := gtables.NewItemUnitOfMeasure(src)
	uom.Item_no, uom.Code, uom.Qty_per_unit_of_measure = item.No, item.Base_unit_of_measure, pieces(1)
	mustOK(t, uom.InsertOrError(false))
}

// costingLine is an item journal line as document posting makes it: quantity without invoiced is
// a receipt or shipment, invoiced without quantity the invoice of the entry of
type costingLine struct {
	item        string
	entryType   gtables.ItemJournalLineEntry_type
	quantity    int
	invoiced    int
	unitCost    string // "" = the item's unit cost, as a sales line gets it
	of          int
	returnOf    int    // the sale a return takes back
	location    string // "" = MAIN
	newLocation string
	date        types.Date // zero = 2026-10-05
}

// postCosting posts the line in a transaction and returns the number of its last entry
func postCosting(t *testing.T, src ftables.Source, l costingLine) int {
	t.Helper()
	no := postCostingEntry(t, src, l)
	checkValueEntries(t, src, l.item, false)
	return no
}

// postCostingEntry is postCosting without the check of the item's value entries
func postCostingEntry(t *testing.T, src ftables.Source, l costingLine) int {
	t.Helper()
	tx, err := ftables.BeginTransaction(src.GetDB())
	mustOK(t, err)
	txSrc := ftables.DBSource(tx, src.GetCompany(), src.GetDBType())
	item := gtables.NewItem(txSrc)
	mustOK(t, item.GetOrError(types.Code(l.item)))
	line := gtables.NewItemJournalLine(txSrc)
	line.InitRecord()
	line.Source_code, line.Document_no = "ITEMJNL", "COSTING"
	line.Posting_date = l.date
	if line.Posting_date.IsZero() {
		line.Posting_date = types.NewDate(2026, 10, 5)
	}
	line.Entry_type, line.Item_no = l.entryType, item.No
	line.Location_code, line.New_location_code = "MAIN", types.Code(l.newLocation)
	if l.location != "" {
		line.Location_code = types.Code(l.location)
	}
	line.Inventory_posting_group, line.Gen_prod_posting_group = item.Inventory_posting_group, item.Gen_prod_posting_group
	if l.entryType == entryTypes.Purchase || l.entryType == entryTypes.Sale {
		setup := gtables.NewGeneralPostingSetup(txSrc)
		setup.SetRange("gen_prod_posting_group", item.Gen_prod_posting_group)
		setup.SetFilter("gen_bus_posting_group", "<>''")
		if setup.FindFirst() {
			line.Gen_bus_posting_group = setup.Gen_bus_posting_group
		}
	}
	line.Unit_of_measure_code, line.Qty_per_unit_of_measure = item.Base_unit_of_measure, pieces(1)
	line.Quantity, line.Quantity_base = pieces(l.quantity), pieces(l.quantity)
	line.Invoiced_quantity, line.Invoiced_qty_base = pieces(l.invoiced), pieces(l.invoiced)
	line.Item_shpt_entry_no, line.Applies_from_entry_no = l.of, l.returnOf
	if l.entryType != entryTypes.Transfer {
		line.Unit_cost = item.Unit_cost
		if l.unitCost != "" {
			line.Unit_cost = amount(l.unitCost)
		}
		line.Unit_amount = line.Unit_cost
		line.Amount = line.Unit_cost.Mul(line.Invoiced_quantity).Round(2)
	}
	err = itemjnl.NewItemJnlPostLine(txSrc).Run(line)
	if err != nil {
		_ = ftables.Rollback(tx)
		t.Fatalf("%+v: %v", l, err)
	}
	entry := gtables.NewItemLedgerEntry(txSrc)
	entry.FindLast()
	no := entry.Entry_no
	mustOK(t, ftables.Commit(tx))
	return no
}

// assembleCosting posts a BOM journal line: quantity of the parent, one component piece each
func assembleCosting(t *testing.T, src ftables.Source, parent, component string, quantity int) {
	t.Helper()
	item := gtables.NewItem(src)
	mustOK(t, item.GetOrError(types.Code(component)))
	bomComponent := gtables.NewBOMComponent(src)
	bomComponent.InitRecord()
	bomComponent.Parent_item_no, bomComponent.Line_no = types.Code(parent), 10000
	bomComponent.Type, bomComponent.No, bomComponent.Quantity_per = gtables.BOMComponent_Type.Item, item.No, pieces(1)
	bomComponent.Unit_of_measure_code = item.Base_unit_of_measure
	mustOK(t, bomComponent.InsertOrError(false))
	tx, err := ftables.BeginTransaction(src.GetDB())
	mustOK(t, err)
	txSrc := ftables.DBSource(tx, src.GetCompany(), src.GetDBType())
	line := gtables.NewBOMJournalLine(txSrc)
	line.InitRecord()
	line.Journal_template_name, line.Journal_batch_name, line.Line_no = "BOM", "DEFAULT", 10000
	mustOK(t, tables.SetUpNewBOMJnlLine(line, gtables.NewBOMJournalLine(txSrc)))
	mustOK(t, line.Validate("posting_date", types.NewDate(2026, 10, 5)))
	mustOK(t, line.Validate("item_no", types.Code(parent)))
	mustOK(t, line.Validate("location_code", types.Code("MAIN")))
	mustOK(t, line.Validate("quantity", pieces(quantity)))
	line.Document_no = "COSTING"
	err = bomjnl.NewBOMJnlPostLine(txSrc).Run(line)
	if err != nil {
		_ = ftables.Rollback(tx)
		t.Fatal(err)
	}
	mustOK(t, ftables.Commit(tx))
	checkValueEntries(t, src, parent, false)
	checkValueEntries(t, src, component, false)
}

// movementCost is the cost of an entry with a quantity and its invoices: by its value entries
// less by the cost fields of the item ledger entries
type movementCost struct{ actual, posted, addCurrActual, addCurrPosted types.Decimal }

func (c movementCost) equal(other movementCost) bool {
	return c.actual.Equal(other.actual) && c.posted.Equal(other.posted) &&
		c.addCurrActual.Equal(other.addCurrActual) && c.addCurrPosted.Equal(other.addCurrPosted)
}

func valueEntriesLessCosts(src ftables.Source, item string) map[int]movementCost {
	costs := map[int]movementCost{}
	valueEntry := gtables.NewValueEntry(src)
	valueEntry.SetRange("item_no", types.Code(item))
	for found := valueEntry.FindSet(); found; found = valueEntry.Next() {
		c := costs[valueEntry.Item_ledger_entry_no]
		c.actual = c.actual.Add(valueEntry.Actual_cost)
		c.posted = c.posted.Add(valueEntry.Cost_posted_to_gl)
		c.addCurrActual = c.addCurrActual.Add(valueEntry.Add_curr_actual_cost)
		c.addCurrPosted = c.addCurrPosted.Add(valueEntry.Add_curr_cost_posted_to_gl)
		costs[valueEntry.Item_ledger_entry_no] = c
	}
	for _, entry := range costingEntries(src, item) {
		no := entry.Entry_no
		if entry.Quantity.IsZero() {
			no = entry.Closed_by_entry_no
		}
		c := costs[no]
		c.actual = c.actual.Sub(entry.Adjusted_cost_invoiced_qty)
		c.posted = c.posted.Sub(entry.Cost_posted_to_gl)
		c.addCurrActual = c.addCurrActual.Sub(entry.Add_curr_adj_cost_inv_qty)
		c.addCurrPosted = c.addCurrPosted.Sub(entry.Add_curr_cost_posted_to_gl)
		costs[no] = c
	}
	return costs
}

// checkValueEntries compares the item's value entries with the cost fields of its item ledger
// entries: the actual cost of each movement and what is posted of it, no expected cost left when all
// is invoiced, and else that of the quantity not invoiced. After Adjust Cost (adjusted) a shipment's
// expected and actual cost together are its adjusted cost
func checkValueEntries(t *testing.T, src ftables.Source, item string, adjusted bool) {
	t.Helper()
	for no, difference := range valueEntriesLessCosts(src, item) {
		if !difference.equal(movementCost{}) {
			t.Errorf("%s entry %d: value entries less costs %+v", item, no, difference)
		}
	}
	type sum struct {
		expected, actual, invoiced types.Decimal
		count                      int
		expectedAdjusted           bool
	}
	sums := map[int]sum{}
	valueEntry := gtables.NewValueEntry(src)
	valueEntry.SetRange("item_no", types.Code(item))
	for found := valueEntry.FindSet(); found; found = valueEntry.Next() {
		s := sums[valueEntry.Item_ledger_entry_no]
		s.expected = s.expected.Add(valueEntry.Expected_cost)
		s.actual = s.actual.Add(valueEntry.Actual_cost)
		s.invoiced = s.invoiced.Add(valueEntry.Invoiced_quantity)
		s.count++
		s.expectedAdjusted = s.expectedAdjusted || valueEntry.Adjustment && !valueEntry.Expected_cost.IsZero()
		sums[valueEntry.Item_ledger_entry_no] = s
	}
	for _, entry := range costingEntries(src, item) {
		if entry.Quantity.IsZero() {
			continue
		}
		s := sums[entry.Entry_no]
		notInvoiced := entry.Quantity.Sub(s.invoiced)
		difference := s.expected.Sub(entry.Unit_cost.Mul(notInvoiced)).Abs()
		if s.count == 0 || notInvoiced.IsZero() && !s.expected.IsZero() ||
			!s.expectedAdjusted && difference.GreaterThan(amount("0.01").Mul(pieces(s.count))) && !(adjusted && entry.Quantity.IsNegative()) {
			t.Errorf("%s entry %d: %d value entries, expected cost %s for %s not invoiced at %s", item, entry.Entry_no, s.count, s.expected, notInvoiced, entry.Unit_cost)
		}
		if adjusted && entry.Quantity.IsNegative() && !notInvoiced.IsZero() && !s.expected.Add(s.actual).Equal(entry.Adjusted_cost_qty) {
			t.Errorf("%s entry %d: expected %s and actual cost %s, adjusted cost %s", item, entry.Entry_no, s.expected, s.actual, entry.Adjusted_cost_qty)
		}
	}
}

func itemNumbers(src ftables.Source) []string { // read first: the company has one database connection
	var items []string
	item := gtables.NewItem(src)
	for found := item.FindSet(); found; found = item.Next() {
		items = append(items, item.No.String())
	}
	return items
}

func costingEntries(src ftables.Source, item string) []*gtables.ItemLedgerEntry {
	var entries []*gtables.ItemLedgerEntry
	rec := gtables.NewItemLedgerEntry(src)
	rec.SetRange("item_no", types.Code(item))
	for found := rec.FindSet(); found; found = rec.Next() {
		entry := gtables.NewItemLedgerEntry(src)
		entry.Copy(rec)
		entries = append(entries, entry)
	}
	return entries
}

// costingTotals: the item's quantity, its value, the value of what is invoiced, the cost of its
// sales (positive) and the entries that are not adjusted
type costingTotals struct {
	quantity, value, invoiced, sales types.Decimal
	notAdjusted                      int
}

func totalsOf(src ftables.Source, item string) costingTotals {
	var sum costingTotals
	for _, entry := range costingEntries(src, item) {
		sum.quantity = sum.quantity.Add(entry.Quantity)
		sum.value = sum.value.Add(entry.Adjusted_cost_qty)
		sum.invoiced = sum.invoiced.Add(entry.Adjusted_cost_invoiced_qty)
		if entry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Sale {
			sum.sales = sum.sales.Sub(entry.Adjusted_cost_qty)
		}
		if !entry.Quantity.IsZero() && !entry.Cost_is_adjusted {
			sum.notAdjusted++
		}
	}
	return sum
}

// costingWant: the item's value on inventory and the cost of its sales; all entries adjusted
type costingWant struct {
	item, value, sales string
	unitCost           string // "" = not checked
}

func (w costingWant) differences(src ftables.Source) []string {
	var found []string
	check := func(name string, got types.Decimal, want string) {
		if !got.Equal(amount(want)) {
			found = append(found, fmt.Sprintf("%s: %s %s, want %s", w.item, name, got, want))
		}
	}
	got := totalsOf(src, w.item)
	check("value", got.value, w.value)
	check("invoiced value", got.invoiced, w.value)
	check("cost of sales", got.sales, w.sales)
	if got.notAdjusted > 0 {
		found = append(found, fmt.Sprintf("%s: %d entries not adjusted", w.item, got.notAdjusted))
	}
	if w.unitCost != "" {
		item := gtables.NewItem(src)
		item.Get(types.Code(w.item))
		check("unit cost", item.Unit_cost, w.unitCost)
	}
	return found
}

// checkCosting reports the differences, or skips them when they are a known finding
func checkCosting(t *testing.T, known string, differences []string) {
	t.Helper()
	switch {
	case known == "" && len(differences) > 0:
		t.Error(strings.Join(differences, "\n"))
	case known != "" && len(differences) == 0:
		t.Errorf("%s is fixed: take the mark away", known)
	case known != "":
		t.Skipf("known, %s:\n%s", known, strings.Join(differences, "\n"))
	}
}

func adjustCost(t *testing.T, src ftables.Source) {
	t.Helper()
	runReport(t, src, reports.AdjustCostItemEntriesID, nil)
	for _, item := range itemNumbers(src) {
		checkValueEntries(t, src, item, true)
	}
}

// secondLocation: a location of the demo data other than MAIN
func secondLocation(t *testing.T, src ftables.Source) string {
	t.Helper()
	location := gtables.NewLocation(src)
	location.SetFilter("code", "<>MAIN")
	if !location.FindFirst() {
		t.Fatal("no second location")
	}
	return location.Code.String()
}

// The demo company's postings — journals, and its sales and purchase documents — have value entries
// that add up to the cost of every item ledger entry
func TestDemoValueEntries(t *testing.T) {
	src := costCompany(t)
	if gtables.NewValueEntry(src).Count() == 0 {
		t.Fatal("no value entries")
	}
	for _, item := range itemNumbers(src) {
		checkValueEntries(t, src, item, false)
	}
}

func TestItemCosting(t *testing.T) {
	src := costCompany(t)
	location2 := secondLocation(t, src)
	purchase, sale := entryTypes.Purchase, entryTypes.Sale
	scenarios := []struct {
		name   string
		known  string
		method gtables.ItemCosting_method
		post   func(t *testing.T, item string)
		want   costingWant
	}{
		{name: "shipped first, the purchase invoiced last", post: func(t *testing.T, item string) {
			receipt := postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 10, unitCost: "100"})
			shipment := postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 4})
			adjustCost(t, src)
			postCosting(t, src, costingLine{item: item, entryType: sale, invoiced: 4, of: shipment})
			adjustCost(t, src)
			postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 10, unitCost: "150", of: receipt})
			adjustCost(t, src)
		}, want: costingWant{value: "900", sales: "600"}},
		{name: "negative stock", post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 4, invoiced: 4})
			adjustCost(t, src)
			receipt := postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 4, unitCost: "130"})
			adjustCost(t, src)
			postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 4, unitCost: "170", of: receipt})
			adjustCost(t, src)
		}, want: costingWant{value: "0", sales: "680"}},
		{name: "transferred before the purchase invoice", post: func(t *testing.T, item string) {
			receipt := postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 3, unitCost: "100"})
			postCosting(t, src, costingLine{item: item, entryType: entryTypes.Transfer, quantity: 3, invoiced: 3, newLocation: location2})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 3, invoiced: 3, location: location2})
			adjustCost(t, src)
			postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 3, unitCost: "150", of: receipt})
			adjustCost(t, src)
		}, want: costingWant{value: "0", sales: "450"}},
		{name: "purchase return", post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 2, invoiced: 2, unitCost: "100"})
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 2, invoiced: 2, unitCost: "150"})
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: -2, invoiced: -2, unitCost: "150"})
			adjustCost(t, src)
		}, want: costingWant{value: "300", sales: "0"}},
		{name: "Average, sold before the purchase invoice", method: costingMethod.Average, post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 5, invoiced: 5, unitCost: "100"})
			receipt := postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 5, unitCost: "100"})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 8, invoiced: 8})
			postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 5, unitCost: "160", of: receipt})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 2, invoiced: 2})
			adjustCost(t, src)
		}, want: costingWant{value: "0", sales: "1300"}},

		{name: "sales return", post: func(t *testing.T, item string) {
			receipt := postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, unitCost: "100"})
			sold := postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 1, invoiced: 1})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: -1, invoiced: -1, returnOf: sold})
			postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 1, unitCost: "150", of: receipt})
			adjustCost(t, src)
		}, want: costingWant{value: "150", sales: "0"}},
		{name: "returned one by one, and sold again", post: func(t *testing.T, item string) {
			receipt := postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 3, unitCost: "50"})
			sold := postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 3, invoiced: 3})
			for i := 0; i < 3; i++ {
				postCosting(t, src, costingLine{item: item, entryType: sale, quantity: -1, invoiced: -1, returnOf: sold})
			}
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 2, invoiced: 2})
			postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 3, unitCost: "33.33333", of: receipt})
			adjustCost(t, src)
		}, want: costingWant{value: "33.34", sales: "66.66"}},
		{name: "sold below zero and returned before the purchase", post: func(t *testing.T, item string) {
			sold := postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 2, invoiced: 2, unitCost: "100"})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: -1, invoiced: -1, returnOf: sold})
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 3, invoiced: 3, unitCost: "150"})
			adjustCost(t, src)
		}, want: costingWant{value: "300", sales: "150"}},
		{name: "sold below zero from its own return, by way of a transfer", post: func(t *testing.T, item string) {
			sold := postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 3, invoiced: 3, unitCost: "100"})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: -2, invoiced: -2, returnOf: sold, location: location2})
			postCosting(t, src, costingLine{item: item, entryType: entryTypes.Transfer, quantity: 2, invoiced: 2, location: location2, newLocation: "MAIN"})
			receipt := postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, unitCost: "100"})
			adjustCost(t, src)
			if sum := totalsOf(src, item); sum.notAdjusted == 0 {
				t.Error("final before the purchase is invoiced")
			}
			postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 1, unitCost: "150", of: receipt})
			adjustCost(t, src)
			if sum := totalsOf(src, item); sum.notAdjusted != 0 {
				t.Errorf("%d entries not adjusted", sum.notAdjusted)
			}
		}, want: costingWant{value: "0", sales: "150"}},
		{name: "a return without its sale has the item's unit cost", post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, invoiced: 1, unitCost: "150"})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 1, invoiced: 1})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: -1, invoiced: -1, unitCost: "120"})
			adjustCost(t, src)
		}, want: costingWant{value: "120", sales: "30"}},
		{name: "3 pieces for 100.00 sold one by one", post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 3, invoiced: 3, unitCost: "33.33333"})
			for i := 0; i < 3; i++ {
				postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 1, invoiced: 1})
			}
			adjustCost(t, src)
		}, want: costingWant{value: "0", sales: "100"}},
		{name: "Average, sold out one by one", known: "#440 finding 4", method: costingMethod.Average, post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 3, invoiced: 3, unitCost: "10"})
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 4, invoiced: 4, unitCost: "11"})
			for i := 0; i < 7; i++ {
				postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 1, invoiced: 1})
			}
			adjustCost(t, src)
		}, want: costingWant{value: "0", sales: "74"}},
		{name: "a starting date between two sales invoices", post: func(t *testing.T, item string) {
			day := func(n int) types.Date { return types.NewDate(2026, 10, n) }
			receipt := postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 4, unitCost: "100", date: day(1)})
			shipment := postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 4, date: day(2)})
			postCosting(t, src, costingLine{item: item, entryType: sale, invoiced: 2, of: shipment, date: day(3)})
			postCosting(t, src, costingLine{item: item, entryType: sale, invoiced: 2, of: shipment, date: day(6)})
			postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 4, unitCost: "150", of: receipt, date: day(6)})
			runReport(t, src, reports.AdjustCostItemEntriesID, map[string]string{"starting_date": "2026-10-04", "ending_date": "2026-10-31"})
		}, want: costingWant{value: "0", sales: "600"}},
		{name: "unit cost of the next piece to be sold", post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 10, invoiced: 10, unitCost: "100"})
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 10, invoiced: 10, unitCost: "200"})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 10, invoiced: 10})
			adjustCost(t, src)
		}, want: costingWant{value: "2000", sales: "1000", unitCost: "200"}},
		{name: "unit cost after a sale, before Adjust Cost", post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, invoiced: 1, unitCost: "100"})
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, invoiced: 1, unitCost: "200"})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 1, invoiced: 1, unitCost: "100"})
			if got := itemOf(t, src, item).Unit_cost; !got.Equal(amount("200")) {
				t.Errorf("unit cost %s, want 200", got)
			}
			adjustCost(t, src)
		}, want: costingWant{value: "200", sales: "100", unitCost: "200"}},
		{name: "unit cost of a receipt invoiced at another price, before Adjust Cost", post: func(t *testing.T, item string) {
			receipt := postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 3, unitCost: "100"})
			postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 1, unitCost: "160", of: receipt})
			if got := itemOf(t, src, item).Unit_cost; !got.Equal(amount("120")) {
				t.Errorf("unit cost %s, want 120: one of three invoiced at 160", got)
			}
			postCosting(t, src, costingLine{item: item, entryType: purchase, invoiced: 2, unitCost: "190", of: receipt})
			if got := itemOf(t, src, item).Unit_cost; !got.Equal(amount("180")) {
				t.Errorf("unit cost %s, want 180", got)
			}
			adjustCost(t, src)
		}, want: costingWant{value: "540", sales: "0", unitCost: "180"}},
		{name: "unit cost with nothing in stock: the last direct cost", post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, invoiced: 1, unitCost: "150"})
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, invoiced: 1, unitCost: "170"})
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 2, invoiced: 2})
			adjustCost(t, src)
		}, want: costingWant{value: "0", sales: "320", unitCost: "170"}},
		{name: "sold below zero, never bought: the unit cost stays", post: func(t *testing.T, item string) {
			never := itemOf(t, src, item)
			never.Unit_cost, never.Average_cost, never.Last_direct_cost = amount("60"), types.Decimal{}, types.Decimal{}
			mustOK(t, never.ModifyOrError(false))
			postCosting(t, src, costingLine{item: item, entryType: sale, quantity: 1, invoiced: 1, unitCost: "60"})
			if got := itemOf(t, src, item).Unit_cost; !got.Equal(amount("60")) {
				t.Errorf("unit cost %s, want 60", got)
			}
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 2, invoiced: 2, unitCost: "70"})
			adjustCost(t, src)
		}, want: costingWant{value: "70", sales: "70", unitCost: "70"}},
		{name: "LIFO, unit cost of the newest piece", method: costingMethod.LIFO, post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, invoiced: 1, unitCost: "150"})
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, invoiced: 1, unitCost: "170"})
			adjustCost(t, src)
		}, want: costingWant{value: "320", sales: "0", unitCost: "170"}},
		{name: "unit cost at each location", post: func(t *testing.T, item string) {
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, invoiced: 1, unitCost: "150"})
			postCosting(t, src, costingLine{item: item, entryType: purchase, quantity: 1, invoiced: 1, unitCost: "170", location: location2})
			for location, want := range map[string]string{"MAIN": "150", location2: "170", "": "170"} { // nothing in stock at the blank one
				if got := tables.ItemUnitCostAt(itemOf(t, src, item), "", types.Code(location)); !got.Equal(amount(want)) {
					t.Errorf("unit cost at %q %s, want %s", location, got, want)
				}
			}
		}, want: costingWant{value: "320", sales: "0", unitCost: "150"}},
	}
	for i, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			s.want.item = fmt.Sprintf("COST%d", i+1)
			costingItem(t, src, s.want.item, s.method)
			s.post(t, s.want.item)
			checkCosting(t, s.known, s.want.differences(src))
		})
	}

	// before the starting date a transfer is left alone at both locations, and a run without dates
	// adjusts it
	t.Run("transferred before the starting date", func(t *testing.T) {
		costingItem(t, src, "COSTDATE", costingMethod.FIFO)
		day := func(n int) types.Date { return types.NewDate(2026, 10, n) }
		receipt := postCosting(t, src, costingLine{item: "COSTDATE", entryType: purchase, quantity: 2, unitCost: "100", date: day(1)})
		postCosting(t, src, costingLine{item: "COSTDATE", entryType: entryTypes.Transfer, quantity: 2, invoiced: 2, newLocation: location2, date: day(2)})
		postCosting(t, src, costingLine{item: "COSTDATE", entryType: purchase, invoiced: 2, unitCost: "150", of: receipt, date: day(6)})
		runReport(t, src, reports.AdjustCostItemEntriesID, map[string]string{"starting_date": "2026-10-04"})
		transferred := func() string {
			var costs []string
			for _, entry := range costingEntries(src, "COSTDATE") {
				if entry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Transfer {
					costs = append(costs, entry.Adjusted_cost_qty.String())
				}
			}
			return strings.Join(costs, " ")
		}
		if got := transferred(); got != "-200 200" && got != "200 -200" {
			t.Errorf("transferred before the starting date: %s", got)
		}
		adjustCost(t, src)
		if got := transferred(); got != "-300 300" && got != "300 -300" {
			t.Errorf("transferred, after a run without dates: %s", got)
		}
	})

	// Post Inventory Cost to G/L posts every difference, and the G/L stays balanced
	t.Run("posted to G/L", func(t *testing.T) {
		postCostToGL(t, src, false)
		for i := range scenarios {
			for _, entry := range costingEntries(src, fmt.Sprintf("COST%d", i+1)) {
				if !entry.Cost_posted_to_gl.Equal(entry.Adjusted_cost_invoiced_qty) {
					t.Errorf("%s entry %d: %s posted to G/L, cost %s", entry.Item_no, entry.Entry_no, entry.Cost_posted_to_gl, entry.Adjusted_cost_invoiced_qty)
				}
			}
		}
		checkPostedCost(t, src)
	})
}

// A component invoiced at 150 after it was received at 100 and assembled: the assembled item, the
// item assembled from that one and their sales cost 150 too
func TestAssemblyCosting(t *testing.T) {
	src := costCompany(t)
	for _, c := range []struct {
		prefix, known string
		method        gtables.ItemCosting_method
	}{{"ASMF", "", costingMethod.FIFO}, {"ASMA", "", costingMethod.Average}} {
		t.Run(c.method.String(), func(t *testing.T) {
			component, assembled, top := c.prefix+"1", c.prefix+"2", c.prefix+"3"
			costingItem(t, src, component, c.method)
			costingItem(t, src, assembled, costingMethod.FIFO)
			costingItem(t, src, top, costingMethod.FIFO)
			receipt := postCosting(t, src, costingLine{item: component, entryType: entryTypes.Purchase, quantity: 2, unitCost: "100"})
			assembleCosting(t, src, assembled, component, 2)
			assembleCosting(t, src, top, assembled, 1)
			postCosting(t, src, costingLine{item: assembled, entryType: entryTypes.Sale, quantity: 1, invoiced: 1})
			postCosting(t, src, costingLine{item: top, entryType: entryTypes.Sale, quantity: 1, invoiced: 1})
			postCosting(t, src, costingLine{item: component, entryType: entryTypes.Purchase, invoiced: 2, unitCost: "150", of: receipt})
			adjustCost(t, src) // all levels in one run
			valueEntries := gtables.NewValueEntry(src).Count()
			adjustCost(t, src)
			if n := gtables.NewValueEntry(src).Count() - valueEntries; n != 0 {
				t.Errorf("a second run posted %d value entries", n)
			}
			var differences []string
			for _, want := range []costingWant{{item: component, value: "0", sales: "0"}, {item: assembled, value: "0", sales: "150"}, {item: top, value: "0", sales: "150"}} {
				differences = append(differences, want.differences(src)...)
			}
			checkCosting(t, c.known, differences)
		})
	}
}

// Random histories of FIFO and LIFO items: receipts and shipments (also below zero) at two
// locations, returns of earlier sales, transfers, invoices later, in parts and at other prices. In the end all is sold
// and invoiced: every outbound entry costs what it was applied to, its invoices add up to it,
// the value is 0, and another run of Adjust Cost changes nothing
func TestRandomItemCosting(t *testing.T) {
	src := costCompany(t)
	locations := []string{"MAIN", secondLocation(t, src)}
	rng := rand.New(rand.NewSource(42))
	type pending struct{ entry, left, returnable int }
	type history struct {
		no                  string
		receipts, shipments []*pending
		quantity            map[string]int
	}
	price := func() string { return fmt.Sprintf("%d.%02d", 50+rng.Intn(100), rng.Intn(100)) }
	receive := func(h *history, location string, n int) {
		entry := postCosting(t, src, costingLine{item: h.no, entryType: entryTypes.Purchase, quantity: n, unitCost: price(), location: location})
		h.receipts = append(h.receipts, &pending{entry: entry, left: n})
		h.quantity[location] += n
	}
	ship := func(h *history, location string, n int) {
		entry := postCosting(t, src, costingLine{item: h.no, entryType: entryTypes.Sale, quantity: n, location: location})
		h.shipments = append(h.shipments, &pending{entry, n, n})
		h.quantity[location] -= n
	}
	// a return of pieces of an earlier sale
	returnSale := func(h *history, location string) {
		if len(h.shipments) == 0 {
			return
		}
		sold := h.shipments[rng.Intn(len(h.shipments))]
		if sold.returnable == 0 {
			return
		}
		n := 1 + rng.Intn(sold.returnable)
		postCosting(t, src, costingLine{item: h.no, entryType: entryTypes.Sale, quantity: -n, invoiced: -n, returnOf: sold.entry, location: location})
		sold.returnable -= n
		h.quantity[location] += n
	}
	transfer := func(h *history, from, to string, n int) {
		postCosting(t, src, costingLine{item: h.no, entryType: entryTypes.Transfer, quantity: n, invoiced: n, location: from, newLocation: to})
		h.quantity[from] -= n
		h.quantity[to] += n
	}
	invoice := func(h *history, all bool) {
		for _, receipt := range h.receipts {
			for receipt.left > 0 && (all || rng.Intn(2) == 0) {
				n := 1 + rng.Intn(receipt.left)
				postCosting(t, src, costingLine{item: h.no, entryType: entryTypes.Purchase, invoiced: n, unitCost: price(), of: receipt.entry})
				receipt.left -= n
			}
		}
		for _, shipment := range h.shipments {
			for shipment.left > 0 && (all || rng.Intn(2) == 0) {
				n := 1 + rng.Intn(shipment.left)
				postCosting(t, src, costingLine{item: h.no, entryType: entryTypes.Sale, invoiced: n, of: shipment.entry})
				shipment.left -= n
			}
		}
	}

	var items []*history
	for i := 0; i < 40; i++ {
		method := costingMethod.FIFO
		if i%4 == 3 {
			method = costingMethod.LIFO
		}
		h := &history{no: fmt.Sprintf("RANDOM%02d", i), quantity: map[string]int{}}
		costingItem(t, src, h.no, method)
		items = append(items, h)
	}
	for phase := 0; phase < 4; phase++ {
		for _, h := range items {
			for i := 0; i < 3; i++ {
				from := rng.Intn(2)
				switch kind := rng.Intn(6); {
				case kind == 5:
					returnSale(h, locations[from])
				case kind < 2:
					receive(h, locations[from], 1+rng.Intn(7))
				case kind < 4:
					ship(h, locations[from], 1+rng.Intn(5))
				case h.quantity[locations[from]] > 0:
					transfer(h, locations[from], locations[1-from], 1+rng.Intn(h.quantity[locations[from]]))
				}
			}
			invoice(h, false)
		}
		adjustCost(t, src)
	}
	for _, h := range items {
		for _, location := range locations {
			if n := h.quantity[location]; n > 0 {
				ship(h, location, n)
			} else if n < 0 {
				receive(h, location, -n)
			}
		}
		invoice(h, true)
	}

	costs := func() string {
		var all strings.Builder
		for _, h := range items {
			for _, entry := range costingEntries(src, h.no) {
				fmt.Fprintln(&all, entry.Entry_no, entry.Adjusted_cost_qty, entry.Adjusted_cost_invoiced_qty, entry.Cost_is_adjusted)
			}
		}
		return all.String()
	}
	adjustCost(t, src)
	adjusted, valueEntries := costs(), gtables.NewValueEntry(src).Count()
	adjustCost(t, src)
	if costs() != adjusted || gtables.NewValueEntry(src).Count() != valueEntries {
		t.Error("a second run of Adjust Cost changed costs")
	}
	postCostToGL(t, src, true)
	checkPostedCost(t, src)
	// the value of each is that of its entries, also without value entries
	for _, h := range items {
		want := totalsOf(src, h.no)
		check := func(how string) {
			got := itemValueOn(src, h.no, types.Date{})
			if !got.Quantity.Equal(want.quantity) || !got.Actual.Equal(want.invoiced) || !got.Expected.IsZero() {
				t.Errorf("%s %s: value %+v, want %+v", h.no, how, got, want)
			}
		}
		check("with value entries")
		deleteValueEntries(t, src, h.no)
		check("without value entries")
	}

	for _, h := range items {
		entries := costingEntries(src, h.no)
		byNo := map[int]*gtables.ItemLedgerEntry{}
		invoices := map[int]types.Decimal{}
		for _, entry := range entries {
			byNo[entry.Entry_no] = entry
			if entry.Closed_by_entry_no != 0 {
				invoices[entry.Closed_by_entry_no] = invoices[entry.Closed_by_entry_no].Add(entry.Adjusted_cost_invoiced_qty)
			}
		}
		for _, entry := range entries {
			if sum, ok := invoices[entry.Entry_no]; ok && !sum.Equal(entry.Adjusted_cost_qty) {
				t.Errorf("%s entry %d costs %s, its invoices %s", h.no, entry.Entry_no, entry.Adjusted_cost_qty, sum)
			}
			if !entry.Quantity.IsNegative() {
				continue
			}
			var applied types.Decimal
			application := gtables.NewItemApplicationEntry(src)
			application.SetRange("item_ledger_entry_no", entry.Entry_no)
			application.SetRange("applied_from_entry_no", entry.Entry_no)
			for found := application.FindSet(); found; found = application.Next() {
				inbound := byNo[application.Applied_to_entry_no]
				applied = applied.Add(inbound.Adjusted_cost_qty.Mul(application.Quantity).Div(inbound.Quantity))
			}
			if applied.Sub(entry.Adjusted_cost_qty).Abs().GreaterThan(amount("0.05")) {
				t.Errorf("%s entry %d costs %s, the entries it was applied to %s", h.no, entry.Entry_no, entry.Adjusted_cost_qty, applied.Round(2))
			}
		}
		sum := totalsOf(src, h.no)
		if !sum.quantity.IsZero() || sum.notAdjusted != 0 || !sum.value.IsZero() || !sum.invoiced.IsZero() {
			t.Errorf("%s: quantity %s, value %s, invoiced %s, %d entries not adjusted", h.no, sum.quantity, sum.value, sum.invoiced, sum.notAdjusted)
		}
	}
}

func itemOf(t *testing.T, src ftables.Source, no string) *gtables.Item {
	t.Helper()
	item := gtables.NewItem(src)
	mustOK(t, item.GetOrError(types.Code(no)))
	return item
}
