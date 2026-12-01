package reports

import (
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Report 13 VAT Register (General Ledger → Reports): per G/L register in the filters the tax
// entries it wrote (its tax entry range) — posting date, document, type, customer/vendor, tax
// posting groups, base and amount — with the register's totals and the totals of all; registers
// without tax entries are left out.
const VATRegisterID = 13

func init() {
	Register(VATRegisterID, "vat-register", func() Report { return &vatRegister{} })
}

type vatRegister struct {
	register    *gtables.GLRegister
	totalBase   types.Decimal
	totalAmount types.Decimal
}

func (r *vatRegister) Definition() *Definition {
	return &Definition{
		OnPreReport: reportHead,
		DataItems: []*DataItem{{
			Name:                "GLRegister",
			Table:               gtables.GLRegisterTableName,
			Key:                 []string{"no"},
			RequestFilterFields: []string{"no", "creation_date", "source_code", "journal_batch_name"},
			OnPreDataItem:       headWithFilters[*gtables.GLRegister](nil),
			OnAfterGetRecord: Trigger(func(rec *gtables.GLRegister, run *Run) error {
				if rec.From_tax_entry_no == 0 || rec.To_tax_entry_no < rec.From_tax_entry_no {
					return Skip()
				}
				taxEntry := gtables.NewTaxEntry(run)
				taxEntry.SetRange("entry_no", rec.From_tax_entry_no, rec.To_tax_entry_no)
				err := taxEntry.CalcSums("base", "amount")
				if err != nil {
					return err
				}
				r.register = rec
				r.totalBase = r.totalBase.Add(taxEntry.Base)
				r.totalAmount = r.totalAmount.Add(taxEntry.Amount)
				run.SetValue("register_base", taxEntry.Base)
				run.SetValue("register_amount", taxEntry.Amount)
				run.SetValue("total_base", r.totalBase)
				run.SetValue("total_amount", r.totalAmount)
				return nil
			}),
			DataItems: []*DataItem{{
				Name:  "TaxEntry",
				Table: gtables.TaxEntryTableName,
				Key:   []string{"entry_no"},
				OnPreDataItem: Trigger(func(rec *gtables.TaxEntry, run *Run) error {
					rec.SetRange("entry_no", r.register.From_tax_entry_no, r.register.To_tax_entry_no)
					return nil
				}),
			}},
		}},
	}
}
