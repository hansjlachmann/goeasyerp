package codeunits

import (
	"strings"
	"testing"
)

// An uploaded file keeps the name of the file only: no path, no control characters, not too long
func TestUploadFileName(t *testing.T) {
	for in, want := range map[string]string{
		"prices.csv":               "prices.csv",
		`C:\Users\hans\prices.csv`: "prices.csv",
		"../../etc/passwd":         "passwd",
		"pri\x00ces\n.csv":         "prices.csv",
		"":                         "upload",
		"..":                       "upload",
		"/":                        "upload",
		"  Prisfil Æøå 2026.CSV  ": "Prisfil Æøå 2026.CSV",
		strings.Repeat("a", 300):   strings.Repeat("a", 200),
	} {
		if got := UploadFileName(in); got != want {
			t.Errorf("UploadFileName(%q) = %q, want %q", in, got, want)
		}
	}
}
