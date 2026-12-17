package widgets

import (
	"fyne.io/fyne/v2/lang"

	"github.com/metal3d/xoboard/internal/i18n"
)

func tr(in string, data ...any) string {
	if len(data) == 0 {
		return i18n.T(in)
	}
	if i18n.ForceEnglish {
		return in
	}
	return lang.Localize(in, data...)
}

func trSafe(in string) string { return i18n.TSafe(in) }

func trf(format string, args ...any) string {
	return i18n.Tf(format, args...)
}
