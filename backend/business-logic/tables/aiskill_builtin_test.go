package tables

import (
	"testing"

	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The built-in skills tell the model table and field names and option numbers: they must be
// the real ones (a renamed field would leave the agent calling the API with names it refuses)
func TestBuiltInSkillNamesExist(t *testing.T) {
	used := map[string][]string{
		"Customer":             {"e_mail", "name", "search_name", "blocked"},
		"Ship_to_Address":      {"customer_no", "code"},
		"Item":                 {"no", "description", "search_description"},
		"Item_Unit_of_Measure": {"item_no", "code"},
		"Sales_Header":         {"document_type", "no", "sell_to_customer_no", "external_document_no", "shipment_date", "your_reference", "ship_to_code", "amount", "amount_including_tax"},
		"Sales_Line":           {"document_type", "document_no", "line_no", "type", "no", "quantity", "unit_price", "unit_of_measure_code", "description"},
		"Sales_Invoice_Line":   {"sell_to_customer_no", "type", "no"},
		"Vendor":               {"vat_registration_no", "e_mail", "name", "blocked"},
		"Purchase_Header":      {"document_type", "no", "buy_from_vendor_no", "vendor_invoice_no", "document_date", "posting_date", "due_date", "currency_code", "amount", "amount_including_tax"},
		"Purchase_Line":        {"document_type", "document_no", "line_no", "type", "no", "quantity", "direct_unit_cost"},
		"Purch_Rcpt_Line":      {"document_no", "line_no", "pay_to_vendor_no", "qty_rcd_not_invoiced"},
		"Purch_Inv_Header":     {"buy_from_vendor_no", "vendor_invoice_no"},
		"Purch_Inv_Line":       {"buy_from_vendor_no", "type", "no", "description"},
		"Item_Vendor":          {"vendor_no", "vendor_item_no", "item_no"},
	}
	for _, skill := range aiBuiltInSkills {
		for _, table := range append(append([]string{}, skill.ReadTables...), skill.WriteTables...) {
			_, ok := gtables.GetTableFactory(table)
			if !ok {
				t.Errorf("skill %s: no table %s", skill.Code, table)
			}
		}
	}
	for table, fields := range used {
		factory, ok := gtables.GetTableFactory(table)
		if !ok {
			t.Errorf("no table %s", table)
			continue
		}
		rec, ok := factory().(interface{ FieldNo(string) int })
		if !ok {
			t.Fatalf("%s has no FieldNo", table)
		}
		for _, field := range fields {
			if rec.FieldNo(field) == 0 {
				t.Errorf("%s has no field %s", table, field)
			}
		}
	}
	options := []struct {
		name      string
		got, want int
	}{
		{"Sales_Header document_type Order", int(gtables.SalesHeader_Document_type.Order), 1},
		{"Sales_Line type Item", int(gtables.SalesLine_Type.Item), 2},
		{"Purchase_Header document_type Invoice", int(gtables.PurchaseHeader_Document_type.Invoice), 2},
		{"Purchase_Line type G/L Account", int(gtables.PurchaseLine_Type.GLAccount), 1},
		{"Purchase_Line type Item", int(gtables.PurchaseLine_Type.Item), 2},
	}
	for _, option := range options {
		if option.got != option.want {
			t.Errorf("%s is %d, the skill says %d", option.name, option.got, option.want)
		}
	}
}
