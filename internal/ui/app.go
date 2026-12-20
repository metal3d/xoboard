package ui

import (
	"context"
	"image/png"
	"log"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	fxsidebar "fyne.io/x/fyne/widget/sidebar"
	"metal3d.org/autobus"

	"github.com/metal3d/xoboard/internal/install"
	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

const (
	appID = install.AppID

	prefDisableDesktopScale = "ui.disableDesktopScale"

	defaultSidebarWidth   = 260
	defaultInspectorWidth = 660

	authModeToken    = "Token"
	authModePassword = "Username & password"
)

// Options are startup options, mostly useful for deep links and testing.
type Options struct {
	CSD        bool
	Server     string
	Token      string
	TokenFile  string
	User       string
	Password   string
	Insecure   bool
	Pool       string
	View       string
	Select     string
	Tab        string
	Screenshot string
}

// App is the application shell and state machine.
type App struct {
	fyneApp fyne.App
	win     fyne.Window
	bus     autobus.Bus

	client      *xo.Client
	user        xo.User
	server      string
	watcher     *xo.Watcher
	watchStatus xo.WatchStatus
	clusters    clusterStore

	inv         *xo.Inventory
	poolID      string
	currentKey  string
	onOverview  bool
	onAssistant bool

	topbar    *widgets.TopBar
	sidebar   *sidebar
	status    *widgets.StatusBar
	overview  *overview
	list      *widgets.ResourceList
	inspector *inspector
	assistant *assistantPage

	content           *fyne.Container
	main              *fyne.Container
	view              *fxsidebar.Sidebar
	rootStack         *fyne.Container
	dockLayer         *fyne.Container
	dockBody          fyne.CanvasObject
	dockTabs          *container.AppTabs
	dockDetails       *container.TabItem
	dockAssistant     *container.TabItem
	dockPlaceholder   fyne.CanvasObject
	dockOpen          bool
	dockDetailsActive bool
	dockWide          bool
	dockRestoreWidth  float32
	pendingAssistant  bool

	sidebarWidth   float32
	inspectorWidth float32

	theme         fyne.Theme
	scaleDisabled bool
	scaleExplicit bool
	scaleEnvSet   bool
	desktopFactor float64

	watchSub    *busSubscription
	connectSeq  int
	loadSeq     int
	loadRunning bool
	loadPending bool
	quitting    bool
	shortcuts   bool
	tickStarted bool

	startView       string
	startSelect     string
	startTab        string
	startPool       string
	screenshotPath  string
	screenshotTaken bool

	pendingSelectID   string
	pendingSelectName string

	consoleWindows map[string]*consoleWindow

	consoleFullscreen bool
	consoleOverlay    *fyne.Container
	consolePanel      *widgets.ConsolePanel

	connectDraft connectDraft

	installOffered bool
	updateOffered  string
}

type connectDraft struct {
	Name     string
	Server   string
	Token    string
	Username string
	Password string
	Insecure bool
	Remember bool
	Mode     string
	Error    string
}

// New creates the application shell.
func New() *App {
	bus, err := autobus.New()
	if err != nil {
		log.Printf("autobus: %v", err)
	}
	return &App{
		bus:        bus,
		onOverview: true,
	}
}

// Run starts the UI.
func (a *App) Run(opts Options) {
	a.startView = opts.View
	a.startSelect = opts.Select
	a.startTab = opts.Tab
	a.startPool = opts.Pool
	a.screenshotPath = opts.Screenshot
	if opts.CSD {
		// Fyne enables client-side decorations on Wayland only; other
		// platforms keep the system decorations.
		os.Setenv("FYNE_UNDECORATED", "1")
	}
	if err := migrateLegacyAppIDPreferences(); err != nil {
		log.Printf("cannot migrate preferences from %s: %v", previousAppID, err)
	}
	a.fyneApp = app.NewWithID(appID)
	a.fyneApp.SetIcon(xoAppIcon)
	a.fyneApp.Lifecycle().SetOnStopped(a.cleanup)
	a.loadClusterProfiles()
	a.scaleDisabled = a.prefBool(prefDisableDesktopScale)
	a.prepareDesktopScale()
	a.sidebarWidth = float32(a.fyneApp.Preferences().FloatWithFallback("ui.sidebarWidth", defaultSidebarWidth))
	a.inspectorWidth = float32(a.fyneApp.Preferences().FloatWithFallback("ui.inspectorWidth", defaultInspectorWidth))
	if a.sidebarWidth < 190 {
		a.sidebarWidth = defaultSidebarWidth
	}
	if a.inspectorWidth < 420 {
		a.inspectorWidth = defaultInspectorWidth
	}
	a.theme = NewTheme()
	a.fyneApp.Settings().SetTheme(a.theme)

	a.win = a.fyneApp.NewWindow("XOboard")
	a.win.SetIcon(xoAppIcon)
	a.win.SetCloseIntercept(func() {
		a.cleanup()
		a.fyneApp.Quit()
	})
	configureInitialWindow(a.win)
	enforceMobilePortrait(a.win)

	a.buildUI()
	a.fyneApp.Settings().AddListener(func(fyne.Settings) {
		fyne.Do(func() {
			if a.win == nil || a.quitting {
				return
			}
			a.rebuildUI()
		})
	})
	if desktopScaleSupported {
		watchDesktopScale(func(factor float64) {
			fyne.Do(func() {
				a.updateDesktopScale(factor)
			})
		})
	}

	cfg, ok := a.resolveConfig(opts)
	a.fyneApp.Lifecycle().SetOnStarted(func() {
		// OnStarted can fire before the Fyne event loop accepts work, so wait
		// one tick before touching widgets from this lifecycle hook.
		go func() {
			time.Sleep(250 * time.Millisecond)
			fyne.Do(func() {
				if a.quitting {
					return
				}
				if ok {
					a.tryConnect(cfg, nil)
					return
				}
				a.showDisconnectedState()
				a.showConnectDialog("")
			})
		}()
	})

	if !a.tickStarted {
		a.tickStarted = true
		go a.tickLoop()
	}
	if a.screenshotPath == "" {
		a.scheduleInstallOffer(0)
		a.checkForUpdate()
	}

	a.win.ShowAndRun()
}

func (a *App) cleanup() {
	if a.quitting {
		return
	}
	a.quitting = true
	a.exitConsoleFullscreen()
	if a.assistant != nil {
		a.assistant.Cancel()
	}
	a.shutdownConsoleWindows()
	if a.inspector != nil {
		a.inspector.Shutdown()
	}
	a.stopData()
	if a.bus != nil {
		_ = a.bus.Close()
	}
}

// buildUI creates the widget tree. It is called again when the desktop theme
// changes, so it must not reset the application state.
func (a *App) buildUI() {
	a.topbar = widgets.NewTopBar(widgets.TopBarCallbacks{
		OnToggle:   a.toggleSidebar,
		OnServer:   a.showServerMenu,
		OnPool:     a.showPoolMenu,
		OnPalette:  a.showPalette,
		OnRefresh:  func() { a.loadInventory(false) },
		OnSettings: a.showSettings,
	})
	a.sidebar = newSidebar(
		func(key string) {
			a.selectView(key)
			dismissSidebarOnMobile(a.view)
		},
		func() {
			a.showConnectDialog("")
			dismissSidebarOnMobile(a.view)
		},
		func() {
			a.showAbout()
			dismissSidebarOnMobile(a.view)
		},
		func() {
			a.showInstallationDialog()
			dismissSidebarOnMobile(a.view)
		},
	)
	a.list = widgets.NewResourceList(a.openRow, func() { a.loadInventory(false) })
	a.inspector = newInspector(a.closeInspector, a.openObjectByID, a.openConsoleWindow, a.hasConsoleWindow, a.toggleDockWide, a.toggleConsoleFullscreen)
	a.overview = newOverview(a.navigateTo, func() { a.loadInventory(false) })
	a.status = widgets.NewStatusBar()
	if a.assistant == nil {
		a.assistant = newAssistantPage(a)
	}

	a.content = container.NewStack(a.overview.Widget())
	// The right dock (details + assistant tabs) is an overlay, not a split
	// pane: changing the split geometry resizes the window content and leaves
	// the Wayland CSD frame in a broken state (transparent band until
	// maximize/unmaximize).
	a.dockOpen = false
	a.dockDetailsActive = false
	a.onAssistant = false
	a.dockWide = false
	a.dockPlaceholder = newDockPlaceholder()
	a.dockDetails = container.NewTabItem(tr("Details"), a.dockPlaceholder)
	a.dockAssistant = container.NewTabItem(tr("Assistant"), a.assistant.Widget())
	a.dockTabs = container.NewAppTabs(a.dockDetails, a.dockAssistant)
	a.dockTabs.OnSelected = func(item *container.TabItem) {
		a.onAssistant = item == a.dockAssistant
		if a.onAssistant {
			if a.sidebar != nil {
				a.sidebar.SetAssistantStatus("", "")
			}
			if a.assistant != nil {
				a.assistant.RefreshConfig()
				a.assistant.ScrollToBottom()
				a.assistant.FocusInput()
			}
		}
		a.updateTitle()
	}
	a.dockBody, a.dockLayer = a.createDockLayout()
	a.dockLayer.Hide()
	center := container.NewStack(a.content, a.dockLayer)
	a.main = container.NewBorder(a.topbar.Widget(), a.status.Widget(), nil, nil, center)

	a.view = fxsidebar.New(a.main, nil)
	a.view.SetWidth(a.sidebarWidth)
	a.view.SetBreakpoint(a.sidebarWidth + a.main.MinSize().Width)
	side := container.NewBorder(a.sidebar.Header(), a.sidebar.Footer(), nil, nil,
		a.view.NewSideScroll(a.sidebar.Nav()))
	a.view.SetSideContent(side)

	if a.rootStack == nil {
		a.rootStack = container.NewStack(a.view)
	} else {
		layers := []fyne.CanvasObject{a.view}
		if a.consoleOverlay != nil {
			layers = append(layers, a.consoleOverlay)
		}
		a.rootStack.Objects = layers
		a.rootStack.Refresh()
	}
	a.win.SetContent(a.rootStack)

	if a.client != nil {
		a.topbar.SetServer(serverLabel(a.server), true)
		a.topbar.SetPool(a.poolName())
		a.status.SetConnection(true, serverLabel(a.server))
	} else {
		a.topbar.SetServer("", false)
		a.topbar.SetPool(a.poolName())
		a.status.SetConnection(false, tr("not connected"))
	}
	a.status.SetRefreshHint()
	a.status.SetWatch(a.watchStatus)
	a.sidebar.SetActive(a.currentKey)
	a.updateTitle()

	if !a.shortcuts {
		canvas := a.win.Canvas()
		canvas.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyK, Modifier: fyne.KeyModifierControl}, func(fyne.Shortcut) {
			a.showPalette()
		})
		canvas.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyR, Modifier: fyne.KeyModifierControl}, func(fyne.Shortcut) {
			a.loadInventory(false)
		})
		canvas.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyJ, Modifier: fyne.KeyModifierControl}, func(fyne.Shortcut) {
			a.toggleAssistant()
		})
		a.shortcuts = true
	}

	if a.onOverview || a.currentKey == "" {
		a.content.Objects = []fyne.CanvasObject{a.overview.Widget()}
	} else {
		a.content.Objects = []fyne.CanvasObject{a.list.Widget()}
	}
	a.content.Refresh()
	a.refreshCurrentView()
}

func (a *App) updateTitle() {
	title := "XOboard"
	if a.server != "" {
		title += " — " + serverLabel(a.server)
	}
	if a.poolID != "" {
		title += " / " + a.poolName()
	}
	if a.currentKey != "" {
		if def, ok := viewByKey(a.currentKey); ok {
			title += " / " + def.displayLabel()
		}
	}
	if a.onAssistant {
		title += " / " + tr("Assistant")
	}
	if a.win != nil {
		a.win.SetTitle(title)
	}
}

func (a *App) toggleSidebar() {
	if a.view != nil {
		a.view.Toggle()
	}
}

// selectView switches the content pane to a collection or to the overview.
func (a *App) selectView(key string) {
	if key == "" {
		key = "overview"
	}
	if key == "assistant" {
		a.toggleAssistant()
		return
	}
	if key == "overview" {
		a.onOverview = true
		a.currentKey = ""
		a.closeInspector()
		a.sidebar.SetActive("overview")
		a.content.Objects = []fyne.CanvasObject{a.overview.Widget()}
		a.content.Refresh()
		a.refreshCurrentView()
		a.updateTitle()
		return
	}
	def, ok := viewByKey(key)
	if !ok || def.Collection == "" {
		return
	}
	a.onOverview = false
	a.currentKey = key
	a.closeInspector()
	a.sidebar.SetActive(key)
	a.content.Objects = []fyne.CanvasObject{a.list.Widget()}
	a.content.Refresh()
	a.list.ResetFilter()
	a.list.ClearAction()
	if key == "vms" {
		a.list.SetAction("", theme.ContentAddIcon(), a.showCreateVM)
	}
	a.list.SetTitle(def.displayTitle(), a.poolSubtitle())
	a.refreshCurrentView()
	a.updateTitle()
}

func (a *App) openRow(row xo.Row) {
	if a.client == nil {
		return
	}
	if a.startTab != "" {
		a.inspector.SetStartTab(a.startTab)
		a.startTab = ""
	}
	a.showInspector(a.client, a.currentKey, row)
}

// showInspector opens an object in the Details tab of the right dock.
func (a *App) showInspector(client *xo.Client, kind string, row xo.Row) {
	if a.inspector == nil || a.dockTabs == nil {
		return
	}
	a.dockDetailsActive = true
	if a.dockDetails != nil {
		a.dockDetails.Content = a.inspector.Widget()
		a.dockTabs.Refresh()
	}
	a.inspector.Show(client, a.inv, kind, row)
	a.openDock()
	a.dockTabs.Select(a.dockDetails)
	a.onAssistant = false
	a.inspector.UpdateWidenAction(a.dockWide)
	a.updateTitle()
}

func (a *App) closeInspector() {
	a.hideInspector()
	if a.list != nil {
		a.list.ClearSelection()
	}
}

// hideInspector clears the Details tab and stops its live sessions. When the
// dock is showing the Assistant tab it stays open; otherwise it closes.
func (a *App) hideInspector() {
	a.exitConsoleFullscreen()
	if a.inspector != nil {
		a.inspector.Hide()
	}
	a.dockDetailsActive = false
	if a.dockDetails != nil && a.dockPlaceholder != nil {
		a.dockDetails.Content = a.dockPlaceholder
		if a.dockTabs != nil {
			a.dockTabs.Refresh()
		}
	}
	if a.dockOpen && !a.onAssistant {
		a.closeDock()
	}
}

func (a *App) openDock() {
	if a.dockLayer == nil {
		return
	}
	a.dockOpen = true
	a.dockLayer.Show()
}

// selectAssistant opens the right dock on the Assistant tab over the current
// view. The conversation widget and history are owned by the app shell, so
// switching tabs, closing the dock or navigating never loses them.
func (a *App) selectAssistant() {
	if a.assistant == nil || a.dockTabs == nil {
		return
	}
	if !a.assistantConfig().Configured() {
		if a.win == nil {
			return
		}
		a.pendingAssistant = true
		a.showSettingsAt("assistant")
		return
	}
	a.pendingAssistant = false
	a.openDock()
	a.dockTabs.Select(a.dockAssistant)
	a.onAssistant = true
	a.assistant.RefreshConfig()
	a.assistant.UpdateWidenAction()
	a.assistant.ScrollToBottom()
	if a.sidebar != nil {
		a.sidebar.SetAssistantStatus("", "")
	}
	a.updateTitle()
	a.assistant.FocusInput()
}

// closeAssistant closes the whole right dock from the assistant close button.
func (a *App) closeAssistant() {
	a.closeDock()
}

func (a *App) closeDock() {
	a.exitConsoleFullscreen()
	if a.dockLayer != nil {
		a.dockLayer.Hide()
	}
	a.dockOpen = false
	a.onAssistant = false
	a.updateTitle()
}

func (a *App) toggleAssistant() {
	if a.dockOpen && a.onAssistant {
		a.closeAssistant()
		return
	}
	a.selectAssistant()
}

func (a *App) resizeDockBy(dx float32) {
	if a.dockLayer == nil {
		return
	}
	size := a.dockLayer.Size()
	if size.Width <= 0 {
		return
	}
	width := clampDockWidth(size.Width, a.inspectorWidth-dx)
	if width == a.inspectorWidth {
		return
	}
	a.inspectorWidth = width
	a.dockWide = false
	a.applyWidths()
}

func (a *App) toggleDockWide() {
	if a.dockLayer == nil {
		return
	}
	if !a.dockWide {
		available := a.dockLayer.Size().Width
		if available <= 0 {
			available = 1000
		}
		a.dockRestoreWidth = a.inspectorWidth
		a.inspectorWidth = clampDockWidth(available, available*maxDockFraction)
		a.dockWide = true
	} else {
		if a.dockRestoreWidth > 0 {
			a.inspectorWidth = a.dockRestoreWidth
		}
		a.dockWide = false
	}
	a.applyWidths()
}

// navigateTo opens a collection and selects the first object with that name.
func (a *App) navigateTo(kind, name string) {
	if kind == "Storage" {
		kind = "srs"
	}
	key := strings.ToLower(kind)
	switch key {
	case "vm":
		key = "vms"
	case "host":
		key = "hosts"
	case "pool":
		key = "pools"
	case "sr":
		key = "srs"
	case "network":
		key = "networks"
	case "task":
		key = "tasks"
	}
	if _, ok := viewByKey(key); !ok || key == "overview" {
		return
	}
	a.pendingSelectName = name
	a.pendingSelectID = ""
	a.selectView(key)
}

// openObjectByID opens a collection and selects one object by identifier.
func (a *App) openObjectByID(kind, id string) {
	if _, ok := viewByKey(kind); !ok {
		return
	}
	a.pendingSelectID = id
	a.pendingSelectName = ""
	a.selectView(kind)
}

// refreshCurrentView renders the current inventory into the active pane.
func (a *App) refreshCurrentView() {
	a.updateCounts()
	a.sidebar.SetActive(sidebarKey(a.onOverview, a.currentKey))
	if a.client != nil {
		a.topbar.SetServer(serverLabel(a.server), true)
		a.topbar.SetPool(a.poolName())
		a.status.SetConnection(true, serverLabel(a.server))
	}
	if a.inv == nil {
		return
	}
	if a.onOverview {
		a.overview.SetContext(serverLabel(a.server), a.user.DisplayName(), a.poolSubtitle())
		a.overview.SetInventory(a.inv, a.poolID)
		return
	}
	if a.currentKey == "" {
		return
	}
	def, table, ok := tableFor(a.currentKey, a.inv, a.poolID)
	if !ok {
		return
	}
	a.list.SetTitle(def.displayTitle(), a.poolSubtitle())
	a.list.SetData(table)
	a.applyPendingSelection()
}

func (a *App) applyPendingSelection() {
	if a.pendingSelectID != "" {
		id := a.pendingSelectID
		a.pendingSelectID = ""
		a.list.SelectByID(id)
		return
	}
	if a.pendingSelectName != "" {
		// A pending name comes from a one-shot navigation (startup selection,
		// overview problem or palette). Try it once: retrying it on every
		// inventory refresh could steal the selection from the user minutes
		// later if the name was not visible at that moment.
		name := a.pendingSelectName
		a.pendingSelectName = ""
		a.list.SelectByName(name)
	}
}

func sidebarKey(overview bool, key string) string {
	if overview || key == "" {
		return "overview"
	}
	return key
}

func (a *App) updateCounts() {
	if a.sidebar == nil || a.inv == nil {
		return
	}
	counts := map[string]int{}
	for _, def := range viewDefs {
		if def.Collection == "" {
			continue
		}
		if _, table, ok := tableFor(def.Key, a.inv, a.poolID); ok {
			counts[def.Key] = len(table.Rows)
		}
	}
	a.sidebar.SetCounts(counts["vms"], counts["hosts"], counts["pools"], counts["srs"], counts["networks"], counts["tasks"])
}

func (a *App) poolName() string {
	if a.poolID == "" {
		return tr("All pools")
	}
	if a.inv != nil {
		if name := a.inv.PoolName(a.poolID); name != "" {
			return name
		}
	}
	return xo.ShortID(a.poolID)
}

func (a *App) poolSubtitle() string {
	if a.poolID == "" {
		return tr("All pools")
	}
	return trf("Pool %s", a.poolName())
}

func (a *App) setPool(id string) {
	if a.poolID == id {
		return
	}
	a.poolID = id
	if a.inv != nil && id != "" {
		if _, ok := a.inv.Pool(id); !ok {
			a.poolID = ""
		}
	}
	a.topbar.SetPool(a.poolName())
	a.closeInspector()
	if a.inv != nil {
		a.updateCounts()
	}
	a.refreshCurrentView()
	a.updateTitle()
	if a.fyneApp != nil {
		a.fyneApp.Preferences().SetString("pool", a.poolID)
	}
}

func (a *App) showPoolMenu() {
	object := a.topbar.PoolObject()
	if object == nil {
		return
	}
	item := func(label, value string) *fyne.MenuItem {
		entry := fyne.NewMenuItem(label, func() { a.setPool(value) })
		if a.poolID == value {
			entry.Icon = theme.ConfirmIcon()
		}
		return entry
	}
	items := []*fyne.MenuItem{item(tr("All pools"), "")}
	if a.inv == nil || len(a.inv.Pools) == 0 {
		items = append(items, fyne.NewMenuItemSeparator(), fyne.NewMenuItem(tr("No pool available"), nil))
	} else {
		items = append(items, fyne.NewMenuItemSeparator())
		pools := slices.Clone(a.inv.Pools)
		slices.SortStableFunc(pools, func(a, b xo.Pool) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
		for _, pool := range pools {
			items = append(items, item(pool.Name, pool.ID))
		}
	}
	menu := fyne.NewMenu("", items...)
	widget.ShowPopUpMenuAtRelativePosition(menu, a.win.Canvas(), fyne.NewPos(0, 38), object)
}

func (a *App) showServerMenu() {
	items := []*fyne.MenuItem{
		fyne.NewMenuItem(tr("Connection settings…"), func() { a.showConnectDialog("") }),
		fyne.NewMenuItem(tr("Refresh now"), func() { a.loadInventory(false) }),
	}
	if len(a.clusters.Clusters) > 0 {
		profiles := slices.Clone(a.clusters.Clusters)
		slices.SortFunc(profiles, func(a, b clusterProfile) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
		savedItems := make([]*fyne.MenuItem, 0, len(profiles))
		for _, profile := range profiles {
			profile := profile
			label := profile.Name
			if label == "" {
				label = serverLabel(profile.Server)
			}
			item := fyne.NewMenuItem(label, func() { a.openSavedCluster(profile) })
			if a.client != nil && clusterKey(a.server) == clusterKey(profile.Server) {
				item.Icon = theme.ConfirmIcon()
			}
			savedItems = append(savedItems, item)
		}
		saved := fyne.NewMenuItem(tr("Saved clusters"), nil)
		saved.ChildMenu = fyne.NewMenu("", savedItems...)
		items = append(items, fyne.NewMenuItemSeparator(), saved)
	}
	if a.server != "" {
		items = append(items,
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem(trf("Server: %s", a.server), nil),
		)
	}
	items = append(items,
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem(tr("About…"), a.showAbout),
	)
	menu := fyne.NewMenu("", items...)
	widget.ShowPopUpMenuAtRelativePosition(menu, a.win.Canvas(), fyne.NewPos(0, 38), a.topbar.ServerObject())
}

// openSavedCluster switches to a saved cluster. A remembered token connects
// directly; otherwise the settings dialog opens with the cluster prefilled.
func (a *App) openSavedCluster(profile clusterProfile) {
	remember := profile.Remember
	a.connectDraft = connectDraft{
		Name:     profile.Name,
		Server:   profile.Server,
		Username: profile.Username,
		Insecure: profile.Insecure,
		Remember: profile.Remember,
		Mode:     authModeToken,
	}
	if profile.Token == "" {
		if profile.Username != "" {
			a.connectDraft.Mode = authModePassword
		}
		a.showConnectDialog("")
		return
	}
	cfg := xo.Config{
		Server:   profile.Server,
		Token:    profile.Token,
		Insecure: profile.Insecure,
		Timeout:  30 * time.Second,
	}
	a.tryConnect(cfg, &remember)
}

func (a *App) showDisconnectedState() {
	a.overview.Reset()
	a.overview.SetMessage(tr("Not connected. Open Connection… to sign in to Xen Orchestra."))
	a.status.SetConnection(false, tr("not connected"))
	a.status.SetWatch(xo.WatchStatus{Mode: "stopped"})
}

// saveConnectionPreferences stores the active connection and updates its saved
// cluster. A nil remember pointer means an automatic reconnection: it keeps the
// token that was already stored for this cluster.
func (a *App) saveConnectionPreferences(cfg xo.Config, remember *bool) {
	if a.fyneApp == nil {
		return
	}
	prefs := a.fyneApp.Preferences()
	prefs.SetString("server", cfg.Server)
	prefs.SetString("username", cfg.Username)
	prefs.SetBool("insecure", cfg.Insecure)
	prefs.RemoveValue("token")
	prefs.RemoveValue("rememberToken")

	profile, exists := a.clusters.profile(cfg.Server)
	if !exists {
		profile = clusterProfile{
			Server:   normalizeClusterServer(cfg.Server),
			Name:     strings.TrimSpace(a.connectDraft.Name),
			Username: cfg.Username,
			Insecure: cfg.Insecure,
		}
	}
	if remember != nil {
		profile.Server = normalizeClusterServer(cfg.Server)
		profile.Username = cfg.Username
		profile.Insecure = cfg.Insecure
		if name := strings.TrimSpace(a.connectDraft.Name); name != "" {
			profile.Name = name
		}
		profile.Token = ""
		profile.Remember = false
		if *remember && cfg.Token != "" {
			profile.Token = cfg.Token
			profile.Remember = true
		}
	}
	a.clusters.put(profile)
	a.clusters.Active = profile.Server
	if err := a.saveClusterProfiles(); err != nil {
		log.Printf("cannot save the cluster profile: %v", err)
		return
	}
	if remember != nil || profile.Token != "" {
		if err := clearLegacyToken(); err != nil {
			log.Printf("cannot remove the legacy token: %v", err)
		}
	}
}

// resolveConfig merges CLI flags, environment variables, saved clusters and
// preferences.
func (a *App) resolveConfig(opts Options) (xo.Config, bool) {
	active, hasActive := a.clusters.activeProfile()
	server := firstNonEmpty(opts.Server, os.Getenv("XOBOARD_SERVER"))
	if server == "" {
		if hasActive {
			server = active.Server
		} else {
			server = a.prefString("server")
		}
	}
	profile, hasProfile := a.clusters.profile(server)
	if hasProfile {
		server = profile.Server
	}

	cfg := xo.Config{Server: server}
	token := firstNonEmpty(opts.Token, os.Getenv("XOBOARD_TOKEN"))
	tokenFile := firstNonEmpty(opts.TokenFile, os.Getenv("XOBOARD_TOKEN_FILE"))
	if token == "" && tokenFile != "" {
		if data, err := os.ReadFile(tokenFile); err == nil {
			token = strings.TrimSpace(string(data))
		}
	}
	username := firstNonEmpty(opts.User, os.Getenv("XOBOARD_USER"))
	password := firstNonEmpty(opts.Password, os.Getenv("XOBOARD_PASSWORD"))
	explicitCredentials := username != "" || password != ""
	if token == "" && !explicitCredentials {
		switch {
		case hasProfile:
			token = profile.Token
		case len(a.clusters.Clusters) == 0:
			token = loadLegacyToken()
		}
	}
	if username == "" {
		if hasProfile {
			username = profile.Username
		} else {
			username = a.prefString("username")
		}
	}
	cfg.Token = token
	cfg.Username = username
	cfg.Password = password
	insecure := opts.Insecure || envBool("XOBOARD_INSECURE")
	if !insecure {
		if hasProfile {
			insecure = profile.Insecure
		} else {
			insecure = a.prefBool("insecure")
		}
	}
	cfg.Insecure = insecure
	if cfg.Token != "" {
		cfg.Username = ""
		cfg.Password = ""
	}
	if a.startPool == "" {
		a.startPool = a.prefString("pool")
	}
	ok := cfg.Server != "" && (cfg.Token != "" || (cfg.Username != "" && cfg.Password != ""))
	return cfg, ok
}

// resolvePoolID accepts a pool identifier or a case-insensitive pool name.
func resolvePoolID(inv *xo.Inventory, value string) string {
	if inv == nil || value == "" {
		return ""
	}
	if _, ok := inv.Pool(value); ok {
		return value
	}
	for _, pool := range inv.Pools {
		if strings.EqualFold(pool.Name, value) {
			return pool.ID
		}
	}
	return ""
}

// prepareDesktopScale exposes the desktop text scaling factor through
// FYNE_SCALE before Fyne creates the application. An explicit FYNE_SCALE wins.
func (a *App) prepareDesktopScale() {
	a.scaleExplicit = os.Getenv("FYNE_SCALE") != ""
	if a.scaleExplicit || a.scaleDisabled {
		return
	}
	factor, ok := readDesktopScale()
	if !ok {
		return
	}
	a.desktopFactor = factor
	a.setDesktopScaleEnv(factor)
}

// setDesktopScaleEnv updates FYNE_SCALE and reports whether it changed.
func (a *App) setDesktopScaleEnv(factor float64) bool {
	if nearlyEqualScale(factor, 1) {
		if !a.scaleEnvSet {
			return false
		}
		if err := os.Unsetenv("FYNE_SCALE"); err != nil {
			log.Printf("cannot clear FYNE_SCALE: %v", err)
			return false
		}
		a.scaleEnvSet = false
		return true
	}
	value := scaleEnvValue(factor)
	if os.Getenv("FYNE_SCALE") == value {
		a.scaleEnvSet = true
		return false
	}
	if err := os.Setenv("FYNE_SCALE", value); err != nil {
		log.Printf("cannot set FYNE_SCALE: %v", err)
		return false
	}
	a.scaleEnvSet = true
	return true
}

// updateDesktopScale runs on the Fyne thread when the portal reports a change.
func (a *App) updateDesktopScale(factor float64) {
	if a.quitting || a.scaleExplicit {
		return
	}
	if nearlyEqualScale(factor, a.desktopFactor) {
		return
	}
	a.desktopFactor = factor
	if a.scaleDisabled {
		return
	}
	if a.setDesktopScaleEnv(factor) {
		a.reapplyScale()
	}
}

// applyScalePreference applies the Settings checkbox immediately.
func (a *App) applyScalePreference() {
	if a.scaleExplicit {
		return
	}
	if a.scaleDisabled {
		if !a.scaleEnvSet {
			return
		}
		if err := os.Unsetenv("FYNE_SCALE"); err != nil {
			log.Printf("cannot clear FYNE_SCALE: %v", err)
			return
		}
		a.scaleEnvSet = false
		a.reapplyScale()
		return
	}
	if a.desktopFactor <= 0 {
		factor, ok := readDesktopScale()
		if !ok {
			return
		}
		a.desktopFactor = factor
	}
	if a.setDesktopScaleEnv(a.desktopFactor) {
		a.reapplyScale()
	}
}

// reapplyScale asks Fyne to recalculate the window scale. Fyne has no public
// SetScale, but applying the current theme triggers the driver's scale refresh.
func (a *App) reapplyScale() {
	if a.fyneApp == nil || a.theme == nil || a.quitting {
		return
	}
	fyne.Do(func() {
		if a.quitting {
			return
		}
		a.fyneApp.Settings().SetTheme(a.theme)
	})
}

func (a *App) prefString(key string) string {
	if a.fyneApp == nil {
		return ""
	}
	return a.fyneApp.Preferences().String(key)
}

// prefBool reads a boolean preference. The string fallback keeps values
// written by older versions usable.
func (a *App) prefBool(key string) bool {
	if a.fyneApp == nil {
		return false
	}
	prefs := a.fyneApp.Preferences()
	return prefs.Bool(key) || strings.EqualFold(strings.TrimSpace(prefs.String(key)), "true")
}

// tryConnect validates the credentials before adopting the client. The SDK
// logs in on creation for username/password connections, so this runs off the
// UI thread.
func (a *App) tryConnect(cfg xo.Config, remember *bool) {
	a.status.SetMessage(tr("Connecting…"), xo.ToneInfo)
	go func() {
		client, err := xo.NewClient(cfg)
		if err != nil {
			fyne.Do(func() {
				if a.quitting {
					return
				}
				a.showConnectDialog(xo.FriendlyError(err))
			})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		user, err := client.Me(ctx)
		fyne.Do(func() {
			if a.quitting {
				return
			}
			if err != nil {
				a.status.SetMessage(xo.FriendlyError(err), xo.ToneBad)
				a.showConnectDialog(xo.FriendlyError(err))
				return
			}
			a.connect(client, user, remember)
		})
	}()
}

func (a *App) connect(client *xo.Client, user xo.User, remember *bool) {
	a.connectSeq++
	seq := a.connectSeq
	if a.assistant != nil {
		a.assistant.Cancel()
	}
	a.closeConsoleWindows()
	a.stopData()
	a.client = client
	a.user = user
	nextServer := client.Config().Server
	if a.server != "" && clusterKey(a.server) != clusterKey(nextServer) {
		a.poolID = ""
	}
	a.server = nextServer
	a.inv = nil
	a.status.SetMessage("", xo.ToneNeutral)
	a.overview.Reset()
	savedCfg := client.Config()
	if savedCfg.Token == "" {
		// Username/password sessions can still remember the token issued by
		// the SDK login; the password itself is never stored.
		savedCfg.Token = client.SessionToken()
	}
	a.saveConnectionPreferences(savedCfg, remember)
	a.topbar.SetServer(serverLabel(a.server), true)
	a.topbar.SetPool(a.poolName())
	a.status.SetConnection(true, serverLabel(a.server))
	a.overview.SetContext(serverLabel(a.server), user.DisplayName(), a.poolSubtitle())
	a.updateTitle()

	if a.startPool != "" {
		a.poolID = a.startPool
		a.startPool = ""
	}
	key := a.startView
	if key == "" {
		key = "overview"
	}
	a.selectView(key)
	if a.startSelect != "" {
		a.pendingSelectName = a.startSelect
		a.startSelect = ""
	}

	a.watchStatus = xo.WatchStatus{Mode: "stopped"}
	a.watcher = xo.NewWatcher(client, a.bus, func(status xo.WatchStatus) {
		fyne.Do(func() {
			if a.quitting || a.connectSeq != seq {
				return
			}
			a.watchStatus = status
			a.status.SetWatch(status)
		})
	})
	a.watcher.Start(context.Background())
	a.watchSub = subscribe(a.bus, xo.Collections, 750*time.Millisecond, func() {
		a.loadInventory(true)
	})

	a.loadInventory(false)
}

func (a *App) stopData() {
	a.watchStatus = xo.WatchStatus{Mode: "stopped"}
	if a.watchSub != nil {
		a.watchSub.stop()
		a.watchSub = nil
	}
	if a.watcher != nil {
		a.watcher.Stop()
		a.watcher = nil
	}
}

// loadInventory reloads the whole inventory. Background reloads (quiet) are
// dropped while a load is already running and replayed afterwards.
func (a *App) loadInventory(quiet bool) {
	if a.client == nil {
		return
	}
	if a.loadRunning {
		if quiet {
			a.loadPending = true
			return
		}
	}
	a.loadSeq++
	seq := a.loadSeq
	client := a.client
	a.loadRunning = true
	if !quiet {
		a.status.SetMessage(tr("Refreshing…"), xo.ToneInfo)
		if a.onOverview {
			a.overview.SetLoading(true)
		} else {
			a.list.SetLoading(true)
		}
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		inv, err := client.Inventory(ctx)
		fyne.Do(func() {
			if seq == a.loadSeq {
				a.loadRunning = false
			}
			if seq != a.loadSeq || client != a.client || a.quitting {
				return
			}
			if err != nil {
				a.status.SetMessage(xo.FriendlyError(err), xo.ToneBad)
				if a.onOverview {
					a.overview.SetLoading(false)
					if a.inv == nil {
						a.overview.SetError(err)
					}
				} else {
					a.list.SetError(err)
				}
			} else {
				a.inv = inv
				a.status.SetUpdated(inv.Fetched)
				a.status.SetMessage("", xo.ToneNeutral)
				a.overview.SetLoading(false)
				if a.startPool != "" {
					a.poolID = resolvePoolID(inv, a.startPool)
					a.startPool = ""
				}
				if a.poolID != "" {
					if _, ok := inv.Pool(a.poolID); !ok {
						a.poolID = ""
						a.topbar.SetPool(tr("All pools"))
					}
				}
				a.refreshCurrentView()
				a.scheduleScreenshot()
			}
			if a.loadPending {
				a.loadPending = false
				a.loadInventory(true)
			}
		})
	}()
}

// scheduleScreenshot is a development helper: it captures the window canvas
// once the first inventory is rendered, writes a PNG and quits.
func (a *App) scheduleScreenshot() {
	if a.screenshotPath == "" || a.screenshotTaken {
		return
	}
	a.screenshotTaken = true
	path := a.screenshotPath
	time.AfterFunc(1200*time.Millisecond, func() {
		fyne.Do(func() {
			if a.win == nil {
				a.fyneApp.Quit()
				return
			}
			image := a.win.Canvas().Capture()
			if image == nil {
				log.Printf("screenshot: empty canvas")
				a.fyneApp.Quit()
				return
			}
			file, err := os.Create(path)
			if err != nil {
				log.Printf("screenshot: %v", err)
				a.fyneApp.Quit()
				return
			}
			if err := png.Encode(file, image); err != nil {
				log.Printf("screenshot: %v", err)
			}
			_ = file.Close()
			a.fyneApp.Quit()
		})
	})
}

func (a *App) tickLoop() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		if a.quitting {
			return
		}
		fyne.Do(func() {
			if a.client == nil || a.quitting {
				return
			}
			a.loadInventory(true)
		})
	}
}

func (a *App) rebuildUI() {
	a.hideInspector()
	assistantOpen := a.onAssistant
	assistantBadge := ""
	var assistantColor fyne.ThemeColorName
	if a.sidebar != nil {
		assistantBadge = a.sidebar.assistantBadge
		assistantColor = a.sidebar.assistantColor
	}
	a.buildUI()
	if a.sidebar != nil {
		a.sidebar.SetAssistantStatus(assistantBadge, assistantColor)
	}
	if assistantOpen {
		a.selectAssistant()
	}
}

func serverLabel(server string) string {
	parsed, err := url.Parse(server)
	if err != nil || parsed.Host == "" {
		return server
	}
	return parsed.Host
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func envBool(key string) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return value == "1" || value == "true" || value == "yes" || value == "on"
}
