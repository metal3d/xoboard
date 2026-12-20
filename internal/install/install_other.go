//go:build !linux || android

package install

// DefaultLayout is not implemented on this platform yet.
func DefaultLayout() (Layout, error) {
	return Layout{}, ErrUnsupported
}

// Installed always reports false where self-installation is unsupported.
func Installed(Layout) bool {
	return false
}

// Install returns ErrUnsupported on this platform.
func Install(Layout, string, []byte) error {
	return ErrUnsupported
}

// Uninstall returns ErrUnsupported on this platform.
func Uninstall(Layout) error {
	return ErrUnsupported
}
