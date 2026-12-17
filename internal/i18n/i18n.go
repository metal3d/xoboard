// Package i18n loads XOboard's translation bundle into Fyne's lang package.
// UI and XO packages call T/Tf/TSafe for user-visible strings.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/lang"
)

//go:embed translations
var translationsFS embed.FS

// ForceEnglish disables translation lookups in unit tests so assertions can
// keep checking the English source strings regardless of the host locale.
var ForceEnglish bool

var bundleKeys = map[string]bool{}

func init() {
	// Fyne's bundled French bundle is missing a few strings used by the
	// widgets: an unselected Select asks for "(Select one)".
	if err := lang.AddTranslationsForLocale([]byte(`{"(Select one)": "(Sélectionner)"}`), fyne.Locale("fr")); err != nil {
		log.Printf("translations: %v", err)
	}
	if err := lang.AddTranslationsFS(translationsFS, "translations"); err != nil {
		log.Printf("translations: %v", err)
	}
	if data, err := translationsFS.ReadFile("translations/fr.json"); err == nil {
		var messages map[string]any
		if json.Unmarshal(data, &messages) == nil {
			for key := range messages {
				bundleKeys[key] = true
			}
		}
	}
}

// T translates a UI string using Fyne's lang bundle. English strings are the
// source keys and fall back to themselves when no translation exists.
func T(in string) string {
	if ForceEnglish {
		return in
	}
	return lang.Localize(in)
}

// Tf translates a format string and substitutes its arguments.
func Tf(format string, args ...any) string {
	return fmt.Sprintf(T(format), args...)
}

// Has reports whether the French catalog has an entry for the key. It is used
// by tests to keep dynamic labels covered.
func Has(key string) bool {
	return bundleKeys[key]
}

// Keys returns every key registered in the French catalog, sorted for stable
// diagnostics in tests.
func Keys() []string {
	keys := make([]string, 0, len(bundleKeys))
	for key := range bundleKeys {
		keys = append(keys, key)
	}
	return keys
}

// TSafe is T for dynamic values (resource labels, column titles, statuses).
// Unknown strings are returned untouched instead of triggering a
// missing-translation error.
func TSafe(in string) string {
	if ForceEnglish || !bundleKeys[in] {
		return in
	}
	return lang.Localize(in)
}
