package itemjnl

import (
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/genjnl"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reservmgt"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/valueentries"
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/i18n"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

const itemLedgEntryTable = gtables.ItemLedgerEntryTableName

var unitPrecision = types.MustDecimal("0.00001")

// ItemJnlPostLine is codeunit 22 Item Jnl.-Post Line: it posts an item journal line — an item
// ledger entry applied to the open entries of the other sign (by Applies-to Entry, else FIFO or
// LIFO by the item's costing method), its application entries, the item's unit cost (average
// and last direct cost), the Item Register and, with Automatic Cost Posting, the inventory value
// to the G/L (codeunit 12). Open it on the posting's transaction; one instance per posting keeps
// the entry numbers, the Item Register and the G/L Register.
//
// With an additional reporting currency every cost has its amount in that currency too
// (Additional-Currency Unit Cost — the document's unit cost when it is in the currency, else the
// LCY unit cost at the posting date's rate —, Add.-Currency Adj. Cost (Qty.), Add.-Curr. Adj.
// Cost (Inv Qty), the item's Add.-Curr. Average Cost) and the inventory posting carries it into
// the G/L.
//
// Reservations: a line that reserved from the inventory (Positive Reserved Qty.) takes the item
// ledger entries it reserved first, the reservations of a supply line (Negative Reserved Qty.) go
// to the entry it posts (codeunit 400 TransferItemJnlToItemLedgEntry).
//
// Item tracking: the entries carry the line's Serial No. and Lot No. (a transfer's New Serial
// No./New Lot No. at its new location); an outbound entry with a serial number takes that
// serial number's inbound entry (Costing Method Specific needs one), with a lot number only that
// lot's; a serial number is on inventory once. Bins: the entries carry the line's Bin Code (a
// transfer's New Bin Code), an outbound entry takes the inbound entries of its bin.
type ItemJnlPostLine struct {
	src ftables.Source

	itemJnlLine        *gtables.ItemJournalLine
	itemLedgEntry      *gtables.ItemLedgerEntry
	item               *gtables.Item
	itemReg            *gtables.ItemRegister
	invtSetup          *gtables.InventorySetup
	sourceCodeSetup    *gtables.SourceCodeSetup
	genPostingSetup    *gtables.GeneralPostingSetup
	itemJnlCheckLine   ItemJnlCheckLine
	genJnlPostLine     *genjnl.GenJnlPostLine
	checkLine          bool
	entryNo            int
	physInvtEntryNo    int
	applicationEntryNo int
	valueEntries       *valueentries.Writer
	costChanges        []costChange                  // of entries posted before, written after the line's value entry
	glParts            map[int][]valueentries.GLPart // by item ledger entry, until its value entry is written
	costLater          bool                          // the caller writes the value entry (RunCostLater)
	invtSetupRead      bool
	glSetupRead        bool
	glSetup            *gtables.GeneralLedgerSetup
	currency           *gtables.Currency // the additional reporting currency (blank without one)
}

// NewItemJnlPostLine opens the posting codeunit in the posting's database (its transaction)
func NewItemJnlPostLine(src ftables.Source) *ItemJnlPostLine {
	return &ItemJnlPostLine{src: src, valueEntries: valueentries.NewWriter(src)}
}

// Run checks and posts a journal line (OnRun); the line gets the posting's changes (Item Shpt.
// Entry No.)
func (p *ItemJnlPostLine) Run(itemJnlLine *gtables.ItemJournalLine) error {
	p.checkLine = true
	return p.run(itemJnlLine)
}

// RunWithoutCheck posts a journal line its caller checked (Item Jnl.-Post Batch)
func (p *ItemJnlPostLine) RunWithoutCheck(itemJnlLine *gtables.ItemJournalLine) error {
	p.checkLine = false
	return p.run(itemJnlLine)
}

func (p *ItemJnlPostLine) run(itemJnlLine *gtables.ItemJournalLine) error {
	p.itemJnlLine = gtables.NewItemJournalLine(p.src)
	p.itemJnlLine.Copy(itemJnlLine)
	err := p.code()
	if err != nil {
		return err
	}
	itemJnlLine.Item_shpt_entry_no = p.itemJnlLine.Item_shpt_entry_no
	return nil
}

// GetItemReg returns the Item Register of the posting (No. 0 before the first entry)
func (p *ItemJnlPostLine) GetItemReg() *gtables.ItemRegister {
	if p.itemReg == nil {
		return gtables.NewItemRegister(p.src)
	}
	return p.itemReg
}

// GetGLReg returns the G/L Register of the inventory postings (No. 0 when none were posted)
func (p *ItemJnlPostLine) GetGLReg() *gtables.GLRegister {
	if p.genJnlPostLine == nil {
		return gtables.NewGLRegister(p.src)
	}
	return p.genJnlPostLine.GetGLReg()
}

func (p *ItemJnlPostLine) code() error {
	itemJnlLine := p.itemJnlLine
	if tables.ItemJnlLineEmptyLine(itemJnlLine) {
		return nil
	}

	if p.checkLine {
		err := p.itemJnlCheckLine.RunCheck(itemJnlLine)
		if err != nil {
			return err
		}
	}

	if itemJnlLine.Document_date.IsZero() {
		itemJnlLine.Document_date = itemJnlLine.Posting_date
	}
	if !p.invtSetupRead {
		p.invtSetupRead = true
		p.invtSetup = gtables.GetInventorySetup(p.src)
		if p.invtSetup.Automatic_cost_posting {
			p.sourceCodeSetup = gtables.GetSourceCodeSetup(p.src)
		}
	}

	if p.entryNo == 0 {
		itemLedgEntry := gtables.NewItemLedgerEntry(p.src)
		itemLedgEntry.LockTable()
		if itemLedgEntry.FindLast() {
			p.entryNo = itemLedgEntry.Entry_no
		}
	}

	err := p.getGLSetup()
	if err != nil {
		return err
	}

	p.item = gtables.NewItem(p.src)
	err = p.item.GetOrError(itemJnlLine.Item_no)
	if err != nil {
		return err
	}
	err = p.item.TestField("blocked", false)
	if err != nil {
		return err
	}

	if p.item.Reserve == gtables.Item_Reserve.Always &&
		!itemJnlLine.Positive_reserved_qty_base.Abs().Equal(itemJnlLine.Quantity_base.Abs()) &&
		(tables.ItemJnlLineSigned(itemJnlLine, itemJnlLine.Quantity_base).IsNegative() || itemJnlLine.Entry_type == gtables.ItemJournalLine_Entry_type.Transfer) {
		return apperrors.ItemMustBeReserved(gtables.ItemTableName, "reserve", p.item.No.String(), p.item.Reserve)
	}

	if itemJnlLine.Inventory_posting_group == "" {
		err = p.item.TestField("inventory_posting_group")
		if err != nil {
			return err
		}
		itemJnlLine.Inventory_posting_group = p.item.Inventory_posting_group
	}

	if p.genPostingSetup == nil ||
		itemJnlLine.Gen_bus_posting_group != p.genPostingSetup.Gen_bus_posting_group ||
		itemJnlLine.Gen_prod_posting_group != p.genPostingSetup.Gen_prod_posting_group {
		p.genPostingSetup = gtables.NewGeneralPostingSetup(p.src)
		err = p.genPostingSetup.GetOrError(map[string]interface{}{"gen_bus_posting_group": itemJnlLine.Gen_bus_posting_group, "gen_prod_posting_group": itemJnlLine.Gen_prod_posting_group})
		if err != nil {
			return err
		}
	}

	if itemJnlLine.Quantity.IsZero() && !itemJnlLine.Invoiced_quantity.IsZero() {
		err = itemJnlLine.TestField("item_shpt_entry_no")
		if err != nil {
			return err
		}
	} else {
		if !itemJnlLine.Quantity.Equal(itemJnlLine.Invoiced_quantity) {
			err = itemJnlLine.TestField("invoiced_quantity", types.Decimal{})
			if err != nil {
				return err
			}
		}
		err = itemJnlLine.TestField("item_shpt_entry_no", 0)
		if err != nil {
			return err
		}
	}

	if itemJnlLine.Qty_per_unit_of_measure.IsZero() {
		itemJnlLine.Qty_per_unit_of_measure = types.NewDecimalFromInt(1)
	}
	itemJnlLine.Quantity = itemJnlLine.Quantity_base
	itemJnlLine.Invoiced_quantity = itemJnlLine.Invoiced_qty_base
	itemJnlLine.Unit_amount = system.Round(itemJnlLine.Unit_amount.Div(itemJnlLine.Qty_per_unit_of_measure), unitPrecision)
	itemJnlLine.Unit_cost = system.Round(itemJnlLine.Unit_cost.Div(itemJnlLine.Qty_per_unit_of_measure), unitPrecision)
	itemJnlLine.Source_currency_unit_cost = system.Round(itemJnlLine.Source_currency_unit_cost.Div(itemJnlLine.Qty_per_unit_of_measure), unitPrecision)

	p.itemLedgEntry = gtables.NewItemLedgerEntry(p.src)
	itemLedgEntry := p.itemLedgEntry
	err = p.initItemLedgEntry(itemLedgEntry)
	if err != nil {
		return err
	}

	followsSale, err := p.takeBackSaleCost(itemLedgEntry)
	if err != nil {
		return err
	}

	itemLedgEntry.Remaining_quantity = itemLedgEntry.Quantity
	itemLedgEntry.Open = !itemLedgEntry.Remaining_quantity.IsZero()
	itemLedgEntry.Positive = itemLedgEntry.Remaining_quantity.IsPositive()
	if !itemLedgEntry.Invoiced_quantity.IsZero() {
		itemLedgEntry.Unit_amount = system.Round(itemLedgEntry.Amount.Div(itemLedgEntry.Invoiced_quantity), unitPrecision)
	}

	if itemLedgEntry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Transfer || p.item.Inventory_value_zero {
		itemLedgEntry.Adjusted_cost_qty = types.Decimal{}
		itemLedgEntry.Adjusted_cost_invoiced_qty = types.Decimal{}
		itemLedgEntry.Add_currency_adj_cost_qty = types.Decimal{}
		itemLedgEntry.Add_curr_adj_cost_inv_qty = types.Decimal{}
	} else {
		if p.item.Costing_method == gtables.Item_Costing_method.Average &&
			itemLedgEntry.Invoiced_quantity.IsNegative() &&
			!itemJnlLine.Drop_shipment {
			itemLedgEntry.Adjusted_cost_qty = system.Round(itemLedgEntry.Quantity.Mul(p.item.Average_cost))
			itemLedgEntry.Add_currency_adj_cost_qty = p.roundAmount(itemLedgEntry.Quantity.Mul(p.item.Add_curr_average_cost))
			itemLedgEntry.Adjusted_cost_invoiced_qty = system.Round(itemLedgEntry.Invoiced_quantity.Mul(p.item.Average_cost))
			itemLedgEntry.Add_curr_adj_cost_inv_qty = p.roundAmount(itemLedgEntry.Invoiced_quantity.Mul(p.item.Add_curr_average_cost))
			itemLedgEntry.Unit_cost = p.item.Average_cost
			itemLedgEntry.Additional_currency_unit_cost = p.item.Add_curr_average_cost
			netInvoicedQty := p.itemNetInvoicedQty(itemLedgEntry.Drop_shipment)
			if netInvoicedQty.IsNegative() {
				itemLedgEntry.Invt_qty_not_adjusted = itemLedgEntry.Invoiced_quantity
			} else {
				if netInvoicedQty.LessThan(itemLedgEntry.Invoiced_quantity.Abs()) {
					itemLedgEntry.Invt_qty_not_adjusted = itemLedgEntry.Invoiced_quantity.Add(netInvoicedQty)
				}
			}
			if itemLedgEntry.Invt_qty_not_adjusted.IsZero() {
				itemLedgEntry.Cost_is_adjusted = true
			} else {
				itemLedgEntry.Adjust_invoice_cost = true
			}
		} else {
			itemLedgEntry.Adjusted_cost_qty = system.Round(itemLedgEntry.Quantity.Mul(itemLedgEntry.Unit_cost))
			itemLedgEntry.Add_currency_adj_cost_qty = p.roundAmount(itemLedgEntry.Quantity.Mul(itemLedgEntry.Additional_currency_unit_cost))
			itemLedgEntry.Adjusted_cost_invoiced_qty = system.Round(itemLedgEntry.Invoiced_quantity.Mul(itemLedgEntry.Unit_cost))
			itemLedgEntry.Add_curr_adj_cost_inv_qty = p.roundAmount(itemLedgEntry.Invoiced_quantity.Mul(itemLedgEntry.Additional_currency_unit_cost))
		}
	}

	if itemLedgEntry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Transfer {
		itemLedgEntry.Cost_is_adjusted = false
	} else {
		if itemLedgEntry.Invoiced_quantity.IsPositive() { // Purchase invoice
			itemLedgEntry.Cost_is_adjusted = !followsSale // Adjust Cost: final when the sale's cost is
			if p.item.Costing_method == gtables.Item_Costing_method.Average && !itemJnlLine.Drop_shipment {
				netInvoicedQty := p.itemNetInvoicedQty(itemLedgEntry.Drop_shipment)
				if netInvoicedQty.IsNegative() {
					err = p.adjustSalesInv()
					if err != nil {
						return err
					}
				}
			}
		}
	}

	itemLedgEntry.Closed_by_entry_no = itemJnlLine.Item_shpt_entry_no

	if itemLedgEntry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Transfer {
		itemLedgEntry.Unit_cost = types.Decimal{}
		itemLedgEntry.Additional_currency_unit_cost = types.Decimal{}
		itemLedgEntry.Unit_amount = types.Decimal{}
	}

	if itemJnlLine.Negative_reserved_qty_base.IsNegative() &&
		itemLedgEntry.Entry_type != gtables.ItemLedgerEntry_Entry_type.Transfer {
		err = reservmgt.New(p.src).TransferItemJnlToItemLedgEntry(itemJnlLine, itemLedgEntry)
		if err != nil {
			return err
		}
	}

	err = p.applyItemLedgEntry(itemLedgEntry, false)
	if err != nil {
		return err
	}

	if itemLedgEntry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Transfer && !itemLedgEntry.Quantity.IsZero() {
		itemLedgEntry.Unit_cost = system.Round(itemLedgEntry.Unit_cost.Div(itemLedgEntry.Quantity), unitPrecision)
		itemLedgEntry.Additional_currency_unit_cost = system.Round(itemLedgEntry.Additional_currency_unit_cost.Div(itemLedgEntry.Quantity), unitPrecision)
		itemLedgEntry.Unit_amount = system.Round(itemLedgEntry.Amount.Div(itemLedgEntry.Quantity), unitPrecision)
	}

	if !itemJnlLine.Phys_inventory || !itemJnlLine.Quantity.IsZero() {
		err = p.insertItemLedgEntry(itemLedgEntry)
		if err != nil {
			return err
		}
		err = p.insertCostChanges()
		if err != nil {
			return err
		}
		if itemLedgEntry.Positive {
			err = p.insertApplicationEntry(itemLedgEntry.Entry_no, itemLedgEntry.Entry_no, 0, 0, itemLedgEntry.Entry_type,
				itemLedgEntry.Posting_date, itemLedgEntry.Document_no, itemLedgEntry.Quantity)
			if err != nil {
				return err
			}
		}
		err = p.updateUnitCost()
		if err == nil {
			err = tables.UpdateItemUnitCost(p.item) // another unit may be the next to be sold
		}
		if err != nil {
			return err
		}
	}

	if itemJnlLine.Phys_inventory {
		err = p.insertPhysInventoryEntry()
		if err != nil {
			return err
		}
	}

	if !itemJnlLine.Quantity.IsZero() && itemJnlLine.Invoiced_quantity.IsZero() {
		itemJnlLine.Item_shpt_entry_no = itemLedgEntry.Entry_no // Entry no. is returned to shipment/receipt
	}
	return nil
}

// takeBackSaleCost: a return with an Applies-from Entry No. has the unit cost of the sale it takes
// back; it follows the sale's later changes (Adjust Cost). A Standard item keeps its standard cost
func (p *ItemJnlPostLine) takeBackSaleCost(itemLedgEntry *gtables.ItemLedgerEntry) (bool, error) {
	itemJnlLine := p.itemJnlLine
	if itemJnlLine.Applies_from_entry_no == 0 {
		return false, nil
	}
	err := itemJnlLine.TestField("entry_type", gtables.ItemJournalLine_Entry_type.Sale)
	if err != nil {
		return false, err
	}
	if !itemLedgEntry.Quantity.IsPositive() || !itemLedgEntry.Quantity.Equal(itemLedgEntry.Invoiced_quantity) {
		return false, itemJnlLine.TestField("applies_from_entry_no", 0) // a return, invoiced at once
	}
	sale, err := tables.GetReturnedSale(p.src, itemJnlLine.Applies_from_entry_no, itemLedgEntry.Item_no, itemLedgEntry.Variant_code, itemLedgEntry.Quantity)
	if err != nil {
		return false, err
	}
	itemLedgEntry.Applies_from_entry_no = sale.Entry_no
	if p.item.Costing_method == gtables.Item_Costing_method.Standard {
		return false, nil
	}
	itemLedgEntry.Unit_cost = tables.SaleUnitCost(sale)
	itemLedgEntry.Additional_currency_unit_cost = system.Round(sale.Add_currency_adj_cost_qty.Div(sale.Quantity), unitPrecision)
	return true, nil
}

// itemNetInvoicedQty is the item's Net Invoiced Qty. for drop shipments or not
func (p *ItemJnlPostLine) itemNetInvoicedQty(dropShipment bool) types.Decimal {
	err := p.item.SetFlowFilter("drop_shipment_filter", system.Format(dropShipment))
	if err != nil {
		return types.Decimal{}
	}
	p.item.CalcFields("net_invoiced_qty")
	_ = p.item.SetFlowFilter("drop_shipment_filter", "")
	return p.item.Net_invoiced_qty
}

// updateUnitCost: an increase of the invoiced inventory updates the item's last direct cost
// (purchases and positive adjustments) and average cost
func (p *ItemJnlPostLine) updateUnitCost() error {
	itemLedgEntry := p.itemLedgEntry
	if itemLedgEntry.Invoiced_quantity.IsPositive() { // Any increase in Net Invoiced Quantity
		p.item.LockTable()
		err := p.item.GetOrError(p.item.No)
		if err != nil {
			return err
		}

		if (itemLedgEntry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Purchase || itemLedgEntry.Entry_type == gtables.ItemLedgerEntry_Entry_type.PositiveAdjmt) &&
			itemLedgEntry.Amount.Add(itemLedgEntry.Discount_amount).IsPositive() {
			p.item.Last_direct_cost = system.Round(itemLedgEntry.Amount.Add(itemLedgEntry.Discount_amount).Div(itemLedgEntry.Invoiced_quantity), unitPrecision)
		}

		if !p.itemJnlLine.Drop_shipment {
			var averageCost, addCurrAverageCost types.Decimal
			netInvoicedQty := p.itemNetInvoicedQty(itemLedgEntry.Drop_shipment)
			if netInvoicedQty.GreaterThan(itemLedgEntry.Invoiced_quantity) {
				averageCost = netInvoicedQty.Sub(itemLedgEntry.Invoiced_quantity).Mul(p.item.Average_cost) // Inventory valuation for this purchase
				averageCost = averageCost.Add(itemLedgEntry.Adjusted_cost_invoiced_qty)                    // Purchase value
				averageCost = averageCost.Div(netInvoicedQty)

				addCurrAverageCost = netInvoicedQty.Sub(itemLedgEntry.Invoiced_quantity).Mul(p.item.Add_curr_average_cost) // Inventory valuation for this purchase
				addCurrAverageCost = addCurrAverageCost.Add(itemLedgEntry.Add_curr_adj_cost_inv_qty)                       // Purchase value
				addCurrAverageCost = addCurrAverageCost.Div(netInvoicedQty)
			} else {
				averageCost = itemLedgEntry.Unit_cost
				addCurrAverageCost = itemLedgEntry.Additional_currency_unit_cost
			}
			p.item.Add_curr_average_cost = system.Round(addCurrAverageCost, unitPrecision)
			err = p.item.Validate("average_cost", system.Round(averageCost, unitPrecision))
			if err != nil {
				return err
			}
		}

		return p.item.ModifyOrError(false)
	}
	return nil
}

// applyItemLedgEntry applies an entry to the open entries of the other sign — the Applies-to
// Entry, else the item's entries in posting date order (FIFO, LIFO from the last) at the same
// location and variant — and writes the application entries; a transfer moves the quantity it
// takes to the new location (InsertTransferEntry)
func (p *ItemJnlPostLine) applyItemLedgEntry(itemLedgEntry *gtables.ItemLedgerEntry, causedByTransfer bool) error {
	if itemLedgEntry.Remaining_quantity.IsZero() ||
		itemLedgEntry.Drop_shipment && itemLedgEntry.Applies_to_entry == 0 {
		return nil
	}

	itemJnlLine := p.itemJnlLine
	oldItemLedgEntry := gtables.NewItemLedgerEntry(p.src)
	itemLedgEntry6 := gtables.NewItemLedgerEntry(p.src)
	reservMgt := reservmgt.New(p.src)
	reservEntry := gtables.NewReservationEntry(p.src)
	entryFindMethod := "-"
	firstReservation := true
	firstApplication := true
	startApplication := false
	for {
		var appliedQty types.Decimal
		// a line that reserved from the inventory takes the item ledger entries it reserved first
		if !itemJnlLine.Positive_reserved_qty_base.IsZero() && !causedByTransfer {
			if firstReservation {
				firstReservation = false

				if itemJnlLine.Positive_reserved_qty_base.IsNegative() {
					return apperrors.ReservQtyNotPositive()
				}

				reservmgt.InitFilterAndSortingLookupFor(reservEntry, true)
				reservmgt.FilterFor(reservEntry, reservmgt.ItemJnlLineSource(itemJnlLine))
				if !reservEntry.FindFirst() {
					return apperrors.ReservError()
				}
			} else {
				if !reservEntry.FindFirst() {
					return itemJnlLine.TestField("positive_reserved_qty_base", types.Decimal{})
				}
			}

			if int(reservEntry.From_type) != reservmgt.TypeItemLedgerEntry {
				return apperrors.ReservNotOnInventory(reservEntry.Item_no.String())
			}
			err := reservEntry.TestField("item_no", itemJnlLine.Item_no)
			if err == nil {
				err = reservEntry.TestField("variant_code", itemJnlLine.Variant_code)
			}
			if err == nil {
				err = reservEntry.TestField("location_code", itemJnlLine.Location_code)
			}
			if err == nil {
				err = reservEntry.TestField("bin_code", itemJnlLine.Bin_code)
			}
			if err == nil {
				err = reservEntry.TestField("serial_no", itemJnlLine.Serial_no)
			}
			if err == nil {
				err = reservEntry.TestField("lot_no", itemJnlLine.Lot_no)
			}
			if err == nil {
				err = reservEntry.TestField("shipment_date", itemJnlLine.Posting_date)
			}
			if err == nil {
				err = reservMgt.CloseReservEntry(reservEntry.Entry_no, gtables.ReservationEntry_Reservation_status.Applied, false, false)
			}
			if err != nil {
				return err
			}
			itemJnlLine.Positive_reserved_qty_base = itemJnlLine.Positive_reserved_qty_base.Sub(reservEntry.Quantity)
			err = oldItemLedgEntry.GetOrError(reservEntry.From_ref_no)
			if err == nil {
				err = oldItemLedgEntry.TestField("item_no", reservEntry.Item_no)
			}
			if err == nil {
				err = oldItemLedgEntry.TestField("variant_code", reservEntry.Variant_code)
			}
			if err == nil {
				err = oldItemLedgEntry.TestField("location_code", reservEntry.Location_code)
			}
			if err == nil {
				err = oldItemLedgEntry.TestField("bin_code", reservEntry.Bin_code)
			}
			if err == nil {
				err = oldItemLedgEntry.TestField("serial_no", reservEntry.Serial_no)
			}
			if err == nil {
				err = oldItemLedgEntry.TestField("lot_no", reservEntry.Lot_no)
			}
			if err != nil {
				return err
			}
			oldItemLedgEntry.Reserved_quantity = oldItemLedgEntry.Reserved_quantity.Add(reservEntry.Quantity)
			appliedQty = reservEntry.Quantity.Neg()
		} else {
			startApplication = true
		}

		if startApplication {
			if itemLedgEntry.Applies_to_entry != 0 {
				if firstApplication {
					firstApplication = false
					err := oldItemLedgEntry.GetOrError(itemLedgEntry.Applies_to_entry)
					if err != nil {
						return err
					}
					err = oldItemLedgEntry.TestField("item_no", itemLedgEntry.Item_no)
					if err != nil {
						return err
					}
					err = oldItemLedgEntry.TestField("variant_code", itemLedgEntry.Variant_code)
					if err != nil {
						return err
					}
					err = oldItemLedgEntry.TestField("open", true)
					if err != nil {
						return err
					}
					err = oldItemLedgEntry.TestField("positive", !itemLedgEntry.Positive)
					if err != nil {
						return err
					}
					err = oldItemLedgEntry.TestField("location_code", itemLedgEntry.Location_code)
					if err != nil {
						return err
					}
					err = oldItemLedgEntry.TestField("bin_code", itemLedgEntry.Bin_code)
					if err != nil {
						return err
					}
					if itemLedgEntry.Serial_no != "" {
						err = oldItemLedgEntry.TestField("serial_no", itemLedgEntry.Serial_no)
						if err != nil {
							return err
						}
					}
					if itemLedgEntry.Lot_no != "" {
						err = oldItemLedgEntry.TestField("lot_no", itemLedgEntry.Lot_no)
						if err != nil {
							return err
						}
					}
					if oldItemLedgEntry.Remaining_quantity.Add(oldItemLedgEntry.Reserved_quantity).Abs().LessThan(
						itemLedgEntry.Remaining_quantity.Add(itemLedgEntry.Reserved_quantity).Abs()) {
						return apperrors.FieldTooLow(itemLedgEntryTable, "remaining_quantity")
					}
				} else {
					return nil
				}
			} else {
				if firstApplication {
					firstApplication = false
					itemLedgEntry6.SetCurrentKey("item_no", "variant_code", "open", "positive", "location_code", "posting_date")
					itemLedgEntry6.SetRange("item_no", itemLedgEntry.Item_no)
					itemLedgEntry6.SetRange("variant_code", itemLedgEntry.Variant_code)
					itemLedgEntry6.SetRange("open", true)
					itemLedgEntry6.SetRange("positive", !itemLedgEntry.Positive)
					if itemLedgEntry.Serial_no == "" {
						itemLedgEntry6.SetRange("location_code", itemLedgEntry.Location_code)
						itemLedgEntry6.SetRange("bin_code", itemLedgEntry.Bin_code)
						if !itemLedgEntry.Positive && itemLedgEntry.Lot_no != "" {
							itemLedgEntry6.SetRange("lot_no", itemLedgEntry.Lot_no)
						}
					}
					if p.item.Costing_method == gtables.Item_Costing_method.Specific {
						var err error
						if !causedByTransfer {
							err = itemJnlLine.TestField("serial_no")
						} else {
							err = itemJnlLine.TestField("new_serial_no")
						}
						if err != nil {
							return err
						}
					}
					if !itemLedgEntry.Positive && itemLedgEntry.Serial_no != "" {
						itemLedgEntry6.SetRange("serial_no", itemLedgEntry.Serial_no)
					}
					if p.item.Costing_method == gtables.Item_Costing_method.LIFO {
						entryFindMethod = "+"
					} else {
						entryFindMethod = "-"
					}
					if itemLedgEntry6.Find(entryFindMethod) {
						err := itemLedgEntry6.TestField("location_code", itemLedgEntry.Location_code)
						if err == nil {
							err = itemLedgEntry6.TestField("bin_code", itemLedgEntry.Bin_code)
						}
						if err == nil && !itemLedgEntry.Positive && itemLedgEntry.Lot_no != "" {
							err = itemLedgEntry6.TestField("lot_no", itemLedgEntry.Lot_no)
						}
						if err != nil {
							return err
						}
					} else {
						if p.item.Costing_method == gtables.Item_Costing_method.Specific || itemLedgEntry.Serial_no == "" {
							return nil
						}
						itemLedgEntry6.SetRange("serial_no", types.Code(""))
						itemLedgEntry6.SetRange("location_code", itemLedgEntry.Location_code)
						itemLedgEntry6.SetRange("bin_code", itemLedgEntry.Bin_code)
						itemLedgEntry6.SetRange("lot_no", itemLedgEntry.Lot_no)
						if !itemLedgEntry6.Find(entryFindMethod) {
							return nil
						}
					}
				} else {
					switch entryFindMethod {
					case "-":
						if !itemLedgEntry6.Next() {
							return nil
						}
					case "+":
						if !itemLedgEntry6.Next(-1) {
							return nil
						}
					}
				}
				oldItemLedgEntry.Copy(itemLedgEntry6)
			}

			if oldItemLedgEntry.Remaining_quantity.Add(oldItemLedgEntry.Reserved_quantity).Abs().GreaterThan(
				itemLedgEntry.Remaining_quantity.Add(itemLedgEntry.Reserved_quantity).Abs()) {
				appliedQty = itemLedgEntry.Remaining_quantity.Add(itemLedgEntry.Reserved_quantity)
			} else {
				appliedQty = oldItemLedgEntry.Remaining_quantity.Neg().Sub(oldItemLedgEntry.Reserved_quantity)
			}
		}

		if !appliedQty.IsZero() {
			oldItemLedgEntry.Remaining_quantity = oldItemLedgEntry.Remaining_quantity.Add(appliedQty)
			oldItemLedgEntry.Open = !oldItemLedgEntry.Remaining_quantity.IsZero()
			var err error
			if itemLedgEntry.Positive {
				err = p.insertApplicationEntry(oldItemLedgEntry.Entry_no, itemLedgEntry.Entry_no, oldItemLedgEntry.Entry_no, 0,
					oldItemLedgEntry.Entry_type, itemLedgEntry.Posting_date, oldItemLedgEntry.Document_no, appliedQty.Neg())
			} else {
				err = p.insertApplicationEntry(itemLedgEntry.Entry_no, oldItemLedgEntry.Entry_no, itemLedgEntry.Entry_no, 0,
					itemLedgEntry.Entry_type, itemLedgEntry.Posting_date, itemLedgEntry.Document_no, appliedQty)
			}
			if err != nil {
				return err
			}
			err = oldItemLedgEntry.ModifyOrError(false)
			if err != nil {
				return err
			}

			if itemLedgEntry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Transfer &&
				appliedQty.IsNegative() &&
				!causedByTransfer {
				err = p.insertTransferEntry(itemLedgEntry, oldItemLedgEntry, appliedQty)
				if err != nil {
					return err
				}
			}

			itemLedgEntry.Remaining_quantity = itemLedgEntry.Remaining_quantity.Sub(appliedQty)
			itemLedgEntry.Open = !itemLedgEntry.Remaining_quantity.IsZero()

			if itemLedgEntry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Transfer && !causedByTransfer {
				itemLedgEntry.Unit_cost = itemLedgEntry.Unit_cost.Add(oldItemLedgEntry.Unit_cost.Mul(appliedQty))
				// the classic adds the entry's own additional-currency unit cost here; the applied
				// entry's, as for the LCY unit cost
				itemLedgEntry.Additional_currency_unit_cost = itemLedgEntry.Additional_currency_unit_cost.Add(
					oldItemLedgEntry.Additional_currency_unit_cost.Mul(appliedQty))
			}

			if itemLedgEntry.Remaining_quantity.Add(itemLedgEntry.Reserved_quantity).IsZero() {
				return nil
			}
		}
	}
}

// adjustSalesInv: a purchase invoice of an average cost item adjusts the cost of the sales that
// were invoiced before there was inventory (Invt. Qty. Not Adjusted) to its unit cost
func (p *ItemJnlPostLine) adjustSalesInv() error {
	itemLedgEntry := p.itemLedgEntry
	qtyAvailableForCostAdj := itemLedgEntry.Invoiced_quantity
	salesInvItemEntry := gtables.NewItemLedgerEntry(p.src)
	salesInvItemEntry.SetCurrentKey("cost_is_adjusted", "item_no", "adjust_invoice_cost")
	salesInvItemEntry.SetRange("cost_is_adjusted", false)
	salesInvItemEntry.SetRange("item_no", itemLedgEntry.Item_no)
	salesInvItemEntry.SetRange("adjust_invoice_cost", true)
	for salesInvItemEntry.FindFirst() && !qtyAvailableForCostAdj.IsZero() {
		old := gtables.NewItemLedgerEntry(p.src)
		old.Copy(salesInvItemEntry)
		if qtyAvailableForCostAdj.GreaterThan(salesInvItemEntry.Invt_qty_not_adjusted.Abs()) {
			salesInvItemEntry.Adjusted_cost_invoiced_qty = system.Round(
				salesInvItemEntry.Adjusted_cost_invoiced_qty.Sub(salesInvItemEntry.Invt_qty_not_adjusted.Mul(salesInvItemEntry.Unit_cost)).Add(
					salesInvItemEntry.Invt_qty_not_adjusted.Mul(itemLedgEntry.Unit_cost)))
			salesInvItemEntry.Add_curr_adj_cost_inv_qty = p.roundAmount(
				salesInvItemEntry.Add_curr_adj_cost_inv_qty.Sub(salesInvItemEntry.Invt_qty_not_adjusted.Mul(salesInvItemEntry.Additional_currency_unit_cost)).Add(
					salesInvItemEntry.Invt_qty_not_adjusted.Mul(itemLedgEntry.Additional_currency_unit_cost)))
			qtyAvailableForCostAdj = qtyAvailableForCostAdj.Add(salesInvItemEntry.Invt_qty_not_adjusted)
			salesInvItemEntry.Invt_qty_not_adjusted = types.Decimal{}
		} else {
			salesInvItemEntry.Adjusted_cost_invoiced_qty = system.Round(
				salesInvItemEntry.Adjusted_cost_invoiced_qty.Add(qtyAvailableForCostAdj.Mul(salesInvItemEntry.Unit_cost)).Sub(
					qtyAvailableForCostAdj.Mul(itemLedgEntry.Unit_cost)))
			salesInvItemEntry.Add_curr_adj_cost_inv_qty = p.roundAmount(
				salesInvItemEntry.Add_curr_adj_cost_inv_qty.Add(qtyAvailableForCostAdj.Mul(salesInvItemEntry.Additional_currency_unit_cost)).Sub(
					qtyAvailableForCostAdj.Mul(itemLedgEntry.Additional_currency_unit_cost)))
			salesInvItemEntry.Invt_qty_not_adjusted = salesInvItemEntry.Invt_qty_not_adjusted.Add(qtyAvailableForCostAdj)
			qtyAvailableForCostAdj = types.Decimal{}
		}
		if salesInvItemEntry.Invt_qty_not_adjusted.IsZero() {
			salesInvItemEntry.Adjust_invoice_cost = false
			salesInvItemEntry.Cost_is_adjusted = true
		}
		if salesInvItemEntry.Invoiced_quantity.Equal(salesInvItemEntry.Quantity) {
			salesInvItemEntry.Adjusted_cost_qty = salesInvItemEntry.Adjusted_cost_invoiced_qty
			salesInvItemEntry.Add_currency_adj_cost_qty = salesInvItemEntry.Add_curr_adj_cost_inv_qty
		}

		if p.invtSetup.Automatic_cost_posting &&
			!salesInvItemEntry.Cost_posted_to_gl.Equal(salesInvItemEntry.Adjusted_cost_invoiced_qty) {
			err := p.postInventoryToGL(salesInvItemEntry)
			if err != nil {
				return err
			}
		}

		err := salesInvItemEntry.ModifyOrError(false)
		if err != nil {
			return err
		}
		p.costChanges = append(p.costChanges, costChange{
			itemLedgEntry: old,
			actual:        salesInvItemEntry.Adjusted_cost_invoiced_qty.Sub(old.Adjusted_cost_invoiced_qty),
			posted:        salesInvItemEntry.Cost_posted_to_gl.Sub(old.Cost_posted_to_gl),
			addCurrActual: salesInvItemEntry.Add_curr_adj_cost_inv_qty.Sub(old.Add_curr_adj_cost_inv_qty),
			addCurrPosted: salesInvItemEntry.Add_curr_cost_posted_to_gl.Sub(old.Add_curr_cost_posted_to_gl),
		})
	}
	return nil
}

// insertTransferEntry writes the entry of a transfer at its new location (and dimension 1 and
// dimension 2) for the quantity taken from an entry, with that entry's cost
func (p *ItemJnlPostLine) insertTransferEntry(itemLedgEntry, oldItemLedgEntry *gtables.ItemLedgerEntry, appliedQty types.Decimal) error {
	itemJnlLine := p.itemJnlLine
	itemLedgEntry4 := gtables.NewItemLedgerEntry(p.src)
	err := p.initItemLedgEntry(itemLedgEntry4)
	if err != nil {
		return err
	}
	itemLedgEntry4.Applies_to_entry = 0

	itemLedgEntry4.Source_type = oldItemLedgEntry.Source_type
	itemLedgEntry4.Source_no = oldItemLedgEntry.Source_no
	itemLedgEntry4.Inventory_posting_group = oldItemLedgEntry.Inventory_posting_group
	itemLedgEntry4.Source_posting_group = oldItemLedgEntry.Source_posting_group

	itemLedgEntry4.Quantity = appliedQty.Neg()
	itemLedgEntry4.Invoiced_quantity = itemLedgEntry4.Quantity
	itemLedgEntry4.Amount = system.Round(oldItemLedgEntry.Amount.Mul(appliedQty).Div(oldItemLedgEntry.Quantity)).Neg()
	itemLedgEntry4.Discount_amount = system.Round(oldItemLedgEntry.Discount_amount.Mul(appliedQty).Div(oldItemLedgEntry.Quantity)).Neg()

	itemLedgEntry.Amount = itemLedgEntry.Amount.Sub(itemLedgEntry4.Amount)
	itemLedgEntry.Discount_amount = itemLedgEntry.Discount_amount.Sub(itemLedgEntry4.Discount_amount)

	itemLedgEntry4.Salespers_purch_code = oldItemLedgEntry.Salespers_purch_code
	itemLedgEntry4.Remaining_quantity = itemLedgEntry4.Quantity
	itemLedgEntry4.Open = !itemLedgEntry4.Remaining_quantity.IsZero()
	itemLedgEntry4.Positive = itemLedgEntry4.Remaining_quantity.IsPositive()
	itemLedgEntry4.Unit_amount = oldItemLedgEntry.Unit_amount
	itemLedgEntry4.Unit_cost = oldItemLedgEntry.Unit_cost
	itemLedgEntry4.Additional_currency_unit_cost = oldItemLedgEntry.Additional_currency_unit_cost

	itemLedgEntry4.Location_code = itemJnlLine.New_location_code
	itemLedgEntry4.Bin_code = itemJnlLine.New_bin_code
	itemLedgEntry4.Serial_no = itemJnlLine.New_serial_no
	itemLedgEntry4.Lot_no = itemJnlLine.New_lot_no
	itemLedgEntry4.Dimension_1_code = itemJnlLine.New_dimension_1_code
	itemLedgEntry4.Dimension_2_code = itemJnlLine.New_dimension_2_code

	itemLedgEntry4.Adjusted_cost_qty = system.Round(itemLedgEntry4.Quantity.Mul(itemLedgEntry4.Unit_cost))
	itemLedgEntry4.Add_currency_adj_cost_qty = p.roundAmount(itemLedgEntry4.Quantity.Mul(itemLedgEntry4.Additional_currency_unit_cost))
	itemLedgEntry4.Adjusted_cost_invoiced_qty = system.Round(itemLedgEntry4.Invoiced_quantity.Mul(itemLedgEntry4.Unit_cost))
	itemLedgEntry4.Add_curr_adj_cost_inv_qty = p.roundAmount(itemLedgEntry4.Invoiced_quantity.Mul(itemLedgEntry4.Additional_currency_unit_cost))

	itemLedgEntry.Adjusted_cost_qty = itemLedgEntry.Adjusted_cost_qty.Sub(itemLedgEntry4.Adjusted_cost_qty)
	itemLedgEntry.Add_currency_adj_cost_qty = itemLedgEntry.Add_currency_adj_cost_qty.Sub(itemLedgEntry4.Add_currency_adj_cost_qty)
	itemLedgEntry.Adjusted_cost_invoiced_qty = itemLedgEntry.Adjusted_cost_invoiced_qty.Sub(itemLedgEntry4.Adjusted_cost_invoiced_qty)
	itemLedgEntry.Add_curr_adj_cost_inv_qty = itemLedgEntry.Add_curr_adj_cost_inv_qty.Sub(itemLedgEntry4.Add_curr_adj_cost_inv_qty)

	err = p.insertApplicationEntry(itemLedgEntry4.Entry_no, itemLedgEntry4.Entry_no, itemLedgEntry.Entry_no,
		oldItemLedgEntry.Entry_no, itemLedgEntry4.Entry_type, itemLedgEntry4.Posting_date,
		itemLedgEntry4.Document_no, itemLedgEntry4.Quantity)
	if err != nil {
		return err
	}

	err = p.applyItemLedgEntry(itemLedgEntry4, true)
	if err != nil {
		return err
	}

	return p.insertItemLedgEntry(itemLedgEntry4)
}

// initItemLedgEntry starts an item ledger entry with the next entry number and the line's
// values; a sale, negative adjustment or transfer takes the quantity out (negative)
func (p *ItemJnlPostLine) initItemLedgEntry(itemLedgEntry2 *gtables.ItemLedgerEntry) error {
	p.entryNo = p.entryNo + 1

	itemJnlLine := p.itemJnlLine
	itemLedgEntry2.Init()
	itemLedgEntry2.Entry_no = p.entryNo
	itemLedgEntry2.Item_no = itemJnlLine.Item_no
	itemLedgEntry2.Posting_date = itemJnlLine.Posting_date
	itemLedgEntry2.Document_date = itemJnlLine.Document_date
	itemLedgEntry2.Entry_type = gtables.ItemLedgerEntryEntry_type(itemJnlLine.Entry_type)
	itemLedgEntry2.Source_no = itemJnlLine.Source_no
	itemLedgEntry2.Document_no = itemJnlLine.Document_no
	itemLedgEntry2.External_document_no = itemJnlLine.External_document_no
	itemLedgEntry2.Description = itemJnlLine.Description
	itemLedgEntry2.Location_code = itemJnlLine.Location_code
	itemLedgEntry2.Transaction_type = itemJnlLine.Transaction_type
	itemLedgEntry2.Transport_method = itemJnlLine.Transport_method
	itemLedgEntry2.Country_code = itemJnlLine.Country_code
	itemLedgEntry2.Entry_exit_point = itemJnlLine.Entry_exit_point
	itemLedgEntry2.Area = itemJnlLine.Area
	itemLedgEntry2.Transaction_specification = itemJnlLine.Transaction_specification
	itemLedgEntry2.Inventory_posting_group = itemJnlLine.Inventory_posting_group
	itemLedgEntry2.Source_posting_group = itemJnlLine.Source_posting_group
	itemLedgEntry2.Unit_cost = itemJnlLine.Unit_cost
	if p.glSetup.Additional_reporting_currency != "" {
		if itemJnlLine.Source_currency_code == p.glSetup.Additional_reporting_currency {
			itemLedgEntry2.Additional_currency_unit_cost = itemJnlLine.Source_currency_unit_cost
		} else {
			unitCost, err := p.exchangeUnitCostToAddCurr(itemJnlLine.Posting_date, itemJnlLine.Unit_cost)
			if err != nil {
				return err
			}
			itemLedgEntry2.Additional_currency_unit_cost = unitCost
		}
	}
	itemLedgEntry2.Amount = itemJnlLine.Amount
	itemLedgEntry2.Discount_amount = itemJnlLine.Discount_amount
	itemLedgEntry2.Salespers_purch_code = itemJnlLine.Salespers_purch_code
	itemLedgEntry2.Source_code = itemJnlLine.Source_code
	itemLedgEntry2.Applies_to_entry = itemJnlLine.Applies_to_entry
	itemLedgEntry2.Dimension_1_code = itemJnlLine.Dimension_1_code
	itemLedgEntry2.Dimension_2_code = itemJnlLine.Dimension_2_code
	itemLedgEntry2.Source_type = gtables.ItemLedgerEntrySource_type(itemJnlLine.Source_type)
	itemLedgEntry2.Journal_batch_name = itemJnlLine.Journal_batch_name
	itemLedgEntry2.Reason_code = itemJnlLine.Reason_code
	itemLedgEntry2.Drop_shipment = itemJnlLine.Drop_shipment
	itemLedgEntry2.Gen_bus_posting_group = itemJnlLine.Gen_bus_posting_group
	itemLedgEntry2.Gen_prod_posting_group = itemJnlLine.Gen_prod_posting_group
	itemLedgEntry2.User_id = types.Code(system.UserId())
	itemLedgEntry2.No_series = itemJnlLine.Posting_no_series
	if itemLedgEntry2.Description == p.item.Description {
		itemLedgEntry2.Description = ""
	}
	itemLedgEntry2.Variant_code = itemJnlLine.Variant_code
	itemLedgEntry2.Bin_code = itemJnlLine.Bin_code
	itemLedgEntry2.Serial_no = itemJnlLine.Serial_no
	itemLedgEntry2.Lot_no = itemJnlLine.Lot_no
	itemLedgEntry2.Unit_of_measure_code = itemJnlLine.Unit_of_measure_code
	itemLedgEntry2.Qty_per_unit_of_measure = itemJnlLine.Qty_per_unit_of_measure

	if itemJnlLine.Entry_type == gtables.ItemJournalLine_Entry_type.Sale ||
		itemJnlLine.Entry_type == gtables.ItemJournalLine_Entry_type.NegativeAdjmt ||
		itemJnlLine.Entry_type == gtables.ItemJournalLine_Entry_type.Transfer {
		itemLedgEntry2.Quantity = itemJnlLine.Quantity.Neg()
		itemLedgEntry2.Invoiced_quantity = itemJnlLine.Invoiced_quantity.Neg()
		if itemJnlLine.Entry_type == gtables.ItemJournalLine_Entry_type.Transfer {
			itemLedgEntry2.Amount = types.Decimal{}
			itemLedgEntry2.Discount_amount = types.Decimal{}
		} else {
			itemLedgEntry2.Amount = itemLedgEntry2.Amount.Neg()
			itemLedgEntry2.Discount_amount = itemLedgEntry2.Discount_amount.Neg()
		}
	} else {
		itemLedgEntry2.Quantity = itemJnlLine.Quantity
		itemLedgEntry2.Invoiced_quantity = itemJnlLine.Invoiced_quantity
	}
	return nil
}

// insertItemLedgEntry writes an item ledger entry — refused when a negative adjustment of an item
// source or a transfer takes more than is on inventory, or a Reserve Always item goes negative —
// its inventory value to the G/L (Automatic Cost Posting), its value entry and the Item Register
func (p *ItemJnlPostLine) insertItemLedgEntry(itemLedgEntry3 *gtables.ItemLedgerEntry) error {
	if itemLedgEntry3.Open {
		if itemLedgEntry3.Entry_type == gtables.ItemLedgerEntry_Entry_type.NegativeAdjmt &&
			itemLedgEntry3.Source_type == gtables.ItemLedgerEntry_Source_type.Item ||
			itemLedgEntry3.Entry_type == gtables.ItemLedgerEntry_Entry_type.Transfer &&
				itemLedgEntry3.Quantity.IsNegative() {
			return apperrors.ItemNotOnInventory(itemLedgEntry3.Item_no.String())
		}
		if (p.item.Reserve == gtables.Item_Reserve.Always ||
			itemLedgEntry3.Serial_no != "" ||
			itemLedgEntry3.Lot_no != "") &&
			itemLedgEntry3.Quantity.IsNegative() {
			ts := i18n.GetInstance()
			lang := fcodeunits.CurrentLanguage()
			errorText := ""
			if itemLedgEntry3.Lot_no != "" {
				errorText = system.StrSubstNo(ts.Message("ITEM_TRACKING_LOT", lang), itemLedgEntry3.Lot_no)
			}
			if itemLedgEntry3.Serial_no != "" {
				errorText = errorText + system.StrSubstNo(ts.Message("ITEM_TRACKING_SERIAL", lang), itemLedgEntry3.Serial_no)
			}
			return apperrors.ItemTrackingNotOnInventory(itemLedgEntry3.Item_no.String(), errorText)
		}

		if itemLedgEntry3.Serial_no != "" {
			oldItemLedgEntry := gtables.NewItemLedgerEntry(p.src)
			oldItemLedgEntry.SetCurrentKey("item_no", "variant_code", "open", "positive")
			oldItemLedgEntry.SetRange("item_no", itemLedgEntry3.Item_no)
			oldItemLedgEntry.SetRange("open", true)
			oldItemLedgEntry.SetRange("positive", itemLedgEntry3.Positive)
			oldItemLedgEntry.SetRange("serial_no", itemLedgEntry3.Serial_no)
			if oldItemLedgEntry.FindFirst() {
				if itemLedgEntry3.Quantity.IsPositive() {
					return apperrors.SerialAlreadyOnInventory(itemLedgEntry3.Serial_no.String())
				}
				return apperrors.SerialShippedNotReceived(itemLedgEntry3.Serial_no.String())
			}
		}
	}
	if p.invtSetup.Automatic_cost_posting &&
		!itemLedgEntry3.Cost_posted_to_gl.Equal(itemLedgEntry3.Adjusted_cost_invoiced_qty) {
		err := p.postInventoryToGL(itemLedgEntry3)
		if err != nil {
			return err
		}
	}

	err := itemLedgEntry3.InsertOrError(false)
	if err != nil {
		return err
	}

	if !p.costLater {
		err = p.InsertValueEntry(itemLedgEntry3)
		if err != nil {
			return err
		}
	}

	return p.insertItemReg(itemLedgEntry3.Entry_no, 0)
}

// insertItemReg: the posting's Item Register — the first entry starts it (the next register
// number), later entries widen its entry ranges
func (p *ItemJnlPostLine) insertItemReg(itemLedgEntryNo, physInvtEntryNo int) error {
	itemJnlLine := p.itemJnlLine
	if p.itemReg == nil || p.itemReg.No == 0 {
		p.itemReg = gtables.NewItemRegister(p.src)
		p.itemReg.LockTable()
		no := 1
		if p.itemReg.FindLast() {
			no = p.itemReg.No + 1
		}
		p.itemReg.Init()
		p.itemReg.No = no
		p.itemReg.From_entry_no = itemLedgEntryNo
		p.itemReg.To_entry_no = itemLedgEntryNo
		p.itemReg.From_phys_inventory_entry_no = physInvtEntryNo
		p.itemReg.To_phys_inventory_entry_no = physInvtEntryNo
		p.itemReg.Creation_date = system.Today()
		p.itemReg.Source_code = itemJnlLine.Source_code
		p.itemReg.Journal_batch_name = itemJnlLine.Journal_batch_name
		p.itemReg.User_id = types.Code(system.UserId())
		return p.itemReg.InsertOrError(false)
	}
	if itemLedgEntryNo < p.itemReg.From_entry_no && itemLedgEntryNo != 0 ||
		p.itemReg.From_entry_no == 0 && itemLedgEntryNo > 0 {
		p.itemReg.From_entry_no = itemLedgEntryNo
	}
	if itemLedgEntryNo > p.itemReg.To_entry_no {
		p.itemReg.To_entry_no = itemLedgEntryNo
	}

	if physInvtEntryNo < p.itemReg.From_phys_inventory_entry_no && physInvtEntryNo != 0 ||
		p.itemReg.From_phys_inventory_entry_no == 0 && physInvtEntryNo > 0 {
		p.itemReg.From_phys_inventory_entry_no = physInvtEntryNo
	}
	if physInvtEntryNo > p.itemReg.To_phys_inventory_entry_no {
		p.itemReg.To_phys_inventory_entry_no = physInvtEntryNo
	}
	return p.itemReg.ModifyOrError(false)
}

// postInventoryToGL posts the change of an entry's inventory value (its adjusted cost not yet
// posted) to the inventory account of its posting group, against the COGS account (sales) or
// the inventory adjustment account of the General Posting Setup
func (p *ItemJnlPostLine) postInventoryToGL(itemLedgEntry *gtables.ItemLedgerEntry) error {
	itemJnlLine := p.itemJnlLine
	genJnlLine := gtables.NewGenJournalLine(p.src)
	genJnlLine.Init()
	genJnlLine.Posting_date = itemJnlLine.Posting_date
	genJnlLine.Document_date = itemJnlLine.Document_date
	genJnlLine.Document_no = itemJnlLine.Document_no
	genJnlLine.External_document_no = itemJnlLine.External_document_no
	genJnlLine.Source_code = p.sourceCodeSetup.Inventory_post_cost
	genJnlLine.System_created_entry = true
	invPostingGr := gtables.NewInventoryPostingGroup(p.src)
	err := invPostingGr.GetOrError(itemLedgEntry.Inventory_posting_group)
	if err != nil {
		return err
	}
	err = invPostingGr.TestField("inventory_account")
	if err != nil {
		return err
	}
	genJnlLine.Account_no = invPostingGr.Inventory_account
	genPostingSetup2 := p.genPostingSetup
	if p.genPostingSetup.Gen_bus_posting_group != itemLedgEntry.Gen_bus_posting_group ||
		p.genPostingSetup.Gen_prod_posting_group != itemLedgEntry.Gen_prod_posting_group {
		genPostingSetup2 = gtables.NewGeneralPostingSetup(p.src)
		err = genPostingSetup2.GetOrError(map[string]interface{}{"gen_bus_posting_group": itemLedgEntry.Gen_bus_posting_group, "gen_prod_posting_group": itemLedgEntry.Gen_prod_posting_group})
		if err != nil {
			return err
		}
	}
	genJnlLine.Description = itemJnlLine.Description
	genJnlLine.Dimension_1_code = itemLedgEntry.Dimension_1_code
	genJnlLine.Dimension_2_code = itemLedgEntry.Dimension_2_code
	err = genJnlLine.Validate("amount", itemLedgEntry.Adjusted_cost_invoiced_qty.Sub(itemLedgEntry.Cost_posted_to_gl))
	if err != nil {
		return err
	}
	genJnlLine.Source_currency_code = p.glSetup.Additional_reporting_currency
	genJnlLine.Source_currency_amount = itemLedgEntry.Add_curr_adj_cost_inv_qty.Sub(itemLedgEntry.Add_curr_cost_posted_to_gl)
	if p.glSetup.Additional_reporting_currency != "" &&
		genJnlLine.Amount.IsZero() &&
		!genJnlLine.Source_currency_amount.IsZero() {
		genJnlLine.Additional_currency_posting = gtables.GenJournalLine_Additional_currency_posting.AdditionalCurrencyAmountOnly
		err = genJnlLine.Validate("amount", genJnlLine.Source_currency_amount)
		if err != nil {
			return err
		}
		genJnlLine.Source_currency_amount = types.Decimal{}
	}
	if p.genJnlPostLine == nil {
		p.genJnlPostLine = genjnl.NewGenJnlPostLine(p.src)
	}
	err = p.genJnlPostLine.Run(genJnlLine)
	if err != nil {
		return err
	}
	cost := itemLedgEntry.Adjusted_cost_invoiced_qty.Sub(itemLedgEntry.Cost_posted_to_gl)
	p.addGLPart(itemLedgEntry.Entry_no, cost)

	if itemLedgEntry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Sale {
		err = genPostingSetup2.TestField("cogs_account")
		if err != nil {
			return err
		}
		genJnlLine.Account_no = genPostingSetup2.Cogs_account
	} else {
		err = genPostingSetup2.TestField("inventory_adjmt_account")
		if err != nil {
			return err
		}
		genJnlLine.Account_no = genPostingSetup2.Inventory_adjmt_account
	}
	err = genJnlLine.Validate("amount", genJnlLine.Amount.Neg())
	if err != nil {
		return err
	}
	genJnlLine.Source_currency_amount = genJnlLine.Source_currency_amount.Neg()
	err = p.genJnlPostLine.Run(genJnlLine)
	if err != nil {
		return err
	}
	p.addGLPart(itemLedgEntry.Entry_no, cost.Neg())

	itemLedgEntry.Cost_posted_to_gl = itemLedgEntry.Adjusted_cost_invoiced_qty
	itemLedgEntry.Add_curr_cost_posted_to_gl = itemLedgEntry.Add_curr_adj_cost_inv_qty
	return nil
}

// addGLPart keeps the G/L entry posted last for the value entry that is written after it
func (p *ItemJnlPostLine) addGLPart(itemLedgEntryNo int, amount types.Decimal) {
	if p.glParts == nil {
		p.glParts = map[int][]valueentries.GLPart{}
	}
	glEntryNo := p.genJnlPostLine.GLEntryNo()
	if glEntryNo != 0 {
		p.glParts[itemLedgEntryNo] = append(p.glParts[itemLedgEntryNo], valueentries.GLPart{GLEntryNo: glEntryNo, Amount: amount})
	}
}

// getGLSetup reads the General Ledger Setup and the additional reporting currency once (its
// rounding precisions are required)
func (p *ItemJnlPostLine) getGLSetup() error {
	if !p.glSetupRead {
		p.glSetupRead = true
		p.glSetup = gtables.GetGeneralLedgerSetup(p.src)
		p.currency = gtables.NewCurrency(p.src)
		if p.glSetup.Additional_reporting_currency != "" {
			err := p.currency.GetOrError(p.glSetup.Additional_reporting_currency)
			if err != nil {
				return err
			}
			err = p.currency.TestField("unit_amount_rounding_precision")
			if err != nil {
				return err
			}
			err = p.currency.TestField("amount_rounding_precision")
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// roundAmount rounds an additional-currency amount to the currency's Amount Rounding Precision
// (classic ROUND(…, Currency."Amount Rounding Precision"); 0.01 without a currency)
func (p *ItemJnlPostLine) roundAmount(amount types.Decimal) types.Decimal {
	if p.currency == nil || p.currency.Amount_rounding_precision.IsZero() {
		return system.Round(amount)
	}
	return system.Round(amount, p.currency.Amount_rounding_precision)
}

// exchangeUnitCostToAddCurr: an LCY unit cost in the additional reporting currency at the
// date's rate, rounded to the currency's Unit-Amount Rounding Precision
func (p *ItemJnlPostLine) exchangeUnitCostToAddCurr(date types.Date, unitCost types.Decimal) (types.Decimal, error) {
	rates := tables.ExchangeRates(p.src)
	acy := p.glSetup.Additional_reporting_currency
	factor, err := rates.ExchangeRate(date, acy)
	if err != nil {
		return types.Decimal{}, err
	}
	amount, err := rates.ExchangeAmtLCYToFCY(date, acy, unitCost, factor)
	if err != nil {
		return types.Decimal{}, err
	}
	return system.Round(amount, p.currency.Unit_amount_rounding_precision), nil
}

// insertApplicationEntry writes an item application entry: the quantity of an item ledger
// entry applied to (from) another
func (p *ItemJnlPostLine) insertApplicationEntry(itemLedgEntryNo, appliedToEntryNo, appliedFromEntryNo, transferedFromEntryNo int,
	entryType gtables.ItemLedgerEntryEntry_type, postingDate types.Date, documentNo types.Code, quantity types.Decimal) error {
	itemApplicationEntry := gtables.NewItemApplicationEntry(p.src)
	if p.applicationEntryNo == 0 {
		itemApplicationEntry.LockTable()
		if itemApplicationEntry.FindLast() {
			p.applicationEntryNo = itemApplicationEntry.Entry_no
		}
	}

	itemApplicationEntry.Init()
	p.applicationEntryNo = p.applicationEntryNo + 1
	itemApplicationEntry.Entry_no = p.applicationEntryNo
	itemApplicationEntry.Item_no = p.itemJnlLine.Item_no
	itemApplicationEntry.Item_ledger_entry_no = itemLedgEntryNo
	itemApplicationEntry.Applied_to_entry_no = appliedToEntryNo
	itemApplicationEntry.Applied_from_entry_no = appliedFromEntryNo
	itemApplicationEntry.Transfered_from_entry_no = transferedFromEntryNo
	if itemLedgEntryNo != appliedToEntryNo {
		itemApplicationEntry.Fixed_applied_to_entry_no = appliedToEntryNo
		itemApplicationEntry.Fixed_application = true
	}
	itemApplicationEntry.Quantity = quantity
	itemApplicationEntry.Entry_type = gtables.ItemApplicationEntryEntry_type(entryType)
	itemApplicationEntry.Posting_date = postingDate
	itemApplicationEntry.Document_no = documentNo
	itemApplicationEntry.Valid = true
	return itemApplicationEntry.InsertOrError(false)
}

// insertPhysInventoryEntry writes the phys. inventory entry of a counted line (the calculated
// and counted quantities) and widens the Item Register's phys. inventory range
func (p *ItemJnlPostLine) insertPhysInventoryEntry() error {
	itemJnlLine := p.itemJnlLine
	physInvtLedgEntry := gtables.NewPhysInventoryLedgerEntry(p.src)
	if p.physInvtEntryNo == 0 {
		physInvtLedgEntry.LockTable()
		if physInvtLedgEntry.FindLast() {
			p.physInvtEntryNo = physInvtLedgEntry.Entry_no
		}
	}

	p.physInvtEntryNo = p.physInvtEntryNo + 1

	physInvtLedgEntry.Init()
	physInvtLedgEntry.Entry_no = p.physInvtEntryNo
	physInvtLedgEntry.Item_no = itemJnlLine.Item_no
	physInvtLedgEntry.Posting_date = itemJnlLine.Posting_date
	physInvtLedgEntry.Document_date = itemJnlLine.Document_date
	physInvtLedgEntry.Entry_type = gtables.PhysInventoryLedgerEntryEntry_type(itemJnlLine.Entry_type)
	physInvtLedgEntry.Document_no = itemJnlLine.Document_no
	physInvtLedgEntry.External_document_no = itemJnlLine.External_document_no
	physInvtLedgEntry.Description = itemJnlLine.Description
	physInvtLedgEntry.Location_code = itemJnlLine.Location_code
	physInvtLedgEntry.Inventory_posting_group = itemJnlLine.Inventory_posting_group
	physInvtLedgEntry.Unit_cost = itemJnlLine.Unit_cost
	physInvtLedgEntry.Amount = itemJnlLine.Amount
	physInvtLedgEntry.Salespers_purch_code = itemJnlLine.Salespers_purch_code
	physInvtLedgEntry.Source_code = itemJnlLine.Source_code
	physInvtLedgEntry.Dimension_1_code = itemJnlLine.Dimension_1_code
	physInvtLedgEntry.Dimension_2_code = itemJnlLine.Dimension_2_code
	physInvtLedgEntry.Journal_batch_name = itemJnlLine.Journal_batch_name
	physInvtLedgEntry.Reason_code = itemJnlLine.Reason_code
	physInvtLedgEntry.User_id = types.Code(system.UserId())
	physInvtLedgEntry.No_series = itemJnlLine.Posting_no_series
	if physInvtLedgEntry.Description == p.item.Description {
		physInvtLedgEntry.Description = ""
	}
	physInvtLedgEntry.Variant_code = itemJnlLine.Variant_code
	physInvtLedgEntry.Bin_code = itemJnlLine.Bin_code
	physInvtLedgEntry.Serial_no = itemJnlLine.Serial_no
	physInvtLedgEntry.Lot_no = itemJnlLine.Lot_no
	physInvtLedgEntry.Unit_of_measure_code = itemJnlLine.Unit_of_measure_code

	physInvtLedgEntry.Quantity = itemJnlLine.Quantity
	physInvtLedgEntry.Unit_amount = itemJnlLine.Unit_amount
	physInvtLedgEntry.Qty_calculated = itemJnlLine.Qty_calculated
	physInvtLedgEntry.Qty_phys_inventory = itemJnlLine.Qty_phys_inventory
	physInvtLedgEntry.Last_item_ledger_entry_no = itemJnlLine.Last_item_ledger_entry_no

	err := physInvtLedgEntry.InsertOrError(false)
	if err != nil {
		return err
	}

	return p.insertItemReg(0, physInvtLedgEntry.Entry_no)
}

// AutomaticCostPosting reports whether the posting puts the inventory value in the G/L (the
// Inventory Setup's Automatic Cost Posting, read with the first posted line)
func (p *ItemJnlPostLine) AutomaticCostPosting() bool {
	return p.invtSetup != nil && p.invtSetup.Automatic_cost_posting
}

// PostInventoryToGL posts the part of an item ledger entry's adjusted cost not yet in the G/L
// (an entry whose cost changed after it was posted, the BOM journal's assembled item); the
// entry's Cost Posted to G/L follows, the caller modifies it
func (p *ItemJnlPostLine) PostInventoryToGL(itemLedgEntry *gtables.ItemLedgerEntry) error {
	err := p.getGLSetup()
	if err != nil {
		return err
	}
	return p.postInventoryToGL(itemLedgEntry)
}

// AdjustSalesInv adjusts the cost of the sales invoiced before an inbound entry of an Average
// item (the BOM journal's assembled item, whose cost is set after codeunit 22 posted it)
func (p *ItemJnlPostLine) AdjustSalesInv(itemLedgEntry *gtables.ItemLedgerEntry) error {
	err := p.getGLSetup()
	if err != nil {
		return err
	}
	p.itemLedgEntry = itemLedgEntry
	err = p.adjustSalesInv()
	if err != nil {
		return err
	}
	return p.insertCostChanges()
}

// AddCurrencyUnitCost: an LCY unit cost in the additional reporting currency at the date's rate
// (0 without one) — the BOM journal's assembled item
func (p *ItemJnlPostLine) AddCurrencyUnitCost(date types.Date, unitCost types.Decimal) (types.Decimal, error) {
	err := p.getGLSetup()
	if err != nil {
		return types.Decimal{}, err
	}
	if p.glSetup.Additional_reporting_currency == "" {
		return types.Decimal{}, nil
	}
	return p.exchangeUnitCostToAddCurr(date, unitCost)
}

// RoundAddCurrAmount rounds an additional-currency amount to the currency's precision
func (p *ItemJnlPostLine) RoundAddCurrAmount(amount types.Decimal) types.Decimal {
	return p.roundAmount(amount)
}

// RoundAddCurrUnitAmount rounds an additional-currency unit amount to the currency's Unit-Amount
// Rounding Precision (0.00001 without one)
func (p *ItemJnlPostLine) RoundAddCurrUnitAmount(amount types.Decimal) types.Decimal {
	if p.currency == nil || p.currency.Unit_amount_rounding_precision.IsZero() {
		return system.Round(amount, unitPrecision)
	}
	return system.Round(amount, p.currency.Unit_amount_rounding_precision)
}
