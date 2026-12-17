//go:build linux

package install

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	desktopFileName = AppID + ".desktop"
	iconFileName    = AppID + ".png"
	scalableName    = AppID + ".svg"
	managedMarker   = "X-XOboard-Managed=true"
)

// DefaultLayout returns the per-user installation paths following the XDG
// base directory convention.
func DefaultLayout() (Layout, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Layout{}, err
	}
	if strings.TrimSpace(home) == "" {
		return Layout{}, errors.New("home directory is not set")
	}
	dataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if dataHome == "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	return Layout{
		BinaryPath:       filepath.Join(home, ".local", "bin", "xoboard"),
		DesktopPath:      filepath.Join(dataHome, "applications", desktopFileName),
		IconPath:         filepath.Join(dataHome, "icons", "hicolor", "256x256", "apps", iconFileName),
		ScalableIconPath: filepath.Join(dataHome, "icons", "hicolor", "scalable", "apps", scalableName),
	}, nil
}

// Installed reports whether the per-user executable and desktop entry exist.
func Installed(layout Layout) bool {
	if !layout.Valid() {
		return false
	}
	info, err := os.Stat(layout.BinaryPath)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return false
	}
	info, err = os.Stat(layout.DesktopPath)
	return err == nil && !info.IsDir()
}

// Install copies the executable, icon and desktop entry for the current user.
func Install(layout Layout, executable string, icon []byte) error {
	if !layout.Valid() {
		return errors.New("invalid installation layout")
	}
	if len(icon) == 0 {
		return errors.New("application icon is empty")
	}
	srcInfo, err := os.Stat(executable)
	if err != nil {
		return fmt.Errorf("executable: %w", err)
	}
	if srcInfo.IsDir() {
		return fmt.Errorf("executable %q is a directory", executable)
	}

	sameFile := false
	if dstInfo, err := os.Stat(layout.BinaryPath); err == nil {
		sameFile = os.SameFile(srcInfo, dstInfo)
	}
	if !sameFile {
		if err := copyExecutable(executable, layout.BinaryPath); err != nil {
			return err
		}
	}
	if err := writeFileAtomic(layout.IconPath, icon, 0o644); err != nil {
		return err
	}
	if err := writeFileAtomic(layout.ScalableIconPath, scalableSVG(icon), 0o644); err != nil {
		return err
	}
	if err := writeFileAtomic(layout.DesktopPath, []byte(desktopEntry(layout)), 0o644); err != nil {
		return err
	}
	removeLegacyInstall(layout)
	return nil
}

// Uninstall removes the executable, icon and desktop entry. Missing files are
// ignored so the operation is idempotent.
func Uninstall(layout Layout) error {
	if !layout.Valid() {
		return errors.New("invalid installation layout")
	}
	var errs []error
	for _, path := range []string{layout.DesktopPath, layout.IconPath, layout.ScalableIconPath, layout.BinaryPath} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	removeLegacyInstall(layout)
	return errors.Join(errs...)
}

func removeLegacyInstall(layout Layout) {
	legacyDesktop := filepath.Join(filepath.Dir(layout.DesktopPath), "xoboard.desktop")
	data, err := os.ReadFile(legacyDesktop)
	if err != nil || !strings.Contains(string(data), managedMarker) {
		return
	}
	_ = os.Remove(legacyDesktop)
	_ = os.Remove(filepath.Join(filepath.Dir(layout.IconPath), "xoboard.png"))
	_ = os.Remove(filepath.Join(filepath.Dir(layout.ScalableIconPath), "xoboard.svg"))
}

func desktopEntry(layout Layout) string {
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=XOboard
GenericName=Xen Orchestra viewer
Comment=Read-only desktop viewer for Xen Orchestra
Exec=%s
Icon=%s
Terminal=false
Categories=System;Monitor;
Keywords=xen;orchestra;xcp-ng;virtualization;vms;
StartupNotify=true
%s
`, desktopExec(layout.BinaryPath), layout.IconPath, managedMarker)
}

func scalableSVG(png []byte) []byte {
	encoded := base64.StdEncoding.EncodeToString(png)
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="256" height="256" viewBox="0 0 256 256">
  <image width="256" height="256" xlink:href="data:image/png;base64,` + encoded + `"/>
</svg>
`)
}

func desktopExec(path string) string {
	path = strings.ReplaceAll(path, "%", "%%")
	if path != "" && !strings.ContainsAny(path, " \t\n\"'\\><~|&;$*?#()`") {
		return path
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range path {
		if r == '\\' || r == '"' || r == '`' || r == '$' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}

func copyExecutable(src, dst string) error {
	file, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open executable: %w", err)
	}
	defer file.Close()
	return writeStreamAtomic(dst, 0o755, func(w io.Writer) error {
		_, err := io.Copy(w, file)
		return err
	})
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	return writeStreamAtomic(path, mode, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

func writeStreamAtomic(path string, mode os.FileMode, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := write(tmp); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
