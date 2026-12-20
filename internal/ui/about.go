package ui

import (
	"net/url"
	"path"
	"runtime/debug"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ui/widgets"
)

const (
	projectName       = "XOboard"
	projectModulePath = "github.com/metal3d/xoboard"

	fyneURL       = "https://fyne.io/"
	xoSDKURL      = "https://github.com/vatesfr/xenorchestra-go-sdk"
	fyneBranchURL = "https://github.com/metal3d/fyne/tree/experiment/no-cgo"
)

// aboutBuildInfo is the project identity shown in the About dialog. Name and
// version come from Go build info (runtime/debug.ReadBuildInfo), not linker
// flags.
type aboutBuildInfo struct {
	Name    string
	Version string
	Module  string
}

func readAboutBuildInfo() aboutBuildInfo {
	info, _ := debug.ReadBuildInfo()
	return aboutBuildInfoFrom(info, appVersion())
}

func aboutBuildInfoFrom(info *debug.BuildInfo, fallback string) aboutBuildInfo {
	version := strings.TrimSpace(fallback)
	if version == "" {
		version = fallbackVersion
	}
	result := aboutBuildInfo{
		Name:    projectName,
		Version: version,
		Module:  projectModulePath,
	}
	if info == nil {
		return result
	}
	if module := strings.TrimSpace(info.Main.Path); module != "" {
		result.Module = module
		if name := moduleName(module); name != "" {
			result.Name = name
		}
	}
	if built := strings.TrimSpace(info.Main.Version); built != "" && built != "(devel)" {
		result.Version = built
	}
	return result
}

func moduleName(module string) string {
	base := path.Base(strings.TrimSpace(module))
	switch strings.ToLower(base) {
	case "", ".", "/":
		return ""
	case "xoboard":
		return projectName
	default:
		return base
	}
}

func projectVersion() string {
	return readAboutBuildInfo().Version
}

// compactVersion keeps the sidebar badge readable for local Go pseudo-versions
// such as v0.0.0-20261217140235-ff2e8a3483d2+dirty. Tagged releases are shown
// unchanged.
func compactVersion(version string) string {
	const pseudoPrefix = "v0.0.0-"
	if strings.HasPrefix(version, pseudoPrefix) {
		rest := strings.TrimPrefix(version, pseudoPrefix)
		if dash := strings.IndexByte(rest, '-'); dash >= 0 {
			revision := rest[dash+1:]
			dirty := ""
			if strings.HasSuffix(revision, "+dirty") {
				revision = strings.TrimSuffix(revision, "+dirty")
				dirty = "+dirty"
			}
			if len(revision) > 7 {
				revision = revision[:7]
			}
			if revision != "" {
				return "dev " + revision + dirty
			}
		}
	}
	if strings.HasPrefix(version, "v") {
		return version
	}
	return "v" + version
}

type aboutContent struct {
	root       fyne.CanvasObject
	name       *widget.Label
	version    *widget.Label
	fyneLink   *widget.Hyperlink
	sdkLink    *widget.Hyperlink
	branchLink *widget.Hyperlink
}

func (a *App) showAbout() {
	if a.win == nil {
		return
	}
	info := readAboutBuildInfo()
	content := newAboutContent(info)
	d := dialog.NewCustom(trf("About %s", info.Name), tr("Close"), content.root, a.win)
	resizeDesktopDialog(d, 560, 500)
	d.Show()
}

func newAboutContent(info aboutBuildInfo) *aboutContent {
	content := &aboutContent{}

	icon := widget.NewIcon(xoAppIcon)
	iconBox := container.NewGridWrap(fyne.NewSize(56, 56), icon)

	content.name = widget.NewLabel(info.Name)
	content.name.SizeName = theme.SizeNameHeadingText
	content.name.TextStyle = fyne.TextStyle{Bold: true}
	content.version = widget.NewLabel(trf("Version %s", info.Version))
	content.version.SizeName = theme.SizeNameCaptionText
	content.version.Importance = widget.LowImportance
	tagline := widget.NewLabel(tr("Experimental desktop viewer for Xen Orchestra"))
	tagline.SizeName = theme.SizeNameCaptionText
	tagline.Importance = widget.LowImportance
	tagline.Wrapping = fyne.TextWrapWord

	heading := container.NewVBox(content.name, content.version, tagline)
	header := container.NewBorder(nil, nil, container.NewCenter(iconBox), nil, heading)

	fyneSection := aboutSection(
		tr("Built with Fyne"),
		tr("XOboard is built with Fyne, the open-source cross-platform Go GUI toolkit for desktop, mobile and web applications. Many thanks to the Fyne project."),
		tr("Fyne project (fyne.io)"), fyneURL,
	)
	content.fyneLink = fyneSection.link

	sdkSection := aboutSection(
		tr("Xen Orchestra Go SDK"),
		tr("XOboard reads Xen Orchestra through the official Xen Orchestra Go SDK v2. Many thanks to the Xen Orchestra Go SDK project."),
		tr("Xen Orchestra Go SDK on GitHub"), xoSDKURL,
	)
	content.sdkLink = sdkSection.link

	branchSection := aboutSection(
		tr("Experimental Fyne branch"),
		tr("This build uses metal3d's experimental Fyne branch for Wayland client-side decorations (CSD) and no-cgo support (purego GL and GLFW)."),
		tr("metal3d/fyne · experiment/no-cgo"), fyneBranchURL,
	)
	content.branchLink = branchSection.link

	buildLabel := mutedLabel(trf("Module %s", info.Module))
	buildLabel.Wrapping = fyne.TextWrapBreak

	body := container.NewVBox(
		header,
		widgets.Hairline(),
		fyneSection.root,
		sdkSection.root,
		branchSection.root,
		widgets.Hairline(),
		buildLabel,
	)
	scroll := container.NewVScroll(container.New(layout.NewCustomPaddedLayout(6, 6, 4, 4), body))
	scroll.SetMinSize(fyne.NewSize(0, 320))
	content.root = scroll
	return content
}

type aboutLinkSection struct {
	root fyne.CanvasObject
	link *widget.Hyperlink
}

func aboutSection(heading, body, linkLabel, rawURL string) aboutLinkSection {
	title := widget.NewLabelWithStyle(heading, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	text := widget.NewLabel(body)
	text.Wrapping = fyne.TextWrapWord
	link := widget.NewHyperlink(linkLabel, parseAboutURL(rawURL))
	section := container.New(layout.NewCustomPaddedVBoxLayout(2), title, text, link)
	return aboutLinkSection{root: section, link: link}
}

func parseAboutURL(raw string) *url.URL {
	parsed, err := url.Parse(raw)
	if err != nil {
		return &url.URL{}
	}
	return parsed
}
