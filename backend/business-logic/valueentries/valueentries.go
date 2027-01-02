// Package valueentries writes value entries (table 910), the costs of the item ledger entries: for
// item posting and for Adjust Cost - Item Entries.
package valueentries

import (
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Writer writes value entries in a posting's transaction; one instance per posting keeps the
// entry numbers
type Writer struct {
	src    ftables.Source
	lastNo int
}

// NewWriter opens the value entries in the posting's database (its transaction)
func NewWriter(src ftables.Source) *Writer { return &Writer{src: src} }

// LastNo is the number of the value entry inserted last (0 before the first)
func (w *Writer) LastNo() int { return w.lastNo }

// MovementOf returns the entry with the quantity that an item ledger entry is about: the receipt
// or shipment of an invoice, else the entry itself (also when date compression removed the receipt)
func (w *Writer) MovementOf(itemLedgEntry *gtables.ItemLedgerEntry) *gtables.ItemLedgerEntry {
	if itemLedgEntry.Quantity.IsZero() && itemLedgEntry.Closed_by_entry_no != 0 {
		movement := gtables.NewItemLedgerEntry(w.src)
		if movement.Get(itemLedgEntry.Closed_by_entry_no) {
			return movement
		}
	}
	return itemLedgEntry
}

// New starts a value entry without costs: the item, its place and the valuation date of
// the movement, the document, posting groups and dimensions of the item ledger entry
func (w *Writer) New(itemLedgEntry, movement *gtables.ItemLedgerEntry) *gtables.ValueEntry {
	valueEntry := gtables.NewValueEntry(w.src)
	valueEntry.InitRecord()
	valueEntry.Item_ledger_entry_no = movement.Entry_no
	if itemLedgEntry.Entry_no != movement.Entry_no {
		valueEntry.Invoice_entry_no = itemLedgEntry.Entry_no
	}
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

// Insert inserts a value entry with the next entry number
func (w *Writer) Insert(valueEntry *gtables.ValueEntry) error {
	if w.lastNo == 0 {
		last := gtables.NewValueEntry(w.src)
		last.LockTable()
		if last.FindLast() {
			w.lastNo = last.Entry_no
		}
	}
	w.lastNo = w.lastNo + 1
	valueEntry.Entry_no = w.lastNo
	valueEntry.Gl_pending = !valueEntry.Actual_cost.Equal(valueEntry.Cost_posted_to_gl) ||
		!valueEntry.Add_curr_actual_cost.Equal(valueEntry.Add_curr_cost_posted_to_gl)
	valueEntry.Created_at = types.Now()
	return valueEntry.InsertOrError(false)
}

// LastOf is the number of the last value entry of an item ledger entry (0 without one)
func (w *Writer) LastOf(itemLedgEntryNo int) int {
	valueEntry := gtables.NewValueEntry(w.src)
	valueEntry.SetRange("item_ledger_entry_no", itemLedgEntryNo)
	if !valueEntry.FindLast() {
		return 0
	}
	return valueEntry.Entry_no
}

// GLPart is the part of a value entry's cost in a G/L entry
type GLPart struct {
	GLEntryNo int
	Amount    types.Decimal
}

// Link keeps the G/L entries the cost of a value entry was posted to
func (w *Writer) Link(valueEntryNo int, parts ...GLPart) error {
	for _, part := range parts {
		link := gtables.NewValueEntryGLLink(w.src)
		link.Value_entry_no = valueEntryNo
		link.Gl_entry_no = part.GLEntryNo
		link.Amount = part.Amount
		err := link.InsertOrError(false)
		if err != nil {
			return err
		}
	}
	return nil
}

// InvoiceOf is the number of the item ledger entry whose cost fields a value entry belongs to: the
// invoice posted after the receipt or shipment, else the receipt or shipment itself. Value entries
// written before they had an Invoice Entry No. are found by their document
func (w *Writer) InvoiceOf(valueEntry *gtables.ValueEntry) int {
	if valueEntry.Invoice_entry_no != 0 {
		return valueEntry.Invoice_entry_no
	}
	movement := gtables.NewItemLedgerEntry(w.src)
	if !movement.Get(valueEntry.Item_ledger_entry_no) || movement.Invoiced_quantity.Equal(movement.Quantity) {
		return valueEntry.Item_ledger_entry_no
	}
	invoice := gtables.NewItemLedgerEntry(w.src)
	invoice.SetCurrentKey("closed_by_entry_no")
	invoice.SetRange("closed_by_entry_no", movement.Entry_no)
	invoice.SetRange("document_no", valueEntry.Document_no)
	if invoice.FindFirst() {
		return invoice.Entry_no
	}
	return valueEntry.Item_ledger_entry_no
}
