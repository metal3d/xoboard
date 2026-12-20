package ui

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

// showConnectDialog is kept as a small alias: the connection fields live in the
// same Settings dialog as the interface preferences.
func (a *App) showConnectDialog(message string) {
	a.connectDraft.Error = message
	a.showSettingsAt("interface")
}

func (a *App) showSettings() {
	a.connectDraft.Error = ""
	a.showSettingsAt("interface")
}

func (a *App) showSettingsDialog(message string) {
	a.connectDraft.Error = message
	a.showSettingsAt("interface")
}

// showSettingsAt displays the saved clusters, connection fields, interface
// preferences and assistant settings. It doubles as the initial connection
// dialog.
func (a *App) showSettingsAt(initialTab string) {
	if a.win == nil {
		return
	}
	draft := a.settingsDraft()

	nameEntry := widget.NewEntry()
	nameEntry.SetText(draft.Name)
	nameEntry.SetPlaceHolder(tr("Optional label, for example Production"))

	serverEntry := widget.NewEntry()
	serverEntry.SetText(draft.Server)
	serverEntry.SetPlaceHolder("https://xo.example.org")

	tokenEntry := widget.NewPasswordEntry()
	tokenEntry.SetText(draft.Token)
	tokenEntry.SetPlaceHolder(tr("Authentication token"))

	usernameEntry := widget.NewEntry()
	usernameEntry.SetText(draft.Username)
	usernameEntry.SetPlaceHolder("admin@example.org")

	passwordEntry := widget.NewPasswordEntry()
	passwordEntry.SetText(draft.Password)
	passwordEntry.SetPlaceHolder(tr("Password (never stored)"))

	insecure := widget.NewCheck(tr("Skip TLS certificate verification"), nil)
	insecure.SetChecked(draft.Insecure)
	remember := widget.NewCheck(tr("Remember the token on this computer"), nil)
	remember.SetChecked(draft.Remember || (rememberTokenByDefault() && draft.Token == ""))

	tokenModeLabel := tr(authModeToken)
	passwordModeLabel := tr(authModePassword)
	mode := widget.NewRadioGroup([]string{tokenModeLabel, passwordModeLabel}, nil)
	mode.Horizontal = !compactSettingsLayout()
	if draft.Mode == authModePassword {
		mode.SetSelected(passwordModeLabel)
	} else {
		mode.SetSelected(tokenModeLabel)
	}
	selectedAuthMode := func() string {
		if mode.Selected == passwordModeLabel {
			return authModePassword
		}
		return authModeToken
	}

	compact := compactSettingsLayout()
	formRow := settingsFormRow
	tokenRow := formRow(tr("Token"), tokenEntry)
	userRow := formRow(tr("Username"), usernameEntry)
	passwordRow := formRow(tr("Password"), passwordEntry)

	applyMode := func(value string) {
		if value == passwordModeLabel {
			tokenRow.Hide()
			userRow.Show()
			passwordRow.Show()
		} else {
			tokenRow.Show()
			userRow.Hide()
			passwordRow.Hide()
		}
		remember.Enable()
	}
	mode.OnChanged = applyMode
	applyMode(mode.Selected)

	authBox := container.NewVBox(
		formRow(tr("Authentication"), mode),
		tokenRow,
		userRow,
		passwordRow,
	)

	labels, byLabel := a.clusters.choices()
	clusterSelect := widget.NewSelect(labels, nil)
	clusterSelect.PlaceHolder = tr("No saved cluster yet")
	clusterByLabel := byLabel
	selectedServer := ""
	if profile, ok := a.clusters.profile(draft.Server); ok {
		selectedServer = profile.Server
	}
	labelFor := func(server string) string {
		key := clusterKey(server)
		for label, value := range clusterByLabel {
			if clusterKey(value) == key {
				return label
			}
		}
		return ""
	}
	if label := labelFor(selectedServer); label != "" {
		clusterSelect.SetSelected(label)
	}
	if len(labels) == 0 {
		clusterSelect.Disable()
	}

	saveCluster := widget.NewButtonWithIcon(tr("Save"), theme.DocumentSaveIcon(), nil)
	forgetCluster := widget.NewButtonWithIcon(tr("Forget"), theme.DeleteIcon(), nil)
	savedStatus := mutedLabel("")
	savedHint := mutedLabel(tr("Select a saved cluster, or connect to add the current one."))
	savedHint.Wrapping = fyne.TextWrapWord
	if selectedServer == "" {
		forgetCluster.Disable()
	}

	var refreshClusters func(string)
	refreshClusters = func(server string) {
		labels, byLabel = a.clusters.choices()
		clusterByLabel = byLabel
		clusterSelect.SetOptions(labels)
		selectedServer = server
		if len(labels) == 0 {
			clusterSelect.ClearSelected()
			clusterSelect.Disable()
		} else {
			clusterSelect.Enable()
			if label := labelFor(server); label != "" {
				clusterSelect.SetSelected(label)
			} else {
				clusterSelect.ClearSelected()
			}
		}
		clusterSelect.Refresh()
		if _, ok := a.clusters.profile(server); ok {
			forgetCluster.Enable()
		} else {
			forgetCluster.Disable()
		}
	}

	clusterSelect.OnChanged = func(label string) {
		server, ok := clusterByLabel[label]
		if !ok {
			return
		}
		profile, ok := a.clusters.profile(server)
		if !ok {
			return
		}
		selectedServer = profile.Server
		nameEntry.SetText(profile.Name)
		serverEntry.SetText(profile.Server)
		usernameEntry.SetText(profile.Username)
		passwordEntry.SetText("")
		if profile.Remember {
			tokenEntry.SetText(profile.Token)
		} else {
			tokenEntry.SetText("")
		}
		insecure.SetChecked(profile.Insecure)
		remember.SetChecked(profile.Remember)
		if profile.Token != "" {
			mode.SetSelected(tokenModeLabel)
		} else if profile.Username != "" {
			mode.SetSelected(passwordModeLabel)
		}
		savedStatus.SetText("")
		forgetCluster.Enable()
	}

	saveCluster.OnTapped = func() {
		server := normalizeClusterServer(serverEntry.Text)
		if server == "" {
			savedStatus.SetText(tr("Enter a server URL first."))
			return
		}
		token := ""
		if selectedAuthMode() == authModeToken && remember.Checked {
			token = strings.TrimSpace(tokenEntry.Text)
		}
		profile := clusterProfile{
			Name:     strings.TrimSpace(nameEntry.Text),
			Server:   server,
			Username: strings.TrimSpace(usernameEntry.Text),
			Insecure: insecure.Checked,
			Token:    token,
			Remember: token != "",
		}
		a.clusters.put(profile)
		if err := a.saveClusterProfiles(); err != nil {
			savedStatus.SetText(trf("Cannot save: %s", err))
			return
		}
		selectedServer = profile.Server
		refreshClusters(selectedServer)
		savedStatus.SetText(tr("Cluster saved."))
	}

	forgetCluster.OnTapped = func() {
		if selectedServer == "" {
			savedStatus.SetText(tr("Select a saved cluster first."))
			return
		}
		if !a.clusters.remove(selectedServer) {
			savedStatus.SetText(tr("This cluster is not saved."))
			return
		}
		if err := a.saveClusterProfiles(); err != nil {
			savedStatus.SetText(trf("Cannot save: %s", err))
			return
		}
		if a.fyneApp != nil && clusterKey(a.prefString("server")) == clusterKey(selectedServer) {
			prefs := a.fyneApp.Preferences()
			prefs.RemoveValue("server")
			prefs.RemoveValue("username")
			prefs.RemoveValue("insecure")
		}
		refreshClusters("")
		savedStatus.SetText(tr("Cluster forgotten."))
	}

	savedRow := container.NewBorder(nil, nil, nil,
		container.NewHBox(saveCluster, forgetCluster), clusterSelect)
	if compact {
		savedRow = container.NewVBox(clusterSelect, container.NewHBox(saveCluster, forgetCluster))
	}
	savedBox := container.NewVBox(savedRow, savedStatus, savedHint)

	navSlider := widget.NewSlider(200, 380)
	navSlider.Step = 10
	navSlider.SetValue(float64(a.sidebarWidth))
	inspectorSlider := widget.NewSlider(360, 1600)
	inspectorSlider.Step = 20
	inspectorSlider.SetValue(float64(a.inspectorWidth))
	navValue := mutedLabel(fmt.Sprintf("%.0f px", a.sidebarWidth))
	inspectorValue := mutedLabel(fmt.Sprintf("%.0f px", a.inspectorWidth))
	navSlider.OnChanged = func(value float64) { navValue.SetText(fmt.Sprintf("%.0f px", value)) }
	inspectorSlider.OnChanged = func(value float64) { inspectorValue.SetText(fmt.Sprintf("%.0f px", value)) }

	scaleCheck := widget.NewCheck(tr("Do not scale the interface with the desktop font size"), nil)
	scaleCheck.SetChecked(a.scaleDisabled)
	scaleHint := mutedLabel(tr("When unchecked, XOboard follows the desktop text scaling factor on Linux."))
	scaleHint.Wrapping = fyne.TextWrapWord
	switch {
	case !desktopScaleSupported:
		scaleCheck.Disable()
		scaleHint.SetText(tr("Desktop font scaling is detected on Linux only."))
	case a.scaleExplicit:
		scaleCheck.Disable()
		scaleHint.SetText(tr("FYNE_SCALE is set in the environment; the desktop factor is ignored."))
	}

	sliderRow := func(label string, slider *widget.Slider, value *widget.Label) fyne.CanvasObject {
		if compact {
			header := container.NewBorder(nil, nil, mutedLabel(label), value)
			return container.NewVBox(header, slider)
		}
		return container.NewBorder(nil, nil,
			container.New(layout.NewGridWrapLayout(fyne.NewSize(130, 30)), mutedLabel(label)),
			container.New(layout.NewGridWrapLayout(fyne.NewSize(64, 30)), value),
			slider,
		)
	}
	interfaceItems := []fyne.CanvasObject{}
	if !compact {
		interfaceItems = append(interfaceItems,
			scaleCheck,
			scaleHint,
			sliderRow(tr("Sidebar"), navSlider, navValue),
			sliderRow(tr("Right panel"), inspectorSlider, inspectorValue),
		)
	}
	interfaceBox := container.NewVBox(interfaceItems...)

	var errorObject fyne.CanvasObject
	if draft.Error != "" {
		errorLabel := widget.NewLabel(draft.Error)
		errorLabel.Wrapping = fyne.TextWrapWord
		errorLabel.Importance = widget.DangerImportance
		errorObject = container.NewBorder(nil, nil, container.NewCenter(statusDot(xo.ToneBad)), nil, errorLabel)
	}

	hint := mutedLabel(tr("XOboard only reads Xen Orchestra. The token can be created with `xo-cli create-token`, or read from a file with -token-file."))
	hint.Wrapping = fyne.TextWrapWord

	contentObjects := make([]fyne.CanvasObject, 0, 14)
	if errorObject != nil {
		contentObjects = append(contentObjects, errorObject)
	}
	contentObjects = append(contentObjects,
		widgets.SectionTitle(tr("Saved clusters")),
		savedBox,
		widgets.SectionTitle(tr("Xen Orchestra")),
		formRow(tr("Name"), nameEntry),
		formRow(tr("Server"), serverEntry),
		authBox,
		insecure,
		remember,
		widgets.SectionTitle(tr("Interface")),
		interfaceBox,
		hint,
	)
	content := container.NewVBox(contentObjects...)

	scroll := container.NewVScroll(container.New(layout.NewCustomPaddedLayout(6, 8, 4, 12), content))
	if compact {
		scroll.SetMinSize(fyne.NewSize(0, 360))
	} else {
		scroll.SetMinSize(fyne.NewSize(560, 360))
	}
	interfaceTab := widgets.NewWheelScroll(scroll).Widget()
	assistantPanel := a.newAssistantSettingsPanel()
	tabs := container.NewAppTabs(
		container.NewTabItem(tr("Interface"), interfaceTab),
		container.NewTabItem(tr("Assistant"), assistantPanel.root),
	)
	if initialTab == "assistant" {
		tabs.SelectIndex(1)
	} else {
		tabs.SelectIndex(0)
	}

	confirmLabel := tr("Connect")
	if a.client != nil {
		confirmLabel = tr("Save & connect")
	}
	if compact {
		if a.client != nil {
			confirmLabel = tr("Save")
		} else {
			confirmLabel = tr("Connect")
		}
	}
	d := dialog.NewCustomConfirm(tr("Settings"), confirmLabel, tr("Cancel"), tabs, func(ok bool) {
		if assistantPanel.cancel != nil {
			assistantPanel.cancel()
		}
		openAssistant := a.pendingAssistant
		a.pendingAssistant = false
		if !ok {
			if a.client == nil {
				a.showDisconnectedState()
			}
			return
		}
		a.applyAssistantSettings(assistantPanel, openAssistant)
		if a.assistant != nil && a.onAssistant && a.assistantConfig().Configured() {
			time.AfterFunc(100*time.Millisecond, func() {
				if fyne.CurrentApp() == nil {
					return
				}
				fyne.Do(func() {
					if a.onAssistant && a.assistant != nil {
						a.assistant.FocusInput()
					}
				})
			})
		}
		a.sidebarWidth = float32(navSlider.Value)
		a.inspectorWidth = float32(inspectorSlider.Value)
		a.dockWide = false
		a.applyWidths()
		scaleChanged := scaleCheck.Checked != a.scaleDisabled
		a.scaleDisabled = scaleCheck.Checked
		if a.fyneApp != nil {
			prefs := a.fyneApp.Preferences()
			prefs.SetFloat("ui.sidebarWidth", float64(a.sidebarWidth))
			prefs.SetFloat("ui.inspectorWidth", float64(a.inspectorWidth))
			prefs.SetBool(prefDisableDesktopScale, a.scaleDisabled)
		}
		cfg := xo.Config{
			Server:   normalizeClusterServer(serverEntry.Text),
			Insecure: insecure.Checked,
			Timeout:  30 * time.Second,
		}
		rememberToken := remember.Checked
		if selectedAuthMode() == authModePassword {
			cfg.Username = strings.TrimSpace(usernameEntry.Text)
			cfg.Password = passwordEntry.Text
		} else {
			cfg.Token = strings.TrimSpace(tokenEntry.Text)
		}
		a.connectDraft = connectDraft{
			Name:     strings.TrimSpace(nameEntry.Text),
			Server:   cfg.Server,
			Token:    cfg.Token,
			Username: cfg.Username,
			Password: cfg.Password,
			Insecure: cfg.Insecure,
			Remember: rememberToken,
			Mode:     selectedAuthMode(),
		}
		if cfg.Server == "" {
			a.showSettingsDialog(tr("Enter the Xen Orchestra server URL."))
			return
		}
		if cfg.Token == "" && (cfg.Username == "" || cfg.Password == "") {
			a.showSettingsDialog(tr("Enter a token, or a username and password."))
			return
		}
		if scaleChanged {
			// Let the dialog close and the connection start before rebuilding
			// the UI with the new scale.
			time.AfterFunc(100*time.Millisecond, func() {
				fyne.Do(a.applyScalePreference)
			})
		}
		a.tryConnect(cfg, &rememberToken)
	}, a.win)
	height := float32(660)
	if canvas := a.win.Canvas(); canvas != nil && canvas.Size().Height > 0 {
		height = min(height, max(canvas.Size().Height-80, 420))
	}
	resizeDesktopDialog(d, 720, height)
	d.Show()
}

// settingsDraft merges the last entered values, the active connection, the
// saved clusters and the stored preferences.
func (a *App) settingsDraft() connectDraft {
	draft := a.connectDraft
	server := draft.Server
	if server == "" {
		server = a.server
	}
	if server == "" {
		if active, ok := a.clusters.activeProfile(); ok {
			server = active.Server
		}
	}
	if server == "" && len(a.clusters.Clusters) > 0 {
		server = a.clusters.Clusters[0].Server
	}
	if server == "" {
		server = a.prefString("server")
	}
	profile, hasProfile := a.clusters.profile(server)
	if draft.Server == "" {
		if hasProfile {
			draft.Server = profile.Server
		} else {
			draft.Server = server
		}
	}
	if draft.Name == "" && hasProfile {
		draft.Name = profile.Name
	}
	if draft.Token == "" && hasProfile && profile.Remember {
		draft.Token = profile.Token
	}
	if draft.Token == "" && !hasProfile && len(a.clusters.Clusters) == 0 {
		draft.Token = loadLegacyToken()
	}
	if draft.Username == "" {
		if hasProfile {
			draft.Username = profile.Username
		} else {
			draft.Username = a.prefString("username")
		}
	}
	if draft.Mode == "" {
		if a.client != nil && a.client.Config().Token == "" {
			draft.Mode = authModePassword
		} else if draft.Token != "" {
			draft.Mode = authModeToken
		} else if draft.Username != "" {
			draft.Mode = authModePassword
		} else {
			draft.Mode = authModeToken
		}
	}
	insecure := draft.Insecure
	if !insecure {
		if hasProfile {
			insecure = profile.Insecure
		} else {
			insecure = a.prefBool("insecure")
		}
	}
	if a.client != nil {
		clientCfg := a.client.Config()
		insecure = clientCfg.Insecure
		if clientCfg.Username != "" {
			draft.Username = clientCfg.Username
		}
		if draft.Server == "" {
			draft.Server = clientCfg.Server
		}
	}
	draft.Insecure = insecure
	draft.Remember = draft.Remember || (hasProfile && profile.Remember) ||
		(!hasProfile && len(a.clusters.Clusters) == 0 && loadLegacyToken() != "")
	return draft
}

// applyWidths resizes the navigation panel and the right dock, then updates
// the widen buttons. It stores the preferences for the next run.
func (a *App) applyWidths() {
	if a.view != nil {
		a.view.SetWidth(a.sidebarWidth)
		if a.main != nil {
			a.view.SetBreakpoint(a.sidebarWidth + a.main.MinSize().Width)
		}
	}
	a.layoutDockBody()
	if a.assistant != nil {
		a.assistant.UpdateWidenAction()
	}
	if a.inspector != nil {
		a.inspector.UpdateWidenAction(a.dockWide)
	}
	if a.fyneApp != nil {
		a.fyneApp.Preferences().SetFloat("ui.sidebarWidth", float64(a.sidebarWidth))
		a.fyneApp.Preferences().SetFloat("ui.inspectorWidth", float64(a.inspectorWidth))
	}
}
