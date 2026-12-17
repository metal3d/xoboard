package ui

import (
	"runtime/debug"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

func TestAboutBuildInfoUsesGoBuildInfo(t *testing.T) {
	info := &debug.BuildInfo{
		Main: debug.Module{
			Path:    "github.com/metal3d/xoboard",
			Version: "v1.2.3",
		},
	}
	got := aboutBuildInfoFrom(info, "0.1.0")
	if got.Name != "XOboard" || got.Version != "v1.2.3" || got.Module != "github.com/metal3d/xoboard" {
		t.Fatalf("about build info = %+v", got)
	}

	devel := &debug.BuildInfo{Main: debug.Module{Path: "github.com/metal3d/xoboard", Version: "(devel)"}}
	if got := aboutBuildInfoFrom(devel, "0.1.0"); got.Version != "0.1.0" || got.Name != "XOboard" {
		t.Fatalf("devel build info = %+v", got)
	}
	if got := aboutBuildInfoFrom(nil, "0.1.0"); got.Name != "XOboard" || got.Version != "0.1.0" || got.Module != projectModulePath {
		t.Fatalf("nil build info = %+v", got)
	}
	if got := aboutBuildInfoFrom(&debug.BuildInfo{Main: debug.Module{Path: "github.com/example/widget", Version: "v2.0.0"}}, "0.1.0"); got.Name != "widget" {
		t.Fatalf("custom module name = %q", got.Name)
	}
}

func TestCompactVersion(t *testing.T) {
	tests := []struct {
		version string
		want    string
	}{
		{"v0.0.0-20261217140235-ff2e8a3483d2", "dev ff2e8a3"},
		{"v0.0.0-20261217140235-ff2e8a3483d2+dirty", "dev ff2e8a3+dirty"},
		{"v1.2.3", "v1.2.3"},
		{"0.1.0", "v0.1.0"},
	}
	for _, tt := range tests {
		if got := compactVersion(tt.version); got != tt.want {
			t.Errorf("compactVersion(%q) = %q, want %q", tt.version, got, tt.want)
		}
	}
}

func TestAboutContentCreditsAndLinks(t *testing.T) {
	info := aboutBuildInfo{
		Name:    "XOboard",
		Version: "v1.2.3",
		Module:  projectModulePath,
	}
	content := newAboutContent(info)
	if content.name.Text != "XOboard" {
		t.Fatalf("name label = %q", content.name.Text)
	}
	if content.version.Text != "Version v1.2.3" {
		t.Fatalf("version label = %q", content.version.Text)
	}
	if content.fyneLink.URL.String() != fyneURL || !strings.Contains(content.fyneLink.Text, "Fyne") {
		t.Fatalf("Fyne link = %q %q", content.fyneLink.Text, content.fyneLink.URL)
	}
	if content.sdkLink.URL.String() != xoSDKURL || !strings.Contains(content.sdkLink.Text, "Xen Orchestra Go SDK") {
		t.Fatalf("SDK link = %q %q", content.sdkLink.Text, content.sdkLink.URL)
	}
	if content.branchLink.URL.String() != fyneBranchURL || !strings.Contains(content.branchLink.Text, "no-cgo") {
		t.Fatalf("branch link = %q %q", content.branchLink.Text, content.branchLink.URL)
	}
	texts := collectLabelTexts(content.root)
	for _, want := range []string{
		"Many thanks to the Fyne project",
		"Many thanks to the Xen Orchestra Go SDK project",
		"experimental Fyne branch",
		"CSD",
		"no-cgo",
		projectModulePath,
	} {
		if !strings.Contains(texts, want) {
			t.Errorf("About dialog is missing %q in labels:\n%s", want, texts)
		}
	}
}

func TestAboutOpensFromSidebar(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	row := a.sidebar.rows["about"]
	if row == nil || !row.Visible() {
		t.Fatal("about row missing from sidebar footer")
	}
	row.Tapped(&fyne.PointEvent{})
	if a.win.Canvas().Overlays().Top() == nil {
		t.Fatal("about dialog did not open from sidebar")
	}
}

func collectLabelTexts(object fyne.CanvasObject) string {
	var texts []string
	var walk func(fyne.CanvasObject)
	walk = func(current fyne.CanvasObject) {
		switch typed := current.(type) {
		case *widget.Label:
			texts = append(texts, typed.Text)
		case *fyne.Container:
			for _, child := range typed.Objects {
				walk(child)
			}
		case *container.Scroll:
			walk(typed.Content)
		}
	}
	walk(object)
	return strings.Join(texts, "\n")
}
