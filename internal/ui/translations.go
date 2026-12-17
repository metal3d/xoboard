package ui

import (
	"strings"

	"fyne.io/fyne/v2/lang"

	"github.com/metal3d/xoboard/internal/i18n"
)

// tr translates a UI string through the shared catalog.
func tr(in string, data ...any) string {
	if len(data) == 0 {
		return i18n.T(in)
	}
	if i18n.ForceEnglish {
		return in
	}
	return lang.Localize(in, data...)
}

// trSafe translates a dynamic label, falling back silently when it is data.
func trSafe(in string) string { return i18n.TSafe(in) }

// trf translates a format string and substitutes its arguments.
func trf(format string, args ...any) string {
	return i18n.Tf(format, args...)
}

// interfaceLanguageName returns the English name of the system/UI language for
// the assistant system prompt, so the model replies in the operator's language.
func interfaceLanguageName() string {
	raw := strings.ToLower(strings.ReplaceAll(string(lang.SystemLocale()), "_", "-"))
	base := strings.Split(raw, "-")[0]
	names := map[string]string{
		"en": "English", "fr": "French", "de": "German", "es": "Spanish",
		"it": "Italian", "pt": "Portuguese", "nl": "Dutch", "pl": "Polish",
		"cs": "Czech", "sv": "Swedish", "da": "Danish", "fi": "Finnish",
		"nb": "Norwegian", "no": "Norwegian", "ru": "Russian", "uk": "Ukrainian",
		"tr": "Turkish", "el": "Greek", "ro": "Romanian", "hu": "Hungarian",
		"ja": "Japanese", "ko": "Korean", "zh": "Chinese", "ar": "Arabic",
		"he": "Hebrew", "hi": "Hindi",
	}
	if name, ok := names[base]; ok {
		return name
	}
	if base != "" {
		return base
	}
	return "English"
}
