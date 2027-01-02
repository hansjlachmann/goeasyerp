package valueentries

import (
	"sort"

	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Place is where an item's stock is
type Place struct{ Variant, Location types.Code }

// Value is the quantity of an item and what it is worth: the actual cost of what is invoiced, which
// is posted to the G/L, and the expected cost of what is received or shipped and not invoiced yet
type Value struct{ Quantity, Actual, Expected types.Decimal }

// Total is the actual and the expected cost
func (v Value) Total() types.Decimal { return v.Actual.Add(v.Expected) }

// IsZero: no quantity and no cost
func (v Value) IsZero() bool {
	return v.Quantity.IsZero() && v.Actual.IsZero() && v.Expected.IsZero()
}

func (v Value) Add(other Value) Value {
	return Value{v.Quantity.Add(other.Quantity), v.Actual.Add(other.Actual), v.Expected.Add(other.Expected)}
}

// PlaceValue is the value of an item in one place
type PlaceValue struct {
	Place
	Value
}

// ValueOnDate is the value of an item on a date (zero: of all entries), by variant and location, of
// the locations in the filter ("": all); places without quantity and cost are left out. It is what
// was posted up to that date, below zero too: later postings do not change it.
//
// Costs from before there were value entries are those of the item ledger entries: an invoice's on
// its own date, and as expected cost before it. They are estimates for an earlier date, because
// Adjust Cost has overwritten what they were then
func ValueOnDate(src ftables.Source, itemNo types.Code, locationFilter string, date types.Date) []PlaceValue {
	onDate := func(posted types.Date) bool { return date.IsZero() || !posted.After(date) }
	movements, order := readMovements(src, itemNo)
	inFilter := locationsInFilter(src, itemNo, locationFilter)

	values := map[Place]Value{}
	for _, entryNo := range order {
		m := movements[entryNo]
		if inFilter != nil && !inFilter[m.entry.Location_code] {
			continue
		}
		var value Value
		if onDate(m.entry.Posting_date) {
			value.Quantity = m.entry.Quantity
		}
		for _, valueEntry := range m.valueEntries {
			if onDate(valueEntry.Posting_date) {
				value.Actual = value.Actual.Add(valueEntry.Actual_cost)
				if m.hasOwn() {
					value.Expected = value.Expected.Add(valueEntry.Expected_cost)
				}
			}
		}
		if !m.hasOwn() {
			value = value.Add(m.earlierValue(onDate))
		}
		place := Place{m.entry.Variant_code, m.entry.Location_code}
		values[place] = values[place].Add(value)
	}

	var places []PlaceValue
	for place, value := range values {
		value.Actual, value.Expected = value.Actual.Round(2), value.Expected.Round(2)
		if !value.IsZero() {
			places = append(places, PlaceValue{place, value})
		}
	}
	sort.Slice(places, func(i, j int) bool {
		a, b := places[i], places[j]
		if a.Variant != b.Variant {
			return a.Variant < b.Variant
		}
		return a.Location < b.Location
	})
	return places
}

// movement is an item ledger entry with a quantity, its invoices and its value entries
type movement struct {
	entry        *gtables.ItemLedgerEntry
	invoices     []*gtables.ItemLedgerEntry
	valueEntries []*gtables.ValueEntry
}

// readMovements reads the movements of an item, by entry no. and in their order
func readMovements(src ftables.Source, itemNo types.Code) (map[int]*movement, []int) {
	movements := map[int]*movement{}
	var order []int
	var invoices []*gtables.ItemLedgerEntry
	add := func(entry *gtables.ItemLedgerEntry) {
		movements[entry.Entry_no] = &movement{entry: entry}
		order = append(order, entry.Entry_no)
	}
	itemLedgEntry := gtables.NewItemLedgerEntry(src)
	itemLedgEntry.SetCurrentKey("item_no", "variant_code", "drop_shipment", "location_code", "posting_date")
	itemLedgEntry.SetRange("item_no", itemNo)
	for found := itemLedgEntry.FindSetBuffered(); found; found = itemLedgEntry.Next() {
		entry := gtables.NewItemLedgerEntry(src)
		entry.Copy(itemLedgEntry)
		if entry.Quantity.IsZero() && entry.Closed_by_entry_no != 0 {
			invoices = append(invoices, entry)
		} else {
			add(entry)
		}
	}
	for _, invoice := range invoices {
		m := movements[invoice.Closed_by_entry_no]
		if m == nil { // date compression removed the receipt or shipment
			add(invoice)
			continue
		}
		m.invoices = append(m.invoices, invoice)
	}
	valueEntry := gtables.NewValueEntry(src)
	valueEntry.SetCurrentKey("item_no", "variant_code", "location_code", "posting_date")
	valueEntry.SetRange("item_no", itemNo)
	for found := valueEntry.FindSetBuffered(); found; found = valueEntry.Next() {
		m := movements[valueEntry.Item_ledger_entry_no]
		if m != nil {
			entry := gtables.NewValueEntry(src)
			entry.Copy(valueEntry)
			m.valueEntries = append(m.valueEntries, entry)
		}
	}
	return movements, order
}

// locationsInFilter are the locations of the item's entries that the filter lets through (nil: all)
func locationsInFilter(src ftables.Source, itemNo types.Code, locationFilter string) map[types.Code]bool {
	if locationFilter == "" {
		return nil
	}
	locations := map[types.Code]bool{}
	itemLedgEntry := gtables.NewItemLedgerEntry(src)
	itemLedgEntry.SetRange("item_no", itemNo)
	itemLedgEntry.SetFilter("location_code", locationFilter)
	for found := itemLedgEntry.FindSetBuffered(); found; found = itemLedgEntry.Next() {
		locations[itemLedgEntry.Location_code] = true
	}
	return locations
}

// hasOwn: the receipt or shipment itself was posted with a value entry, so that its value entries
// have all of its cost
func (m *movement) hasOwn() bool {
	for _, valueEntry := range m.valueEntries {
		if !valueEntry.Adjustment && valueEntry.Invoice_entry_no == 0 &&
			valueEntry.Posting_date.Equal(m.entry.Posting_date) && valueEntry.Invoiced_quantity.Equal(m.entry.Invoiced_quantity) {
			return true
		}
	}
	return false
}

// entryOf is the number of the item ledger entry a value entry of the movement belongs to (InvoiceOf)
func (m *movement) entryOf(valueEntry *gtables.ValueEntry) int {
	if valueEntry.Invoice_entry_no != 0 {
		return valueEntry.Invoice_entry_no
	}
	if !m.entry.Invoiced_quantity.Equal(m.entry.Quantity) {
		for _, invoice := range m.invoices {
			if invoice.Document_no == valueEntry.Document_no {
				return invoice.Entry_no
			}
		}
	}
	return m.entry.Entry_no
}

// earlierValue is the part of the value on a date of a movement from before there were value entries
// that these do not have: the actual cost without one, and the expected cost
func (m *movement) earlierValue(onDate func(types.Date) bool) Value {
	if !onDate(m.entry.Posting_date) {
		return Value{}
	}
	var value Value
	notInvoiced := m.entry.Quantity
	for _, entry := range append([]*gtables.ItemLedgerEntry{m.entry}, m.invoices...) {
		notInvoiced = notInvoiced.Sub(entry.Invoiced_quantity)
		withoutValueEntry := entry.Adjusted_cost_invoiced_qty
		posted := withoutValueEntry // the cost the invoice was posted with
		for _, valueEntry := range m.valueEntries {
			if m.entryOf(valueEntry) == entry.Entry_no {
				withoutValueEntry = withoutValueEntry.Sub(valueEntry.Actual_cost)
				if valueEntry.Adjustment {
					posted = posted.Sub(valueEntry.Actual_cost)
				}
			}
		}
		if onDate(entry.Posting_date) {
			value.Actual = value.Actual.Add(withoutValueEntry)
		} else {
			value.Expected = value.Expected.Add(posted) // not invoiced yet on the date
		}
	}
	if !notInvoiced.IsZero() {
		unitCost := m.entry.Unit_cost
		if m.entry.Quantity.IsNegative() { // Adjust Cost spreads the cost of a shipment evenly
			unitCost = m.entry.Adjusted_cost_qty.Div(m.entry.Quantity)
		}
		value.Expected = value.Expected.Add(unitCost.Mul(notInvoiced).Round(2))
	}
	return value
}
