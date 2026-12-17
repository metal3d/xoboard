package ui

import (
	"embed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

//go:embed icons/*.svg icons/*.png
var iconFS embed.FS

// xoAppIcon is the square application icon derived from the official Xen
// Orchestra badge. It is used for the window/app icon and the per-user
// desktop entry and installer.
var xoAppIconData = mustReadIcon("icons/xo-app-icon.png")
var xoAppIcon = fyne.NewStaticResource("xo-app-icon.png", xoAppIconData)

func mustReadIcon(name string) []byte {
	data, err := iconFS.ReadFile(name)
	if err != nil {
		return nil
	}
	return data
}

func customIcon(name string) fyne.Resource {
	data, err := iconFS.ReadFile("icons/" + name + ".svg")
	if err != nil {
		return theme.DocumentIcon()
	}
	return theme.NewThemedResource(&fyne.StaticResource{
		StaticName:    name + ".svg",
		StaticContent: data,
	})
}

var (
	iconVM        = customIcon("vm")
	iconHost      = customIcon("host")
	iconPool      = customIcon("pool")
	iconNetwork   = customIcon("network")
	iconAssistant = customIcon("assistant")
)
