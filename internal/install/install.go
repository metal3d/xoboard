// Package install manages the per-user XOboard installation.
package install

import "errors"

// ErrUnsupported is returned on platforms without a self-install
// implementation.
var ErrUnsupported = errors.New("self-installation is not supported on this platform")

// Layout describes the files managed by a per-user installation.
type Layout struct {
	BinaryPath  string
	DesktopPath string
	IconPath    string
}

// Valid reports whether all installation paths are set.
func (l Layout) Valid() bool {
	return l.BinaryPath != "" && l.DesktopPath != "" && l.IconPath != ""
}
