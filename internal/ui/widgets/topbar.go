package widgets

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/xo"
)

type TopBarCallbacks struct {
	OnToggle   func()
	OnServer   func()
	OnPool     func()
	OnPalette  func()
	OnRefresh  func()
	OnSettings func()
}

// TopBar has three variants: full (wordmark and two chips), compact (icon-only
// search, shorter chips) and narrow (server chip only, no pool selector). The
// switch keeps the window's minimum width small enough for a phone-sized
// window.
var _ Component = (*TopBar)(nil)

type TopBar struct {
	root fyne.CanvasObject

	serverChip    *Chip
	poolChip      *Chip
	compactServer *Chip
	compactPool   *Chip
	narrowServer  *Chip
	mode          int
}

func NewTopBar(cb TopBarCallbacks) *TopBar {
	t := &TopBar{}
	full := t.build(cb, "full")
	compact := t.build(cb, "compact")
	narrow := t.build(cb, "narrow")
	compact.Hide()
	narrow.Hide()
	t.root = container.New(topBarSwitch{bar: t}, full, compact, narrow)
	return t
}

func (t *TopBar) build(cb TopBarCallbacks, kind string) fyne.CanvasObject {
	compact := kind == "compact"
	narrow := kind == "narrow"
	serverChip := NewChip(cb.OnServer)
	serverChip.SetText(tr("not connected"))
	serverChip.SetDot(ToneColor(xo.ToneBad))

	poolChip := NewChip(cb.OnPool)
	poolChip.SetText(tr("All pools"))

	switch kind {
	case "compact":
		t.compactServer = serverChip
		t.compactPool = poolChip
	case "narrow":
		t.narrowServer = serverChip
		poolChip = nil
	default:
		t.serverChip = serverChip
		t.poolChip = poolChip
	}

	accent := canvas.NewRectangle(ToneColor(xo.ToneInfo))
	accent.CornerRadius = 3
	accent.SetMinSize(fyne.NewSize(10, 10))
	logoBox := container.NewHBox(container.New(layout.NewGridWrapLayout(fyne.NewSize(10, 10)), accent))
	if kind == "full" {
		word := widget.NewLabel("xoboard")
		word.TextStyle = fyne.TextStyle{Bold: true}
		word.SizeName = theme.SizeNameSubHeadingText
		logoBox.Add(word)
	}
	logo := container.NewCenter(logoBox)

	chipWidth := float32(205)
	switch kind {
	case "compact":
		chipWidth = 125
	case "narrow":
		chipWidth = 170
	}
	chipWrap := func(chip *Chip) fyne.CanvasObject {
		return container.New(layout.NewGridWrapLayout(fyne.NewSize(chipWidth, 36)), chip)
	}

	var search fyne.CanvasObject
	if compact || narrow {
		btn := widget.NewButtonWithIcon("", theme.SearchIcon(), cb.OnPalette)
		btn.Importance = widget.MediumImportance
		search = container.New(layout.NewGridWrapLayout(fyne.NewSize(36, 36)), btn)
	} else {
		btn := widget.NewButtonWithIcon(tr("Search or jump…"), theme.SearchIcon(), cb.OnPalette)
		btn.Importance = widget.MediumImportance
		search = container.New(layout.NewGridWrapLayout(fyne.NewSize(195, 36)), btn)
	}

	refreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), cb.OnRefresh)
	refreshBtn.Importance = widget.LowImportance
	settingsBtn := widget.NewButtonWithIcon("", theme.SettingsIcon(), cb.OnSettings)
	settingsBtn.Importance = widget.LowImportance
	menuBtn := widget.NewButtonWithIcon("", theme.MenuIcon(), cb.OnToggle)
	menuBtn.Importance = widget.LowImportance

	gap := canvas.NewRectangle(color.Transparent)
	gap.SetMinSize(fyne.NewSize(10, 1))
	leftObjects := []fyne.CanvasObject{menuBtn}
	if !narrow {
		leftObjects = append(leftObjects, logo, gap)
	}
	leftObjects = append(leftObjects, chipWrap(serverChip))
	if poolChip != nil {
		leftObjects = append(leftObjects, chipWrap(poolChip))
	}
	left := container.NewHBox(leftObjects...)
	var right *fyne.Container
	if narrow {
		right = container.NewHBox(search, refreshBtn)
	} else {
		right = container.NewHBox(search, refreshBtn, settingsBtn)
	}
	bar := container.NewBorder(nil, nil, left, right)
	padded := container.New(layout.NewCustomPaddedLayout(8, 8, 14, 10), bar)

	bg := canvas.NewRectangle(TopBarColor())
	sep := Hairline()
	return container.NewStack(
		bg,
		container.NewBorder(nil, sep, nil, nil, padded),
	)
}

var _ fyne.Layout = topBarSwitch{}

// topBarSwitch lays out the full bar while it fits and the compact bar below
// that width. Its minimum size is the compact bar's, which allows the window to
// become narrow.
type topBarSwitch struct {
	bar *TopBar
}

func (l topBarSwitch) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 3 {
		return
	}
	mode := 0
	if size.Width < objects[0].MinSize().Width {
		mode = 1
	}
	if size.Width < objects[1].MinSize().Width {
		mode = 2
	}
	for index, object := range objects {
		if index != mode {
			object.Hide()
			continue
		}
		object.Show()
		object.Move(fyne.NewPos(0, 0))
		object.Resize(size)
	}
	l.bar.mode = mode
}

func (l topBarSwitch) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) < 3 {
		return fyne.NewSize(0, 0)
	}
	narrow := objects[2].MinSize()
	height := narrow.Height
	for _, object := range objects {
		height = max(height, object.MinSize().Height)
	}
	return fyne.NewSize(narrow.Width, height)
}

func (t *TopBar) Widget() fyne.CanvasObject {
	return t.root
}

// Mode returns the active bar variant: 0 full, 1 compact, 2 narrow.
func (t *TopBar) Mode() int {
	return t.mode
}

// SetServer updates the server chip and its connection dot.
func (t *TopBar) SetServer(name string, ok bool) {
	for _, chip := range []*Chip{t.serverChip, t.compactServer, t.narrowServer} {
		if chip == nil {
			continue
		}
		if name == "" {
			name = tr("not connected")
		}
		chip.SetText(name)
		if ok {
			chip.SetDot(ToneColor(xo.ToneOK))
		} else {
			chip.SetDot(ToneColor(xo.ToneBad))
		}
	}
}

// SetPool updates the pool filter chip.
func (t *TopBar) SetPool(name string) {
	if name == "" {
		name = tr("All pools")
	}
	for _, chip := range []*Chip{t.poolChip, t.compactPool} {
		if chip == nil {
			continue
		}
		chip.SetText(name)
	}
}

func (t *TopBar) ServerObject() fyne.CanvasObject {
	switch t.mode {
	case 1:
		return t.compactServer
	case 2:
		return t.narrowServer
	default:
		return t.serverChip
	}
}

func (t *TopBar) PoolObject() fyne.CanvasObject {
	switch t.mode {
	case 1:
		return t.compactPool
	case 2:
		return nil
	default:
		return t.poolChip
	}
}

// TopBarColor returns the top bar background from the theme's header surface,
// so it stays distinct from the page background in both light and dark mode.
func TopBarColor() color.Color {
	settings := fyne.CurrentApp().Settings()
	th := settings.Theme()
	variant := settings.ThemeVariant()
	return th.Color(theme.ColorNameHeaderBackground, variant)
}
