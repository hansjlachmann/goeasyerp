package reports

import (
	"maps"
	"slices"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/valueentries"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Report 795 Adjust Cost - Item Entries: the item ledger entries whose cost is not adjusted get
// their actual cost. Inbound entries take the cost of their invoices (a transfer the cost of
// the entry it came from); outbound entries take the cost of the inbound entries they were
// applied to (FIFO, LIFO, Standard) or, for an Average item, the cost of their invoices; an
// assembled item (BOM) takes the cost of its components, a return the cost of the sale it takes back
// (Applies-from Entry No.). The G/L follows at once with
// Automatic Cost Posting, else with report 1002 Post Inventory Cost to G/L. The additional-currency costs (Add.-Currency Adj. Cost (Qty.),
// Add.-Curr. Adj. Cost (Inv Qty), the item's Add.-Curr. Average Cost) follow the same way.
//
// Every change is also posted as a value entry (adjustcostentries.go). An entry that cannot be
// adjusted is skipped and named in the message.
const AdjustCostItemEntriesID = 795

func init() {
	Register(AdjustCostItemEntriesID, "adjust-cost-item-entries", func() Report { return &adjustCostItemEntries{} })
}

type adjustCostItemEntries struct {
	run       *Run
	item      *gtables.Item
	startDate types.Date
	endDate   types.Date
	window    *system.Window

	bomLedgerEntry *gtables.BOMLedgerEntry
	addCurrency    types.Code        // the additional reporting currency
	currency       *gtables.Currency // the additional reporting currency's rounding

	valueEntries  *valueentries.Writer
	firstOpenDate types.Date // no adjustment is posted before it
	changed       bool       // the pass changed a cost
	changedItems  map[types.Code]bool
	toPost        []*gtables.ValueEntry // the value entries of this run the G/L does not have
	skipped       map[int]bool
	skippedTexts  []string
}

func (r *adjustCostItemEntries) Definition() *Definition {
	return &Definition{
		Options: []Option{
			{Name: "starting_date", Type: "date"},
			{Name: "ending_date", Type: "date"},
		},
		OnPreReport: r.onPreReport,
		Transaction: true,
	}
}

// onPreReport is the classic report's one Integer record (MaxIteration=1): it updates the
// receipts, then the shipments
func (r *adjustCostItemEntries) onPreReport(run *Run) error {
	r.run = run
	r.startDate = run.OptionDate("starting_date")
	r.endDate = run.OptionDate("ending_date")
	r.item = gtables.NewItem(run)
	r.bomLedgerEntry = gtables.NewBOMLedgerEntry(run)
	r.valueEntries = valueentries.NewWriter(run)
	r.firstOpenDate = tables.FirstOpenPostingDate(run)
	r.skipped = map[int]bool{}
	r.changedItems = map[types.Code]bool{}

	itemLedgEntry := gtables.NewItemLedgerEntry(run)
	itemLedgEntry.LockTable()
	lastItemLedgEntryNo := 0
	if itemLedgEntry.FindLast() {
		lastItemLedgEntryNo = itemLedgEntry.Entry_no
	}
	r.window = system.OpenWindow(run.Text("WINDOW_INCREASE"))
	r.window.Update(2, lastItemLedgEntryNo)

	glSetup := gtables.GetGeneralLedgerSetup(run)
	r.currency = gtables.NewCurrency(run)
	r.addCurrency = glSetup.Additional_reporting_currency
	if r.addCurrency != "" {
		err := r.currency.GetOrError(glSetup.Additional_reporting_currency)
		if err != nil {
			return err
		}
		err = r.currency.TestField("amount_rounding_precision")
		if err != nil {
			return err
		}
	} else {
		tables.InitRoundingPrecision(r.currency)
	}
	r.window.Close()
	// a changed cost goes on: to an assembled item and its sales, to a return and what was made or
	// sold of it. A pass takes it one level further
	for pass := 0; pass < maxPasses; pass++ {
		r.changed = false
		r.window = system.OpenWindow(run.Text("WINDOW_INCREASE"))
		r.window.Update(2, lastItemLedgEntryNo)
		err := r.updateReceipts()
		r.window.Close()
		if err != nil {
			return err
		}
		r.window = system.OpenWindow(run.Text("WINDOW_DECREASE"))
		r.window.Update(2, lastItemLedgEntryNo)
		err = r.updateShipments()
		r.window.Close()
		if err != nil {
			return err
		}
		if r.changed {
			continue
		}
		settled, err := r.settleReturns()
		if err != nil {
			return err
		}
		if !settled {
			break
		}
	}
	// the next unit to be sold can cost something else now
	for _, itemNo := range slices.Sorted(maps.Keys(r.changedItems)) {
		if r.getItem(itemNo) {
			err := tables.UpdateItemUnitCost(r.item)
			if err != nil {
				return err
			}
		}
	}
	if gtables.GetInventorySetup(run).Automatic_cost_posting {
		err := postValueEntriesToGL(run, r.toPost)
		if err != nil {
			return err
		}
	}
	r.reportSkipped()
	return nil
}

// updateReceipts: the inbound entries not adjusted take the cost of their invoices, a transfer
// the cost of the entry it was transferred from
func (r *adjustCostItemEntries) updateReceipts() error {
	run := r.run
	purchRcptItemEntry := gtables.NewItemLedgerEntry(run)
	purchRcptItemEntry.SetCurrentKey("cost_is_adjusted")
	purchRcptItemEntry.SetRange("cost_is_adjusted", false)
	purchRcptItemEntry.SetFilter("quantity", ">0")
	for found := purchRcptItemEntry.FindSetBuffered(); found; found = purchRcptItemEntry.Next() {
		r.window.Update(1, purchRcptItemEntry.Entry_no)
		purchReceiptEntry2 := gtables.NewItemLedgerEntry(run)
		purchReceiptEntry2.Copy(purchRcptItemEntry)
		var sources []int
		assembled, components, final, isAssembly := r.assembledCost(purchRcptItemEntry)
		switch {
		case isAssembly:
			setCost(purchReceiptEntry2, assembled)
			purchReceiptEntry2.Cost_is_adjusted = final
			sources = components
		case purchRcptItemEntry.Applies_from_entry_no != 0 && purchRcptItemEntry.Quantity.Equal(purchRcptItemEntry.Invoiced_quantity):
			returned, final, err := r.returnedCost(purchRcptItemEntry)
			if err != nil {
				err = r.skip(purchRcptItemEntry, err)
				if err != nil {
					return err
				}
				continue
			}
			setCost(purchReceiptEntry2, returned)
			purchReceiptEntry2.Cost_is_adjusted = final
			sources = []int{purchRcptItemEntry.Applies_from_entry_no}
		case purchRcptItemEntry.Entry_type != gtables.ItemLedgerEntry_Entry_type.Transfer:
			// Receipt invoices
			purchCostTracedBack := purchRcptItemEntry.Adjusted_cost_invoiced_qty
			purchCostTracedBackAddCurr := purchRcptItemEntry.Add_curr_adj_cost_inv_qty
			purchQtyTracedBack := purchRcptItemEntry.Invoiced_quantity
			if !purchRcptItemEntry.Quantity.Equal(purchRcptItemEntry.Invoiced_quantity) {
				purchInvItemEntry := gtables.NewItemLedgerEntry(run)
				purchInvItemEntry.SetCurrentKey("closed_by_entry_no")
				purchInvItemEntry.SetRange("closed_by_entry_no", purchRcptItemEntry.Entry_no)
				purchInvItemEntry.SetFilter("invoiced_quantity", ">0")
				for found2 := purchInvItemEntry.FindSetBuffered(); found2; found2 = purchInvItemEntry.Next() {
					purchCostTracedBack = purchCostTracedBack.Add(purchInvItemEntry.Adjusted_cost_invoiced_qty)
					purchCostTracedBackAddCurr = purchCostTracedBackAddCurr.Add(purchInvItemEntry.Add_curr_adj_cost_inv_qty)
					purchQtyTracedBack = purchQtyTracedBack.Add(purchInvItemEntry.Invoiced_quantity)
				}
			}
			purchReceiptEntry2.Adjusted_cost_qty = purchCostTracedBack.Add(
				system.Round(purchReceiptEntry2.Unit_cost.Mul(purchReceiptEntry2.Quantity.Sub(purchQtyTracedBack))))
			purchReceiptEntry2.Add_currency_adj_cost_qty = purchCostTracedBackAddCurr.Add(
				r.roundAmount(purchReceiptEntry2.Additional_currency_unit_cost.Mul(purchReceiptEntry2.Quantity.Sub(purchQtyTracedBack))))
			if purchQtyTracedBack.Equal(purchReceiptEntry2.Quantity) {
				purchReceiptEntry2.Cost_is_adjusted = true
			}
		default:
			// Receipt transfer: in the period with the shipment of the transfer
			if !r.inPeriod(purchRcptItemEntry.Posting_date) {
				continue
			}
			itemApplicationEntry := gtables.NewItemApplicationEntry(run)
			itemApplicationEntry.SetCurrentKey("item_ledger_entry_no", "applied_to_entry_no", "applied_from_entry_no")
			itemApplicationEntry.SetRange("item_ledger_entry_no", purchRcptItemEntry.Entry_no)
			itemApplicationEntry.SetRange("applied_to_entry_no", purchRcptItemEntry.Entry_no)
			itemApplicationEntry.SetFilter("applied_from_entry_no", "<>0")
			if !itemApplicationEntry.FindFirst() {
				err := r.skip(purchRcptItemEntry, notAdjustable{run.Text("NO_APPLICATION")})
				if err != nil {
					return err
				}
				continue
			}
			transferredFrom := itemApplicationEntry.Transfered_from_entry_no
			sources = []int{transferredFrom}
			purchRcptItemEntry2, err := r.inboundEntry(transferredFrom)
			if err != nil {
				err = r.skip(purchRcptItemEntry, err)
				if err != nil {
					return err
				}
				continue
			}
			share, rounding := r.appliedCost(r.transferApplication(itemApplicationEntry), purchRcptItemEntry2)
			received := cost{}.sub(share.add(rounding))
			setCost(purchReceiptEntry2, received)
			purchReceiptEntry2.Cost_is_adjusted = purchRcptItemEntry2.Cost_is_adjusted
		}
		change := costChange{purchRcptItemEntry, purchReceiptEntry2}
		err := r.save(change)
		if err != nil {
			return err
		}
		err = r.postCostChanges(purchReceiptEntry2, []costChange{change}, cost{}, nil, sources)
		if err != nil {
			return err
		}
		difference := invoicedCost(change.new).sub(invoicedCost(change.old))
		if isAssembly && !difference.isZero() {
			err = r.updateAverageCost(purchReceiptEntry2, difference)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// updateShipments: the outbound entries not adjusted take the cost of the inbound entries
// they were applied to (Average: their invoices' cost) and pass it on to their invoices; a
// component's change goes to the assembled item
func (r *adjustCostItemEntries) updateShipments() error {
	run := r.run
	salesRcptItemEntry := gtables.NewItemLedgerEntry(run)
	salesRcptItemEntry.SetCurrentKey("cost_is_adjusted")
	salesRcptItemEntry.SetRange("cost_is_adjusted", false)
	salesRcptItemEntry.SetFilter("quantity", "<0")
	for found := salesRcptItemEntry.FindSetBuffered(); found; found = salesRcptItemEntry.Next() {
		r.window.Update(1, salesRcptItemEntry.Entry_no)
		itemCostAtAvg := r.getItem(salesRcptItemEntry.Item_no) &&
			r.item.Costing_method == gtables.Item_Costing_method.Average &&
			!salesRcptItemEntry.Drop_shipment &&
			salesRcptItemEntry.Entry_type != gtables.ItemLedgerEntry_Entry_type.Transfer
		invoicedLater := !salesRcptItemEntry.Invoiced_quantity.Equal(salesRcptItemEntry.Quantity)
		if r.shipmentInPeriod(salesRcptItemEntry, invoicedLater) && (invoicedLater || !itemCostAtAvg) {
			err := r.adjustShipment(salesRcptItemEntry, itemCostAtAvg)
			if err != nil {
				err = r.skip(salesRcptItemEntry, err)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// maxPasses stops a run whose costs would go round in circles; a pass is a level of assembly or return
const maxPasses = 100

// inPeriod: the date is from the starting date to the ending date
func (r *adjustCostItemEntries) inPeriod(date types.Date) bool {
	return !date.Before(r.startDate) && (!date.After(r.endDate) || r.endDate.IsZero())
}

// shipmentInPeriod: the period has the shipment or one of its invoices. A shipment is adjusted with
// all its invoices or not at all
func (r *adjustCostItemEntries) shipmentInPeriod(shipment *gtables.ItemLedgerEntry, invoicedLater bool) bool {
	if r.inPeriod(shipment.Posting_date) {
		return true
	}
	if !invoicedLater {
		return false
	}
	invoice := gtables.NewItemLedgerEntry(r.run)
	invoice.SetCurrentKey("closed_by_entry_no")
	invoice.SetRange("closed_by_entry_no", shipment.Entry_no)
	for found := invoice.FindSetBuffered(); found; found = invoice.Next() {
		if r.inPeriod(invoice.Posting_date) {
			return true
		}
	}
	return false
}

// setCost sets the cost of an entry that is invoiced
func setCost(itemLedgEntry *gtables.ItemLedgerEntry, c cost) {
	itemLedgEntry.Adjusted_cost_qty, itemLedgEntry.Adjusted_cost_invoiced_qty = c.amount, c.amount
	itemLedgEntry.Add_currency_adj_cost_qty, itemLedgEntry.Add_curr_adj_cost_inv_qty = c.addCurr, c.addCurr
}

// save modifies an entry whose cost, or whether it is final, changed
func (r *adjustCostItemEntries) save(change costChange) error {
	before, after := change.old, change.new
	if invoicedCost(after).sub(invoicedCost(before)).isZero() && after.Cost_is_adjusted == before.Cost_is_adjusted &&
		after.Adjusted_cost_qty.Equal(before.Adjusted_cost_qty) && after.Add_currency_adj_cost_qty.Equal(before.Add_currency_adj_cost_qty) {
		return nil
	}
	r.changed = true
	r.changedItems[after.Item_no] = true
	return after.ModifyOrError(false)
}

// adjustShipment adjusts one outbound entry and its invoices (the body of the shipment loop)
func (r *adjustCostItemEntries) adjustShipment(salesRcptItemEntry *gtables.ItemLedgerEntry, itemCostAtAvg bool) error {
	run := r.run
	purchCostTracedBack := types.Decimal{}
	salesCostTracedBack := types.Decimal{}
	purchCostTracedBackAddCurr := types.Decimal{}
	salesCostTracedBackAddCurr := types.Decimal{}
	purchQtyTracedBack := types.Decimal{}
	salesQtyTracedBack := types.Decimal{}
	purchCostIsAdjusted := true
	oldShipment := gtables.NewItemLedgerEntry(run)
	oldShipment.Copy(salesRcptItemEntry)
	var rounding cost
	var sources []int
	if !itemCostAtAvg {
		// Entries closed by the shipment
		itemApplicationEntry := gtables.NewItemApplicationEntry(run)
		itemApplicationEntry.SetCurrentKey("item_ledger_entry_no", "applied_to_entry_no", "applied_from_entry_no")
		itemApplicationEntry.SetRange("item_ledger_entry_no", salesRcptItemEntry.Entry_no)
		itemApplicationEntry.SetRange("applied_from_entry_no", salesRcptItemEntry.Entry_no)
		for found := itemApplicationEntry.FindSetBuffered(); found; found = itemApplicationEntry.Next() {
			purchRcptItemEntry, err := r.inboundEntry(itemApplicationEntry.Applied_to_entry_no)
			if err != nil {
				return err
			}
			sources = append(sources, purchRcptItemEntry.Entry_no)
			share, rest := r.appliedCost(itemApplicationEntry, purchRcptItemEntry)
			rounding = rounding.add(rest)
			purchCostTracedBack = purchCostTracedBack.Add(share.amount).Add(rest.amount)
			purchCostTracedBackAddCurr = purchCostTracedBackAddCurr.Add(share.addCurr).Add(rest.addCurr)
			purchQtyTracedBack = purchQtyTracedBack.Add(itemApplicationEntry.Quantity)
			if !purchRcptItemEntry.Cost_is_adjusted {
				purchCostIsAdjusted = false
			}
		}
		// Update the shipment
		salesRcptItemEntry.Adjusted_cost_qty = system.Round(
			purchCostTracedBack.Add(salesRcptItemEntry.Unit_cost.Mul(salesRcptItemEntry.Quantity.Sub(purchQtyTracedBack))))
		salesRcptItemEntry.Add_currency_adj_cost_qty = r.roundAmount(
			purchCostTracedBackAddCurr.Add(salesRcptItemEntry.Additional_currency_unit_cost.Mul(salesRcptItemEntry.Quantity.Sub(purchQtyTracedBack))))
	}

	qtyToDistribute := types.Decimal{}
	costToDistribute := types.Decimal{}
	costToDistributeAddCurr := types.Decimal{}
	var changes []costChange
	if salesRcptItemEntry.Invoiced_quantity.Equal(salesRcptItemEntry.Quantity) {
		salesRcptItemEntry.Adjusted_cost_invoiced_qty = salesRcptItemEntry.Adjusted_cost_qty
		salesRcptItemEntry.Add_curr_adj_cost_inv_qty = salesRcptItemEntry.Add_currency_adj_cost_qty
		salesQtyTracedBack = salesRcptItemEntry.Invoiced_quantity
	} else {
		qtyToDistribute = salesRcptItemEntry.Quantity
		costToDistribute = salesRcptItemEntry.Adjusted_cost_qty
		costToDistributeAddCurr = salesRcptItemEntry.Add_currency_adj_cost_qty
	}
	if !qtyToDistribute.IsZero() {
		// Adjust shipment invoices
		salesInvItemEntry := gtables.NewItemLedgerEntry(run)
		salesInvItemEntry.SetCurrentKey("closed_by_entry_no")
		salesInvItemEntry.SetRange("closed_by_entry_no", salesRcptItemEntry.Entry_no)
		salesInvItemEntry.SetFilter("invoiced_quantity", "<0")
		for found := salesInvItemEntry.FindSetBuffered(); found; found = salesInvItemEntry.Next() {
			if itemCostAtAvg {
				if salesInvItemEntry.Cost_is_adjusted {
					salesCostTracedBack = salesCostTracedBack.Add(salesInvItemEntry.Adjusted_cost_invoiced_qty)
					salesCostTracedBackAddCurr = salesCostTracedBackAddCurr.Add(salesInvItemEntry.Add_curr_adj_cost_inv_qty)
					salesQtyTracedBack = salesQtyTracedBack.Add(salesInvItemEntry.Invoiced_quantity)
				}
			} else {
				oldInvoice, invoice := gtables.NewItemLedgerEntry(run), gtables.NewItemLedgerEntry(run)
				oldInvoice.Copy(salesInvItemEntry)
				salesInvItemEntry.Adjusted_cost_invoiced_qty = system.Round(
					costToDistribute.Div(qtyToDistribute).Mul(salesInvItemEntry.Invoiced_quantity))
				salesInvItemEntry.Add_curr_adj_cost_inv_qty = r.roundAmount(
					costToDistributeAddCurr.Div(qtyToDistribute).Mul(salesInvItemEntry.Invoiced_quantity))
				costToDistribute = costToDistribute.Sub(salesInvItemEntry.Adjusted_cost_invoiced_qty)
				costToDistributeAddCurr = costToDistributeAddCurr.Sub(salesInvItemEntry.Add_curr_adj_cost_inv_qty)
				qtyToDistribute = qtyToDistribute.Sub(salesInvItemEntry.Invoiced_quantity)
				salesQtyTracedBack = salesQtyTracedBack.Add(salesInvItemEntry.Invoiced_quantity)
				if purchQtyTracedBack.Equal(salesRcptItemEntry.Quantity) && purchCostIsAdjusted {
					salesInvItemEntry.Cost_is_adjusted = true
				}
				invoice.Copy(salesInvItemEntry)
				changes = append(changes, costChange{oldInvoice, invoice})
			}
		}
	}

	// Adjust shipment
	salesShipmentEntry2 := gtables.NewItemLedgerEntry(run)
	salesShipmentEntry2.Copy(salesRcptItemEntry)
	if itemCostAtAvg {
		salesShipmentEntry2.Adjusted_cost_qty = system.Round(
			salesCostTracedBack.Add(salesShipmentEntry2.Unit_cost.Mul(salesShipmentEntry2.Quantity.Sub(salesQtyTracedBack))))
		salesShipmentEntry2.Add_currency_adj_cost_qty = r.roundAmount(
			salesCostTracedBackAddCurr.Add(salesShipmentEntry2.Additional_currency_unit_cost.Mul(salesShipmentEntry2.Quantity.Sub(salesQtyTracedBack))))
		if salesQtyTracedBack.Equal(salesShipmentEntry2.Quantity) {
			salesShipmentEntry2.Cost_is_adjusted = true
		}
	} else {
		if purchQtyTracedBack.Equal(salesShipmentEntry2.Quantity) &&
			salesQtyTracedBack.Equal(salesShipmentEntry2.Quantity) &&
			purchCostIsAdjusted {
			salesShipmentEntry2.Cost_is_adjusted = true
		}
	}
	for _, change := range changes {
		err := r.save(change)
		if err != nil {
			return err
		}
	}
	err := r.save(costChange{oldShipment, salesShipmentEntry2})
	if err != nil || itemCostAtAvg { // an Average item's invoices keep their cost
		return err
	}
	return r.postShipmentChanges(oldShipment, salesShipmentEntry2, changes, rounding, sources)
}

// settleReturns makes the returns final that only wait for themselves, once no cost changes any more:
// below zero a sale can take its cost from a return, whose own sale took its cost, by way of a transfer
// or another return, from the first one. What took its cost from them gets final in the next pass
func (r *adjustCostItemEntries) settleReturns() (bool, error) {
	var settled []*gtables.ItemLedgerEntry
	returned := gtables.NewItemLedgerEntry(r.run)
	returned.SetCurrentKey("cost_is_adjusted")
	returned.SetRange("cost_is_adjusted", false)
	returned.SetFilter("quantity", ">0")
	returned.SetFilter("applies_from_entry_no", "<>0")
	for found := returned.FindSetBuffered(); found; found = returned.Next() {
		if r.costSettled(returned.Entry_no, map[int]bool{}) {
			entry := gtables.NewItemLedgerEntry(r.run)
			entry.Copy(returned)
			settled = append(settled, entry)
		}
	}
	for _, entry := range settled {
		entry.Cost_is_adjusted = true
		err := entry.ModifyOrError(false)
		if err != nil {
			return false, err
		}
	}
	return len(settled) != 0, nil
}

// costSettled: nothing can change the cost of an entry any more. Every entry it gets its cost from, and
// theirs, is final or is one of those already followed (seen). Not settled is what waits for an
// invoice, for stock, or for a run with other dates
func (r *adjustCostItemEntries) costSettled(entryNo int, seen map[int]bool) bool {
	if seen[entryNo] {
		return true
	}
	seen[entryNo] = true
	entry := gtables.NewItemLedgerEntry(r.run)
	if r.skipped[entryNo] || !entry.Get(entryNo) {
		return false
	}
	if entry.Cost_is_adjusted {
		return true
	}
	application := gtables.NewItemApplicationEntry(r.run)
	application.SetCurrentKey("item_ledger_entry_no", "applied_to_entry_no", "applied_from_entry_no")
	application.SetRange("item_ledger_entry_no", entryNo)
	var sources []int
	switch {
	case entry.Quantity.IsNegative():
		average := r.getItem(entry.Item_no) && r.item.Costing_method == gtables.Item_Costing_method.Average &&
			entry.Entry_type != gtables.ItemLedgerEntry_Entry_type.Transfer
		if entry.Open || average || !r.shipmentInPeriod(entry, !entry.Invoiced_quantity.Equal(entry.Quantity)) {
			return false
		}
		application.SetRange("applied_from_entry_no", entryNo)
		for found := application.FindSetBuffered(); found; found = application.Next() {
			sources = append(sources, application.Applied_to_entry_no)
		}
	case entry.Applies_from_entry_no != 0:
		sources = []int{entry.Applies_from_entry_no}
	case entry.Entry_type == gtables.ItemLedgerEntry_Entry_type.Transfer:
		application.SetRange("applied_to_entry_no", entryNo)
		application.SetFilter("applied_from_entry_no", "<>0")
		if !r.inPeriod(entry.Posting_date) || !application.FindFirst() {
			return false
		}
		sources = []int{application.Transfered_from_entry_no}
	default:
		_, sources, _, _ = r.assembledCost(entry)
	}
	for _, source := range sources {
		if !r.costSettled(source, seen) {
			return false
		}
	}
	return len(sources) != 0
}

// postShipmentChanges posts the changed costs of a shipment: of the shipment itself when it is
// invoiced, else of its invoices and the expected cost of what is not invoiced
func (r *adjustCostItemEntries) postShipmentChanges(oldShipment, shipment *gtables.ItemLedgerEntry, invoices []costChange, rounding cost, sources []int) error {
	if shipment.Entry_type == gtables.ItemLedgerEntry_Entry_type.Transfer {
		rounding = cost{} // part of the transferred cost: the entry at the new location has it too
	}
	if shipment.Invoiced_quantity.Equal(shipment.Quantity) {
		return r.postCostChanges(shipment, []costChange{{oldShipment, shipment}}, rounding, nil, sources)
	}
	expected := cost{shipment.Adjusted_cost_qty, shipment.Add_currency_adj_cost_qty}
	invoiced := shipment.Invoiced_quantity
	invoice := gtables.NewItemLedgerEntry(r.run)
	invoice.SetCurrentKey("closed_by_entry_no")
	invoice.SetRange("closed_by_entry_no", shipment.Entry_no)
	for found := invoice.FindSetBuffered(); found; found = invoice.Next() {
		expected = expected.sub(invoicedCost(invoice))
		invoiced = invoiced.Add(invoice.Invoiced_quantity)
	}
	if !invoiced.Equal(shipment.Quantity) {
		return r.postCostChanges(shipment, invoices, cost{}, &expected, sources) // the rounding follows with the last invoice
	}
	return r.postCostChanges(shipment, invoices, rounding, nil, sources)
}

// getItem (GetItem): the item of an entry, kept between entries
func (r *adjustCostItemEntries) getItem(itemNo types.Code) bool {
	if itemNo != "" && itemNo == r.item.No {
		return true
	}
	return r.item.Get(itemNo)
}

// roundAmount rounds an additional-currency amount (the currency's Amount Rounding Precision)
func (r *adjustCostItemEntries) roundAmount(amount types.Decimal) types.Decimal {
	return system.Round(amount, r.currency.Amount_rounding_precision)
}

// assembledCost is the cost of an assembled item's entry: what its components cost now, with the
// item's indirect cost, calculated as the BOM journal does when it posts. final when the cost of
// every component is; known is false when the entry is no assembly or its components are gone
func (r *adjustCostItemEntries) assembledCost(assembled *gtables.ItemLedgerEntry) (total cost, components []int, final, known bool) {
	if !r.isBOMProduct(assembled) || assembled.Invoiced_quantity.IsZero() {
		return cost{}, nil, true, false
	}
	final = true
	for _, component := range r.bomComponents() {
		if component.Reference_type == gtables.BOMLedgerEntry_Reference_type.Resource {
			resLedgEntry := gtables.NewResLedgerEntry(r.run)
			if !resLedgEntry.Get(component.Reference_entry_no) {
				return cost{}, nil, true, false
			}
			addCurr, err := r.addCurrCost(assembled, resLedgEntry.Total_cost)
			if err != nil {
				return cost{}, nil, true, false
			}
			total = total.add(cost{resLedgEntry.Total_cost, addCurr})
			continue
		}
		itemLedgEntry := gtables.NewItemLedgerEntry(r.run)
		if !itemLedgEntry.Get(component.Reference_entry_no) {
			return cost{}, nil, true, false
		}
		total = total.sub(cost{itemLedgEntry.Adjusted_cost_qty, itemLedgEntry.Add_currency_adj_cost_qty})
		components = append(components, itemLedgEntry.Entry_no)
		final = final && itemLedgEntry.Cost_is_adjusted
	}
	if len(components) == 0 || !r.getItem(assembled.Item_no) {
		return cost{}, nil, final, false
	}
	hundred := types.NewDecimalFromInt(100)
	indirectFactor := types.NewDecimalFromInt(1).Add(r.item.Indirect_cost_percent.Div(hundred))
	unitCost := system.Round(total.amount.Div(assembled.Invoiced_quantity).Mul(indirectFactor), types.MustDecimal("0.00001"))
	return cost{system.Round(unitCost.Mul(assembled.Invoiced_quantity)), r.roundAmount(total.addCurr.Mul(indirectFactor))}, components, final, true
}

// addCurrCost is a resource's cost in the additional reporting currency, at the rate of the
// assembled item's posting date
func (r *adjustCostItemEntries) addCurrCost(assembled *gtables.ItemLedgerEntry, amount types.Decimal) (types.Decimal, error) {
	if r.addCurrency == "" {
		return types.Decimal{}, nil
	}
	rates := tables.ExchangeRates(r.run)
	factor, err := rates.ExchangeRate(assembled.Posting_date, r.addCurrency)
	if err != nil {
		return types.Decimal{}, err
	}
	return rates.ExchangeAmtLCYToFCY(assembled.Posting_date, r.addCurrency, amount, factor)
}

// updateAverageCost: the changed cost of an assembled item's entry changes the item's average cost
func (r *adjustCostItemEntries) updateAverageCost(itemLedgerEntry2 *gtables.ItemLedgerEntry, change cost) error {
	r.item.LockTable()
	if !r.getItem(itemLedgerEntry2.Item_no) || r.item.Costing_method == gtables.Item_Costing_method.Standard {
		return nil
	}
	costInvQtyChange, addCurrencyCostInvQtyChange := change.amount, change.addCurr
	// adjust average cost
	r.item.CalcFields("net_invoiced_qty")
	if r.item.Net_invoiced_qty.GreaterThan(itemLedgerEntry2.Invoiced_quantity) {
		r.item.Average_cost = r.item.Net_invoiced_qty.Mul(r.item.Average_cost)
		r.item.Average_cost = r.item.Average_cost.Add(costInvQtyChange)
		r.item.Average_cost = r.item.Average_cost.Div(r.item.Net_invoiced_qty)

		r.item.Add_curr_average_cost = r.item.Net_invoiced_qty.Mul(r.item.Add_curr_average_cost)
		r.item.Add_curr_average_cost = r.item.Add_curr_average_cost.Add(addCurrencyCostInvQtyChange)
		r.item.Add_curr_average_cost = r.item.Add_curr_average_cost.Div(r.item.Net_invoiced_qty)
	} else {
		r.item.Average_cost = itemLedgerEntry2.Adjusted_cost_invoiced_qty.Div(itemLedgerEntry2.Invoiced_quantity)
		r.item.Add_curr_average_cost = itemLedgerEntry2.Add_curr_adj_cost_inv_qty.Div(itemLedgerEntry2.Invoiced_quantity)
	}
	// the additional-currency average first: the average cost's trigger keeps it (see Item)
	err := r.item.Validate("add_curr_average_cost", system.Round(r.item.Add_curr_average_cost, r.currency.Unit_amount_rounding_precision))
	if err != nil {
		return err
	}
	err = r.item.Validate("average_cost", system.Round(r.item.Average_cost, types.MustDecimal("0.00001")))
	if err != nil {
		return err
	}
	return r.item.ModifyOrError(false)
}

// isBOMProduct (IsBOMProduct): the entry is an assembled item
func (r *adjustCostItemEntries) isBOMProduct(itemLedgerEntry *gtables.ItemLedgerEntry) bool {
	if r.getBOMLedgerEntry(itemLedgerEntry) {
		return r.bomLedgerEntry.Entry_type == gtables.BOMLedgerEntry_Entry_type.BOM
	}
	return false
}

// getBOMLedgerEntry (GetBOMLedgerEntry): the BOM ledger entry pointing at an item entry
func (r *adjustCostItemEntries) getBOMLedgerEntry(itemLedgerEntry *gtables.ItemLedgerEntry) bool {
	bomLedgerEntry := r.bomLedgerEntry
	if bomLedgerEntry.Reference_type == gtables.BOMLedgerEntry_Reference_type.Item &&
		bomLedgerEntry.Reference_entry_no == itemLedgerEntry.Entry_no && bomLedgerEntry.Entry_no != 0 {
		return true
	}
	bomLedgerEntry.SetCurrentKey("reference_type", "reference_entry_no")
	bomLedgerEntry.SetRange("reference_type", gtables.BOMLedgerEntry_Reference_type.Item)
	bomLedgerEntry.SetRange("reference_entry_no", itemLedgerEntry.Entry_no)
	if bomLedgerEntry.FindFirst() {
		return true
	}
	bomLedgerEntry.Init()
	return false
}

// bomComponents are the component entries of the assembly in the BOM ledger entry
func (r *adjustCostItemEntries) bomComponents() []*gtables.BOMLedgerEntry {
	bomRegister := gtables.NewBOMRegister(r.run)
	if !r.getBOMRegisterLine(bomRegister) {
		return nil
	}
	var components []*gtables.BOMLedgerEntry
	bomLedgerEntry2 := gtables.NewBOMLedgerEntry(r.run)
	bomLedgerEntry2.SetRange("entry_no", r.bomLedgerEntry.Entry_no+1, bomRegister.To_entry_no)
	for found := bomLedgerEntry2.FindSetBuffered(); found; found = bomLedgerEntry2.Next() {
		if bomLedgerEntry2.Entry_type == gtables.BOMLedgerEntry_Entry_type.BOM {
			break // the next assembly of the register
		}
		component := gtables.NewBOMLedgerEntry(r.run)
		component.Copy(bomLedgerEntry2)
		components = append(components, component)
	}
	return components
}

// getBOMRegisterLine (GetBOMRegisterLine): the BOM register holding the BOM ledger entry
func (r *adjustCostItemEntries) getBOMRegisterLine(bomRegister *gtables.BOMRegister) bool {
	bomRegister.SetCurrentKey("from_entry_no", "to_entry_no")
	bomRegister.SetFilter("from_entry_no", ".."+system.Format(r.bomLedgerEntry.Entry_no))
	bomRegister.SetFilter("to_entry_no", system.Format(r.bomLedgerEntry.Entry_no)+"..")
	return bomRegister.FindFirst()
}
