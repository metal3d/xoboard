package widgets

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/xo"
)

// ToneColor maps a resource tone to a theme colour.
func ToneColor(tone xo.Tone) color.Color {
	settings := fyne.CurrentApp().Settings()
	th := settings.Theme()
	variant := settings.ThemeVariant()
	switch tone {
	case xo.ToneOK:
		return th.Color(theme.ColorNameSuccess, variant)
	case xo.ToneWarn:
		return th.Color(theme.ColorNameWarning, variant)
	case xo.ToneBad:
		return th.Color(theme.ColorNameError, variant)
	case xo.ToneInfo:
		return th.Color(theme.ColorNamePrimary, variant)
	case xo.ToneMuted:
		return th.Color(theme.ColorNamePlaceHolder, variant)
	default:
		return th.Color(theme.ColorNameForeground, variant)
	}
}

// ImportanceForTone maps a tone to a Fyne label or button importance.
func ImportanceForTone(tone xo.Tone) widget.Importance {
	switch tone {
	case xo.ToneBad:
		return widget.DangerImportance
	case xo.ToneWarn:
		return widget.WarningImportance
	case xo.ToneOK:
		return widget.SuccessImportance
	case xo.ToneMuted:
		return widget.LowImportance
	default:
		return widget.MediumImportance
	}
}

// MutedLabel is the small caption text used for secondary information.
func MutedLabel(text string) *widget.Label {
	label := widget.NewLabel(text)
	label.SizeName = theme.SizeNameCaptionText
	label.Importance = widget.LowImportance
	return label
}

// StatusDot is the coloured bullet used in tables and the status bar.
func StatusDot(tone xo.Tone) *canvas.Text {
	dot := canvas.NewText("●", ToneColor(tone))
	dot.TextSize = 11
	dot.TextStyle = fyne.TextStyle{Monospace: true}
	return dot
}

// MiddleTruncate keeps the beginning and the end of a long name.
func MiddleTruncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit || limit < 8 {
		return text
	}
	keep := limit - 1
	head := keep * 2 / 3
	tail := keep - head
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}
