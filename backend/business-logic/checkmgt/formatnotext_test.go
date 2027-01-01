package checkmgt

import (
	"errors"
	"testing"

	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
)

func TestFormatNoTextEnUS(t *testing.T) {
	cases := []struct {
		amount   string
		currency string
		want     [2]string
		wantCode apperrors.ErrorCode
	}{
		{"0", "NOK", [2]string{"**** ZERO AND 0/100 NOK"}, ""},
		{"0.56", "NOK", [2]string{"**** ZERO AND 56/100 NOK"}, ""},
		{"1.00", "", [2]string{"**** ONE AND 0/100"}, ""},
		{"1.005", "NOK", [2]string{"**** ONE AND 1/100 NOK"}, ""},
		{"13", "NOK", [2]string{"**** THIRTEEN AND 0/100 NOK"}, ""},
		{"19", "NOK", [2]string{"**** NINETEEN AND 0/100 NOK"}, ""},
		{"20", "NOK", [2]string{"**** TWENTY AND 0/100 NOK"}, ""},
		{"21.05", "USD", [2]string{"**** TWENTY ONE AND 5/100 USD"}, ""},
		{"99.99", "NOK", [2]string{"**** NINETY NINE AND 99/100 NOK"}, ""},
		{"100", "NOK", [2]string{"**** ONE HUNDRED AND 0/100 NOK"}, ""},
		{"101", "NOK", [2]string{"**** ONE HUNDRED ONE AND 0/100 NOK"}, ""},
		{"999", "NOK", [2]string{"**** NINE HUNDRED NINETY NINE AND 0/100 NOK"}, ""},
		{"1000", "NOK", [2]string{"**** ONE THOUSAND AND 0/100 NOK"}, ""},
		{"1000000", "NOK", [2]string{"**** ONE MILLION AND 0/100 NOK"}, ""},
		{"1234567890", "NOK", [2]string{
			"**** ONE BILLION TWO HUNDRED THIRTY FOUR MILLION FIVE HUNDRED SIXTY SEVEN",
			"THOUSAND EIGHT HUNDRED NINETY AND 0/100 NOK",
		}, ""},
		// A four-character currency fills the second line. A fifth character overflows it.
		{"777777777777.99", "ABCD", [2]string{
			"**** SEVEN HUNDRED SEVENTY SEVEN BILLION SEVEN HUNDRED SEVENTY SEVEN MILLION",
			"SEVEN HUNDRED SEVENTY SEVEN THOUSAND SEVEN HUNDRED SEVENTY SEVEN AND 99/100 ABCD",
		}, ""},
		{"777777777777.99", "ABCDE", [2]string{}, apperrors.ErrCheckAmountTooLong},
	}
	for _, tc := range cases {
		t.Run(tc.amount+"/"+tc.currency, func(t *testing.T) {
			amount, err := types.NewDecimalFromString(tc.amount)
			if err != nil {
				t.Fatal(err)
			}
			got, err := FormatNoText(amount, tc.currency, "en-US")
			if tc.wantCode != "" {
				var appErr *apperrors.AppError
				if !errors.As(err, &appErr) || appErr.Code != tc.wantCode {
					t.Fatalf("FormatNoText returned %v, want %s", err, tc.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("FormatNoText = %q, want %q", got, tc.want)
			}
		})
	}
}
