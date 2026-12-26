package i18n

import "strings"

// Language is a language of the application: its code (the folder of its texts,
// translations/<code>), the name it has in the language picker, and whether its texts are
// complete. A language whose texts are not complete yet can be chosen; a text it does not
// have yet is shown in the default language (English). The checks that every text exists in
// every language — and that an app brings its texts in every language — cover the complete
// languages only.
type Language struct {
	Code     string
	Name     string
	Complete bool
}

// languages: every language of the application, in the order of the language picker. A new
// language is added here (not complete), then its texts; it becomes complete when all its
// texts are there.
var languages = []Language{
	{Code: "en-US", Name: "English (US)", Complete: true},
	{Code: "da-DK", Name: "Dansk", Complete: true},
	{Code: "nb-NO", Name: "Norsk (Bokmål)", Complete: true},
	{Code: "de-DE", Name: "Deutsch (beta)", Complete: false},
	{Code: "sv-SE", Name: "Svenska (beta)", Complete: false},
}

// Languages returns the languages of the application, in the order of the language picker
func Languages() []Language {
	return append([]Language(nil), languages...)
}

// LanguageCodes returns the codes of every language of the application
func LanguageCodes() []string {
	codes := make([]string, 0, len(languages))
	for _, l := range languages {
		codes = append(codes, l.Code)
	}
	return codes
}

// CompleteLanguages returns the codes of the languages whose texts are complete: every text
// must exist in each of them
func CompleteLanguages() []string {
	var codes []string
	for _, l := range languages {
		if l.Complete {
			codes = append(codes, l.Code)
		}
	}
	return codes
}

// LookupLanguage returns the language with the code in any letter case ("DE-DE" → de-DE)
func LookupLanguage(code string) (Language, bool) {
	for _, l := range languages {
		if strings.EqualFold(l.Code, code) {
			return l, true
		}
	}
	return Language{}, false
}

// LanguageComplete reports whether the language's texts are complete (false for a language the
// application does not have)
func LanguageComplete(code string) bool {
	l, ok := LookupLanguage(code)
	return ok && l.Complete
}
