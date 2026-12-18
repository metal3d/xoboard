package ui

import (
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ui/widgets"
)

type sidebar struct {
	header fyne.CanvasObject
	nav    *fyne.Container
	footer fyne.CanvasObject

	rows     map[string]*widgets.NavRow
	onSelect func(key string)
	active   string

	assistantBadge string
	assistantColor fyne.ThemeColorName
}

func newSidebar(onSelect func(key string), onConnect, onAbout, onInstall func()) *sidebar {
	s := &sidebar{
		rows:     map[string]*widgets.NavRow{},
		onSelect: onSelect,
	}
	s.nav = container.NewVBox()

	connect := widgets.NewNavRow(tr("Connection…"), theme.AccountIcon(), onConnect)
	s.rows["connection"] = connect
	installRow := widgets.NewNavRow(tr("Installation…"), theme.DownloadIcon(), onInstall)
	s.rows["install"] = installRow
	about := widgets.NewNavRow(tr("About…"), theme.InfoIcon(), onAbout)
	s.rows["about"] = about
	readonly := mutedLabel(tr("Read-only · no actions"))
	readonly.Alignment = fyne.TextAlignCenter
	s.footer = container.NewVBox(
		widgets.Hairline(),
		container.New(layout.NewCustomPaddedLayout(4, 2, 8, 8), connect),
		container.New(layout.NewCustomPaddedLayout(0, 2, 8, 8), installRow),
		container.New(layout.NewCustomPaddedLayout(0, 6, 8, 8), about),
		container.New(layout.NewCustomPaddedLayout(0, 10, 8, 8), readonly),
	)
	s.header = newSidebarHeader()
	s.Rebuild()
	return s
}

// Header returns the fixed application header shown above the scrollable nav.
func (s *sidebar) Header() fyne.CanvasObject {
	return s.header
}

// fallbackVersion is used by plain `go build` binaries, where the Fyne
// toolchain has not injected the FyneApp.toml metadata.
const fallbackVersion = "0.1.2"

func appVersion() string {
	if fyne.CurrentApp() == nil {
		return fallbackVersion
	}
	metadata := fyne.CurrentApp().Metadata()
	if metadata.Name == "" || metadata.Version == "" || metadata.Version == "0.0.1" {
		return fallbackVersion
	}
	return metadata.Version
}

func newSidebarHeader() fyne.CanvasObject {
	logo := widget.NewIcon(xoAppIcon)
	logoWrap := container.NewGridWrap(fyne.NewSize(42, 36), logo)

	name := widget.NewLabel("XOboard")
	name.TextStyle = fyne.TextStyle{Bold: true}
	name.SizeName = theme.SizeNameSubHeadingText
	name.Alignment = fyne.TextAlignCenter

	tagline := widget.NewLabel(tr("Xen Orchestra viewer"))
	tagline.SizeName = theme.SizeNameCaptionText
	tagline.Importance = widget.LowImportance
	tagline.Alignment = fyne.TextAlignCenter

	version := widget.NewLabel(compactVersion(projectVersion()))
	version.SizeName = theme.SizeNameCaptionText
	version.Importance = widget.LowImportance
	version.Alignment = fyne.TextAlignCenter

	title := container.New(layout.NewCustomPaddedVBoxLayout(0), name, tagline, version)
	brand := container.New(
		layout.NewCustomPaddedVBoxLayout(6),
		container.NewCenter(logoWrap),
		title,
	)
	return container.NewVBox(
		container.New(layout.NewCustomPaddedLayout(12, 10, 10, 10), brand),
		widgets.Hairline(),
	)
}

// Nav returns the scrollable navigation content.
func (s *sidebar) Nav() fyne.CanvasObject {
	return s.nav
}

// Footer returns the pinned bottom content of the panel.
func (s *sidebar) Footer() fyne.CanvasObject {
	return s.footer
}

type navItem struct {
	key   string
	title string
	icon  fyne.Resource
}

// Rebuild redraws the navigation. It is called once: the items are fixed and
// only their badges change.
func (s *sidebar) Rebuild() {
	overview := widgets.NewNavRow(tr("Overview"), theme.HomeIcon(), func() { s.selectKey("overview") })
	s.rows["overview"] = overview

	items := []navItem{
		{key: "vms", title: "Virtual machines", icon: iconVM},
		{key: "hosts", title: "Hosts", icon: iconHost},
		{key: "pools", title: "Pools", icon: iconPool},
		{key: "srs", title: "Storage", icon: theme.StorageIcon()},
		{key: "networks", title: "Networks", icon: iconNetwork},
		{key: "tasks", title: "Tasks", icon: theme.HistoryIcon()},
	}

	objects := []fyne.CanvasObject{
		container.New(layout.NewCustomPaddedLayout(8, 2, 10, 8), overview),
		container.New(layout.NewCustomPaddedLayout(12, 2, 10, 8), widgets.SectionTitle(tr("Infrastructure"))),
	}
	for _, item := range items {
		item := item
		row := widgets.NewNavRow(tr(item.title), item.icon, func() { s.selectKey(item.key) })
		s.rows[item.key] = row
		if item.key == "tasks" {
			objects = append(objects,
				container.New(layout.NewCustomPaddedLayout(12, 2, 10, 8), widgets.SectionTitle(tr("Activity"))))
		}
		objects = append(objects, container.New(layout.NewCustomPaddedLayout(0, 0, 8, 8), row))
	}

	assistantRow := widgets.NewNavRow(tr("Assistant"), iconAssistant, func() { s.selectKey("assistant") })
	s.rows["assistant"] = assistantRow
	assistantRow.SetBadge(s.assistantBadge)
	assistantRow.SetIconColor(s.assistantColor)
	objects = append(objects, container.New(layout.NewCustomPaddedLayout(8, 0, 8, 8), assistantRow))

	s.nav.Objects = objects
	s.nav.Refresh()
	if s.active != "" {
		s.SetActive(s.active)
	}
}

func (s *sidebar) selectKey(key string) {
	if s.onSelect != nil {
		s.onSelect(key)
	}
}

// SetActive highlights a navigation row.
func (s *sidebar) SetActive(key string) {
	s.active = key
	for rowKey, row := range s.rows {
		row.SetActive(rowKey == key)
	}
}

// SetAssistantStatus sets the badge and icon colour of the Assistant row:
// "…" while a turn runs, "!" when an approval is pending or a turn failed,
// "•" for an unread reply while the operator is on another page.
func (s *sidebar) SetAssistantStatus(badge string, color fyne.ThemeColorName) {
	s.assistantBadge = badge
	s.assistantColor = color
	if row := s.rows["assistant"]; row != nil {
		row.SetBadge(badge)
		row.SetIconColor(color)
	}
}

// SetCounts updates the badges. Zero hides the badge.
func (s *sidebar) SetCounts(vms, hosts, pools, srs, networks, tasks int) {
	set := func(key string, count int) {
		row := s.rows[key]
		if row == nil {
			return
		}
		if count > 0 {
			row.SetBadge(intText(count))
		} else {
			row.SetBadge("")
		}
	}
	set("vms", vms)
	set("hosts", hosts)
	set("pools", pools)
	set("srs", srs)
	set("networks", networks)
	set("tasks", tasks)
}

func intText(value int) string {
	if value <= 0 {
		return ""
	}
	return strconv.Itoa(value)
}
