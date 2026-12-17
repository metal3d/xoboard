package ui

import (
	"bytes"
	"image"
	_ "image/png"
	"testing"
)

func TestAppIconIsSquare(t *testing.T) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(xoAppIconData))
	if err != nil {
		t.Fatalf("decode app icon: %v", err)
	}
	if cfg.Width != 256 || cfg.Height != 256 {
		t.Fatalf("app icon dimensions = %dx%d, want 256x256", cfg.Width, cfg.Height)
	}
}
