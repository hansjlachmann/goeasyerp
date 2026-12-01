package reports

import (
	"sort"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// More fixed asset reports (Assets & Depreciations → Reports → Fixed Assets):
//   - 5608 Fixed Asset - Acquisition List: the assets of a depreciation book acquired between
//     two dates — acquisition date, location, vendor, acquisition cost — disposed assets only
//     when asked;
//   - 5609 Fixed Asset Document Nos.: the FA ledger entries in document number order, warning
//     where a number is missing in the series and where a number is used on two posting dates;
//   - 5611 FA Posting Group - Net Change: per FA posting group the net change of a book's FA
//     ledger entries between two dates per posting category and type, with the G/L account of
//     the posting group the change is posted to.
const (
	FixedAssetAcquisitionListID = 5608
	FixedAssetDocumentNosID     = 5609
	FAPostingGroupNetChangeID   = 5611
)

func init() {
	Register(FixedAssetAcquisitionListID, "fixed-asset-acquisition-list", func() Report { return &faAcquisitionList{} })
	Register(FixedAssetDocumentNosID, "fixed-asset-document-nos", func() Report { return &faDocumentNos{} })
	Register(FAPostingGroupNetChangeID, "fa-posting-group-net-change", func() Report { return &faPostingGroupNetChange{} })
}

// faPeriodOptions: the depreciation book and the period of a report
func faPeriodOptions() []Option {
	return []Option{
		{Name: "depreciation_book", Type: "text", Required: true, Relation: &OptionRelation{Table: "Depreciation_Book", Columns: []string{"code", "description"}}},
		{Name: "starting_date", Type: "date", Required: true},
		{Name: "ending_date", Type: "date", Required: true},
	}
}

// faPeriodDefaults (OnOpenForm): the FA Setup's default book, the year up to the work date
func faPeriodDefaults(run *Run) error {
	err := defaultDeprBook(run, "depreciation_book")
	if err != nil {
		return err
	}
	workDate := system.WorkDate()
	if run.Option("starting_date") == "" {
		run.SetOption("starting_date", types.NewDate(workDate.Year(), 1, 1).String())
	}
	if run.Option("ending_date") == "" {
		run.SetOption("ending_date", workDate.String())
	}
	return nil
}

// faPeriod: the book and the period from the options, the period in the head
func faPeriod(run *Run) (*gtables.DepreciationBook, types.Date, types.Date, error) {
	deprBook, err := faReportDeprBook(run, "depreciation_book")
	if err != nil {
		return nil, types.Date{}, types.Date{}, err
	}
	startingDate := run.OptionDate("starting_date")
	endingDate := run.OptionDate("ending_date")
	err = faValidateDates(run, startingDate, endingDate)
	if err != nil {
		return nil, types.Date{}, types.Date{}, err
	}
	setPeriodText(run, startingDate.String()+".."+endingDate.String())
	run.SetValue("starting_date", startingDate)
	run.SetValue("ending_date", endingDate)
	return deprBook, startingDate, endingDate, nil
}

// Report 5608 Fixed Asset - Acquisition List
type faAcquisitionList struct {
	deprBookCode   types.Code
	startingDate   types.Date
	endingDate     types.Date
	includeDisposd bool
	total          types.Decimal
}

func (r *faAcquisitionList) Definition() *Definition {
	options := append(faPeriodOptions(), Option{Name: "include_disposed_assets", Type: "bool", Default: "false"})
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        options,
		OnInitReport:   faPeriodDefaults,
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			deprBook, startingDate, endingDate, err := faPeriod(run)
			if err != nil {
				return err
			}
			r.deprBookCode, r.startingDate, r.endingDate = deprBook.Code, startingDate, endingDate
			r.includeDisposd = run.OptionBool("include_disposed_assets")
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "FixedAsset",
			Table:               gtables.FixedAssetTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "fa_class_code", "fa_subclass_code", "fa_location_code", "budgeted_asset"},
			OnPreDataItem:       headWithFilters[*gtables.FixedAsset](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.FixedAsset, run *Run) error {
				if rec.Inactive {
					return Skip()
				}
				faDeprBook := gtables.NewFADepreciationBook(run)
				if !faDeprBook.Get(map[string]interface{}{"fa_no": rec.No, "depreciation_book_code": r.deprBookCode}) {
					return Skip()
				}
				acquisitionDate := faDeprBook.Acquisition_date
				if acquisitionDate.IsZero() || acquisitionDate.Before(r.startingDate) || acquisitionDate.After(r.endingDate) {
					return Skip()
				}
				disposed := !faDeprBook.Disposal_date.IsZero() && !faDeprBook.Disposal_date.After(r.endingDate)
				if disposed && !r.includeDisposd {
					return Skip()
				}
				faDeprBook.CalcFields("acquisition_cost")
				r.total = r.total.Add(faDeprBook.Acquisition_cost)
				run.SetValue("acquisition_date", acquisitionDate)
				run.SetValue("disposal_date", types.Date{})
				if disposed {
					run.SetValue("disposal_date", faDeprBook.Disposal_date)
				}
				run.SetValue("acquisition_cost", faDeprBook.Acquisition_cost)
				run.SetValue("total", r.total)
				return nil
			}),
		}},
	}
}

// Report 5609 Fixed Asset Document Nos.
type faDocumentNos struct {
	lastNo   types.Code
	lastDate types.Date
}

func (r *faDocumentNos) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "FALedgerEntry",
			Table:               gtables.FALedgerEntryTableName,
			Key:                 []string{"document_no", "posting_date"},
			RequestFilterFields: []string{"document_no", "posting_date", "depreciation_book_code", "fa_no"},
			OnPreDataItem:       headWithFilters[*gtables.FALedgerEntry](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.FALedgerEntry, run *Run) error {
				run.SetValue("warning_text", "")
				if r.lastNo != "" {
					switch {
					case rec.Document_no == r.lastNo:
						if !rec.Posting_date.Equal(r.lastDate) {
							run.SetValue("warning_text", run.Text("DOCUMENT_NO_ON_TWO_DATES", rec.Document_no.String()))
						}
					case rec.Document_no.String() != system.IncStr(r.lastNo.String()):
						run.SetValue("warning_text", run.Text("GAP_BETWEEN", r.lastNo.String(), rec.Document_no.String()))
					}
				}
				r.lastNo, r.lastDate = rec.Document_no, rec.Posting_date
				return nil
			}),
		}},
	}
}

// Report 5611 FA Posting Group - Net Change
type faPostingGroupNetChange struct {
	deprBookCode types.Code
	startingDate types.Date
	endingDate   types.Date
	lines        []faNetChangeLine
	group        *gtables.FAPostingGroup
}

// faNetChangeLine: the net change of one posting category and type
type faNetChangeLine struct {
	category  gtables.FALedgerEntryFa_posting_category
	postType  gtables.FALedgerEntryFa_posting_type
	netChange types.Decimal
}

func (r *faPostingGroupNetChange) Definition() *Definition {
	return &Definition{
		OptionsCaption: "OPTIONS",
		Options:        faPeriodOptions(),
		OnInitReport:   faPeriodDefaults,
		OnPreReport: func(run *Run) error {
			setReportHeadValues(run)
			deprBook, startingDate, endingDate, err := faPeriod(run)
			if err != nil {
				return err
			}
			r.deprBookCode, r.startingDate, r.endingDate = deprBook.Code, startingDate, endingDate
			return nil
		},
		DataItems: []*DataItem{{
			Name:                "FAPostingGroup",
			Table:               gtables.FAPostingGroupTableName,
			Key:                 []string{"code"},
			RequestFilterFields: []string{"code"},
			OnPreDataItem:       headWithFilters[*gtables.FAPostingGroup](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.FAPostingGroup, run *Run) error {
				type lineKey struct {
					category gtables.FALedgerEntryFa_posting_category
					postType gtables.FALedgerEntryFa_posting_type
				}
				sums := map[lineKey]types.Decimal{}
				faLedgEntry := gtables.NewFALedgerEntry(run)
				faLedgEntry.SetRange("fa_posting_group", rec.Code)
				faLedgEntry.SetRange("depreciation_book_code", r.deprBookCode)
				faLedgEntry.SetRange("fa_posting_date", r.startingDate, r.endingDate)
				for found := faLedgEntry.FindSetBuffered(); found; found = faLedgEntry.Next() {
					key := lineKey{faLedgEntry.Fa_posting_category, faLedgEntry.Fa_posting_type}
					sums[key] = sums[key].Add(faLedgEntry.Amount)
				}
				r.lines = r.lines[:0]
				for key, amount := range sums {
					if !amount.IsZero() {
						r.lines = append(r.lines, faNetChangeLine{key.category, key.postType, amount})
					}
				}
				if len(r.lines) == 0 {
					return Skip()
				}
				r.group = rec
				sort.Slice(r.lines, func(i, j int) bool {
					if r.lines[i].category != r.lines[j].category {
						return r.lines[i].category < r.lines[j].category
					}
					return r.lines[i].postType < r.lines[j].postType
				})
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "NetChange",
				Table: IntegerTable,
				OnPreDataItem: Trigger(func(rec *Integer, run *Run) error {
					rec.SetRange("number", 1, len(r.lines))
					return nil
				}),
				OnAfterGetRecord: Trigger(func(rec *Integer, run *Run) error {
					line := r.lines[rec.Number-1]
					accountNo := faNetChangeAccount(r.group, line)
					accountName := ""
					if accountNo != "" {
						glAcc := gtables.NewGLAccount(run)
						if glAcc.Get(accountNo) {
							accountName = glAcc.Name.String()
						}
					}
					run.SetValue("posting_type", run.Text(faPostingTypeKey(line.postType)))
					run.SetValue("posting_category", "")
					switch line.category {
					case gtables.FALedgerEntry_Fa_posting_category.Disposal:
						run.SetValue("posting_category", run.Text("DISPOSAL"))
					case gtables.FALedgerEntry_Fa_posting_category.BalDisposal:
						run.SetValue("posting_category", run.Text("BAL_DISPOSAL"))
					}
					run.SetValue("account_no", accountNo.String())
					run.SetValue("account_name", accountName)
					run.SetValue("net_change", line.netChange)
					return nil
				}),
			}},
		}},
	}
}

// faPostingTypeKey: the shared report text of an FA posting type
func faPostingTypeKey(postType gtables.FALedgerEntryFa_posting_type) string {
	switch postType {
	case gtables.FALedgerEntry_Fa_posting_type.Depreciation:
		return "FA_DEPRECIATION"
	case gtables.FALedgerEntry_Fa_posting_type.WriteDown:
		return "FA_WRITE_DOWN"
	case gtables.FALedgerEntry_Fa_posting_type.Appreciation:
		return "FA_APPRECIATION"
	case gtables.FALedgerEntry_Fa_posting_type.Custom1:
		return "FA_CUSTOM_1"
	case gtables.FALedgerEntry_Fa_posting_type.Custom2:
		return "FA_CUSTOM_2"
	case gtables.FALedgerEntry_Fa_posting_type.ProceedsOnDisposal:
		return "FA_PROCEEDS_ON_DISPOSAL"
	case gtables.FALedgerEntry_Fa_posting_type.SalvageValue:
		return "FA_SALVAGE_VALUE"
	case gtables.FALedgerEntry_Fa_posting_type.GainLoss:
		return "FA_GAIN_LOSS"
	case gtables.FALedgerEntry_Fa_posting_type.BookValueOnDisposal:
		return "FA_BOOK_VALUE_ON_DISPOSAL"
	}
	return "FA_ACQUISITION_COST"
}

// faNetChangeAccount: the posting group's G/L account a net change is posted to (codeunit 5602's
// choice by posting type and category); a gain/loss goes to the gains account when it is a gain
// (negative), else to the losses account; salvage value has none
func faNetChangeAccount(group *gtables.FAPostingGroup, line faNetChangeLine) types.Code {
	postType := gtables.FALedgerEntry_Fa_posting_type
	switch line.postType {
	case postType.ProceedsOnDisposal:
		return group.Sales_acc_on_disposal
	case postType.GainLoss:
		if line.netChange.IsNegative() {
			return group.Gains_acc_on_disposal
		}
		return group.Losses_acc_on_disposal
	case postType.BookValueOnDisposal:
		return group.Book_value_acc_on_disposal
	case postType.SalvageValue:
		return ""
	}
	switch line.category {
	case gtables.FALedgerEntry_Fa_posting_category.Disposal:
		return []types.Code{group.Acq_cost_acc_on_disposal, group.Accum_depr_acc_on_disposal, group.Write_down_acc_on_disposal,
			group.Appreciation_acc_on_disposal, group.Custom_1_account_on_disposal, group.Custom_2_account_on_disposal}[line.postType]
	case gtables.FALedgerEntry_Fa_posting_category.BalDisposal:
		return []types.Code{"", "", group.Write_down_bal_acc_on_disp, group.Apprec_bal_acc_on_disp,
			group.Custom_1_bal_acc_on_disposal, group.Custom_2_bal_acc_on_disposal}[line.postType]
	}
	return []types.Code{group.Acquisition_cost_account, group.Accum_depreciation_account, group.Write_down_account,
		group.Appreciation_account, group.Custom_1_account, group.Custom_2_account}[line.postType]
}
