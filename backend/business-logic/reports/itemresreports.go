package reports

import (
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/valueentries"
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/format"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The item and resource list reports (main menu Inventory → Item Reports, Resources →
// Reports):
//   - 701 Inventory - List: the items with their unit, inventory (in the FlowFilters, e.g. a
//     location), costs and prices;
//   - 1001 Inventory Valuation: per item its quantity and value on a date, what is invoiced and
//     what is not apart, and the totals;
//   - 1101 Resource - List: the resources with their group, unit, cost and price.
const (
	InventoryListID      = 701
	InventoryValuationID = 1001
	ResourceListID       = 1101
)

func init() {
	Register(InventoryListID, "inventory-list", func() Report { return &inventoryList{} })
	Register(InventoryValuationID, "inventory-valuation", func() Report { return &inventoryValuation{} })
	Register(ResourceListID, "resource-list", func() Report { return &resourceList{} })
}

// Report 701 Inventory - List
type inventoryList struct{}

func (r *inventoryList) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "search_description", "inventory_posting_group", "location_filter"},
			OnPreDataItem:       headWithFilters[*gtables.Item](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Item, run *Run) error {
				rec.CalcFields("quantity_on_hand")
				return nil
			}),
		}},
	}
}

// Report 1001 Inventory Valuation: the quantity of each item on a date and its value, by variant and
// location when it is in more than one place. Items below zero count with their negative value, and
// an item without quantity is printed when it still has a value
type inventoryValuation struct {
	date   types.Date
	places []valueentries.PlaceValue // of the item, when there is more than one
	total  valueentries.Value
}

func (r *inventoryValuation) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        []Option{{Name: "as_of_date", Type: "date", Required: true}},
		OnInitReport: func(run *Run) error {
			run.SetOption("as_of_date", system.WorkDate().String())
			return nil
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.date = run.OptionDate("as_of_date")
			if r.date.IsZero() {
				r.date = system.WorkDate()
			}
			run.SetValue("as_of_date", r.date)
			r.setValues(run, "total", r.total)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Item",
			Table:               gtables.ItemTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "description", "inventory_posting_group", "costing_method", "location_filter"},
			OnPreDataItem:       headWithFilters[*gtables.Item](nil),
			OnAfterGetRecord:    Trigger(r.itemOnAfterGetRecord),
			DataItems: []*DataItem{{
				Name:  "Place",
				Table: IntegerTable,
				OnPreDataItem: Trigger(func(rec *Integer, run *Run) error {
					rec.SetRange("number", 1, len(r.places))
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *Integer, run *Run) error {
					place := r.places[rec.Number-1]
					run.SetValue("location_code", place.Location.String())
					run.SetValue("variant_code", place.Variant.String())
					r.setValues(run, "place", place.Value)
					return nil
				}),
			}},
		}},
	}
}

// itemOnAfterGetRecord: the item's quantity and value on the date
func (r *inventoryValuation) itemOnAfterGetRecord(rec *gtables.Item, run *Run) error {
	r.places = valueentries.ValueOnDate(run, rec.No, rec.Location_filter, r.date)
	if len(r.places) == 0 {
		return Skip()
	}
	var value valueentries.Value
	for _, place := range r.places {
		value = value.Add(place.Value)
	}
	if len(r.places) == 1 && r.places[0].Variant == "" {
		run.SetValue("item_location_code", r.places[0].Location.String())
		r.places = nil
	} else {
		run.SetValue("item_location_code", "")
	}
	r.total = r.total.Add(value)
	r.setValues(run, "item", value)
	r.setValues(run, "total", r.total)
	return nil
}

// setValues puts a value in the columns of a line; the unit cost is that of its quantity
func (r *inventoryValuation) setValues(run *Run, line string, value valueentries.Value) {
	unitCost := ""
	if !value.Quantity.IsZero() {
		unitCost = format.Decimal(value.Total().Div(value.Quantity), "2:5", fcodeunits.CurrentLanguage())
	}
	run.SetValue(line+"_quantity", value.Quantity)
	run.SetValue(line+"_unit_cost", unitCost)
	run.SetValue(line+"_actual", value.Actual)
	run.SetValue(line+"_expected", value.Expected)
	run.SetValue(line+"_value", value.Total())
}

// openEntryValue is the value of the remaining quantity of an open entry, today
func openEntryValue(item *gtables.Item, rec *gtables.ItemLedgerEntry) types.Decimal {
	var cost types.Decimal
	switch {
	case item.Costing_method == gtables.Item_Costing_method.Average:
		cost = item.Average_cost
	case !rec.Quantity.IsZero():
		cost = rec.Adjusted_cost_qty.Div(rec.Quantity)
	}
	return rec.Remaining_quantity.Mul(cost).Round(2)
}

// Report 1101 Resource - List
type resourceList struct{}

func (r *resourceList) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Resource",
			Table:               gtables.ResourceTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "type", "resource_group_no", "gen_prod_posting_group"},
			OnPreDataItem:       headWithFilters[*gtables.Resource](nil),
		}},
	}
}
