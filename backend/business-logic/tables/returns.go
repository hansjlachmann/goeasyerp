package tables

import (
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// A return takes back the cost of the sale it returns: Applies-from Entry No. is the sale's item
// ledger entry. Without it the return costs the item's unit cost.

// returnedSale reads the sale's entry with the quantity: the shipment when entryNo is its invoice
func returnedSale(src ftables.Source, entryNo int) *gtables.ItemLedgerEntry {
	sale := gtables.NewItemLedgerEntry(src)
	if !sale.Get(entryNo) {
		return nil
	}
	if sale.Quantity.IsZero() && sale.Closed_by_entry_no != 0 && !sale.Get(sale.Closed_by_entry_no) {
		return nil
	}
	return sale
}

// returnableQty is the quantity of a sale that no return has taken back (positive)
func returnableQty(src ftables.Source, sale *gtables.ItemLedgerEntry) types.Decimal {
	quantity := sale.Quantity.Neg()
	returned := gtables.NewItemLedgerEntry(src)
	returned.SetCurrentKey("applies_from_entry_no")
	returned.SetRange("applies_from_entry_no", sale.Entry_no)
	for found := returned.FindSetBuffered(); found; found = returned.Next() {
		quantity = quantity.Sub(returned.Quantity)
	}
	return quantity
}

// GetReturnedSale returns the entry of the sale that a return of an item (quantity in the base unit)
// takes back; an error when entryNo is not a sale of the item and variant, or less than the quantity
// is left of it
func GetReturnedSale(src ftables.Source, entryNo int, itemNo, variantCode types.Code, quantityBase types.Decimal) (*gtables.ItemLedgerEntry, error) {
	sale := returnedSale(src, entryNo)
	if sale == nil || sale.Entry_type != gtables.ItemLedgerEntry_Entry_type.Sale || !sale.Quantity.IsNegative() ||
		sale.Item_no != itemNo || sale.Variant_code != variantCode {
		return nil, apperrors.ReturnEntryNotSale(system.Format(entryNo), itemNo.String())
	}
	left := returnableQty(src, sale)
	if quantityBase.GreaterThan(left) {
		return nil, apperrors.ReturnQtyTooHigh(system.Format(left), system.Format(sale.Entry_no))
	}
	return sale, nil
}

// SaleUnitCost is the unit cost of a sale's entry, in the base unit
func SaleUnitCost(sale *gtables.ItemLedgerEntry) types.Decimal {
	return system.Round(sale.Adjusted_cost_qty.Div(sale.Quantity), types.MustDecimal("0.00001"))
}

// FindReturnedSale finds the entry of a posted invoice's line, for the credit memo copied from it: of
// the invoice, the line's item, variant and quantity. 0 when there is none, such as for a line that
// invoiced several shipments. taken: the entries found for the lines before
func FindReturnedSale(src ftables.Source, invoiceNo types.Code, line *gtables.SalesLine, taken map[int]bool) int {
	if line.Type != gtables.SalesLine_Type.Item || !line.Quantity_base.IsPositive() {
		return 0
	}
	invoiced := gtables.NewItemLedgerEntry(src)
	invoiced.SetCurrentKey("document_no", "posting_date")
	invoiced.SetRange("document_no", invoiceNo)
	invoiced.SetRange("entry_type", gtables.ItemLedgerEntry_Entry_type.Sale)
	invoiced.SetRange("item_no", line.No)
	invoiced.SetRange("variant_code", line.Variant_code)
	for found := invoiced.FindSetBuffered(); found; found = invoiced.Next() {
		if taken[invoiced.Entry_no] || !invoiced.Invoiced_quantity.Neg().Equal(line.Quantity_base) {
			continue
		}
		sale, err := GetReturnedSale(src, invoiced.Entry_no, line.No, line.Variant_code, line.Quantity_base)
		if err == nil {
			taken[invoiced.Entry_no] = true
			return sale.Entry_no
		}
	}
	return 0
}

// OnValidate_Applies_from_entry_no: only on a credit memo's item line; the line costs what the sale did
func (salesLineLogic) OnValidate_Applies_from_entry_no(rec *gtables.SalesLine) error {
	if rec.Applies_from_entry_no == 0 {
		return nil
	}
	err := rec.TestField("document_type", gtables.SalesLine_Document_type.CreditMemo)
	if err == nil {
		err = rec.TestField("type", gtables.SalesLine_Type.Item)
	}
	if err != nil {
		return err
	}
	sale, err := GetReturnedSale(rec, rec.Applies_from_entry_no, rec.No, rec.Variant_code, rec.Quantity_base)
	if err != nil {
		return err
	}
	rec.Applies_from_entry_no = sale.Entry_no
	item := gtables.NewItem(rec)
	if item.Get(rec.No) && item.Costing_method == gtables.Item_Costing_method.Standard {
		return nil
	}
	return rec.Validate("unit_cost_lcy", system.Round(SaleUnitCost(sale).Mul(rec.Qty_per_unit_of_measure), types.MustDecimal("0.00001")))
}

// OnValidate_Applies_from_entry_no: only on a sale of a negative quantity
func (itemJournalLineLogic) OnValidate_Applies_from_entry_no(rec *gtables.ItemJournalLine) error {
	if rec.Applies_from_entry_no == 0 {
		return nil
	}
	err := rec.TestField("entry_type", gtables.ItemJournalLine_Entry_type.Sale)
	if err != nil {
		return err
	}
	sale, err := GetReturnedSale(rec, rec.Applies_from_entry_no, rec.Item_no, rec.Variant_code, rec.Quantity_base.Neg())
	if err != nil {
		return err
	}
	rec.Applies_from_entry_no = sale.Entry_no
	return nil
}
