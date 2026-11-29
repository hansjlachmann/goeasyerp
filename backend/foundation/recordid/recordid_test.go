package recordid_test

import (
	"strings"
	"testing"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// The RecordID of records with every kind of key field: the canonical text, and Parse gives
// the same values back
func TestFormatAndParse(t *testing.T) {
	vendor := &gtables.Vendor{No: types.NewCode(" v10000 ")}
	invoice := &gtables.PurchaseHeader{Document_type: 2, No: types.NewCode("1023")}
	period := &gtables.AccountingPeriod{Starting_date: types.NewDate(2026, time.March, 1)}
	closing := &gtables.AccountingPeriod{Starting_date: types.NewDate(2026, time.December, 31).Closing()}
	disc := &gtables.CustInvoiceDisc{Code: types.NewCode("GOLD"), Minimum_amount: types.MustDecimal("1500.50")}
	total := &gtables.ProjectJournalQuantity{Is_total: true, Unit_of_measure_code: "HOUR", Line_type: 1, Work_type_code: "a|b:c%d"}
	lang := &gtables.Language{Code: "NB-NO"}

	cases := []struct {
		rec  recordid.Described
		want string
	}{
		{vendor, "23:V10000"},
		{invoice, "38:2|1023"},
		{period, "50:2026-03-01"},
		{closing, "50:C2026-12-31"},
		{disc, "19:GOLD|1500.5|"},
		{total, "278:1|HOUR|1|A%7CB%3AC%25D"},
		{lang, "8:NB-NO"},
	}
	for _, c := range cases {
		id, err := recordid.Format(c.rec)
		if err != nil {
			t.Fatalf("%T: %v", c.rec, err)
		}
		if id.String() != c.want {
			t.Errorf("%T: %q, want %q", c.rec, id.String(), c.want)
		}
		parsed, err := recordid.Parse(id.String())
		if err != nil {
			t.Fatalf("parse %q: %v", id.String(), err)
		}
		if !parsed.Equal(id) || parsed.TableID() != c.rec.GetTableID() || parsed.String() != c.want {
			t.Errorf("round trip of %q: %q", c.want, parsed.String())
		}
	}
	values, _ := recordid.Parse("278:1|HOUR|1|A%7CB%3AC%25D")
	if got := values.KeyValues(); len(got) != 4 || got[3] != "A|B:C%D" {
		t.Errorf("key values: %q", got)
	}
}

// The same record gives the same text whatever the form its values came in (a code typed in
// lower case, a decimal with trailing zeros); different records never the same text
func TestCanonical(t *testing.T) {
	a, _ := recordid.Format(&gtables.CustInvoiceDisc{Code: "gold ", Minimum_amount: types.MustDecimal("1500.500")})
	b, _ := recordid.Format(&gtables.CustInvoiceDisc{Code: "GOLD", Minimum_amount: types.MustDecimal("1500.5")})
	if a.String() != b.String() {
		t.Errorf("the same record: %q and %q", a, b)
	}
	seen := map[string]string{}
	for _, key := range []struct{ code, amount string }{
		{"A", "1"}, {"A", "10"}, {"A|1", "0"}, {"A", "1.5"}, {"A1", "0"}, {"A:1", "0"}, {"A%", "1"}, {"A%7C", "1"}, {"", "0"}, {"A", "-1"},
	} {
		id, err := recordid.Format(&gtables.CustInvoiceDisc{Code: types.NewCode(key.code), Minimum_amount: types.MustDecimal(key.amount)})
		if err != nil {
			t.Fatal(err)
		}
		name := key.code + " / " + key.amount
		if other, ok := seen[id.String()]; ok {
			t.Errorf("%s and %s give the same text %q", name, other, id)
		}
		seen[id.String()] = name
		parsed, err := recordid.Parse(id.String())
		if err != nil || parsed.KeyValues()[0] != strings.ToUpper(key.code) {
			t.Errorf("%s: parsed %q, %v", name, parsed.KeyValues(), err)
		}
	}
	// whole numbers without leading zeros, booleans 0/1, date-times in UTC to the second
	for _, c := range []struct {
		kind  tables.Kind
		value any
		want  string
	}{
		{tables.KindInt, 7, "7"},
		{tables.KindInt, -12, "-12"},
		{tables.KindBool, false, "0"},
		{tables.KindDateTime, types.NewDateTimeFromTime(time.Date(2026, 11, 29, 10, 0, 0, 999, time.FixedZone("x", 3600))), "2026-11-29T09:00:00Z"},
		{tables.KindDate, types.Date{}, ""},
	} {
		got, err := recordid.Canonical(c.kind, c.value)
		if err != nil || got != c.want {
			t.Errorf("%v: %q %v, want %q", c.value, got, err, c.want)
		}
	}
	if _, err := recordid.Canonical(tables.KindCode, 5); err == nil {
		t.Error("an int as a code accepted")
	}
	if _, err := recordid.Canonical(tables.KindBlob, []byte("x")); err == nil {
		t.Error("a blob key accepted")
	}
}

// Parse refuses what no record gives
func TestParseRefuses(t *testing.T) {
	for _, bad := range []string{"38", "x:1", "038:1", "-1:1", "0:1", "38:A:B", "38:A%", "38:A%2", "38:A%41", "38:A%7c"} {
		if _, err := recordid.Parse(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	blank, err := recordid.Parse("")
	if err != nil || !blank.IsZero() || blank.String() != "" {
		t.Errorf("blank: %v %v", blank, err)
	}
	if !(recordid.RecordID{}).IsZero() || recordid.New(23, "V1").IsZero() {
		t.Error("IsZero")
	}
}

// Display names the table and the options by their captions
func TestDisplay(t *testing.T) {
	id, _ := recordid.Format(&gtables.PurchaseHeader{Document_type: 2, No: "1023"})
	if got := id.Display("en-US"); got != "Purchase Header: Invoice, 1023" {
		t.Errorf("en-US: %q", got)
	}
	if got := id.Display("nb-NO"); !strings.HasSuffix(got, ", 1023") || got == "Purchase Header: Invoice, 1023" {
		t.Errorf("nb-NO: %q", got)
	}
}
