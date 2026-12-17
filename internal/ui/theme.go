package ui

import (
	"image/color"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

// NewTheme returns the XOboard theme. It follows the desktop light/dark
// preference and uses the Vates palette for surfaces and accents.
func NewTheme() fyne.Theme {
	return xoTheme{Theme: theme.DefaultTheme()}
}

type xoTheme struct {
	fyne.Theme
}

func (t xoTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	if value, ok := xoPalette(variant)[name]; ok {
		return value
	}
	return t.Theme.Color(name, variant)
}

func xoPalette(variant fyne.ThemeVariant) map[fyne.ThemeColorName]color.Color {
	if variant == theme.VariantLight {
		return map[fyne.ThemeColorName]color.Color{
			theme.ColorNameBackground:                hex("#F7F5EA"),
			theme.ColorNameForeground:                hex("#1A1B38"),
			theme.ColorNameButton:                    hex("#ECE8D6"),
			theme.ColorNameDisabled:                  hex("#8C897A"),
			theme.ColorNameDisabledButton:            hex("#E3DFC9"),
			theme.ColorNameError:                     hex("#BE1621"),
			theme.ColorNameForegroundOnError:         hex("#FFFFFF"),
			theme.ColorNameForegroundOnSuccess:       hex("#FFFFFF"),
			theme.ColorNameForegroundOnWarning:       hex("#1A1B38"),
			theme.ColorNameHover:                     hex("#E9E5D4"),
			theme.ColorNameHeaderBackground:          hex("#FFFDF0"),
			theme.ColorNameHyperlink:                 hex("#1A5FB4"),
			theme.ColorNameInputBackground:           hex("#FFFFFF"),
			theme.ColorNameInputBorder:               hex("#D8D3BE"),
			theme.ColorNameMenuBackground:            hex("#FFFDF0"),
			theme.ColorNameOverlayBackground:         hex("#FFFDF0"),
			theme.ColorNamePlaceHolder:               hex("#8A8778"),
			theme.ColorNamePressed:                   hex("#DED9C5"),
			theme.ColorNamePrimary:                   hex("#5B4DE0"),
			theme.ColorNameScrollBar:                 hex("#B9B3A0"),
			theme.ColorNameScrollBarBackground:       hex("#EFECD9"),
			theme.ColorNameSeparator:                 hex("#DDD8C4"),
			theme.ColorNameShadow:                    alpha("#000000", 0x40),
			theme.ColorNameSuccess:                   hex("#2CA878"),
			theme.ColorNameWarning:                   hex("#D96A0B"),
			theme.ColorNameInnerWindowBorder:         hex("#DDD8C4"),
			theme.ColorNameInnerWindowBorderInactive: hex("#E9E5D4"),
			widgets.ColorNameCard:                    hex("#FFFFFF"),
			widgets.ColorNameSidebar:                 hex("#F1EEDC"),
			widgets.ColorNameSidebarSelection:        hex("#E3DFC9"),
		}
	}
	return map[fyne.ThemeColorName]color.Color{
		theme.ColorNameBackground:                hex("#151724"),
		theme.ColorNameForeground:                hex("#E9EBF4"),
		theme.ColorNameButton:                    hex("#252A42"),
		theme.ColorNameDisabled:                  hex("#6B7086"),
		theme.ColorNameDisabledButton:            hex("#1D2133"),
		theme.ColorNameError:                     hex("#E05A63"),
		theme.ColorNameForegroundOnError:         hex("#FFFFFF"),
		theme.ColorNameForegroundOnSuccess:       hex("#0D1F18"),
		theme.ColorNameForegroundOnWarning:       hex("#1A1B38"),
		theme.ColorNameHover:                     hex("#2A304B"),
		theme.ColorNameHeaderBackground:          hex("#11131F"),
		theme.ColorNameHyperlink:                 hex("#8FD8EA"),
		theme.ColorNameInputBackground:           hex("#1E2236"),
		theme.ColorNameInputBorder:               hex("#343A57"),
		theme.ColorNameMenuBackground:            hex("#1B1F30"),
		theme.ColorNameOverlayBackground:         hex("#1B1F30"),
		theme.ColorNamePlaceHolder:               hex("#7E849C"),
		theme.ColorNamePressed:                   hex("#323A5C"),
		theme.ColorNamePrimary:                   hex("#8F84FF"),
		theme.ColorNameScrollBar:                 hex("#4A5170"),
		theme.ColorNameScrollBarBackground:       hex("#1A1D2B"),
		theme.ColorNameSeparator:                 hex("#2B3048"),
		theme.ColorNameShadow:                    alpha("#000000", 0x80),
		theme.ColorNameSuccess:                   hex("#2CA878"),
		theme.ColorNameWarning:                   hex("#F08019"),
		theme.ColorNameInnerWindowBorder:         hex("#2B3048"),
		theme.ColorNameInnerWindowBorderInactive: hex("#23273A"),
		widgets.ColorNameCard:                    hex("#1D2133"),
		widgets.ColorNameSidebar:                 hex("#12141F"),
		widgets.ColorNameSidebarSelection:        hex("#2A3150"),
	}
}

// ToneColor maps a resource tone to a theme colour.
func ToneColor(tone xo.Tone) color.Color {
	return widgets.ToneColor(tone)
}

func hex(value string) color.NRGBA {
	value = strings.TrimPrefix(value, "#")
	if len(value) != 6 {
		return color.NRGBA{A: 0xFF}
	}
	r, _ := strconv.ParseUint(value[0:2], 16, 8)
	g, _ := strconv.ParseUint(value[2:4], 16, 8)
	b, _ := strconv.ParseUint(value[4:6], 16, 8)
	return color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 0xFF}
}

func alpha(value string, a uint8) color.NRGBA {
	c := hex(value)
	c.A = a
	return c
}
