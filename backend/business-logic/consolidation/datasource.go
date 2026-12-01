package consolidation

import (
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/i18n"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// UseAcy: the business unit consolidates its company's amounts in that company's additional
// reporting currency (Data Source ACY) instead of its local currency
func UseAcy(busUnit *gtables.BusinessUnit) bool {
	return busUnit.Data_source == gtables.BusinessUnit_Data_source.AdditionalReportingCurrencyACY
}

// Amounts is the debit and credit of a group to consolidate on an account: the additional-currency
// amounts when the unit consolidates them (useAcy) or the account is valued at the historical
// rate, else the local-currency amounts
func (g *Group) Amounts(useAcy bool, method Method) (debit, credit types.Decimal) {
	if useAcy || method == HistoricalRate {
		return g.AcyDebitAmount, g.AcyCreditAmount
	}
	return g.DebitAmount, g.CreditAmount
}

// CheckDataSource checks the business unit's Data Source against the additional reporting
// currency the amounts come in (the subsidiary's, or the one an export file names; blank: none).
// A unit consolidating ACY needs that currency, and it must be the unit's Currency Code — or,
// when the unit has none, this company's local currency (when the General Ledger Setup names it).
func CheckDataSource(src ftables.Source, busUnit *gtables.BusinessUnit, addCurrency types.Code) error {
	if !UseAcy(busUnit) {
		return nil
	}
	lang := fcodeunits.CurrentLanguage()
	ts := i18n.GetInstance()
	if addCurrency == "" {
		return system.Error(ts.Message("CONSOL_NO_ADD_CURRENCY", lang), busUnit.Code, busUnit.Company_name)
	}
	if busUnit.Currency_code != "" {
		if busUnit.Currency_code != addCurrency {
			return system.Error(ts.Message("CONSOL_ADD_CURRENCY_MISMATCH", lang), busUnit.Code, addCurrency, busUnit.Currency_code)
		}
		return nil
	}
	lcyCode := gtables.GetGeneralLedgerSetup(src).Lcy_code
	if lcyCode != "" && lcyCode != addCurrency {
		return system.Error(ts.Message("CONSOL_ADD_CURRENCY_MISMATCH", lang), busUnit.Code, addCurrency, lcyCode)
	}
	return nil
}

// CheckHistoricalRate: an account valued at the historical rate consolidates the subsidiary's
// additional-currency amounts, so a subsidiary without an additional reporting currency
// (addCurrency blank) cannot consolidate one that has entries — it would consolidate 0
func CheckHistoricalRate(busUnit *gtables.BusinessUnit, acc SubsidAccount, group *Group, addCurrency types.Code) error {
	if acc.Method != HistoricalRate || addCurrency != "" {
		return nil
	}
	if group.DebitAmount.IsZero() && group.CreditAmount.IsZero() {
		return nil
	}
	ts := i18n.GetInstance()
	return system.Error(ts.Message("CONSOL_HISTORICAL_NO_ADD_CURRENCY", fcodeunits.CurrentLanguage()), acc.No, busUnit.Code, busUnit.Company_name)
}

// SubsidiaryAddCurrency is the additional reporting currency of the subsidiary's General
// Ledger Setup (blank: none)
func SubsidiaryAddCurrency(src ftables.Source, subsidiary string) types.Code {
	glSetup := gtables.NewGeneralLedgerSetup(src)
	glSetup.ChangeCompany(subsidiary)
	if !glSetup.Get("") {
		return ""
	}
	return glSetup.Additional_reporting_currency
}
