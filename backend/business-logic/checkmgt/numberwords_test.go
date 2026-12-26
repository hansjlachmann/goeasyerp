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
		{"nb-NO", "121", "**** ETT HUNDRE TJUEEN OG 0/100 X"},
		{"nb-NO", "21000", "**** TJUEEN TUSEN OG 0/100 X"},
		{"da-DK", "21", "**** ENOGTYVE OG 0/100 X"},
		{"da-DK", "30", "**** TREDIVE OG 0/100 X"},
		{"da-DK", "99", "**** NIOGHALVFEMS OG 0/100 X"},
		{"da-DK", "121", "**** ET HUNDREDE ENOGTYVE OG 0/100 X"},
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

// One hundred and one thousand take the language's own form: "ETT HUNDRE", "ET TUSIND";
// more of them the plain words ("TO HUNDRE", "TO TUSIND"); one million and one billion
// are singular ("EN MILLION")
func TestAmountInWordsOneHundredAndOneThousand(t *testing.T) {
	cases := []struct {
		language string
		amount   string
		want     string
	}{
		{"en-US", "100", "**** ONE HUNDRED AND 0/100 X"},
		{"en-US", "1000", "**** ONE THOUSAND AND 0/100 X"},
		{"en-US", "1100", "**** ONE THOUSAND ONE HUNDRED AND 0/100 X"},
		{"nb-NO", "100", "**** ETT HUNDRE OG 0/100 X"},
		{"nb-NO", "1000", "**** ETT TUSEN OG 0/100 X"},
		{"nb-NO", "1100", "**** ETT TUSEN ETT HUNDRE OG 0/100 X"},
		{"nb-NO", "200", "**** TO HUNDRE OG 0/100 X"},
		{"nb-NO", "2000", "**** TO TUSEN OG 0/100 X"},
		{"nb-NO", "100000", "**** ETT HUNDRE TUSEN OG 0/100 X"},
		{"da-DK", "100", "**** ET HUNDREDE OG 0/100 X"},
		{"da-DK", "1000", "**** ET TUSIND OG 0/100 X"},
		{"da-DK", "1121", "**** ET TUSIND ET HUNDREDE ENOGTYVE OG 0/100 X"},
		{"da-DK", "300", "**** TRE HUNDREDE OG 0/100 X"},
		{"da-DK", "11000", "**** ELLEVE TUSIND OG 0/100 X"},
		{"da-DK", "1", "**** EN OG 0/100 X"},
		// one million and one billion in the singular, more in the plural
		{"en-US", "1000000", "**** ONE MILLION AND 0/100 X"},
		{"nb-NO", "1000000", "**** EN MILLION OG 0/100 X"},
		{"nb-NO", "2000000", "**** TO MILLIONER OG 0/100 X"},
		{"nb-NO", "1001000", "**** EN MILLION ETT TUSEN OG 0/100 X"},
		{"nb-NO", "1000000000", "**** EN MILLIARD OG 0/100 X"},
		{"nb-NO", "3000000000", "**** TRE MILLIARDER OG 0/100 X"},
		{"da-DK", "1000000", "**** EN MILLION OG 0/100 X"},
		{"da-DK", "21000000", "**** ENOGTYVE MILLIONER OG 0/100 X"},
		{"da-DK", "1000000000", "**** EN MILLIARD OG 0/100 X"},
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
