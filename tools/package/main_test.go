package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/metal3d/xoboard/internal/appmeta"
)

func testMetadata() appmeta.Metadata {
	return appmeta.Metadata{
		Details: appmeta.Details{
			Icon:    "internal/ui/icons/xo-badge.png",
			Name:    "XOboard",
			ID:      "tech.vates.xoboard",
			Version: "v1.2.3-rc1",
			Build:   4,
		},
	}
}

func TestParseTargets(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		arch    string
		want    []target
		wantErr bool
	}{
		{
			name:   "all",
			target: "all",
			arch:   "amd64",
			want: []target{
				{goos: "linux", goarch: "amd64"},
				{goos: "windows", goarch: "amd64"},
			},
		},
		{name: "linux arm64", target: "linux", arch: "arm64", want: []target{{goos: "linux", goarch: "arm64"}}},
		{name: "windows", target: "windows", arch: "amd64", want: []target{{goos: "windows", goarch: "amd64"}}},
		{name: "empty arch", target: "linux", arch: "", wantErr: true},
		{name: "unknown target", target: "darwin", arch: "amd64", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseTargets(tt.target, tt.arch)
			if tt.wantErr {
				if err == nil {
					t.Fatal("parseTargets() error = nil, want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseTargets() error = %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("parseTargets() = %+v, want %+v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("parseTargets()[%d] = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestArtifactName(t *testing.T) {
	meta := testMetadata()
	meta.Details.Version = "1.2.3"
	tests := []struct {
		name   string
		target target
		want   string
	}{
		{name: "linux", target: target{goos: "linux", goarch: "amd64"}, want: "XOboard-1.2.3-linux-amd64"},
		{name: "windows", target: target{goos: "windows", goarch: "arm64"}, want: "XOboard-1.2.3-windows-arm64.exe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := artifactName(meta, tt.target); got != tt.want {
				t.Fatalf("artifactName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCombinedVersion(t *testing.T) {
	meta := testMetadata()
	if got := combinedVersion(meta); got != "v1.2.3-rc1.4" {
		t.Fatalf("combinedVersion() = %q", got)
	}
	meta.Details.Version = "0.1.0"
	if got := combinedVersion(meta); got != "0.1.0.4" {
		t.Fatalf("combinedVersion() = %q", got)
	}
}

func TestFileVersion(t *testing.T) {
	tests := []struct {
		name    string
		version string
		build   int
		want    [4]int
	}{
		{name: "semver with build", version: "0.1.0", build: 4, want: [4]int{0, 1, 0, 4}},
		{name: "v prefix and prerelease", version: "v1.2.3-rc1", build: 2, want: [4]int{1, 2, 3, 2}},
		{name: "short version", version: "2", build: 0, want: [4]int{2, 0, 0, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := appmeta.Metadata{Details: appmeta.Details{Version: tt.version, Build: tt.build}}
			got := fileVersion(meta)
			values := [4]int{got.Major, got.Minor, got.Patch, got.Build}
			if values != tt.want {
				t.Fatalf("fileVersion() = %v, want %v", values, tt.want)
			}
		})
	}
}

func TestWriteManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.xml")
	meta := testMetadata()
	meta.Details.Name = "X&O"
	if err := writeManifest(path, meta); err != nil {
		t.Fatalf("writeManifest() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		`name="X&amp;O"`,
		`version="v1.2.3-rc1.4"`,
		`type="win32"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("manifest missing %q:\n%s", want, text)
		}
	}
}

func TestWriteChecksums(t *testing.T) {
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "b"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "a"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeChecksums(dist, []string{"b", "a"}); err != nil {
		t.Fatalf("writeChecksums() error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dist, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[0], "  a") || !strings.HasSuffix(lines[1], "  b") {
		t.Fatalf("checksums = %q", string(data))
	}
}
