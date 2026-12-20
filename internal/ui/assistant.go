package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"metal3d.org/autobus"

	"github.com/metal3d/xoboard/internal/ai"
	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

// assistantPage hosts the AI conversation inside the right dock. Its state
// (history and widgets) lives as long as the application shell, so switching
// tabs, closing the dock or navigating never resets the conversation. The
// conversation is ephemeral: it is never written to disk.
type assistantPage struct {
	app *App

	root         fyne.CanvasObject
	title        *widget.Label
	subtitle     *widget.Label
	tokenLabel   *widget.Label
	welcome      fyne.CanvasObject
	welcomeNote  *widget.Label
	suggestions  []*widget.Button
	body         *fyne.Container
	scroll       *reflowScroll
	setupBtn     *widget.Button
	input        *widget.Entry
	sendBtn      *widget.Button
	stopBtn      *widget.Button
	clearAction  *widget.Button
	configAction *widget.Button
	closeAction  *widget.Button
	wideAction   *widget.Button
	scrollTimer  *time.Timer

	conv        []ai.Message
	running     bool
	runID       uint64
	cancel      context.CancelFunc
	stream      *assistantStream
	activeTool  *assistantToolStep
	lastUsage   ai.UsageInfo
	hasUsage    bool
	eventSub    *autobus.Subscription
	eventClosed bool
	scrollSeq   uint64
}

func newAssistantPage(app *App) *assistantPage {
	p := &assistantPage{app: app}

	p.title = widget.NewLabel(tr("Assistant"))
	p.title.SizeName = theme.SizeNameHeadingText
	p.title.TextStyle = fyne.TextStyle{Bold: true}
	p.subtitle = widget.NewLabel("")
	p.subtitle.SizeName = theme.SizeNameCaptionText
	p.subtitle.Importance = widget.LowImportance
	p.tokenLabel = widget.NewLabel("")
	p.tokenLabel.SizeName = theme.SizeNameCaptionText
	p.tokenLabel.Importance = widget.LowImportance
	if compactSettingsLayout() {
		p.subtitle.Truncation = fyne.TextTruncateEllipsis
		p.tokenLabel.Truncation = fyne.TextTruncateEllipsis
	}

	p.clearAction = newAssistantIconButton(theme.ContentClearIcon(), p.clearConversation)
	p.configAction = newAssistantIconButton(theme.SettingsIcon(), func() {
		if p.app != nil {
			p.app.showSettingsAt("assistant")
		}
	})
	p.closeAction = newAssistantIconButton(theme.CancelIcon(), func() {
		if p.app != nil {
			p.app.closeAssistant()
		}
	})
	p.wideAction = newAssistantIconButton(theme.ViewFullScreenIcon(), func() {
		if p.app != nil {
			p.app.toggleDockWide()
		}
	})
	hideOnMobile(p.wideAction)
	titleRow := container.NewBorder(nil, nil, p.title, container.NewHBox(
		container.NewCenter(p.clearAction),
		container.NewCenter(p.wideAction),
		container.NewCenter(p.configAction),
		container.NewCenter(p.closeAction),
	))
	var metaRow fyne.CanvasObject
	if compactSettingsLayout() {
		metaRow = container.NewVBox(p.subtitle, p.tokenLabel)
	} else {
		metaRow = container.NewBorder(nil, nil, p.subtitle, p.tokenLabel)
	}
	header := container.NewVBox(titleRow, metaRow)
	paddedHeader := container.New(layout.NewCustomPaddedLayout(14, 8, 20, 20), header)

	p.input = widget.NewEntry()
	p.input.SetPlaceHolder(tr("Ask about your Xen Orchestra infrastructure…"))
	p.input.OnSubmitted = func(string) { p.submit() }
	p.sendBtn = widget.NewButtonWithIcon(tr("Send"), theme.MailSendIcon(), p.submit)
	p.sendBtn.Importance = widget.HighImportance
	p.stopBtn = widget.NewButtonWithIcon(tr("Stop"), theme.MediaStopIcon(), p.stop)
	p.stopBtn.Importance = widget.LowImportance
	p.stopBtn.Hide()
	inputRow := container.NewBorder(nil, nil, nil, container.NewHBox(p.stopBtn, p.sendBtn), p.input)
	inputBar := container.NewVBox(widgets.Hairline(),
		container.New(layout.NewCustomPaddedLayout(8, 10, 20, 20), inputRow))

	p.welcome, p.welcomeNote, p.suggestions = p.buildWelcome()
	p.body = container.New(layout.NewCustomPaddedVBoxLayout(10))
	p.body.Objects = []fyne.CanvasObject{p.welcome}
	p.scroll = newReflowScroll(container.New(layout.NewCustomPaddedLayout(14, 24, 16, 16), p.body))
	panel := container.NewBorder(container.NewVBox(paddedHeader, widgets.Hairline()), inputBar, nil, nil, p.scroll)
	sep := canvas.NewRectangle(currentThemeColor(theme.ColorNameSeparator))
	sep.SetMinSize(fyne.NewSize(1, 1))
	bg := canvas.NewRectangle(currentThemeColor(theme.ColorNameBackground))
	p.root = container.NewStack(bg, container.NewBorder(nil, nil, sep, nil, panel))

	p.RefreshConfig()
	p.listenEvents()
	return p
}

func (p *assistantPage) setupActionLabel(disabled bool) string {
	if compactSettingsLayout() {
		if disabled {
			return tr("Assistant settings…")
		}
		return tr("Choose a model…")
	}
	if disabled {
		return tr("Enable the assistant in Settings…")
	}
	return tr("Choose a model in Settings…")
}

func (p *assistantPage) buildWelcome() (fyne.CanvasObject, *widget.Label, []*widget.Button) {
	heading := widget.NewLabelWithStyle(tr("Ask about your infrastructure"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	heading.Wrapping = fyne.TextWrapWord
	note := widget.NewLabel("")
	note.Wrapping = fyne.TextWrapWord
	note.SizeName = theme.SizeNameCaptionText
	note.Importance = widget.LowImportance

	bullets := []string{
		tr("Read-only tools inspect VMs, hosts, pools, storage repositories, networks, tasks and live stats when you ask."),
		tr("The assistant can open a resource or change the active view for you; it never modifies Xen Orchestra."),
		tr("Conversation is kept in memory for this session only and is not saved to disk."),
	}
	p.setupBtn = widget.NewButtonWithIcon(p.setupActionLabel(true), theme.SettingsIcon(), func() {
		if p.app != nil {
			p.app.showSettingsAt("assistant")
		}
	})
	p.setupBtn.Importance = widget.HighImportance

	rows := []fyne.CanvasObject{heading, note, container.NewHBox(p.setupBtn)}
	for _, bullet := range bullets {
		label := widget.NewLabel("•  " + bullet)
		label.Wrapping = fyne.TextWrapWord
		label.SizeName = theme.SizeNameCaptionText
		label.Importance = widget.LowImportance
		rows = append(rows, label)
	}

	suggestions := []struct{ label, prompt string }{
		{"What needs attention?", "Inspect the Xen Orchestra overview and recent failed tasks, then explain what is wrong and what I should look at next."},
		{"Summarize the VMs", "List the virtual machines and give me a concise summary of their power state, resources and anything unusual."},
		{"Review recent failed tasks", "Review the recent Xen Orchestra tasks, highlight failures, and explain their likely causes."},
		{"Check storage usage", "Check storage repositories usage and highlight anything close to full or in maintenance."},
	}
	var buttons []*widget.Button
	buttonRow := container.NewVBox()
	for _, suggestion := range suggestions {
		prompt := suggestion.prompt
		btn := widget.NewButton(tr(suggestion.label), func() { p.send(tr(prompt)) })
		btn.Alignment = widget.ButtonAlignLeading
		btn.Importance = widget.LowImportance
		buttons = append(buttons, btn)
		buttonRow.Add(btn)
	}
	rows = append(rows, container.New(layout.NewCustomPaddedVBoxLayout(4), buttonRow.Objects...))
	return widgets.Card(container.NewVBox(rows...)), note, buttons
}

func (p *assistantPage) Widget() fyne.CanvasObject {
	return p.root
}

func (p *assistantPage) Show() {
	p.root.Show()
}

func (p *assistantPage) Hide() {
	p.root.Hide()
}

func (p *assistantPage) listenEvents() {
	if p.app == nil || p.app.bus == nil {
		return
	}
	sub, err := p.app.bus.Subscribe(ai.EventChannel)
	if err != nil {
		return
	}
	p.eventSub = sub
	go func() {
		for message := range sub.Messages {
			event, ok := message.Value.(ai.Event)
			if !ok {
				continue
			}
			fyne.Do(func() { p.handleBusEvent(event) })
		}
	}()
}

func (p *assistantPage) handleBusEvent(event ai.Event) {
	if p.app == nil {
		return
	}
	sidebar := p.app.sidebar
	status := p.app.status
	switch event.Kind {
	case ai.EventTurnStarted:
		if sidebar != nil {
			sidebar.SetAssistantStatus("…", "")
		}
		if status != nil && p.app.onAssistant {
			status.SetMessage(tr("Assistant is thinking…"), xo.ToneInfo)
		}
	case ai.EventApprovalRequested:
		if sidebar != nil {
			sidebar.SetAssistantStatus("!", theme.ColorNameWarning)
		}
		if status != nil {
			status.SetMessage(trf("Assistant needs approval: %s", event.Summary), xo.ToneWarn)
		}
	case ai.EventApprovalResolved:
		if sidebar != nil && p.running {
			sidebar.SetAssistantStatus("…", "")
		}
		if status != nil && p.app.onAssistant {
			status.SetMessage(tr("Assistant is thinking…"), xo.ToneInfo)
		}
	case ai.EventTurnFinished:
		if p.app.onAssistant {
			if sidebar != nil {
				sidebar.SetAssistantStatus("", "")
			}
			if status != nil {
				status.SetMessage(tr("Assistant ready"), xo.ToneNeutral)
			}
		} else {
			if sidebar != nil {
				if event.OK {
					sidebar.SetAssistantStatus("•", "")
				} else {
					sidebar.SetAssistantStatus("!", theme.ColorNameWarning)
				}
			}
			if status != nil {
				if event.Error != "" && !strings.Contains(event.Error, "context canceled") {
					status.SetMessage(trf("Assistant: %s", truncateInline(event.Error, 120)), xo.ToneWarn)
				} else if event.OK {
					status.SetMessage(tr("Assistant finished — open Assistant to read the reply"), xo.ToneInfo)
				}
			}
		}
	}
}

// RefreshConfig updates the header, input state and welcome text from the
// current preferences.
func (p *assistantPage) RefreshConfig() {
	if p.app == nil {
		return
	}
	cfg := p.app.assistantConfig()
	if !cfg.Enabled {
		p.subtitle.SetText(tr("Disabled · enable it in Settings"))
		p.input.SetPlaceHolder(tr("Assistant is disabled — enable it in Settings"))
		p.tokenLabel.SetText(trf("window %s tokens", formatTokenCount(cfg.ContextWindow)))
		p.welcomeNote.SetText(tr("Assistant is disabled. Enable it and choose a provider and model in Settings."))
	} else if cfg.Model == "" {
		p.subtitle.SetText(assistantProviderLabel(cfg.Provider) + " · " + tr("no model selected"))
		p.input.SetPlaceHolder(tr("Choose a model in Settings to start chatting"))
		if !p.hasUsage {
			p.tokenLabel.SetText(trf("window %s tokens", formatTokenCount(cfg.ContextWindow)))
		}
		p.welcomeNote.SetText(tr("Assistant is enabled but no model is configured. Open Settings to choose one."))
	} else {
		p.subtitle.SetText(assistantProviderLabel(cfg.Provider) + " · " + cfg.Model)
		p.input.SetPlaceHolder(tr("Ask about your Xen Orchestra infrastructure…"))
		p.welcomeNote.SetText(trf("Ready with %s · %s. Read-only tools inspect the live inventory freely; nothing in Xen Orchestra is modified.",
			assistantProviderLabel(cfg.Provider), cfg.Model))
		if !p.hasUsage {
			p.tokenLabel.SetText(trf("window %s tokens", formatTokenCount(cfg.ContextWindow)))
		}
	}
	if p.setupBtn != nil {
		if cfg.Configured() {
			p.setupBtn.Hide()
		} else {
			p.setupBtn.SetText(p.setupActionLabel(!cfg.Enabled))
			p.setupBtn.Show()
		}
		p.setupBtn.Refresh()
	}
	p.welcomeNote.Refresh()
	ready := cfg.Configured() && !p.running
	for _, button := range p.suggestions {
		if ready {
			button.Enable()
		} else {
			button.Disable()
		}
	}
	if ready {
		p.input.Enable()
		p.sendBtn.Enable()
	} else {
		p.input.Disable()
		p.sendBtn.Disable()
	}
	if p.running {
		p.stopBtn.Show()
		p.stopBtn.Enable()
	} else {
		p.stopBtn.Hide()
	}
	p.clearAction.Refresh()
	p.UpdateWidenAction()
}

// UpdateWidenAction reflects whether the dock is currently in wide mode.
func (p *assistantPage) UpdateWidenAction() {
	updateWidenButton(p.wideAction, p.app != nil && p.app.dockWide)
}

// FocusInput gives the keyboard focus to the input when the assistant can be used.
func (p *assistantPage) FocusInput() {
	if p.app == nil || p.app.win == nil || p.app.win.Canvas() == nil || p.input == nil || p.input.Disabled() {
		return
	}
	p.app.win.Canvas().Focus(p.input)
}

// Ask sends a prompt into the conversation (used by the diagnostics AI help
// buttons). If a turn is already running the prompt is placed in the input so
// it is not lost.
func (p *assistantPage) Ask(prompt string) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || p.app == nil {
		return
	}
	if p.running {
		p.input.SetText(prompt)
		return
	}
	p.send(prompt)
}

func (p *assistantPage) submit() {
	if p.running {
		return
	}
	text := strings.TrimSpace(p.input.Text)
	if text == "" {
		return
	}
	p.input.SetText("")
	p.send(text)
}

func (p *assistantPage) stop() {
	if p.cancel != nil {
		p.cancel()
	}
	if p.stopBtn != nil {
		p.stopBtn.Disable()
	}
}

// Cancel stops an in-flight turn, for example when switching server context
// or closing the application.
func (p *assistantPage) Cancel() {
	if p.cancel != nil {
		p.cancel()
	}
}

func (p *assistantPage) clearConversation() {
	if p.running || p.app == nil {
		return
	}
	p.runID++
	p.scrollSeq++
	if p.scrollTimer != nil {
		p.scrollTimer.Stop()
		p.scrollTimer = nil
	}
	p.conv = nil
	p.stream = nil
	p.activeTool = nil
	p.lastUsage = ai.UsageInfo{}
	p.hasUsage = false
	p.body.Objects = []fyne.CanvasObject{p.welcome}
	p.welcome.Show()
	p.body.Refresh()
	p.scroll.Refresh()
	p.scroll.scroll.ScrollToTop()
	p.tokenLabel.SetText(trf("window %s tokens", formatTokenCount(p.app.assistantConfig().ContextWindow)))
	p.RefreshConfig()
	if p.app.win != nil && p.app.win.Canvas() != nil {
		p.app.win.Canvas().Focus(p.input)
	}
}

func (p *assistantPage) setRunningUI(running bool) {
	p.running = running
	if running {
		p.stopBtn.Show()
		p.stopBtn.Enable()
		p.clearAction.Hide()
		p.sendBtn.Disable()
		p.input.Disable()
		for _, button := range p.suggestions {
			button.Disable()
		}
	} else {
		p.stopBtn.Hide()
		p.clearAction.Show()
		p.RefreshConfig()
	}
}

func (p *assistantPage) appendItem(object fyne.CanvasObject) {
	if len(p.body.Objects) == 1 && p.body.Objects[0] == p.welcome {
		p.welcome.Hide()
		p.body.Objects = nil
	}
	p.body.Objects = append(p.body.Objects, object)
	p.refreshChat(true)
}

func (p *assistantPage) refreshChat(scrollBottom bool) {
	p.body.Refresh()
	p.scroll.Refresh()
	if scrollBottom {
		p.scrollToBottom()
	}
}

// ScrollToBottom moves the conversation to the latest message. Fyne lays out
// markdown and wrapped labels after the refresh call, so the scroll is
// repeated after the next layout passes.
func (p *assistantPage) ScrollToBottom() {
	p.scrollToBottom()
}

func (p *assistantPage) scrollToBottom() {
	if p.scroll == nil || p.scroll.scroll == nil {
		return
	}
	p.scroll.Refresh()
	p.scroll.scroll.ScrollToBottom()
	if fyne.CurrentApp() == nil || p.scrollTimer != nil {
		return
	}
	p.scrollSeq++
	seq := p.scrollSeq
	p.scrollTimer = time.AfterFunc(80*time.Millisecond, func() {
		if fyne.CurrentApp() == nil {
			return
		}
		fyne.Do(func() {
			p.scrollTimer = nil
			if seq != p.scrollSeq || p.root == nil || !p.root.Visible() {
				return
			}
			p.scroll.Refresh()
			p.scroll.scroll.ScrollToBottom()
		})
	})
}

func (p *assistantPage) addUserItem(text string) {
	content := widget.NewLabel(text)
	content.Wrapping = fyne.TextWrapWord
	card := widgets.Card(container.NewVBox(chatRoleLabel(tr("You")), content))
	p.appendItem(card)
}

func (p *assistantPage) addErrorItem(text string) {
	title := widget.NewLabel(tr("Assistant error"))
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.Importance = widget.DangerImportance
	message := widget.NewLabel(text)
	message.Wrapping = fyne.TextWrapWord
	p.appendItem(widgets.Card(container.NewVBox(
		container.NewHBox(statusDot(xo.ToneBad), title), message)))
}

func chatRoleLabel(text string) *widget.Label {
	label := widget.NewLabel(text)
	label.SizeName = theme.SizeNameCaptionText
	label.TextStyle = fyne.TextStyle{Bold: true}
	label.Importance = widget.LowImportance
	return label
}

func (p *assistantPage) ensureStream() *assistantStream {
	if p.stream != nil {
		return p.stream
	}
	p.stream = newAssistantStream(p)
	p.appendItem(p.stream.root)
	return p.stream
}

func (p *assistantPage) finalizeStream() {
	if p.stream == nil {
		return
	}
	p.stream.finalize()
	p.stream = nil
	p.refreshChat(false)
}

func (p *assistantPage) updateTokenLabel(info ai.UsageInfo) {
	prefix := ""
	if info.Estimated {
		prefix = "~"
	}
	p.tokenLabel.SetText(trf("context %s%s / %s tokens",
		prefix, formatTokenCount(info.ContextTokens), formatTokenCount(info.ContextWindow)))
	p.tokenLabel.Refresh()
}

func (p *assistantPage) send(text string) {
	if p.app == nil || p.running {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	cfg := p.app.assistantConfig()
	if !cfg.Enabled {
		p.addErrorItem(tr("The assistant is disabled. Enable it in Settings to start chatting."))
		return
	}
	if cfg.Model == "" {
		p.addErrorItem(tr("No model is configured. Choose a model in Settings."))
		return
	}
	p.addUserItem(text)
	p.hasUsage = false
	p.tokenLabel.SetText(trf("window %s tokens", formatTokenCount(cfg.ContextWindow)))
	p.runID++
	id := p.runID
	p.stream = nil
	p.activeTool = nil
	p.setRunningUI(true)
	p.ensureStream()

	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	client := p.app.client
	inv := p.app.inv
	poolID := p.app.poolID
	tools := p.app.buildAssistantTools(client, inv, poolID)
	note := p.app.assistantContextNote()
	provider, err := ai.NewProvider(cfg)
	if err != nil {
		cancel()
		p.finishRun(id, err)
		return
	}
	agent := &ai.Agent{
		Provider:         provider,
		Model:            cfg.Model,
		Tools:            tools,
		SystemPrompt:     cfg.SystemPrompt,
		ContextNote:      note,
		ResponseLanguage: interfaceLanguageName(),
		ContextWindow:    cfg.ContextWindow,
		MaxOutputTokens:  cfg.MaxTokens,
		MaxToolRounds:    12,
		Bus:              p.app.bus,
	}
	history := p.conv
	hooks := ai.Hooks{
		OnDelta: func(text string) {
			fyne.Do(func() {
				if p.runID != id {
					return
				}
				stream := p.ensureStream()
				stream.setAnswer(text)
				p.refreshChat(true)
			})
		},
		OnThinking: func(text string) {
			fyne.Do(func() {
				if p.runID != id {
					return
				}
				stream := p.ensureStream()
				stream.setThinking(text)
				p.refreshChat(true)
			})
		},
		OnToolStart: func(name, summary string) {
			fyne.Do(func() {
				if p.runID != id {
					return
				}
				p.finalizeStream()
				step := newAssistantToolStep(summary)
				p.activeTool = step
				p.appendItem(step.root)
			})
		},
		OnToolEnd: func(name, summary, result string, runErr error) {
			fyne.Do(func() {
				if p.runID != id {
					return
				}
				step := p.activeTool
				if step == nil {
					step = newAssistantToolStep(summary)
					p.appendItem(step.root)
				}
				p.activeTool = nil
				step.finish(runErr)
				p.refreshChat(true)
			})
		},
		OnToolDenied: func(name, summary string) {
			fyne.Do(func() {
				if p.runID != id {
					return
				}
				step := newAssistantToolStep(summary)
				step.denied()
				p.appendItem(step.root)
			})
		},
		OnApproval: func(ctx context.Context, request ai.ApprovalRequest) (bool, error) {
			state := &assistantApproval{answer: make(chan bool, 1)}
			fyne.Do(func() {
				if p.runID != id {
					return
				}
				p.finalizeStream()
				p.addApprovalCard(request, state)
			})
			select {
			case approved := <-state.answer:
				return approved, nil
			case <-ctx.Done():
				fyne.Do(func() {
					if state.card != nil {
						state.card.cancel()
					} else {
						state.cancelled = true
					}
				})
				return false, ctx.Err()
			}
		},
		OnUsage: func(info ai.UsageInfo) {
			fyne.Do(func() {
				if p.runID != id {
					return
				}
				p.lastUsage = info
				p.hasUsage = true
				p.updateTokenLabel(info)
			})
		},
	}
	go func() {
		runErr := agent.Run(ctx, &history, text, hooks)
		fyne.Do(func() {
			p.conv = history
			p.finishRun(id, runErr)
		})
	}()
}

func (p *assistantPage) finishRun(id uint64, err error) {
	if p.runID != id {
		return
	}
	p.finalizeStream()
	if p.activeTool != nil {
		p.activeTool.finish(err)
		p.activeTool = nil
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			muted := mutedLabel(tr("Stopped."))
			p.appendItem(container.New(layout.NewCustomPaddedLayout(0, 0, 10, 0), muted))
		} else {
			p.addErrorItem(truncateInline(err.Error(), 600))
		}
	}
	p.cancel = nil
	p.setRunningUI(false)
	if p.app != nil && p.app.sidebar != nil && p.app.onAssistant {
		p.app.sidebar.SetAssistantStatus("", "")
	}
	p.refreshChat(true)
}

func monoLabel(text string) *widget.Label {
	label := widget.NewLabel(text)
	label.TextStyle = fyne.TextStyle{Monospace: true}
	return label
}

// assistantStream is one assistant message bubble. Text is rendered as
// Markdown through Fyne's goldmark-backed RichText. Reasoning text exposed by
// thinking models is kept behind a toggle so it does not clutter the answer.
type assistantStream struct {
	page          *assistantPage
	root          fyne.CanvasObject
	rich          *widget.RichText
	copyBtn       *widgets.CopyAction
	raw           string
	thinking      string
	thinkingLabel *widget.Label
	thinkingBtn   *widget.Button
	thinkingShown bool
}

func newAssistantStream(page *assistantPage) *assistantStream {
	s := &assistantStream{page: page}
	s.rich = widget.NewRichTextFromMarkdown("")
	s.rich.Wrapping = fyne.TextWrapWord
	s.rich.Selectable = true
	s.rich.ParseMarkdown(tr("_Thinking…_"))

	s.copyBtn = widgets.NewCopyAction(func() string { return s.raw })
	header := container.NewBorder(nil, nil, chatRoleLabel(tr("Assistant")), s.copyBtn)

	s.thinkingLabel = widget.NewLabel("")
	s.thinkingLabel.Wrapping = fyne.TextWrapWord
	s.thinkingLabel.SizeName = theme.SizeNameCaptionText
	s.thinkingLabel.Importance = widget.LowImportance
	s.thinkingLabel.TextStyle = fyne.TextStyle{Italic: true}
	s.thinkingLabel.Hide()

	s.thinkingBtn = widget.NewButton(tr("Show reasoning"), func() {
		s.thinkingShown = !s.thinkingShown
		s.syncThinkingVisibility()
		if s.page != nil {
			s.page.refreshChat(false)
		}
	})
	s.thinkingBtn.Importance = widget.LowImportance
	s.thinkingBtn.Hide()

	content := container.NewVBox(
		header,
		container.NewHBox(s.thinkingBtn),
		s.thinkingLabel,
		s.rich,
	)
	s.root = widgets.Card(content)
	return s
}

func (s *assistantStream) setAnswer(text string) {
	s.raw = text
	if strings.TrimSpace(text) == "" {
		s.rich.ParseMarkdown(tr("_Thinking…_"))
		return
	}
	s.rich.ParseMarkdown(text)
}

func (s *assistantStream) setThinking(text string) {
	s.thinking = text
	if strings.TrimSpace(text) == "" {
		s.thinkingBtn.Hide()
		s.thinkingLabel.Hide()
		return
	}
	s.thinkingBtn.Show()
	s.thinkingLabel.SetText(text)
	s.syncThinkingVisibility()
}

func (s *assistantStream) syncThinkingVisibility() {
	if strings.TrimSpace(s.thinking) == "" {
		return
	}
	if s.thinkingShown {
		s.thinkingBtn.SetText(tr("Hide reasoning"))
		s.thinkingLabel.Show()
	} else {
		s.thinkingBtn.SetText(tr("Show reasoning"))
		s.thinkingLabel.Hide()
	}
}

func (s *assistantStream) finalize() {
	switch {
	case strings.TrimSpace(s.raw) != "":
		s.rich.ParseMarkdown(s.raw)
	case strings.TrimSpace(s.thinking) != "":
		s.rich.ParseMarkdown("")
	default:
		s.rich.ParseMarkdown(tr("_(no response)_"))
	}
	if strings.TrimSpace(s.thinking) != "" {
		s.thinkingBtn.Show()
		s.syncThinkingVisibility()
	}
	s.rich.Refresh()
}

// assistantToolStep is a compact timeline row for one tool call.
type assistantToolStep struct {
	root    fyne.CanvasObject
	dot     *canvas.Text
	label   *widget.Label
	summary string
}

func newAssistantToolStep(summary string) *assistantToolStep {
	step := &assistantToolStep{summary: summary}
	step.dot = statusDot(xo.ToneInfo)
	step.label = widget.NewLabel(trf("Running · %s", summary))
	step.label.SizeName = theme.SizeNameCaptionText
	step.label.Wrapping = fyne.TextWrapWord
	step.label.Importance = widget.LowImportance
	row := container.NewBorder(nil, nil, container.NewCenter(step.dot), nil, step.label)
	step.root = container.New(layout.NewCustomPaddedLayout(0, 0, 12, 8), row)
	return step
}

func (s *assistantToolStep) finish(err error) {
	if err != nil {
		s.dot.Color = ToneColor(xo.ToneBad)
		s.label.SetText(trf("%s · failed: %s", s.summary, truncateInline(err.Error(), 160)))
		s.label.Importance = widget.DangerImportance
	} else {
		s.dot.Color = ToneColor(xo.ToneOK)
		s.label.SetText(trf("%s · done", s.summary))
		s.label.Importance = widget.LowImportance
	}
	s.dot.Refresh()
	s.label.Refresh()
}

func (s *assistantToolStep) denied() {
	s.dot.Color = ToneColor(xo.ToneWarn)
	s.dot.Refresh()
	s.label.SetText(trf("%s · denied", s.summary))
	s.label.Importance = widget.WarningImportance
	s.label.Refresh()
}

type assistantApproval struct {
	answer    chan bool
	resolved  bool
	cancelled bool
	card      *assistantApprovalCard
}

type assistantApprovalCard struct {
	state       *assistantApproval
	root        fyne.CanvasObject
	status      *widget.Label
	approveBtn  *widget.Button
	denyBtn     *widget.Button
	confirmName string
}

func (p *assistantPage) addApprovalCard(request ai.ApprovalRequest, state *assistantApproval) {
	card := &assistantApprovalCard{state: state, confirmName: request.ConfirmName}
	state.card = card

	heading := widget.NewLabel(tr("Approval required"))
	heading.TextStyle = fyne.TextStyle{Bold: true}
	heading.Importance = widget.WarningImportance
	summary := widget.NewLabel(request.Summary)
	summary.TextStyle = fyne.TextStyle{Bold: true}
	summary.Wrapping = fyne.TextWrapWord

	noteText := tr("This sensitive data will be sent to the model. Approve only if you agree.")
	if request.Mutating {
		noteText = tr("This action will change the infrastructure. Review the exact request before approving.")
	}
	note := mutedLabel(noteText)
	note.Wrapping = fyne.TextWrapWord

	arguments := monoLabel(truncateToolOutput(request.Arguments, 1200))
	arguments.Wrapping = fyne.TextWrapBreak
	arguments.SizeName = theme.SizeNameCaptionText

	rows := []fyne.CanvasObject{
		container.NewHBox(container.NewCenter(statusDot(xo.ToneWarn)), heading),
		summary,
		note,
		arguments,
	}

	if request.ConfirmName != "" {
		label := trf("Type %q to confirm this destructive action.", request.ConfirmName)
		confirmHint := mutedLabel(label)
		confirmHint.Wrapping = fyne.TextWrapWord
		entry := widget.NewEntry()
		entry.SetPlaceHolder(request.ConfirmName)
		rows = append(rows, confirmHint, entry)

		card.approveBtn = widget.NewButton(tr("Approve"), nil)
		card.approveBtn.Importance = widget.DangerImportance
		card.approveBtn.Disable()
		entry.OnChanged = func(value string) {
			if strings.TrimSpace(value) == request.ConfirmName {
				card.approveBtn.Enable()
			} else {
				card.approveBtn.Disable()
			}
		}
	} else {
		card.approveBtn = widget.NewButton(tr("Approve"), nil)
		card.approveBtn.Importance = widget.HighImportance
	}
	card.denyBtn = widget.NewButton(tr("Deny"), nil)
	card.denyBtn.Importance = widget.LowImportance

	card.approveBtn.OnTapped = func() {
		if state.resolved {
			return
		}
		state.resolved = true
		card.setResolved(tr("Approved — running the action…"), widget.SuccessImportance)
		select {
		case state.answer <- true:
		default:
		}
	}
	card.denyBtn.OnTapped = func() {
		if state.resolved {
			return
		}
		state.resolved = true
		card.setResolved(tr("Denied — the action was not executed."), widget.LowImportance)
		select {
		case state.answer <- false:
		default:
		}
	}
	rows = append(rows, container.NewHBox(card.denyBtn, card.approveBtn))

	card.status = mutedLabel("")
	card.status.Hide()
	rows = append(rows, card.status)
	card.root = widgets.Card(container.NewVBox(rows...))
	p.appendItem(card.root)
	if state.cancelled {
		state.resolved = true
		card.setResolved(tr("Cancelled — the request was stopped."), widget.LowImportance)
	}
}

func (c *assistantApprovalCard) setResolved(text string, importance widget.Importance) {
	c.denyBtn.Disable()
	c.approveBtn.Disable()
	c.status.SetText(text)
	c.status.Importance = importance
	c.status.Show()
	c.status.Refresh()
}

func (c *assistantApprovalCard) cancel() {
	if c.state.resolved {
		return
	}
	c.state.resolved = true
	c.setResolved(tr("Cancelled — the request was stopped."), widget.LowImportance)
}

func truncateInline(text string, maxRunes int) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) <= maxRunes {
		return string(runes)
	}
	if maxRunes <= 1 {
		return "…"
	}
	return string(runes[:maxRunes-1]) + "…"
}

// assistantStatusIcon is kept next to the assistant helpers so both the
// sidebar and diagnostics cards can use the same icon.
var assistantStatusIcon = iconAssistant

// newAssistantIconButton creates a compact low-importance icon button used in
// the assistant header.
func newAssistantIconButton(icon fyne.Resource, onTap func()) *widget.Button {
	button := widget.NewButtonWithIcon("", icon, onTap)
	button.Importance = widget.LowImportance
	return button
}
