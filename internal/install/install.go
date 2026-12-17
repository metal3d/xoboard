// Package install manages the per-user XOboard installation.
package install

import "errors"

// AppID is the reverse-DNS application identifier shared with Fyne's
// UniqueID, the Wayland app_id and the desktop entry filename.
const AppID = "tech.vates.xoboard"

// ErrUnsupported is returned on platforms without a self-install
// implementation.
var ErrUnsupported = errors.New("self-installation is not supported on this platform")

// Layout describes the files managed by a per-user installation.
type Layout struct {
	BinaryPath       string
	DesktopPath      string
	IconPath         string
	ScalableIconPath string
}

// Valid reports whether all installation paths are set.
func (l Layout) Valid() bool {
	return l.BinaryPath != "" && l.DesktopPath != "" && l.IconPath != "" && l.ScalableIconPath != ""
}
