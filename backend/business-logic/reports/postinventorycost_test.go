package reports_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/glcheck"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

func automaticCostPosting(t *testing.T, src ftables.Source, on bool) {
	t.Helper()
	setup := gtables.GetInventorySetup(src)
	setup.Automatic_cost_posting = on
	mustOK(t, setup.ModifyOrError(false))
}

// postCostToGL runs report 1002, per posting group or per item ledger entry
func postCostToGL(t *testing.T, src ftables.Source, perPostingGroup bool) {
	t.Helper()
	if perPostingGroup {
		runReport(t, src, reports.PostInventoryCostToGLID, map[string]string{"post_level": "1", "document_no": "INVTCOST"})
	} else {
		runReport(t, src, reports.PostInventoryCostToGLID, map[string]string{"post_level": "2"})
	}
}

// checkPostedCost: every value entry is in the G/L, on its own date or a later one (of a closed
// period), and its links add up with those of the others to the G/L entries. What has no links adds
// up to 0 on its date (a transfer)
func checkPostedCost(t *testing.T, src ftables.Source) {
	t.Helper()
	type posted struct {
		date   types.Date
		amount types.Decimal
	}
	glEntries := map[int]*posted{}
	glEntry := gtables.NewGLEntry(src)
	for found := glEntry.FindSet(); found; found = glEntry.Next() {
		glEntries[glEntry.Entry_no] = &posted{glEntry.Posting_date, glEntry.Amount}
	}
	links := map[int][]posted{}
	linked := map[int]bool{}
	link := gtables.NewValueEntryGLLink(src)
	for found := link.FindSet(); found; found = link.Next() {
		entry := glEntries[link.Gl_entry_no]
		if entry == nil {
			t.Errorf("value entry %d is linked to G/L entry %d, which is gone", link.Value_entry_no, link.Gl_entry_no)
			continue
		}
		entry.amount = entry.amount.Sub(link.Amount)
		linked[link.Gl_entry_no] = true
		links[link.Value_entry_no] = append(links[link.Value_entry_no], posted{entry.date, link.Amount})
	}
	for no := range linked {
		if !glEntries[no].amount.Round(2).IsZero() {
			t.Errorf("G/L entry %d: %s more than its links", no, glEntries[no].amount)
		}
	}
	withoutLinks := map[string]types.Decimal{}
	valueEntry := gtables.NewValueEntry(src)
	for found := valueEntry.FindSet(); found; found = valueEntry.Next() {
		if valueEntry.Gl_pending || !valueEntry.Cost_posted_to_gl.Equal(valueEntry.Actual_cost) {
			t.Errorf("value entry %d: cost %s, posted %s, pending %v", valueEntry.Entry_no, valueEntry.Actual_cost, valueEntry.Cost_posted_to_gl, valueEntry.Gl_pending)
		}
		own := links[valueEntry.Entry_no]
		if len(own) == 0 {
			withoutLinks[valueEntry.Posting_date.String()] = withoutLinks[valueEntry.Posting_date.String()].Add(valueEntry.Cost_posted_to_gl)
			continue
		}
		var sum, debit types.Decimal
		for _, part := range own {
			sum = sum.Add(part.amount)
			if part.amount.IsPositive() {
				debit = debit.Add(part.amount)
			}
			if part.date.Before(valueEntry.Posting_date) {
				t.Errorf("value entry %d of %s posted on %s", valueEntry.Entry_no, valueEntry.Posting_date, part.date)
			}
		}
		if !sum.IsZero() || debit.LessThan(valueEntry.Actual_cost.Abs()) {
			t.Errorf("value entry %d: cost %s, links %+v", valueEntry.Entry_no, valueEntry.Actual_cost, own)
		}
	}
	for date, sum := range withoutLinks {
		if !sum.Round(2).IsZero() {
			t.Errorf("value entries of %s without links: %s", date, sum)
		}
	}
	if result := glcheck.Check(src, nil); !result.Balanced() {
		t.Errorf("G/L Balance Check: %d dates, %d transactions", len(result.Dates), len(result.Transactions))
	}
}

// Report 1002 posts the pending value entries on their own dates, those of a closed period on the
// first open date, per posting group and per item ledger entry; a second run posts nothing
func TestPostValueEntriesToGL(t *testing.T) {
	src := costCompany(t)
	day := func(n int) types.Date { return types.NewDate(2026, 10, n) }
	inventory := func() string { // what each date has more on the inventory account since the last call
		t.Helper()
		group := gtables.NewInventoryPostingGroup(src)
		mustOK(t, group.GetOrError(itemOf(t, src, "T1").Inventory_posting_group))
		var dates []string
		glEntry := gtables.NewGLEntry(src)
		glEntry.SetCurrentKey("gl_account_no", "posting_date")
		glEntry.SetRange("gl_account_no", group.Inventory_account)
		glEntry.SetRange("source_code", gtables.GetSourceCodeSetup(src).Inventory_post_cost)
		sums := map[int]types.Decimal{}
		for found := glEntry.FindSet(); found; found = glEntry.Next() {
			if glEntry.Posting_date.Month() == 10 && glEntry.Posting_date.Year() == 2026 {
				sums[glEntry.Posting_date.Day()] = sums[glEntry.Posting_date.Day()].Add(glEntry.Amount)
			}
		}
		for d := 1; d <= 31; d++ {
			if sum := sums[d].Round(2); !sum.IsZero() {
				dates = append(dates, fmt.Sprintf("%d: %s", d, sum))
			}
		}
		return strings.Join(dates, ", ")
	}
	automaticCostPosting(t, src, false)
	before := inventory()
	if before != "" {
		t.Fatalf("inventory cost posted in October before: %s", before)
	}

	// bought on the 1st, sold on the 2nd, invoiced higher on the 10th: the correction of the sale too
	costingItem(t, src, "POST1", costingMethod.FIFO)
	receipt := postCosting(t, src, costingLine{item: "POST1", entryType: entryTypes.Purchase, quantity: 2, unitCost: "100", date: day(1)})
	postCosting(t, src, costingLine{item: "POST1", entryType: entryTypes.Sale, quantity: 1, invoiced: 1, date: day(2)})
	postCosting(t, src, costingLine{item: "POST1", entryType: entryTypes.Purchase, invoiced: 1, unitCost: "150", of: receipt, date: day(10)})
	postCosting(t, src, costingLine{item: "POST1", entryType: entryTypes.Purchase, invoiced: 1, unitCost: "170", of: receipt, date: day(12)})
	adjustCost(t, src)
	t.Run("on the date of each cost", func(t *testing.T) {
		postCostToGL(t, src, false)
		if got := inventory(); got != "2: -100, 10: 150, 12: 110" {
			t.Errorf("inventory account: %s", got)
		}
		checkPostedCost(t, src)
		checkValueEntries(t, src, "POST1", true)
	})
	t.Run("a second run posts nothing", func(t *testing.T) {
		n := gtables.NewGLEntry(src).Count()
		postCostToGL(t, src, true)
		if got := gtables.NewGLEntry(src).Count(); got != n {
			t.Errorf("%d G/L entries more", got-n)
		}
	})

	t.Run("a closed period, per posting group", func(t *testing.T) {
		postCosting(t, src, costingLine{item: "POST1", entryType: entryTypes.Purchase, quantity: 1, invoiced: 1, unitCost: "40", date: day(15)})
		postCosting(t, src, costingLine{item: "POST1", entryType: entryTypes.Purchase, quantity: 1, invoiced: 1, unitCost: "60", date: day(25)})
		setup := gtables.GetGeneralLedgerSetup(src)
		setup.Allow_posting_from = day(20)
		mustOK(t, setup.ModifyOrError(false))
		if got := tables.FirstOpenPostingDate(src); !got.Equal(day(20)) {
			t.Fatalf("first open date %s", got)
		}
		postCostToGL(t, src, true)
		if got := inventory(); got != "2: -100, 10: 150, 12: 110, 20: 40, 25: 60" {
			t.Errorf("inventory account: %s", got)
		}
		checkPostedCost(t, src)
		setup.Allow_posting_from = types.Date{}
		mustOK(t, setup.ModifyOrError(false))
	})

	t.Run("costs on two dates that add up to 0", func(t *testing.T) {
		costingItem(t, src, "POST2", costingMethod.FIFO)
		entryNo := postCosting(t, src, costingLine{item: "POST2", entryType: entryTypes.Purchase, quantity: 1, invoiced: 1, unitCost: "10", date: day(26)})
		postCostToGL(t, src, false)
		for i, cost := range []string{"5", "-5"} { // a correction and its reversal
			first := gtables.NewValueEntry(src)
			first.SetRange("item_ledger_entry_no", entryNo)
			if !first.FindFirst() {
				t.Fatal("no value entry")
			}
			last := gtables.NewValueEntry(src)
			last.FindLast()
			first.Entry_no, first.Posting_date = last.Entry_no+1, day(27+i)
			first.Actual_cost, first.Cost_posted_to_gl, first.Gl_pending, first.Adjustment = amount(cost), types.Decimal{}, true, true
			mustOK(t, first.InsertOrError(false))
		}
		postCostToGL(t, src, false)
		if got := inventory(); got != "2: -100, 10: 150, 12: 110, 20: 40, 25: 60, 26: 10, 27: 5, 28: -5" {
			t.Errorf("inventory account: %s", got)
		}
		checkPostedCost(t, src)
	})
}

// Costs from before there were value entries, or before they had an Invoice Entry No., are posted
// once
func TestPostEarlierCostToGL(t *testing.T) {
	src := costCompany(t)
	automaticCostPosting(t, src, false)
	prepare := func(item string) int {
		costingItem(t, src, item, costingMethod.FIFO)
		receipt := postCosting(t, src, costingLine{item: item, entryType: entryTypes.Purchase, quantity: 3, unitCost: "100"})
		for _, unitCost := range []string{"110", "120", "130"} {
			postCosting(t, src, costingLine{item: item, entryType: entryTypes.Purchase, invoiced: 1, unitCost: unitCost, of: receipt})
		}
		return receipt
	}
	posted := func(item string) string {
		var costs []string
		for _, entry := range costingEntries(src, item) {
			costs = append(costs, entry.Cost_posted_to_gl.String())
		}
		return strings.Join(costs, " ")
	}
	remove := func(valueEntry *gtables.ValueEntry) {
		for found := valueEntry.FindSetBuffered(); found; found = valueEntry.Next() {
			old := gtables.NewValueEntry(src)
			old.Copy(valueEntry)
			mustOK(t, old.DeleteOrError(false))
		}
	}

	prepare("OLD1") // no value entries at all
	all := gtables.NewValueEntry(src)
	all.SetRange("item_no", types.Code("OLD1"))
	remove(all)
	part := prepare("OLD2") // the receipt and the first invoice are older than the value entries
	some := gtables.NewValueEntry(src)
	some.SetRange("item_ledger_entry_no", part)
	some.SetRange("entry_no", 0, func() int { some.FindFirst(); return some.Entry_no + 1 }())
	remove(some)
	prepare("OLD3") // value entries without an Invoice Entry No.: all invoices have one document no.
	unlabelled := gtables.NewValueEntry(src)
	unlabelled.SetRange("item_no", types.Code("OLD3"))
	for found := unlabelled.FindSetBuffered(); found; found = unlabelled.Next() {
		old := gtables.NewValueEntry(src)
		old.Copy(unlabelled)
		old.Invoice_entry_no = 0
		mustOK(t, old.ModifyOrError(false))
	}

	inventoryGroup := gtables.NewInventoryPostingGroup(src)
	mustOK(t, inventoryGroup.GetOrError(itemOf(t, src, "T1").Inventory_posting_group))
	before := glBalance(src, inventoryGroup.Inventory_account.String())
	postCostToGL(t, src, false)
	if got := glBalance(src, inventoryGroup.Inventory_account.String()).Sub(before); !got.Equal(amount("1080")) {
		t.Errorf("inventory account: %s more, want 1080 (3 items of 360)", got)
	}
	for _, item := range []string{"OLD1", "OLD2"} {
		if got := posted(item); got != "0 110 120 130" {
			t.Errorf("%s posted to G/L: %s", item, got)
		}
	}
	n := gtables.NewGLEntry(src).Count()
	postCostToGL(t, src, false)
	if got := gtables.NewGLEntry(src).Count(); got != n {
		t.Errorf("a second run posted %d G/L entries", got-n)
	}
	if result := glcheck.Check(src, nil); !result.Balanced() {
		t.Error("the G/L does not balance")
	}
}

// With Automatic Cost Posting report 795 posts its corrections to the G/L itself: on the first open
// date when theirs is closed, and only its own. Without it they wait for report 1002
func TestAdjustCostPostsToGL(t *testing.T) {
	src := costCompany(t)
	day := func(n int) types.Date { return types.NewDate(2026, 10, n) }
	pending := func() int {
		valueEntry := gtables.NewValueEntry(src)
		valueEntry.SetRange("gl_pending", true)
		return valueEntry.Count()
	}
	// sells 1 of 2 at 100, then the purchase is invoiced at 150: 50 more for the sale
	prepare := func(item string, invoiced types.Date) {
		costingItem(t, src, item, costingMethod.FIFO)
		receipt := postCosting(t, src, costingLine{item: item, entryType: entryTypes.Purchase, quantity: 2, unitCost: "100", date: day(1)})
		postCosting(t, src, costingLine{item: item, entryType: entryTypes.Sale, quantity: 1, invoiced: 1, date: day(2)})
		postCosting(t, src, costingLine{item: item, entryType: entryTypes.Purchase, invoiced: 2, unitCost: "150", of: receipt, date: invoiced})
	}
	lastPosted := func(item string) string { // the adjustment of the sale in the G/L
		t.Helper()
		valueEntry := gtables.NewValueEntry(src)
		valueEntry.SetRange("item_no", types.Code(item))
		valueEntry.SetRange("adjustment", true)
		if !valueEntry.FindLast() {
			t.Fatal("no adjustment")
		}
		var lines []string
		link := gtables.NewValueEntryGLLink(src)
		link.SetRange("value_entry_no", valueEntry.Entry_no)
		for found := link.FindSetBuffered(); found; found = link.Next() {
			glEntry := gtables.NewGLEntry(src)
			mustOK(t, glEntry.GetOrError(link.Gl_entry_no))
			lines = append(lines, fmt.Sprintf("%d: %s", glEntry.Posting_date.Day(), glEntry.Amount))
		}
		return strings.Join(lines, ", ")
	}
	automaticCostPosting(t, src, true)
	adjustCost(t, src)
	postCostToGL(t, src, false)
	checkPostedCost(t, src)

	prepare("AUTO1", day(10))
	adjustCost(t, src)
	if got := lastPosted("AUTO1"); got != "10: -50, 10: 50" {
		t.Errorf("correction in the G/L: %s", got)
	}
	checkPostedCost(t, src) // nothing is pending
	checkValueEntries(t, src, "AUTO1", true)
	n := gtables.NewGLEntry(src).Count()
	adjustCost(t, src)
	postCostToGL(t, src, false)
	if got := gtables.NewGLEntry(src).Count(); got != n {
		t.Errorf("another run of both reports posted %d G/L entries", got-n)
	}

	prepare("AUTO2", day(12))
	setup := gtables.GetGeneralLedgerSetup(src)
	setup.Allow_posting_from = day(20)
	mustOK(t, setup.ModifyOrError(false))
	adjustCost(t, src)
	if got := lastPosted("AUTO2"); got != "20: -50, 20: 50" {
		t.Errorf("correction of a closed period in the G/L: %s", got)
	}
	setup.Allow_posting_from = types.Date{}
	mustOK(t, setup.ModifyOrError(false))

	automaticCostPosting(t, src, false)
	prepare("MANUAL", day(14))
	before := pending()
	adjustCost(t, src)
	if got := pending(); got != before+1 {
		t.Errorf("without automatic cost posting: %d pending, want %d", got, before+1)
	}
	automaticCostPosting(t, src, true)
	adjustCost(t, src)
	if got := pending(); got != before+1 {
		t.Errorf("costs that were pending before the run: %d, want %d", got, before+1)
	}
	postCostToGL(t, src, false)
	checkPostedCost(t, src)
}
