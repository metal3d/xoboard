package main

import (
	_ "embed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/metal3d/xoboard/internal/appmeta"
)

// The metadata is embedded so release binaries built with plain `go build`
// still report their real application identity from any working directory.
//
//go:embed FyneApp.toml
var fyneAppMetadata []byte

func init() {
	meta, err := appmeta.Parse(fyneAppMetadata)
	if err != nil {
		fyne.LogError("failed to parse embedded FyneApp.toml", err)
		return
	}
	app.SetMetadata(fyne.AppMetadata{
		ID:         meta.Details.ID,
		Name:       meta.Details.Name,
		Version:    meta.Details.Version,
		Build:      meta.Details.Build,
		Migrations: meta.Migrations,
	})
}
