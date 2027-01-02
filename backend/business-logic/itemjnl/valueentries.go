package itemjnl

import (
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Value entries (table 910): item posting writes the cost of every item ledger entry as an entry
// of its own, next to the entry's cost fields, which stay in charge until the reports work from
// the value entries (#440).
//
// A value entry belongs to a movement: an entry with a quantity. A receipt or shipment that is
// not invoiced has an expected cost; its invoice — an item ledger entry without quantity — is a
// value entry of the receipt or shipment, with the actual cost and the expected cost it takes back.

// costChange is the changed actual cost of an item ledger entry posted before
type costChange struct {
	itemLedgEntry                                *gtables.ItemLedgerEntry
	actual, posted, addCurrActual, addCurrPosted types.Decimal
}

// RunCostLater posts a line as Run does, but leaves its value entry to the caller, which sets the
// cost of the entry afterwards and then calls InsertValueEntry (the BOM journal's assembled item)
func (p *ItemJnlPostLine) RunCostLater(itemJnlLine *gtables.ItemJournalLine) error {
	p.costLater = true
	defer func() { p.costLater = false }()
	return p.Run(itemJnlLine)
}

// InsertValueEntry writes the value entry of an item ledger entry from its costs
func (p *ItemJnlPostLine) InsertValueEntry(itemLedgEntry *gtables.ItemLedgerEntry) error {
	movement := p.valueEntries.MovementOf(itemLedgEntry)
	valueEntry := p.valueEntries.New(itemLedgEntry, movement)
	valueEntry.Invoiced_quantity = itemLedgEntry.Invoiced_quantity
	valueEntry.Actual_cost = itemLedgEntry.Adjusted_cost_invoiced_qty
	valueEntry.Add_curr_actual_cost = itemLedgEntry.Add_curr_adj_cost_inv_qty
	valueEntry.Cost_posted_to_gl = itemLedgEntry.Cost_posted_to_gl
	valueEntry.Add_curr_cost_posted_to_gl = itemLedgEntry.Add_curr_cost_posted_to_gl
	valueEntry.Amount = itemLedgEntry.Amount
	valueEntry.Discount_amount = itemLedgEntry.Discount_amount
	if movement.Entry_no == itemLedgEntry.Entry_no {
		valueEntry.Expected_cost = itemLedgEntry.Adjusted_cost_qty.Sub(itemLedgEntry.Adjusted_cost_invoiced_qty)
		valueEntry.Add_curr_expected_cost = itemLedgEntry.Add_currency_adj_cost_qty.Sub(itemLedgEntry.Add_curr_adj_cost_inv_qty)
	} else {
		err := p.takeBackExpectedCost(valueEntry, movement)
		if err != nil {
			return err
		}
	}
	if itemLedgEntry.Applies_from_entry_no != 0 {
		valueEntry.Applies_from_entry_no = p.valueEntries.LastOf(itemLedgEntry.Applies_from_entry_no)
	}
	return p.insertLinked(valueEntry, itemLedgEntry.Entry_no)
}

// insertLinked writes a value entry of an item ledger entry with the G/L entries posted for it
func (p *ItemJnlPostLine) insertLinked(valueEntry *gtables.ValueEntry, itemLedgEntryNo int) error {
	err := p.valueEntries.Insert(valueEntry)
	if err == nil {
		err = p.valueEntries.Link(valueEntry.Entry_no, p.glParts[itemLedgEntryNo]...)
	}
	delete(p.glParts, itemLedgEntryNo)
	return err
}

// takeBackExpectedCost: an invoice takes back its share of the expected cost that the value
// entries of the receipt or shipment still have, the last invoice all of it. Nothing for a
// receipt or shipment posted before there were value entries
func (p *ItemJnlPostLine) takeBackExpectedCost(valueEntry *gtables.ValueEntry, movement *gtables.ItemLedgerEntry) error {
	posted := gtables.NewValueEntry(p.src)
	posted.SetCurrentKey("item_ledger_entry_no", "entry_type")
	posted.SetRange("item_ledger_entry_no", movement.Entry_no)
	err := posted.CalcSums("invoiced_quantity", "expected_cost", "add_curr_expected_cost")
	if err != nil {
		return err
	}
	expected, addCurrExpected := posted.Expected_cost.Round(2), p.roundAmount(posted.Add_curr_expected_cost)
	notInvoiced := movement.Quantity.Sub(posted.Invoiced_quantity).Round(5)
	if valueEntry.Invoiced_quantity.Abs().LessThan(notInvoiced.Abs()) {
		expected = expected.Mul(valueEntry.Invoiced_quantity).Div(notInvoiced).Round(2)
		addCurrExpected = p.roundAmount(addCurrExpected.Mul(valueEntry.Invoiced_quantity).Div(notInvoiced))
	}
	valueEntry.Expected_cost = expected.Neg()
	valueEntry.Add_curr_expected_cost = addCurrExpected.Neg()
	return nil
}

// insertCostChanges writes the cost changes of entries posted before (adjustSalesInv) as
// adjustments on the date of the entry that caused them
func (p *ItemJnlPostLine) insertCostChanges() error {
	causedBy := p.valueEntries.LastNo()
	for _, change := range p.costChanges {
		valueEntry := p.valueEntries.New(change.itemLedgEntry, p.valueEntries.MovementOf(change.itemLedgEntry))
		valueEntry.Adjustment = true
		valueEntry.Caused_by_entry_no = causedBy
		valueEntry.Posting_date = p.itemLedgEntry.Posting_date
		valueEntry.Document_no = p.itemLedgEntry.Document_no
		valueEntry.Source_code = p.itemLedgEntry.Source_code
		valueEntry.Reason_code = p.itemLedgEntry.Reason_code
		valueEntry.Actual_cost = change.actual
		valueEntry.Add_curr_actual_cost = change.addCurrActual
		valueEntry.Cost_posted_to_gl = change.posted
		valueEntry.Add_curr_cost_posted_to_gl = change.addCurrPosted
		err := p.insertLinked(valueEntry, change.itemLedgEntry.Entry_no)
		if err != nil {
			return err
		}
	}
	p.costChanges = nil
	return nil
}
