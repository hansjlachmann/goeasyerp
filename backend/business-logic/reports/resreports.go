package reports

import (
	"sort"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/resprice"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The resource reports of the main menu (Resources → Reports), next to 1101 Resource - List and
// 1103 Resource Register:
//   - 1104 Resource - Cost Breakdown: per resource its usage in the Date Filter by work type —
//     quantity, direct cost and total cost;
//   - 1105 Resource Statistics: per resource its usage (quantity, cost, price) and sales
//     (quantity, price) in the Date Filter, the profit on the sales and the profit %;
//   - 1106 Resource Usage: per resource its capacity against its usage in the Date Filter, the
//     capacity left and the usage as a percentage of the capacity;
//   - 1115 Resource - Price List: the resources' unit cost and the unit price codeunit 221 finds
//     for a project, work type and currency (the resource's, its group's or the price of all
//     resources; else the resource card's).
const (
	ResourceCostBreakdownID = 1104
	ResourceStatisticsID    = 1105
	ResourceUsageID         = 1106
	ResourcePriceListID     = 1115
)

func init() {
	Register(ResourceCostBreakdownID, "resource-cost-breakdown", func() Report { return &resourceCostBreakdown{} })
	Register(ResourceStatisticsID, "resource-statistics", func() Report { return &resourceStatistics{} })
	Register(ResourceUsageID, "resource-usage", func() Report { return &resourceUsage{} })
	Register(ResourcePriceListID, "resource-price-list", func() Report { return &resourcePriceList{} })
}

// resourceFilters are the request filters of the reports per resource
var resourceFilters = []string{"no", "type", "resource_group_no"}

// resourceFiltersWith: the resource filters and some FlowFilters
func resourceFiltersWith(flowFilters ...string) []string {
	return append(append([]string{}, resourceFilters...), flowFilters...)
}

// resourceHead: the filters and the Date Filter's period in the head
var resourceHead = headWithFilters[*gtables.Resource](func(rec *gtables.Resource) string {
	return rec.Date_filter
})

// Report 1104 Resource - Cost Breakdown
type resourceCostBreakdown struct {
	lines          []resCostLine
	totalDirect    types.Decimal
	totalCost      types.Decimal
	resTotalDirect types.Decimal
	resTotalCost   types.Decimal
}

// resCostLine: a resource's usage of one work type
type resCostLine struct {
	workType   types.Code
	quantity   types.Decimal
	directCost types.Decimal
	totalCost  types.Decimal
}

func (r *resourceCostBreakdown) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Resource",
			Table:               gtables.ResourceTableName,
			Key:                 []string{"no"},
			RequestFilterFields: resourceFiltersWith("date_filter"),
			OnPreDataItem:       resourceHead,
			OnAfterGetRecord: Trigger(func(rec *gtables.Resource, run *Run) error {
				byWorkType := map[types.Code]*resCostLine{}
				resLedgEntry := gtables.NewResLedgerEntry(run)
				resLedgEntry.SetCurrentKey("resource_no", "posting_date")
				resLedgEntry.SetRange("resource_no", rec.No)
				resLedgEntry.SetRange("entry_type", gtables.ResLedgerEntry_Entry_type.Usage)
				if rec.Date_filter != "" {
					resLedgEntry.SetFilter("posting_date", rec.Date_filter)
				}
				for found := resLedgEntry.FindSetBuffered(); found; found = resLedgEntry.Next() {
					line, ok := byWorkType[resLedgEntry.Work_type_code]
					if !ok {
						line = &resCostLine{workType: resLedgEntry.Work_type_code}
						byWorkType[resLedgEntry.Work_type_code] = line
					}
					line.quantity = line.quantity.Add(resLedgEntry.Quantity)
					line.directCost = line.directCost.Add(resLedgEntry.Quantity.Mul(resLedgEntry.Direct_unit_cost).Round(2))
					line.totalCost = line.totalCost.Add(resLedgEntry.Total_cost)
				}
				if len(byWorkType) == 0 {
					return Skip()
				}
				r.lines = r.lines[:0]
				r.resTotalDirect, r.resTotalCost = types.Decimal{}, types.Decimal{}
				for _, line := range byWorkType {
					r.lines = append(r.lines, *line)
					r.resTotalDirect = r.resTotalDirect.Add(line.directCost)
					r.resTotalCost = r.resTotalCost.Add(line.totalCost)
				}
				sort.Slice(r.lines, func(i, j int) bool { return r.lines[i].workType < r.lines[j].workType })
				r.totalDirect = r.totalDirect.Add(r.resTotalDirect)
				r.totalCost = r.totalCost.Add(r.resTotalCost)
				run.SetValue("res_direct_cost", r.resTotalDirect)
				run.SetValue("res_total_cost", r.resTotalCost)
				run.SetValue("total_direct_cost", r.totalDirect)
				run.SetValue("total_cost", r.totalCost)
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "WorkType",
				Table: IntegerTable,
				OnPreDataItem: Trigger(func(rec *Integer, run *Run) error {
					rec.SetRange("number", 1, len(r.lines))
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *Integer, run *Run) error {
					line := r.lines[rec.Number-1]
					description := run.Text("NO_WORK_TYPE")
					if line.workType != "" {
						workType := gtables.NewWorkType(run)
						description = line.workType.String()
						if workType.Get(line.workType) {
							description = workType.Description.String()
						}
					}
					run.SetValue("work_type_code", line.workType.String())
					run.SetValue("work_type_description", description)
					run.SetValue("quantity", line.quantity)
					run.SetValue("direct_cost", line.directCost)
					run.SetValue("cost", line.totalCost)
					return nil
				}),
			}},
		}},
	}
}

// Report 1105 Resource Statistics
type resourceStatistics struct {
	totals []types.Decimal
}

// resourceStatisticsColumns: usage qty., usage cost, usage price, sales qty., sales price, profit
const resourceStatisticsColumns = 6

func (r *resourceStatistics) Definition() *Definition {
	return &Definition{
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.totals = make([]types.Decimal, resourceStatisticsColumns)
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Resource",
			Table:               gtables.ResourceTableName,
			Key:                 []string{"no"},
			RequestFilterFields: resourceFiltersWith("date_filter", "chargeable_filter", "unit_of_measure_filter"),
			OnPreDataItem:       resourceHead,
			OnAfterGetRecord: Trigger(func(rec *gtables.Resource, run *Run) error {
				rec.CalcFields("usage_qty", "usage_cost", "usage_price", "sales_qty", "sales_cost", "sales_price")
				profit := rec.Sales_price.Sub(rec.Sales_cost)
				columns := []types.Decimal{rec.Usage_qty, rec.Usage_cost, rec.Usage_price, rec.Sales_qty, rec.Sales_price, profit}
				allZero := true
				for _, c := range columns {
					if !c.IsZero() {
						allZero = false
					}
				}
				if allZero {
					return Skip()
				}
				addColumns(r.totals, columns)
				setColumns(run, "col", columns)
				setColumns(run, "total", r.totals)
				run.SetValue("profit_pct", percentOf(profit, rec.Sales_price))
				run.SetValue("total_profit_pct", percentOf(r.totals[5], r.totals[4]))
				return nil
			}),
		}},
	}
}

// Report 1106 Resource Usage
type resourceUsage struct {
	totalCapacity types.Decimal
	totalUsage    types.Decimal
}

func (r *resourceUsage) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "Resource",
			Table:               gtables.ResourceTableName,
			Key:                 []string{"no"},
			RequestFilterFields: resourceFiltersWith("date_filter", "unit_of_measure_filter"),
			OnPreDataItem:       resourceHead,
			OnAfterGetRecord: Trigger(func(rec *gtables.Resource, run *Run) error {
				rec.CalcFields("capacity", "usage_qty")
				if rec.Capacity.IsZero() && rec.Usage_qty.IsZero() {
					return Skip()
				}
				r.totalCapacity = r.totalCapacity.Add(rec.Capacity)
				r.totalUsage = r.totalUsage.Add(rec.Usage_qty)
				run.SetValue("balance", rec.Capacity.Sub(rec.Usage_qty))
				run.SetValue("usage_pct", percentOf(rec.Usage_qty, rec.Capacity))
				run.SetValue("total_capacity", r.totalCapacity)
				run.SetValue("total_usage", r.totalUsage)
				run.SetValue("total_balance", r.totalCapacity.Sub(r.totalUsage))
				run.SetValue("total_usage_pct", percentOf(r.totalUsage, r.totalCapacity))
				return nil
			}),
		}},
	}
}

// Report 1115 Resource - Price List
type resourcePriceList struct {
	projectNo    types.Code
	workTypeCode types.Code
	currencyCode types.Code
}

func (r *resourcePriceList) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options: []Option{
			{Name: "project_no", Type: "text", Relation: &OptionRelation{Table: "Project", Columns: []string{"no", "description"}}},
			{Name: "work_type_code", Type: "text", Relation: &OptionRelation{Table: "Work_Type", Columns: []string{"code", "description"}}},
			{Name: "currency_code", Type: "text", Relation: &OptionRelation{Table: "Currency", Columns: []string{"code", "description"}}},
		},
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			r.projectNo = types.Code(system.UpperCase(run.Option("project_no")))
			r.workTypeCode = types.Code(system.UpperCase(run.Option("work_type_code")))
			r.currencyCode = types.Code(system.UpperCase(run.Option("currency_code")))
			if r.projectNo != "" {
				project := gtables.NewProject(run)
				err := project.GetOrError(r.projectNo)
				if err != nil {
					return err
				}
			}
			if r.workTypeCode != "" {
				workType := gtables.NewWorkType(run)
				err := workType.GetOrError(r.workTypeCode)
				if err != nil {
					return err
				}
			}
			if r.currencyCode != "" {
				currency := gtables.NewCurrency(run)
				err := currency.GetOrError(r.currencyCode)
				if err != nil {
					return err
				}
			}
			run.SetValue("project_no", r.projectNo.String())
			run.SetValue("work_type_code", r.workTypeCode.String())
			run.SetValue("currency_code", r.currencyCode.String())
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "Resource",
			Table:               gtables.ResourceTableName,
			Key:                 []string{"no"},
			RequestFilterFields: resourceFilters,
			OnPreDataItem:       headWithFilters[*gtables.Resource](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.Resource, run *Run) error {
				resPrice := gtables.NewResourcePrice(run)
				resPrice.Init()
				resPrice.Project_no = r.projectNo
				resPrice.Code = rec.No
				resPrice.Work_type_code = r.workTypeCode
				resPrice.Currency_code = r.currencyCode
				err := resprice.FindResPrice(resPrice)
				if err != nil {
					return err
				}
				run.SetValue("unit_price", resPrice.Unit_price)
				run.SetValue("price_currency", resPrice.Currency_code.String())
				run.SetValue("price_from", r.priceFrom(run, resPrice))
				return nil
			}),
		}},
	}
}

// priceFrom: where the price comes from — the resource's own price, its group's, all
// resources' (for the project when it is the project's)
func (r *resourcePriceList) priceFrom(run *Run, resPrice *gtables.ResourcePrice) string {
	var from string
	switch resPrice.Type {
	case gtables.ResourcePrice_Type.GroupResource:
		from = run.Text("PRICE_OF_GROUP", resPrice.Code.String())
	case gtables.ResourcePrice_Type.All:
		from = run.Text("PRICE_OF_ALL")
	default:
		from = run.Text("PRICE_OF_RESOURCE")
	}
	if resPrice.Project_no != "" {
		from = run.Text("PRICE_OF_PROJECT", from, resPrice.Project_no.String())
	}
	return from
}
