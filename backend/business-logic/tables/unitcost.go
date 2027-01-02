package tables

import (
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The unit cost of a FIFO item is the cost of the next unit to be sold: of its oldest entry in
// stock (LIFO: its newest), the one that posting applies a sale to. Standard and Average items
// have their standard and average cost.

// ItemUnitCost is the unit cost of an item, of all its locations and variants
func ItemUnitCost(item *gtables.Item) types.Decimal {
	if !costsNextUnit(item) {
		return otherUnitCost(item)
	}
	next := gtables.NewItemLedgerEntry(item)
	next.SetCurrentKey("item_no", "open", "positive", "posting_date")
	next.SetRange("item_no", item.No)
	return nextUnitCost(item, next)
}

// ItemUnitCostAt is the unit cost of an item's variant at a location, where a sale takes it from
func ItemUnitCostAt(item *gtables.Item, variantCode, locationCode types.Code) types.Decimal {
	if !costsNextUnit(item) {
		return item.Unit_cost
	}
	next := gtables.NewItemLedgerEntry(item)
	next.SetCurrentKey("item_no", "variant_code", "open", "positive", "location_code", "posting_date")
	next.SetRange("item_no", item.No)
	next.SetRange("variant_code", variantCode)
	next.SetRange("location_code", locationCode)
	return nextUnitCost(item, next)
}

// UpdateItemUnitCost saves the item's unit cost after its entries changed; item is read again
func UpdateItemUnitCost(item *gtables.Item) error {
	if !costsNextUnit(item) {
		return nil
	}
	err := item.GetOrError(item.No)
	if err != nil || ItemUnitCost(item).Equal(item.Unit_cost) {
		return err
	}
	item.LockTable()
	err = item.GetOrError(item.No)
	if err != nil {
		return err
	}
	err = updateItemUnitCost(item)
	if err != nil {
		return err
	}
	return item.ModifyOrError(false)
}

// costsNextUnit: the item costs what its next unit does
func costsNextUnit(item *gtables.Item) bool {
	return item.No != "" && !item.Inventory_value_zero &&
		(item.Costing_method == gtables.Item_Costing_method.FIFO || item.Costing_method == gtables.Item_Costing_method.LIFO)
}

// otherUnitCost: the unit cost of an item that does not cost what its next unit does
func otherUnitCost(item *gtables.Item) types.Decimal {
	if item.Costing_method == gtables.Item_Costing_method.Standard {
		return item.Standard_cost
	}
	return item.Average_cost
}

// nextUnitCost is the unit cost of the next of the entries in stock. With nothing in stock it is what
// the item cost last, with its indirect cost. An item that was never bought has its average cost, or
// keeps the unit cost it was given
func nextUnitCost(item *gtables.Item, next *gtables.ItemLedgerEntry) types.Decimal {
	next.SetRange("open", true)
	next.SetRange("positive", true)
	found := false
	if item.Costing_method == gtables.Item_Costing_method.LIFO {
		found = next.FindLast()
	} else {
		found = next.FindFirst()
	}
	if found {
		return system.Round(receivedCost(next).Div(next.Quantity), unitPrecision)
	}
	if item.Last_direct_cost.IsPositive() {
		indirect := types.NewDecimalFromInt(1).Add(item.Indirect_cost_percent.Div(types.NewDecimalFromInt(100)))
		return system.Round(item.Last_direct_cost.Mul(indirect), unitPrecision)
	}
	if item.Average_cost.IsPositive() {
		return item.Average_cost
	}
	return item.Unit_cost
}

// receivedCost is the cost of a receipt with its invoices: Adjust Cost has not given it to the receipt
// yet when the invoice was posted later
func receivedCost(receipt *gtables.ItemLedgerEntry) types.Decimal {
	if receipt.Cost_is_adjusted || receipt.Invoiced_quantity.Equal(receipt.Quantity) {
		return receipt.Adjusted_cost_qty
	}
	invoiced, quantity := receipt.Adjusted_cost_invoiced_qty, receipt.Invoiced_quantity
	invoice := gtables.NewItemLedgerEntry(receipt)
	invoice.SetCurrentKey("closed_by_entry_no")
	invoice.SetRange("closed_by_entry_no", receipt.Entry_no)
	for found := invoice.FindSetBuffered(); found; found = invoice.Next() {
		invoiced = invoiced.Add(invoice.Adjusted_cost_invoiced_qty)
		quantity = quantity.Add(invoice.Invoiced_quantity)
	}
	return invoiced.Add(system.Round(receipt.Unit_cost.Mul(receipt.Quantity.Sub(quantity))))
}
