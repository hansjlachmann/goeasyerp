package i18n

import "testing"

// The languages of the application: German and Swedish can be chosen while their texts are not
// complete; a missing text is shown in English, and every letter case of a code is the language
func TestLanguages(t *testing.T) {
	ts := GetInstance()
	if got := ts.CanonicalLanguage("DE-DE"); got != "de-DE" {
		t.Errorf("CanonicalLanguage(DE-DE) = %q", got)
	}
	if got := ts.CanonicalLanguage("sv-se"); got != "sv-SE" {
		t.Errorf("CanonicalLanguage(sv-se) = %q", got)
	}
	if got := ts.CanonicalLanguage("fr-FR"); got != "en-US" {
		t.Errorf("CanonicalLanguage(fr-FR) = %q, want the default", got)
	}
	for _, code := range []string{"en-US", "nb-NO", "da-DK"} {
		if !LanguageComplete(code) {
			t.Errorf("%s is not complete", code)
		}
	}
	for _, code := range []string{"de-DE", "sv-SE"} {
		if LanguageComplete(code) {
			t.Errorf("%s is complete before its texts are", code)
		}
		_, ok := LookupLanguage(code)
		if !ok {
			t.Errorf("%s is not a language", code)
		}
	}
	if LanguageComplete("fr-FR") {
		t.Error("fr-FR is complete")
	}
	// a text the language does not have yet: English
	if got, want := ts.Translate("tables.customer.caption", "sv-SE"), ts.Translate("tables.customer.caption", "en-US"); got != want {
		t.Errorf("sv-SE text %q, want the English %q", got, want)
	}
	// the supported languages are the application's, in the picker's order
	codes := ts.GetSupportedLanguages()
	if len(codes) != len(languages) || codes[0] != "en-US" {
		t.Errorf("supported languages %v", codes)
	}
	// every language of the application has a translations folder only when it has texts; a
	// complete language has one
	for _, code := range CompleteLanguages() {
		ts.mu.RLock()
		_, ok := ts.translations[code]
		ts.mu.RUnlock()
		if !ok {
			t.Errorf("complete language %s has no texts", code)
		}
	}
}
