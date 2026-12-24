package company

import (
	"errors"
	"strings"
	"testing"

	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
)

func TestNormalizeName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr apperrors.ErrorCode
	}{
		{name: "plain", input: "main", want: "main"},
		{name: "upper case and spaces trimmed", input: "  Main ", want: "main"},
		{name: "underscore and digits", input: "demo_01", want: "demo_01"},
		{name: "hyphen", input: "a-b", want: "a-b"},
		{name: "two characters allowed", input: "ab", want: "ab"},
		{name: "fifty characters allowed", input: strings.Repeat("a", 50), want: strings.Repeat("a", 50)},
		{name: "one character refused", input: "a", wantErr: apperrors.ErrCompanyNameLength},
		{name: "fifty one characters refused", input: strings.Repeat("a", 51), wantErr: apperrors.ErrCompanyNameLength},
		{name: "empty refused", input: "", wantErr: apperrors.ErrCompanyNameLength},
		{name: "blank refused", input: "   ", wantErr: apperrors.ErrCompanyNameLength},
		{name: "space inside refused", input: "my company", wantErr: apperrors.ErrCompanyInvalidName},
		{name: "dollar refused", input: "main$test", wantErr: apperrors.ErrCompanyInvalidName},
		{name: "dot refused", input: "main.test", wantErr: apperrors.ErrCompanyInvalidName},
		{name: "slash refused", input: "main/test", wantErr: apperrors.ErrCompanyInvalidName},
		{name: "quote refused", input: "main'test", wantErr: apperrors.ErrCompanyInvalidName},
		{name: "ae refused", input: "mæin", wantErr: apperrors.ErrCompanyInvalidName},
		{name: "o slash refused", input: "møin", wantErr: apperrors.ErrCompanyInvalidName},
		{name: "a ring refused", input: "måin", wantErr: apperrors.ErrCompanyInvalidName},
		{name: "e acute refused", input: "méin", wantErr: apperrors.ErrCompanyInvalidName},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeName(tt.input)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("NormalizeName(%q) = %q, want error %s", tt.input, got, tt.wantErr)
				}
				var appErr *apperrors.AppError
				if !errors.As(err, &appErr) {
					t.Fatalf("NormalizeName(%q) error %v is not an *AppError", tt.input, err)
				}
				if appErr.Code != tt.wantErr {
					t.Fatalf("NormalizeName(%q) error code = %s, want %s", tt.input, appErr.Code, tt.wantErr)
				}
				if got != "" {
					t.Fatalf("NormalizeName(%q) = %q, want empty string on error", tt.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeName(%q) returned error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("NormalizeName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
