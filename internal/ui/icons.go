package ui

import (
	"embed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

//go:embed icons/*.svg icons/*.png
var iconFS embed.FS

// xoBadge is the official Xen Orchestra product badge from the Vates brand
// resources. It is the only project mark: window/app icon, sidebar and About
// dialog all use it rather than a separate custom logo.
var xoBadge = fyne.NewStaticResource("xo-badge.png", mustReadIcon("icons/xo-badge.png"))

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
