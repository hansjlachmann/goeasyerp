package reports

import (
	"errors"
	"strings"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The value entries of report 795 Adjust Cost - Item Entries: a changed cost is posted as an entry
// of its own, the correct cost less the cost posted before. No value entry is changed.

// maxSkippedShown: the entries the message names, the others are counted
const maxSkippedShown = 10

// notAdjustable is the reason why an entry cannot be adjusted: the run skips the entry, reports it
// and goes on with the others. Nothing of the entry is written yet when it is returned
type notAdjustable struct{ reason string }

func (e notAdjustable) Error() string { return e.reason }

// skip keeps an entry that cannot be adjusted for the message; any other error ends the run
func (r *adjustCostItemEntries) skip(itemLedgEntry *gtables.ItemLedgerEntry, err error) error {
	var reason notAdjustable
	if !errors.As(err, &reason) {
		return err
	}
	if r.skipped[itemLedgEntry.Entry_no] {
		return nil // named in a pass before
	}
	r.skipped[itemLedgEntry.Entry_no] = true
	if len(r.skipped) <= maxSkippedShown {
		r.skippedTexts = append(r.skippedTexts, r.run.Text("SKIPPED_ENTRY", itemLedgEntry.Entry_no, itemLedgEntry.Item_no, reason.reason))
	}
	return nil
}

// reportSkipped names the entries that were not adjusted
func (r *adjustCostItemEntries) reportSkipped() {
	if len(r.skipped) > 0 {
		r.run.Message("%1", r.run.Text("SKIPPED", len(r.skipped), strings.Join(r.skippedTexts, "\n")))
	}
}

// cost is an amount in LCY and in the additional reporting currency
type cost struct{ amount, addCurr types.Decimal }

func (c cost) add(other cost) cost {
	return cost{c.amount.Add(other.amount), c.addCurr.Add(other.addCurr)}
}
func (c cost) sub(other cost) cost {
	return cost{c.amount.Sub(other.amount), c.addCurr.Sub(other.addCurr)}
}
func (c cost) isZero() bool { return c.amount.IsZero() && c.addCurr.IsZero() }

// share is the part of a cost for a part of its quantity, rounded
func (r *adjustCostItemEntries) share(c cost, quantity, of types.Decimal) cost {
	return cost{system.Round(c.amount.Mul(quantity).Div(of)), r.roundAmount(c.addCurr.Mul(quantity).Div(of))}
}

// inboundEntry reads an entry whose cost another entry takes
func (r *adjustCostItemEntries) inboundEntry(entryNo int) (*gtables.ItemLedgerEntry, error) {
	inbound := gtables.NewItemLedgerEntry(r.run)
	if !inbound.Get(entryNo) {
		return nil, notAdjustable{r.run.Text("ENTRY_MISSING", entryNo)}
	}
	if inbound.Quantity.IsZero() {
		return nil, notAdjustable{r.run.Text("ENTRY_WITHOUT_QUANTITY", entryNo)}
	}
	return inbound, nil
}

// appliedCost is the cost an application takes from an inbound entry: its share by quantity. The
// application that takes the last of an entry whose cost is final also takes what the rounding of
// the shares left (rounding), so that quantity 0 has value 0. It has the sign of the quantity
func (r *adjustCostItemEntries) appliedCost(application *gtables.ItemApplicationEntry, inbound *gtables.ItemLedgerEntry) (share, rounding cost) {
	total := cost{inbound.Adjusted_cost_qty, inbound.Add_currency_adj_cost_qty}
	share = r.share(total, application.Quantity, inbound.Quantity)
	if inbound.Open || !inbound.Cost_is_adjusted {
		return share, cost{}
	}
	taken := gtables.NewItemApplicationEntry(r.run)
	taken.SetCurrentKey("applied_to_entry_no", "entry_no")
	taken.SetRange("applied_to_entry_no", inbound.Entry_no)
	taken.SetFilter("item_ledger_entry_no", "<>"+system.Format(inbound.Entry_no))
	if !taken.FindLast() || taken.Entry_no != application.Entry_no {
		return share, cost{}
	}
	var quantity types.Decimal
	rest := total
	for found := taken.FindSetBuffered(); found; found = taken.Next() {
		quantity = quantity.Add(taken.Quantity)
		rest = rest.add(r.share(total, taken.Quantity, inbound.Quantity)) // taken: negative
	}
	if !quantity.Neg().Equal(inbound.Quantity) {
		return share, cost{}
	}
	return share, cost{}.sub(rest)
}

// transferApplication is the application that took the transferred quantity from the entry it came
// from: posting writes it just before the one of the entry at the new location
func (r *adjustCostItemEntries) transferApplication(received *gtables.ItemApplicationEntry) *gtables.ItemApplicationEntry {
	shipped := gtables.NewItemApplicationEntry(r.run)
	if shipped.Get(received.Entry_no-1) &&
		shipped.Item_ledger_entry_no == received.Applied_from_entry_no &&
		shipped.Applied_to_entry_no == received.Transfered_from_entry_no &&
		shipped.Quantity.Neg().Equal(received.Quantity) {
		return shipped
	}
	shipped.Copy(received) // no such application: the share alone
	shipped.Quantity = received.Quantity.Neg()
	return shipped
}

// returnedCost is the cost a return takes back from the sale it applies from: its share by quantity,
// and the return that takes the last of the sale also what the rounding of the others left. final
// when the cost of the sale is.
//
// A sale below zero can take its cost from its own return. What it took from other entries then
// decides; when there is nothing else the return keeps the cost it was posted with
func (r *adjustCostItemEntries) returnedCost(returned *gtables.ItemLedgerEntry) (total cost, final bool, err error) {
	sale, err := r.inboundEntry(returned.Applies_from_entry_no)
	if err != nil {
		return cost{}, false, err
	}
	var others cost
	var othersQty types.Decimal
	fromReturn, othersFinal := false, true
	application := gtables.NewItemApplicationEntry(r.run)
	application.SetCurrentKey("item_ledger_entry_no", "applied_to_entry_no", "applied_from_entry_no")
	application.SetRange("item_ledger_entry_no", sale.Entry_no)
	application.SetRange("applied_from_entry_no", sale.Entry_no)
	for found := application.FindSetBuffered(); found; found = application.Next() {
		if application.Applied_to_entry_no == returned.Entry_no {
			fromReturn = true
			continue
		}
		inbound, err := r.inboundEntry(application.Applied_to_entry_no)
		if err != nil {
			return cost{}, false, err
		}
		share, rounding := r.appliedCost(application, inbound)
		others = others.add(share).add(rounding)
		othersQty = othersQty.Add(application.Quantity)
		othersFinal = othersFinal && inbound.Cost_is_adjusted
	}
	if fromReturn {
		if othersQty.IsZero() {
			return invoicedCost(returned), !sale.Open, nil
		}
		return r.share(others, returned.Quantity, othersQty), othersFinal && !sale.Open, nil
	}

	saleCost := cost{sale.Adjusted_cost_qty, sale.Add_currency_adj_cost_qty}
	rest := cost{}.sub(saleCost)
	quantity := types.Decimal{}
	last := 0
	other := gtables.NewItemLedgerEntry(r.run)
	other.SetCurrentKey("applies_from_entry_no")
	other.SetRange("applies_from_entry_no", sale.Entry_no)
	for found := other.FindSetBuffered(); found; found = other.Next() {
		quantity = quantity.Add(other.Quantity)
		last = max(last, other.Entry_no)
		if other.Entry_no != returned.Entry_no {
			rest = rest.sub(r.share(saleCost, other.Quantity, sale.Quantity))
		}
	}
	if last == returned.Entry_no && quantity.Equal(sale.Quantity.Neg()) {
		return rest, sale.Cost_is_adjusted, nil
	}
	return r.share(saleCost, returned.Quantity, sale.Quantity), sale.Cost_is_adjusted, nil
}

// costChange is an item ledger entry before and after it is adjusted
type costChange struct{ old, new *gtables.ItemLedgerEntry }

func invoicedCost(itemLedgEntry *gtables.ItemLedgerEntry) cost {
	return cost{itemLedgEntry.Adjusted_cost_invoiced_qty, itemLedgEntry.Add_curr_adj_cost_inv_qty}
}

// movementPosted is what the value entries of a movement have
type movementPosted struct {
	expected, rounding cost
	lastAdjustment     int
	opened             bool // it has the value entry of its own posting
}

func (r *adjustCostItemEntries) movementPosted(entryNo int) movementPosted {
	var posted movementPosted
	valueEntry := gtables.NewValueEntry(r.run)
	valueEntry.SetCurrentKey("item_ledger_entry_no", "entry_type")
	valueEntry.SetRange("item_ledger_entry_no", entryNo)
	for found := valueEntry.FindSetBuffered(); found; found = valueEntry.Next() {
		posted.expected = posted.expected.add(cost{valueEntry.Expected_cost, valueEntry.Add_curr_expected_cost})
		if valueEntry.Entry_type == gtables.ValueEntry_Entry_type.Rounding {
			posted.rounding = posted.rounding.add(cost{valueEntry.Actual_cost, valueEntry.Add_curr_actual_cost})
		}
		if valueEntry.Adjustment {
			posted.lastAdjustment = max(posted.lastAdjustment, valueEntry.Entry_no)
		} else {
			posted.opened = true
		}
	}
	return posted
}

// costCause is the value entry a changed cost follows, and its posting date
type costCause struct {
	entryNo int
	date    types.Date
}

// causeOf finds it among the value entries of the entries the cost comes from: the last one by
// posting date of those written since the entry was adjusted before, else of all
func (r *adjustCostItemEntries) causeOf(sources []int, lastAdjustment int) costCause {
	var recent, all costCause
	latest := func(cause *costCause, valueEntry *gtables.ValueEntry) {
		if cause.entryNo == 0 || valueEntry.Posting_date.After(cause.date) ||
			valueEntry.Posting_date.Equal(cause.date) && valueEntry.Entry_no > cause.entryNo {
			*cause = costCause{valueEntry.Entry_no, valueEntry.Posting_date}
		}
	}
	for _, source := range sources {
		valueEntry := gtables.NewValueEntry(r.run)
		valueEntry.SetCurrentKey("item_ledger_entry_no", "entry_type")
		valueEntry.SetRange("item_ledger_entry_no", source)
		for found := valueEntry.FindSetBuffered(); found; found = valueEntry.Next() {
			latest(&all, valueEntry)
			if valueEntry.Entry_no > lastAdjustment {
				latest(&recent, valueEntry)
			}
		}
	}
	if recent.entryNo != 0 {
		return recent
	}
	return all
}

// postCostChanges posts what changed in the costs of a movement and its invoices: the actual cost
// of each, the rounding of the movement as an entry of its own, and the expected cost of what is
// not invoiced (expected; nil: it did not change)
func (r *adjustCostItemEntries) postCostChanges(movement *gtables.ItemLedgerEntry, changes []costChange, rounding cost, expected *cost, sources []int) error {
	differences := make([]cost, len(changes))
	changed := expected != nil || !rounding.isZero()
	for i, change := range changes {
		differences[i] = invoicedCost(change.new).sub(invoicedCost(change.old))
		changed = changed || !differences[i].isZero()
	}
	if !changed {
		return nil
	}
	posted := r.movementPosted(movement.Entry_no)
	cause := r.causeOf(sources, posted.lastAdjustment)
	roundingLeft := rounding.sub(posted.rounding)
	for i, change := range changes {
		if i == len(changes)-1 && !roundingLeft.isZero() {
			differences[i] = differences[i].sub(roundingLeft)
			err := r.postAdjustment(change.new, movement, gtables.ValueEntry_Entry_type.Rounding, roundingLeft, cost{}, cause)
			if err != nil {
				return err
			}
		}
		err := r.postAdjustment(change.new, movement, gtables.ValueEntry_Entry_type.DirectCost, differences[i], cost{}, cause)
		if err != nil {
			return err
		}
	}
	if expected == nil || !posted.opened { // posted before there were value entries
		return nil
	}
	return r.postAdjustment(movement, movement, gtables.ValueEntry_Entry_type.DirectCost, cost{}, expected.sub(posted.expected), cause)
}

// postAdjustment inserts the value entry of a changed cost. Its posting date is that of the change
// it follows, not before the entry itself and not in a closed period
func (r *adjustCostItemEntries) postAdjustment(itemLedgEntry, movement *gtables.ItemLedgerEntry, entryType gtables.ValueEntryEntry_type, actual, expected cost, cause costCause) error {
	if actual.isZero() && expected.isZero() {
		return nil
	}
	valueEntry := r.valueEntries.New(itemLedgEntry, movement)
	valueEntry.Entry_type = entryType
	valueEntry.Adjustment = true
	valueEntry.Caused_by_entry_no = cause.entryNo
	for _, date := range []types.Date{cause.date, r.firstOpenDate} {
		if date.After(valueEntry.Posting_date) {
			valueEntry.Posting_date = date
		}
	}
	valueEntry.Actual_cost, valueEntry.Add_curr_actual_cost = actual.amount, actual.addCurr
	valueEntry.Expected_cost, valueEntry.Add_curr_expected_cost = expected.amount, expected.addCurr
	valueEntry.User_id = types.Code(system.UserId())
	err := r.valueEntries.Insert(valueEntry)
	if err == nil && valueEntry.Gl_pending {
		r.toPost = append(r.toPost, valueEntry)
	}
	return err
}
