// Command package builds the XOboard release binaries for Linux and Windows.
//
// Linux binaries are built with CGO_ENABLED=0. Windows binaries are GUI
// executables with the application icon, manifest and version resource embedded
// through a generated COFF resource object. No Fyne CLI is required.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/fyne-io/image/ico"
	"github.com/josephspurrier/goversioninfo"

	"github.com/metal3d/xoboard/internal/appmeta"
)

type options struct {
	target string
	arch   string
	dist   string
	goCmd  string
	tags   string
}

type target struct {
	goos   string
	goarch string
}

func main() {
	var opts options
	flag.StringVar(&opts.target, "target", "all", "target platform: all, linux or windows")
	flag.StringVar(&opts.arch, "arch", "amd64", "target architecture")
	flag.StringVar(&opts.dist, "dist", "dist", "output directory")
	flag.StringVar(&opts.goCmd, "go", "go", "Go command to use")
	flag.StringVar(&opts.tags, "tags", "wayland", "comma-separated build tags")
	flag.Parse()

	if err := run(opts); err != nil {
		fmt.Fprintln(os.Stderr, "package:", err)
		os.Exit(1)
	}
}

func run(opts options) error {
	targets, err := parseTargets(opts.target, opts.arch)
	if err != nil {
		return err
	}

	meta, err := appmeta.Load("FyneApp.toml")
	if err != nil {
		return fmt.Errorf("load metadata: %w", err)
	}
	if err := validateMetadata(meta); err != nil {
		return err
	}

	if err := os.MkdirAll(opts.dist, 0o755); err != nil {
		return err
	}

	var built []string
	for _, t := range targets {
		name := artifactName(meta, t)
		out := filepath.Join(opts.dist, name)

		if t.goos == "windows" {
			if err := buildWindows(opts, meta, t, out); err != nil {
				return err
			}
		} else {
			if err := buildLinux(opts, t, out); err != nil {
				return err
			}
		}

		built = append(built, name)
		fmt.Println("built", out)
	}

	if err := writeChecksums(opts.dist, built); err != nil {
		return err
	}
	fmt.Println("wrote", filepath.Join(opts.dist, "SHA256SUMS"))
	return nil
}

func parseTargets(name, arch string) ([]target, error) {
	if arch == "" {
		return nil, errors.New("architecture must not be empty")
	}
	switch name {
	case "all":
		return []target{
			{goos: "linux", goarch: arch},
			{goos: "windows", goarch: arch},
		}, nil
	case "linux":
		return []target{{goos: "linux", goarch: arch}}, nil
	case "windows":
		return []target{{goos: "windows", goarch: arch}}, nil
	default:
		return nil, fmt.Errorf("unknown target %q (expected all, linux or windows)", name)
	}
}

func validateMetadata(meta appmeta.Metadata) error {
	switch {
	case strings.TrimSpace(meta.Details.Name) == "":
		return errors.New("FyneApp.toml Details.Name is empty")
	case strings.TrimSpace(meta.Details.Icon) == "":
		return errors.New("FyneApp.toml Details.Icon is empty")
	case strings.TrimSpace(meta.Details.Version) == "":
		return errors.New("FyneApp.toml Details.Version is empty")
	case meta.Details.Build < 1:
		return errors.New("FyneApp.toml Details.Build must be >= 1")
	}
	if _, err := os.Stat(meta.Details.Icon); err != nil {
		return fmt.Errorf("icon %q: %w", meta.Details.Icon, err)
	}
	return nil
}

func artifactName(meta appmeta.Metadata, t target) string {
	name := fmt.Sprintf("%s-%s-%s-%s", meta.Details.Name, meta.Details.Version, t.goos, t.goarch)
	if t.goos == "windows" {
		name += ".exe"
	}
	return name
}

func combinedVersion(meta appmeta.Metadata) string {
	return fmt.Sprintf("%s.%d", meta.Details.Version, meta.Details.Build)
}

func fileVersion(meta appmeta.Metadata) goversioninfo.FileVersion {
	version := goversioninfo.FileVersion{Build: 1}
	clean := strings.TrimPrefix(strings.TrimSpace(meta.Details.Version), "v")
	if i := strings.IndexAny(clean, "-+"); i >= 0 {
		clean = clean[:i]
	}
	parts := strings.Split(clean, ".")
	set := func(dst *int, index int) {
		if index >= len(parts) {
			return
		}
		if n, err := strconv.Atoi(parts[index]); err == nil && n >= 0 {
			*dst = n
		}
	}
	set(&version.Major, 0)
	set(&version.Minor, 1)
	set(&version.Patch, 2)
	if meta.Details.Build > 0 {
		version.Build = meta.Details.Build
	}
	return version
}

func buildLinux(opts options, t target, out string) error {
	return goBuild(opts, t, out, "-s -w")
}

func buildWindows(opts options, meta appmeta.Metadata, t target, out string) error {
	dir, err := os.MkdirTemp("", "xoboard-winres-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	icoPath := filepath.Join(dir, meta.Details.Name+".ico")
	if err := writeICO(meta.Details.Icon, icoPath); err != nil {
		return err
	}

	manifestPath := filepath.Join(dir, meta.Details.Name+".manifest")
	if err := writeManifest(manifestPath, meta); err != nil {
		return err
	}

	sysoName := fmt.Sprintf("xoboard_windows_%s.syso", t.goarch)
	sysoPath := sysoName
	if err := writeWindowsResources(meta, icoPath, manifestPath, sysoPath, t.goarch); err != nil {
		return err
	}
	defer os.Remove(sysoPath)

	return goBuild(opts, t, out, "-s -w -H=windowsgui")
}

func writeICO(iconPath, outPath string) error {
	src, err := os.Open(iconPath)
	if err != nil {
		return fmt.Errorf("open icon: %w", err)
	}
	defer src.Close()

	img, _, err := image.Decode(src)
	if err != nil {
		return fmt.Errorf("decode icon: %w", err)
	}

	dst, err := os.Create(outPath)
	if err != nil {
		return err
	}
	if err := ico.Encode(dst, img); err != nil {
		dst.Close()
		return fmt.Errorf("encode icon: %w", err)
	}
	return dst.Close()
}

func writeManifest(path string, meta appmeta.Metadata) error {
	var name bytes.Buffer
	if err := xml.EscapeText(&name, []byte(meta.Details.Name)); err != nil {
		return err
	}
	manifest := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0" xmlns:asmv3="urn:schemas-microsoft-com:asm.v3">
<assemblyIdentity version="%s" processorArchitecture="*" name="%s" type="win32"/>
</assembly>`, combinedVersion(meta), name.String())
	return os.WriteFile(path, []byte(manifest), 0o644)
}

func writeWindowsResources(meta appmeta.Metadata, icoPath, manifestPath, outPath, arch string) error {
	vi := &goversioninfo.VersionInfo{}
	vi.ProductName = meta.Details.Name
	vi.IconPath = icoPath
	vi.ManifestPath = manifestPath
	vi.StringFileInfo.FileDescription = meta.Details.Name
	vi.StringFileInfo.InternalName = meta.Details.Name
	vi.StringFileInfo.OriginalFilename = meta.Details.Name + ".exe"
	vi.StringFileInfo.ProductVersion = combinedVersion(meta)
	vi.FixedFileInfo.FileVersion = fileVersion(meta)

	vi.Build()
	vi.Walk()
	if err := vi.WriteSyso(outPath, arch); err != nil {
		return fmt.Errorf("write Windows resources: %w", err)
	}
	return nil
}

func goBuild(opts options, t target, out, ldflags string) error {
	args := []string{"build", "-trimpath"}
	if strings.TrimSpace(opts.tags) != "" {
		args = append(args, "-tags", opts.tags)
	}
	args = append(args, "-ldflags", ldflags, "-o", out, ".")

	cmd := exec.Command(opts.goCmd, args...)
	cmd.Env = buildEnv(t)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("build %s/%s: %w", t.goos, t.goarch, err)
	}
	return nil
}

func buildEnv(t target) []string {
	env := make([]string, 0, len(os.Environ())+3)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "GOOS", "GOARCH", "CGO_ENABLED":
			continue
		}
		env = append(env, entry)
	}
	return append(env,
		"GOOS="+t.goos,
		"GOARCH="+t.goarch,
		"CGO_ENABLED=0",
	)
}

func writeChecksums(dist string, names []string) error {
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)

	var body strings.Builder
	for _, name := range sorted {
		data, err := os.ReadFile(filepath.Join(dist, name))
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(&body, "%x  %s\n", sum, name)
	}
	return os.WriteFile(filepath.Join(dist, "SHA256SUMS"), []byte(body.String()), 0o644)
}
