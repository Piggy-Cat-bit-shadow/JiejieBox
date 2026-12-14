package locale

import (
	"reflect"
	"testing"
)

func TestLocaleRegistry(t *testing.T) {
	const expectedLocaleCount = 52
	if len(locales) != expectedLocaleCount {
		t.Fatalf("locale count = %d, want %d", len(locales), expectedLocaleCount)
	}
	if locales[0] != defaultLocale {
		t.Fatal("first locale is not the default locale")
	}
	seen := make(map[string]bool, len(locales))
	for _, selectedLocale := range locales {
		if selectedLocale == nil {
			t.Fatal("nil locale entry")
		}
		if selectedLocale.Locale == "" {
			t.Fatal("empty locale identifier")
		}
		if seen[selectedLocale.Locale] {
			t.Fatalf("duplicate locale %q", selectedLocale.Locale)
		}
		seen[selectedLocale.Locale] = true
		value := reflect.ValueOf(*selectedLocale)
		valueType := value.Type()
		for i := 0; i < value.NumField(); i++ {
			if value.Field(i).Kind() != reflect.String {
				t.Fatalf("locale %q field %s is not a string", selectedLocale.Locale, valueType.Field(i).Name)
			}
			if value.Field(i).String() == "" {
				t.Errorf("locale %q field %s is empty", selectedLocale.Locale, valueType.Field(i).Name)
			}
		}
		matched, loaded := selectLocale(selectedLocale.Locale)
		if !loaded || matched != selectedLocale {
			t.Errorf("selectLocale(%q) = %v, %v; want its registered locale", selectedLocale.Locale, matched, loaded)
		}
	}
}

func TestSelectLocale(t *testing.T) {
	testCases := []struct {
		localeID string
		expected string
		loaded   bool
	}{
		{"en", "en", true},
		{"en-US", "en", true},
		{"zh", "zh-Hans", true},
		{"zh-CN", "zh-Hans", true},
		{"zh-SG", "zh-Hans", true},
		{"zh-TW", "zh-Hant", true},
		{"zh-HK", "zh-HK", true},
		{"zh-MO", "zh-HK", true},
		{"zh-Hans", "zh-Hans", true},
		{"zh-Hant", "zh-Hant", true},
		{"zh-CHS", "zh-Hans", true},
		{"zh-CHT", "zh-Hant", true},
		{"cmn", "zh-Hans", true},
		{"cmn-TW", "zh-Hant", true},
		{"yue", "zh-HK", true},
		{"yue-Hans", "zh-Hans", true},
		{"yue-Hant", "zh-HK", true},
		{"fa", "fa", true},
		{"ru", "ru", true},
		{"de", "de", true},
		{"fr-CA", "fr-CA", true},
		{"es-419", "es-419", true},
		{"pt-BR", "pt-BR", true},
		{"pt-PT", "pt-PT", true},
		{"nb", "nb", true},
		{"no", "nb", true},
		{"sw", "en", true},
		{"C", "en", true},
		{"POSIX", "en", true},
		{"zh-CN,en;q=0.8", "zh-Hans", true},
		{"", "", false},
	}
	for _, testCase := range testCases {
		selectedLocale, loaded := selectLocale(testCase.localeID)
		if loaded != testCase.loaded {
			t.Errorf("selectLocale(%q) loaded = %v, want %v", testCase.localeID, loaded, testCase.loaded)
			continue
		}
		if !loaded {
			if selectedLocale != nil {
				t.Errorf("selectLocale(%q) = %v, want nil", testCase.localeID, selectedLocale)
			}
			continue
		}
		if selectedLocale == nil {
			t.Errorf("selectLocale(%q) = nil, want %q", testCase.localeID, testCase.expected)
			continue
		}
		if selectedLocale.Locale != testCase.expected {
			t.Errorf("selectLocale(%q) = %q, want %q", testCase.localeID, selectedLocale.Locale, testCase.expected)
		}
	}
}
