package reports_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/resprice"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The resource, fixed asset and VAT register reports print from the demo data; their amounts
// agree with the resource, FA and tax ledgers
func TestResourceFAAndVATReports(t *testing.T) {
	src := itemCompany(t)
	period := "2026-01-01..2026-10-06"
	want := func(id int, printed string, texts ...string) {
		t.Helper()
		for _, text := range texts {
			if !strings.Contains(printed, text) {
				t.Errorf("report %d does not print %q", id, text)
			}
		}
	}

	// a resource used this year
	usage := gtables.NewResLedgerEntry(src)
	usage.SetRange("entry_type", gtables.ResLedgerEntry_Entry_type.Usage)
	usage.SetRange("posting_date", types.NewDate(2026, 1, 1), types.NewDate(2026, 10, 6))
	if !usage.FindLast() {
		t.Fatal("the demo has no resource usage this year")
	}
	resNo := usage.Resource_no.String()
	oneResource := map[string][]ftables.FieldFilter{"Resource": {{Field: "no", Expression: resNo}, {Field: "date_filter", Expression: period}}}
	usage.SetRange("resource_no", usage.Resource_no)
	mustOK(t, usage.CalcSums("quantity", "total_cost"))
	res := gtables.NewResource(src)
	mustOK(t, res.GetOrError(usage.Resource_no))

	// 1104: the resource's usage cost in the period
	want(1104, runItemReport(t, src, 1104, nil, oneResource), res.Name.String(), amountText(usage.Total_cost))

	// 1105: usage and sales as the resource's FlowFields
	mustOK(t, res.SetFlowFilter("date_filter", period))
	res.CalcFields("usage_qty", "usage_cost", "sales_price", "sales_cost", "capacity")
	want(1105, runItemReport(t, src, 1105, nil, oneResource), qtyText(res.Usage_qty), amountText(res.Usage_cost),
		amountText(res.Sales_price), amountText(res.Sales_price.Sub(res.Sales_cost)))
	if !res.Usage_qty.Equal(usage.Quantity) {
		t.Errorf("usage qty %s, entries %s", res.Usage_qty, usage.Quantity)
	}

	// 1106: capacity against usage
	if !res.Capacity.IsZero() || !res.Usage_qty.IsZero() {
		want(1106, runItemReport(t, src, 1106, nil, oneResource), qtyText(res.Usage_qty), qtyText(res.Capacity.Sub(res.Usage_qty)))
	}

	// 1115: the price codeunit 221 finds
	resPrice := gtables.NewResourcePrice(src)
	resPrice.Init()
	resPrice.Code = res.No
	mustOK(t, resprice.FindResPrice(resPrice))
	want(1115, runItemReport(t, src, 1115, nil, map[string][]ftables.FieldFilter{"Resource": {{Field: "no", Expression: resNo}}}),
		res.Name.String(), amountText(resPrice.Unit_price))

	// fixed assets in the FA Setup's default book
	faSetup := gtables.GetFASetup(src)
	book := faSetup.Default_depr_book.String()
	faOptions := map[string]string{"depreciation_book": book, "starting_date": "2000-01-01", "ending_date": "2026-10-06", "include_disposed_assets": "true"}

	// 5608: the acquisition cost of the assets acquired
	var acquired types.Decimal
	faDeprBook := gtables.NewFADepreciationBook(src)
	faDeprBook.SetRange("depreciation_book_code", faSetup.Default_depr_book)
	for found := faDeprBook.FindSet(); found; found = faDeprBook.Next() {
		fa := gtables.NewFixedAsset(src)
		if faDeprBook.Acquisition_date.IsZero() || !fa.Get(faDeprBook.Fa_no) || fa.Inactive {
			continue
		}
		faDeprBook.CalcFields("acquisition_cost")
		acquired = acquired.Add(faDeprBook.Acquisition_cost)
	}
	if acquired.IsZero() {
		t.Fatal("the demo has no fixed assets acquired")
	}
	want(5608, runItemReport(t, src, 5608, faOptions, nil), amountText(acquired))

	// 5609: the FA entries' document numbers
	faLedgEntry := gtables.NewFALedgerEntry(src)
	if !faLedgEntry.FindFirst() {
		t.Fatal("the demo has no FA ledger entries")
	}
	want(5609, runItemReport(t, src, 5609, nil, nil), faLedgEntry.Document_no.String())

	// 5611: a posting group's acquisition cost net change
	faLedgEntry.Reset()
	faLedgEntry.SetRange("depreciation_book_code", faSetup.Default_depr_book)
	faLedgEntry.SetRange("fa_posting_category", gtables.FALedgerEntry_Fa_posting_category.Blank)
	faLedgEntry.SetRange("fa_posting_type", gtables.FALedgerEntry_Fa_posting_type.AcquisitionCost)
	if !faLedgEntry.FindFirst() {
		t.Fatal("the demo has no acquisition cost entries")
	}
	group := faLedgEntry.Fa_posting_group
	faLedgEntry.SetRange("fa_posting_group", group)
	faLedgEntry.SetRange("fa_posting_date", types.NewDate(2000, 1, 1), types.NewDate(2026, 10, 6))
	mustOK(t, faLedgEntry.CalcSums("amount"))
	faPostingGroup := gtables.NewFAPostingGroup(src)
	mustOK(t, faPostingGroup.GetOrError(group))
	delete(faOptions, "include_disposed_assets")
	want(5611, runItemReport(t, src, 5611, faOptions, map[string][]ftables.FieldFilter{"FAPostingGroup": {{Field: "code", Expression: group.String()}}}),
		faPostingGroup.Acquisition_cost_account.String(), amountText(faLedgEntry.Amount))

	// 13: a register's tax entries and their total
	glRegister := gtables.NewGLRegister(src)
	glRegister.SetFilter("from_tax_entry_no", "<>0")
	if !glRegister.FindLast() {
		t.Fatal("the demo has no G/L register with tax entries")
	}
	taxEntry := gtables.NewTaxEntry(src)
	taxEntry.SetRange("entry_no", glRegister.From_tax_entry_no, glRegister.To_tax_entry_no)
	mustOK(t, taxEntry.CalcSums("amount"))
	if !taxEntry.FindFirst() {
		t.Fatal("register without tax entries")
	}
	printed := runItemReport(t, src, 13, nil, map[string][]ftables.FieldFilter{"GLRegister": {{Field: "no", Expression: strconv.Itoa(glRegister.No)}}})
	want(13, printed, taxEntry.Document_no.String(), amountText(taxEntry.Amount))
}
