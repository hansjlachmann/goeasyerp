package i18n

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Every translation file must be valid YAML: the loader only logs a warning for a file it
// cannot parse, and then every key of that file shows as its raw name in the UI.
func TestTranslationFilesAreValidYAML(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "translations", "*", "*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no translation files found (%v)", err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]interface{}
		if err := yaml.Unmarshal(raw, &v); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

// Load each file separately so a key in another file cannot hide a missing text.
func TestCompleteLanguagesHaveAllEnglishTexts(t *testing.T) {
	load := func(lang, file string) map[string]string {
		t.Helper()
		texts := make(map[string]string)
		ts := TranslationService{translations: map[string]map[string]string{lang: texts}}
		path := filepath.Join("..", "..", "..", "translations", lang, file)
		if err := ts.loadFile(lang, path); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return texts
	}

	for _, file := range []string{"messages.yaml", "errors.yaml", "common.yaml"} {
		keys := slices.Sorted(maps.Keys(load("en-US", file)))
		for _, lang := range CompleteLanguages() {
			if lang == "en-US" {
				continue
			}
			texts := load(lang, file)
			for _, key := range keys {
				if _, ok := texts[key]; !ok {
					t.Errorf("%s/%s: missing %s", lang, file, key)
				}
			}
		}
	}
}

// Every translations folder is a language of the application (Languages), and its texts are
// texts English has — a translated key that English lacks is a typo nobody would see — with
// the same placeholders (%1, %2 …): a text missing one drops a value from the message
func TestTranslationsMatchEnglish(t *testing.T) {
	ts := GetInstance()
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	english := ts.translations[ts.defaultLang]
	placeholder := regexp.MustCompile(`%[0-9]`)
	for lang, texts := range ts.translations {
		_, ok := LookupLanguage(lang)
		if !ok {
			t.Errorf("translations/%s is not a language of the application (i18n.Languages)", lang)
			continue
		}
		if lang == ts.defaultLang {
			continue
		}
		for key, text := range texts {
			en, ok := english[key]
			if !ok {
				t.Errorf("%s: %s is not an English text", lang, key)
				continue
			}
			want := placeholder.FindAllString(en, -1)
			got := placeholder.FindAllString(text, -1)
			sort.Strings(want)
			sort.Strings(got)
			if strings.Join(want, ",") != strings.Join(got, ",") {
				t.Errorf("%s: %s has placeholders %v, English %v", lang, key, got, want)
			}
		}
	}
}
