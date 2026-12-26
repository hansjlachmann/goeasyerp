package format

import (
	"testing"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
)

func TestDecimalInLanguage(t *testing.T) {
	tests := []struct {
		name     string
		amount   string
		places   string
		language string
		want     string
	}{
		{
			name:     "en-US thousands and fixed decimals",
			amount:   "1234567.891",
			places:   "2:2",
			language: "en-US",
			want:     "1,234,567.89",
		},
		{
			name:     "nb-NO space thousands and comma decimal",
			amount:   "1234567.891",
			places:   "2:2",
			language: "nb-NO",
			want:     "1 234 567,89",
		},
		{
			name:     "da-DK dot thousands and comma decimal",
			amount:   "1234567.891",
			places:   "2:2",
			language: "da-DK",
			want:     "1.234.567,89",
		},
		{
			name:     "de-DE dot thousands and comma decimal",
			amount:   "1234567.891",
			places:   "2:2",
			language: "de-DE",
			want:     "1.234.567,89",
		},
		{
			name:     "sv-SE space thousands and comma decimal",
			amount:   "1234567.891",
			places:   "2:2",
			language: "sv-SE",
			want:     "1 234 567,89",
		},
		{
			name:     "blank places defaults to 0:5",
			amount:   "1234.5",
			places:   "",
			language: "en-US",
			want:     "1,234.5",
		},
		{
			name:     "integer padded to min places",
			amount:   "12",
			places:   "2:2",
			language: "en-US",
			want:     "12.00",
		},
		{
			name:     "positive rounds half away from zero",
			amount:   "2.345",
			places:   "0:2",
			language: "en-US",
			want:     "2.35",
		},
		{
			name:     "negative rounds half away from zero",
			amount:   "-2.345",
			places:   "0:2",
			language: "en-US",
			want:     "-2.35",
		},
		{
			name:     "negative rounding to zero has no minus sign",
			amount:   "-0.001",
			places:   "0:2",
			language: "en-US",
			want:     "0",
		},
		{
			name:     "rounding carries into thousands separator",
			amount:   "999.999",
			places:   "0:2",
			language: "en-US",
			want:     "1,000",
		},
		{
			name:     "negative amount in nb-NO with blank places",
			amount:   "-1234.5",
			places:   "",
			language: "nb-NO",
			want:     "-1 234,5",
		},
		{
			name:     "unsupported language falls back to en-US",
			amount:   "1234.5",
			places:   "",
			language: "fr-FR",
			want:     "1,234.5",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DecimalInLanguage(types.MustDecimal(tc.amount), tc.places, tc.language)
			if got != tc.want {
				t.Errorf("DecimalInLanguage(%s, %q, %q) = %q, want %q", tc.amount, tc.places, tc.language, got, tc.want)
			}
		})
	}
}

func TestDateInLanguage(t *testing.T) {
	date := types.NewDate(2026, time.March, 7)

	tests := []struct {
		name     string
		date     types.Date
		language string
		want     string
	}{
		{
			name:     "en-US",
			date:     date,
			language: "en-US",
			want:     "03/07/2026",
		},
		{
			name:     "nb-NO",
			date:     date,
			language: "nb-NO",
			want:     "07.03.2026",
		},
		{
			name:     "da-DK",
			date:     date,
			language: "da-DK",
			want:     "07.03.2026",
		},
		{
			name:     "de-DE",
			date:     date,
			language: "de-DE",
			want:     "07.03.2026",
		},
		{
			name:     "sv-SE",
			date:     date,
			language: "sv-SE",
			want:     "2026-03-07",
		},
		{
			name:     "fr-FR falls back to en-US",
			date:     date,
			language: "fr-FR",
			want:     "03/07/2026",
		},
		{
			name:     "blank date in en-US",
			date:     types.Date{},
			language: "en-US",
			want:     "",
		},
		{
			name:     "blank date in nb-NO",
			date:     types.Date{},
			language: "nb-NO",
			want:     "",
		},
		{
			name:     "blank date in da-DK",
			date:     types.Date{},
			language: "da-DK",
			want:     "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DateInLanguage(tc.date, tc.language)
			if got != tc.want {
				t.Errorf("DateInLanguage(%v, %q) = %q, want %q", tc.date, tc.language, got, tc.want)
			}
		})
	}
}
