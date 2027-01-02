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
	movement := p.movementOf(itemLedgEntry)
	valueEntry := p.newValueEntry(itemLedgEntry, movement)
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
	return p.insertValueEntry(valueEntry)
}

// movementOf returns the entry with the quantity that an item ledger entry is about: the receipt
// or shipment of an invoice, else the entry itself (also when date compression removed the receipt)
func (p *ItemJnlPostLine) movementOf(itemLedgEntry *gtables.ItemLedgerEntry) *gtables.ItemLedgerEntry {
	if itemLedgEntry.Quantity.IsZero() && itemLedgEntry.Closed_by_entry_no != 0 {
		movement := gtables.NewItemLedgerEntry(p.src)
		if movement.Get(itemLedgEntry.Closed_by_entry_no) {
			return movement
		}
	}
	return itemLedgEntry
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
	causedBy := p.valueEntryNo
	for _, change := range p.costChanges {
		valueEntry := p.newValueEntry(change.itemLedgEntry, p.movementOf(change.itemLedgEntry))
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
		err := p.insertValueEntry(valueEntry)
		if err != nil {
			return err
		}
	}
	p.costChanges = nil
	return nil
}

// newValueEntry starts a value entry without costs: the item, its place and the valuation date of
// the movement, the document, posting groups and dimensions of the item ledger entry
func (p *ItemJnlPostLine) newValueEntry(itemLedgEntry, movement *gtables.ItemLedgerEntry) *gtables.ValueEntry {
	valueEntry := gtables.NewValueEntry(p.src)
	valueEntry.InitRecord()
	valueEntry.Item_ledger_entry_no = movement.Entry_no
	valueEntry.Item_no = movement.Item_no
	valueEntry.Variant_code = movement.Variant_code
	valueEntry.Location_code = movement.Location_code
	valueEntry.Valuation_date = movement.Posting_date
	valueEntry.Entry_type = gtables.ValueEntry_Entry_type.DirectCost
	valueEntry.Posting_date = itemLedgEntry.Posting_date
	valueEntry.Document_no = itemLedgEntry.Document_no
	valueEntry.Item_entry_type = gtables.ValueEntryItem_entry_type(itemLedgEntry.Entry_type)
	valueEntry.Drop_shipment = itemLedgEntry.Drop_shipment
	valueEntry.Source_type = gtables.ValueEntrySource_type(itemLedgEntry.Source_type)
	valueEntry.Source_no = itemLedgEntry.Source_no
	valueEntry.Salespers_purch_code = itemLedgEntry.Salespers_purch_code
	valueEntry.Inventory_posting_group = itemLedgEntry.Inventory_posting_group
	valueEntry.Gen_bus_posting_group = itemLedgEntry.Gen_bus_posting_group
	valueEntry.Gen_prod_posting_group = itemLedgEntry.Gen_prod_posting_group
	valueEntry.Dimension_1_code = itemLedgEntry.Dimension_1_code
	valueEntry.Dimension_2_code = itemLedgEntry.Dimension_2_code
	valueEntry.Reason_code = itemLedgEntry.Reason_code
	valueEntry.Source_code = itemLedgEntry.Source_code
	valueEntry.User_id = itemLedgEntry.User_id
	return valueEntry
}

// insertValueEntry inserts a value entry with the next entry number
func (p *ItemJnlPostLine) insertValueEntry(valueEntry *gtables.ValueEntry) error {
	if p.valueEntryNo == 0 {
		last := gtables.NewValueEntry(p.src)
		last.LockTable()
		if last.FindLast() {
			p.valueEntryNo = last.Entry_no
		}
	}
	p.valueEntryNo = p.valueEntryNo + 1
	valueEntry.Entry_no = p.valueEntryNo
	valueEntry.Gl_pending = !valueEntry.Actual_cost.Equal(valueEntry.Cost_posted_to_gl) ||
		!valueEntry.Add_curr_actual_cost.Equal(valueEntry.Add_curr_cost_posted_to_gl)
	valueEntry.Created_at = types.Now()
	return valueEntry.InsertOrError(false)
}
