//go:build linux

package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultLayout(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	layout, err := DefaultLayout()
	if err != nil {
		t.Fatalf("DefaultLayout() error = %v", err)
	}
	if want := filepath.Join(home, ".local", "bin", "xoboard"); layout.BinaryPath != want {
		t.Errorf("BinaryPath = %q, want %q", layout.BinaryPath, want)
	}
	if want := filepath.Join(home, ".local", "share", "applications", "tech.vates.xoboard.desktop"); layout.DesktopPath != want {
		t.Errorf("DesktopPath = %q, want %q", layout.DesktopPath, want)
	}
	if want := filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", "tech.vates.xoboard.png"); layout.IconPath != want {
		t.Errorf("IconPath = %q, want %q", layout.IconPath, want)
	}
	if want := filepath.Join(home, ".local", "share", "icons", "hicolor", "scalable", "apps", "tech.vates.xoboard.svg"); layout.ScalableIconPath != want {
		t.Errorf("ScalableIconPath = %q, want %q", layout.ScalableIconPath, want)
	}

	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	layout, err = DefaultLayout()
	if err != nil {
		t.Fatalf("DefaultLayout() with XDG_DATA_HOME error = %v", err)
	}
	if want := filepath.Join(data, "applications", "tech.vates.xoboard.desktop"); layout.DesktopPath != want {
		t.Errorf("DesktopPath with XDG_DATA_HOME = %q, want %q", layout.DesktopPath, want)
	}
}

func TestInstallAndUninstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	layout, err := DefaultLayout()
	if err != nil {
		t.Fatalf("DefaultLayout() error = %v", err)
	}

	src := filepath.Join(t.TempDir(), "xoboard-local")
	if err := os.WriteFile(src, []byte("#!/bin/sh\necho xoboard\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	icon := []byte("fake-png-icon")

	if Installed(layout) {
		t.Fatal("Installed() = true before installation")
	}
	if err := Install(layout, src, icon); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	if !Installed(layout) {
		t.Fatal("Installed() = false after installation")
	}

	gotExe, err := os.ReadFile(layout.BinaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotExe) != "#!/bin/sh\necho xoboard\n" {
		t.Fatalf("installed executable = %q", gotExe)
	}
	info, err := os.Stat(layout.BinaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("installed executable mode = %v", info.Mode())
	}
	gotIcon, err := os.ReadFile(layout.IconPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotIcon) != string(icon) {
		t.Fatalf("installed icon = %q", gotIcon)
	}
	svg, err := os.ReadFile(layout.ScalableIconPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), `data:image/png;base64,`) || !strings.Contains(string(svg), `<svg`) {
		t.Fatalf("scalable icon is not an embedded SVG image:\n%s", svg)
	}
	desktop, err := os.ReadFile(layout.DesktopPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(desktop)
	for _, want := range []string{
		"Type=Application",
		"Name=XOboard",
		"Exec=" + layout.BinaryPath,
		"Icon=" + layout.IconPath,
		managedMarker,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("desktop entry missing %q:\n%s", want, text)
		}
	}

	if err := Uninstall(layout); err != nil {
		t.Fatalf("Uninstall() error = %v", err)
	}
	if Installed(layout) {
		t.Fatal("Installed() = true after uninstall")
	}
	for _, path := range []string{layout.BinaryPath, layout.DesktopPath, layout.IconPath, layout.ScalableIconPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s still exists after uninstall (err = %v)", path, err)
		}
	}
	if err := Uninstall(layout); err != nil {
		t.Fatalf("second Uninstall() error = %v", err)
	}
}

func TestInstallValidation(t *testing.T) {
	dir := t.TempDir()
	valid := Layout{
		BinaryPath:       filepath.Join(dir, "bin", "xoboard"),
		DesktopPath:      filepath.Join(dir, "applications", "tech.vates.xoboard.desktop"),
		IconPath:         filepath.Join(dir, "icons", "tech.vates.xoboard.png"),
		ScalableIconPath: filepath.Join(dir, "icons", "scalable", "tech.vates.xoboard.svg"),
	}
	exe := filepath.Join(t.TempDir(), "exe")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		op   func() error
	}{
		{name: "invalid layout", op: func() error { return Install(Layout{}, exe, []byte("icon")) }},
		{name: "empty icon", op: func() error { return Install(valid, exe, nil) }},
		{name: "missing executable", op: func() error {
			return Install(valid, filepath.Join(t.TempDir(), "missing"), []byte("icon"))
		}},
		{name: "executable is directory", op: func() error { return Install(valid, t.TempDir(), []byte("icon")) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.op(); err == nil {
				t.Fatal("error = nil, want an error")
			}
		})
	}
}

func TestInstallAndUninstallRemoveLegacyFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	layout, err := DefaultLayout()
	if err != nil {
		t.Fatalf("DefaultLayout() error = %v", err)
	}
	legacyDesktop := filepath.Join(filepath.Dir(layout.DesktopPath), "xoboard.desktop")
	legacyIcon := filepath.Join(filepath.Dir(layout.IconPath), "xoboard.png")
	legacySVG := filepath.Join(filepath.Dir(layout.ScalableIconPath), "xoboard.svg")
	writeLegacy := func() {
		for path, content := range map[string]string{
			legacyDesktop: "[Desktop Entry]\nName=XOboard\n" + managedMarker + "\n",
			legacyIcon:    "old-icon",
			legacySVG:     "<svg/>",
		} {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	assertLegacyRemoved := func() {
		t.Helper()
		for _, path := range []string{legacyDesktop, legacyIcon, legacySVG} {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("legacy file %s still exists after cleanup (err = %v)", path, err)
			}
		}
	}

	writeLegacy()
	src := filepath.Join(t.TempDir(), "xoboard")
	if err := os.WriteFile(src, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Install(layout, src, []byte("icon")); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	assertLegacyRemoved()

	writeLegacy()
	if err := Uninstall(layout); err != nil {
		t.Fatalf("Uninstall() error = %v", err)
	}
	assertLegacyRemoved()
}

func TestDesktopExecQuoting(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "simple", path: "/home/patrice/.local/bin/xoboard", want: "/home/patrice/.local/bin/xoboard"},
		{name: "spaces", path: "/home/pat rice/bin/xoboard", want: `"/home/pat rice/bin/xoboard"`},
		{name: "quotes and percent", path: `/home/a"b/100%/xo`, want: `"/home/a\"b/100%%/xo"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := desktopExec(tt.path); got != tt.want {
				t.Fatalf("desktopExec(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}
