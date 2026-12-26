package checkmgt

import (
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
)

// Each language joins tens and ones its own way: English "TWENTY ONE", Norwegian "TJUEEN",
// Danish "ENOGTYVE" (the ones first)
func TestAmountInWordsJoinsTensAndOnesByLanguage(t *testing.T) {
	cases := []struct {
		language string
		amount   string
		want     string
	}{
		{"en-US", "21", "**** TWENTY ONE AND 0/100 X"},
		{"en-US", "30", "**** THIRTY AND 0/100 X"},
		{"en-US", "1234.56", "**** ONE THOUSAND TWO HUNDRED THIRTY FOUR AND 56/100 X"},
		{"nb-NO", "21", "**** TJUEEN OG 0/100 X"},
		{"nb-NO", "30", "**** TRETTI OG 0/100 X"},
		{"nb-NO", "99", "**** NITTINI OG 0/100 X"},
		{"nb-NO", "121", "**** EN HUNDRE TJUEEN OG 0/100 X"},
		{"nb-NO", "21000", "**** TJUEEN TUSEN OG 0/100 X"},
		{"da-DK", "21", "**** ENOGTYVE OG 0/100 X"},
		{"da-DK", "30", "**** TREDIVE OG 0/100 X"},
		{"da-DK", "99", "**** NIOGHALVFEMS OG 0/100 X"},
		{"da-DK", "121", "**** EN HUNDREDE ENOGTYVE OG 0/100 X"},
		{"da-DK", "35000", "**** FEMOGTREDIVE TUSIND OG 0/100 X"},
		{"da-DK", "15", "**** FEMTEN OG 0/100 X"},
	}
	for _, c := range cases {
		amount, err := types.NewDecimalFromString(c.amount)
		if err != nil {
			t.Fatal(err)
		}
		got, err := FormatNoText(amount, "X", c.language)
		if err != nil {
			t.Fatalf("%s %s: %v", c.language, c.amount, err)
		}
		if got[0] != c.want || got[1] != "" {
			t.Errorf("%s %s = %q, want %q", c.language, c.amount, got, c.want)
		}
	}
}
