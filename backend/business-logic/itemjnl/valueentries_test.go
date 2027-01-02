package itemjnl

import (
	"fmt"
	"strings"
	"testing"

	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// documentLine is an item journal line as document posting makes it: a quantity that is not
// invoiced, or the invoice of a receipt or shipment (of)
type documentLine struct {
	itemNo             string
	entryType          gtables.ItemJournalLineEntry_type
	quantity, invoiced string
	unitCost           string
	of, appliesTo, day int
	dropShipment       bool
}

// postDocumentLine posts a line and returns the number of the last item ledger entry
func postDocumentLine(t *testing.T, src ftables.Source, l documentLine) int {
	t.Helper()
	tx, err := ftables.BeginTransaction(src.GetDB())
	must(t, err)
	txSrc := ftables.DBSource(tx, src.GetCompany(), src.GetDBType())
	line := gtables.NewItemJournalLine(txSrc)
	line.InitRecord()
	line.Posting_date, line.Document_no = date(t, l.day, 10, 2026), types.Code(fmt.Sprintf("DOC%d", l.day))
	line.Entry_type, line.Item_no, line.Location_code = l.entryType, types.Code(l.itemNo), "MAIN"
	line.Source_code, line.Gen_prod_posting_group = "ITEMJNL", "RETAIL"
	line.Unit_of_measure_code, line.Qty_per_unit_of_measure = "PCS", dec("1")
	line.Quantity, line.Quantity_base = dec(l.quantity), dec(l.quantity)
	line.Invoiced_quantity, line.Invoiced_qty_base = dec(l.invoiced), dec(l.invoiced)
	line.Unit_cost, line.Unit_amount = dec(l.unitCost), dec(l.unitCost)
	line.Amount = line.Unit_cost.Mul(line.Invoiced_quantity)
	line.Item_shpt_entry_no, line.Applies_to_entry, line.Drop_shipment = l.of, l.appliesTo, l.dropShipment
	err = NewItemJnlPostLine(txSrc).Run(line)
	if err != nil {
		_ = ftables.Rollback(tx)
		t.Fatal(err)
	}
	must(t, ftables.Commit(tx))
	last := gtables.NewItemLedgerEntry(src)
	last.FindLast()
	return last.Entry_no
}

// checkValues compares the item's value entries: movement (1 = the item's first item ledger
// entry), location, posting day/valuation day, invoiced quantity, expected, actual and posted cost
func checkValues(t *testing.T, src ftables.Source, itemNo string, want ...string) {
	t.Helper()
	position := map[int]int{}
	for i, entry := range entries(src, itemNo) {
		position[entry.Entry_no] = i + 1
	}
	var got []string
	numbers := map[int]int{}
	e := gtables.NewValueEntry(src)
	e.SetRange("item_no", types.Code(itemNo))
	for found := e.FindSet(); found; found = e.Next() {
		numbers[e.Entry_no] = len(got) + 1
		s := fmt.Sprintf("%d %s %d/%d qty %s expected %s actual %s posted %s", position[e.Item_ledger_entry_no], e.Location_code,
			e.Posting_date.Day(), e.Valuation_date.Day(), e.Invoiced_quantity, e.Expected_cost, e.Actual_cost, e.Cost_posted_to_gl)
		if e.Adjustment {
			s += fmt.Sprintf(" caused by %d", numbers[e.Caused_by_entry_no])
		}
		if e.Gl_pending {
			s += " pending"
		}
		got = append(got, s)
		if e.Created_at.IsZero() || e.Document_no == "" || e.Inventory_posting_group != "RESALE" {
			t.Errorf("value entry %d: created at %s, document %q, posting group %q", e.Entry_no, e.Created_at, e.Document_no, e.Inventory_posting_group)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s value entries:\n%s\nwant:\n%s", itemNo, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func automaticCostPosting(t *testing.T, src ftables.Source, on bool) {
	t.Helper()
	setup := gtables.GetInventorySetup(src)
	setup.Automatic_cost_posting = on
	must(t, setup.ModifyOrError(false))
}

func TestValueEntries(t *testing.T) {
	src := demoCompany(t)
	types := gtables.ItemJournalLine_Entry_type
	post := func(l documentLine) int { t.Helper(); return postDocumentLine(t, src, l) }

	t.Run("received and shipped, invoiced in parts", func(t *testing.T) {
		testItem(t, src, "V1", 0, "")
		receipt := post(documentLine{itemNo: "V1", entryType: types.Purchase, quantity: "3", invoiced: "0", unitCost: "33.33333", day: 1})
		shipment := post(documentLine{itemNo: "V1", entryType: types.Sale, quantity: "2", invoiced: "0", unitCost: "33.33333", day: 2})
		post(documentLine{itemNo: "V1", entryType: types.Purchase, quantity: "0", invoiced: "1", unitCost: "40", of: receipt, day: 3})
		post(documentLine{itemNo: "V1", entryType: types.Purchase, quantity: "0", invoiced: "2", unitCost: "40", of: receipt, day: 4})
		post(documentLine{itemNo: "V1", entryType: types.Sale, quantity: "0", invoiced: "2", unitCost: "33.33333", of: shipment, day: 5})
		checkValues(t, src, "V1",
			"1 MAIN 1/1 qty 0 expected 100 actual 0 posted 0",
			"2 MAIN 2/2 qty 0 expected -66.67 actual 0 posted 0",
			"1 MAIN 3/1 qty 1 expected -33.33 actual 40 posted 40",
			"1 MAIN 4/1 qty 2 expected -66.67 actual 80 posted 80",
			"2 MAIN 5/2 qty -2 expected 66.67 actual -66.67 posted -66.67")
	})

	t.Run("transfer", func(t *testing.T) {
		testItem(t, src, "V2", 0, "")
		_, err := postItemLines(t, src,
			itemLine{entryType: types.Purchase, itemNo: "V2", qty: "4", unitAmount: "25", day: 1},
			itemLine{entryType: types.Transfer, itemNo: "V2", qty: "3", newLocation: "OSLO", day: 2})
		must(t, err)
		checkValues(t, src, "V2",
			"1 MAIN 1/1 qty 4 expected 0 actual 100 posted 100",
			"3 OSLO 2/2 qty 3 expected 0 actual 75 posted 75",
			"2 MAIN 2/2 qty -3 expected 0 actual -75 posted -75")
	})

	t.Run("drop shipment", func(t *testing.T) {
		testItem(t, src, "V3", 0, "")
		receipt := post(documentLine{itemNo: "V3", entryType: types.Purchase, quantity: "2", invoiced: "0", unitCost: "50", day: 1, dropShipment: true})
		post(documentLine{itemNo: "V3", entryType: types.Sale, quantity: "2", invoiced: "2", unitCost: "50", appliesTo: receipt, day: 1, dropShipment: true})
		checkValues(t, src, "V3",
			"1 MAIN 1/1 qty 0 expected 100 actual 0 posted 0",
			"2 MAIN 1/1 qty -2 expected 0 actual -100 posted -100")
		e := gtables.NewValueEntry(src)
		e.SetRange("item_no", "V3")
		e.SetRange("drop_shipment", true)
		if e.Count() != 2 {
			t.Errorf("%d drop shipment value entries", e.Count())
		}
	})

	t.Run("a receipt without value entries", func(t *testing.T) { // posted before the update
		testItem(t, src, "V4", 0, "")
		receipt := post(documentLine{itemNo: "V4", entryType: types.Purchase, quantity: "2", invoiced: "0", unitCost: "50", day: 1})
		e := gtables.NewValueEntry(src)
		e.SetRange("item_no", "V4")
		e.DeleteAll()
		post(documentLine{itemNo: "V4", entryType: types.Purchase, quantity: "0", invoiced: "2", unitCost: "60", of: receipt, day: 2})
		checkValues(t, src, "V4", "1 MAIN 2/1 qty 2 expected 0 actual 120 posted 120")
	})

	t.Run("without automatic cost posting", func(t *testing.T) {
		automaticCostPosting(t, src, false)
		defer automaticCostPosting(t, src, true)
		testItem(t, src, "V5", 0, "")
		post(documentLine{itemNo: "V5", entryType: types.Purchase, quantity: "2", invoiced: "2", unitCost: "50", day: 1})
		checkValues(t, src, "V5", "1 MAIN 1/1 qty 2 expected 0 actual 100 posted 0 pending")
	})

	// an Average item sold below zero: the next purchase changes the cost of the sale
	t.Run("a sale adjusted by a purchase", func(t *testing.T) {
		testItem(t, src, "V6", gtables.Item_Costing_method.Average, "")
		post(documentLine{itemNo: "V6", entryType: types.Purchase, quantity: "1", invoiced: "1", unitCost: "50", day: 1})
		post(documentLine{itemNo: "V6", entryType: types.Sale, quantity: "3", invoiced: "3", unitCost: "50", day: 2})
		post(documentLine{itemNo: "V6", entryType: types.Purchase, quantity: "5", invoiced: "5", unitCost: "80", day: 3})
		checkValues(t, src, "V6",
			"1 MAIN 1/1 qty 1 expected 0 actual 50 posted 50",
			"2 MAIN 2/2 qty -3 expected 0 actual -150 posted -150",
			"3 MAIN 3/3 qty 5 expected 0 actual 400 posted 400",
			"2 MAIN 3/2 qty 0 expected 0 actual -60 posted -60 caused by 3")
	})

	// the costs in the additional reporting currency (1 EUR = 11.50) follow the same way
	t.Run("additional reporting currency", func(t *testing.T) {
		currency := gtables.NewCurrency(src)
		must(t, currency.GetOrError("EUR"))
		currency.Residual_gains_account, currency.Residual_losses_account = "6160", "6170"
		must(t, currency.ModifyOrError(false))
		glSetup := gtables.GetGeneralLedgerSetup(src)
		glSetup.Additional_reporting_currency = "EUR"
		must(t, glSetup.ModifyOrError(false))
		testItem(t, src, "V7", 0, "")
		receipt := post(documentLine{itemNo: "V7", entryType: types.Purchase, quantity: "3", invoiced: "0", unitCost: "115", day: 1})
		post(documentLine{itemNo: "V7", entryType: types.Purchase, quantity: "0", invoiced: "1", unitCost: "230", of: receipt, day: 2})
		post(documentLine{itemNo: "V7", entryType: types.Purchase, quantity: "0", invoiced: "2", unitCost: "230", of: receipt, day: 3})
		want := []string{"30 0 0", "-10 20 20", "-20 40 40"}
		e := gtables.NewValueEntry(src)
		e.SetRange("item_no", "V7")
		for found := e.FindSet(); found; found = e.Next() {
			got := fmt.Sprint(e.Add_curr_expected_cost, " ", e.Add_curr_actual_cost, " ", e.Add_curr_cost_posted_to_gl)
			if len(want) == 0 || got != want[0] {
				t.Errorf("value entry %d: EUR expected, actual, posted %s, want %v", e.Entry_no, got, want)
				return
			}
			want = want[1:]
		}
		if len(want) > 0 {
			t.Errorf("missing %v", want)
		}
	})
}
