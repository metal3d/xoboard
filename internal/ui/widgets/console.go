package widgets

import (
	"context"
	"image"
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/xo"
)

// ConsolePanel is the interactive VM console tab. It connects lazily when the
// tab is selected and forwards keyboard and pointer input to the VM.
type ConsolePanel struct {
	root          fyne.CanvasObject
	stage         *consoleStage
	view          *canvas.Image
	status        *widget.Label
	dot           *canvas.Text
	reconnect     *widget.Button
	windowBtn     *widget.Button
	fullscreenBtn *widget.Button
	onWindow      func()
	onFullscreen  func()
	fullscreen    bool

	client  *xo.Client
	vmID    string
	console *xo.Console

	active     bool
	external   bool
	connecting bool
	seq        int
}

func NewConsolePanel(client *xo.Client, vmID string) *ConsolePanel {
	p := &ConsolePanel{client: client, vmID: vmID}

	blank := image.NewRGBA(image.Rect(0, 0, 1, 1))
	p.view = canvas.NewImageFromImage(blank)
	p.view.FillMode = canvas.ImageFillContain
	p.view.ScaleMode = canvas.ImageScaleSmooth
	p.view.SetMinSize(fyne.NewSize(1, 1))

	p.stage = newConsoleStage(p.view)
	stage := p.stage

	p.dot = canvas.NewText("●", ToneColor(xo.ToneNeutral))
	p.dot.TextSize = 8
	p.status = MutedLabel(tr("Not connected"))
	p.status.Truncation = fyne.TextTruncateEllipsis
	p.reconnect = widget.NewButtonWithIcon(tr("Reconnect"), theme.ViewRefreshIcon(), func() {
		p.Stop()
		p.Start()
	})
	p.reconnect.Importance = widget.LowImportance
	p.windowBtn = widget.NewButtonWithIcon(tr("Window"), theme.ViewFullScreenIcon(), func() {
		if p.onWindow != nil {
			p.onWindow()
		}
	})
	p.windowBtn.Importance = widget.LowImportance
	p.windowBtn.Hide()
	p.fullscreenBtn = widget.NewButtonWithIcon("", theme.ViewFullScreenIcon(), func() {
		if p.onFullscreen != nil {
			p.onFullscreen()
		}
	})
	p.fullscreenBtn.Importance = widget.LowImportance
	p.fullscreenBtn.Hide()

	inputHint := MutedLabel(tr("Keyboard + mouse"))
	applyConsolePlatformDefaults(inputHint)
	toolbar := container.NewBorder(nil, nil,
		container.NewCenter(p.dot),
		container.NewHBox(inputHint, p.windowBtn, p.fullscreenBtn, p.reconnect),
		p.status,
	)
	p.root = container.NewBorder(
		container.New(layout.NewCustomPaddedLayout(6, 8, 12, 10), toolbar),
		nil, nil, nil, stage,
	)
	return p
}

func (p *ConsolePanel) Widget() fyne.CanvasObject {
	return p.root
}

// SetOnWindow sets the callback that opens this VM console in a separate OS
// window. A nil callback hides the Window button (used inside that window).
func (p *ConsolePanel) SetOnWindow(fn func()) {
	p.onWindow = fn
	if p.windowBtn == nil {
		return
	}
	if fn == nil {
		p.windowBtn.Hide()
	} else {
		p.windowBtn.Show()
	}
}

// SetOnFullscreen sets the callback for the fullscreen action. A nil callback
// hides the action (desktop builds use a separate OS window instead).
func (p *ConsolePanel) SetOnFullscreen(fn func()) {
	p.onFullscreen = fn
	if p.fullscreenBtn == nil {
		return
	}
	if fn == nil {
		p.fullscreenBtn.Hide()
	} else {
		p.fullscreenBtn.Show()
	}
	p.fullscreenBtn.Refresh()
}

// SetFullscreen updates the fullscreen action icon to reflect the active state.
func (p *ConsolePanel) SetFullscreen(active bool) {
	p.fullscreen = active
	if p.fullscreenBtn == nil {
		return
	}
	if active {
		p.fullscreenBtn.Icon = theme.ViewRestoreIcon()
	} else {
		p.fullscreenBtn.Icon = theme.ViewFullScreenIcon()
	}
	p.fullscreenBtn.Refresh()
}

// SetOnBack handles the Android back action while the console stage has focus.
func (p *ConsolePanel) SetOnBack(fn func()) {
	if p.stage != nil {
		p.stage.onBack = fn
	}
}

// SetObject points the panel at another VM. Any running session is closed.
func (p *ConsolePanel) SetObject(client *xo.Client, vmID string) {
	p.Stop()
	p.client = client
	p.vmID = vmID
	p.view.Image = image.NewRGBA(image.Rect(0, 0, 1, 1))
	p.view.Refresh()
	p.status.SetText(tr("Not connected"))
	p.dot.Color = ToneColor(xo.ToneNeutral)
	p.dot.Refresh()
}

// Start connects the console if it is not already running.
func (p *ConsolePanel) Start() {
	p.active = true
	if p.stage != nil {
		p.stage.Focus()
	}
	if p.external {
		p.setStatus(xo.ToneInfo, tr("Console open in a separate window"))
		if p.stage != nil {
			p.stage.SetMessage(tr("Console open in a separate window.\nUse “Focus window” to bring it back."))
		}
		return
	}
	if p.stage != nil {
		p.stage.SetMessage("")
	}
	if p.console != nil || p.connecting {
		return
	}
	if p.client == nil || p.vmID == "" {
		p.setStatus(xo.ToneWarn, tr("No VM selected"))
		return
	}
	p.seq++
	seq := p.seq
	p.connecting = true
	p.reconnect.Disable()
	p.setStatus(xo.ToneInfo, tr("Connecting…"))
	client := p.client
	vmID := p.vmID

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		console, err := client.OpenConsole(ctx, vmID)
		fyne.Do(func() {
			if p.seq != seq || !p.active {
				if console != nil {
					go console.Close()
				}
				return
			}
			p.connecting = false
			p.reconnect.Enable()
			if err != nil {
				p.setStatus(xo.ToneBad, consoleError(err))
				return
			}
			width, height := console.Size()
			p.console = console
			p.stage.Attach(console, width, height)
			p.setStatus(xo.ToneOK, trf("%d×%d · connected", width, height))
			p.listen(console, seq)
		})
	}()
}

// Stop closes the console and resets the tab.
func (p *ConsolePanel) Stop() {
	p.active = false
	p.stopSession()
	if p.external {
		p.setStatus(xo.ToneInfo, tr("Console open in a separate window"))
		if p.stage != nil {
			p.stage.SetMessage(tr("Console open in a separate window.\nUse “Focus window” to bring it back."))
		}
		if p.reconnect != nil {
			p.reconnect.Disable()
		}
		return
	}
	if p.stage != nil {
		p.stage.SetMessage("")
	}
	if p.status != nil {
		p.setStatus(xo.ToneNeutral, tr("Not connected"))
	}
	if p.reconnect != nil {
		p.reconnect.Enable()
	}
}

// SetExternal tells the tab that this VM's console lives in a separate OS
// window. The tab keeps the external state and never opens a second session.
func (p *ConsolePanel) SetExternal(external bool) {
	if p.external == external {
		return
	}
	p.external = external
	p.stopSession()
	if external {
		p.setStatus(xo.ToneInfo, tr("Console open in a separate window"))
		if p.stage != nil {
			p.stage.SetMessage(tr("Console open in a separate window.\nUse “Focus window” to bring it back."))
		}
		if p.windowBtn != nil {
			p.windowBtn.SetText(tr("Focus window"))
		}
		if p.reconnect != nil {
			p.reconnect.Disable()
		}
		return
	}
	if p.stage != nil {
		p.stage.SetMessage("")
	}
	if p.windowBtn != nil {
		p.windowBtn.SetText(tr("Window"))
	}
	if p.reconnect != nil {
		p.reconnect.Enable()
	}
	if p.status != nil {
		p.setStatus(xo.ToneNeutral, tr("Not connected"))
	}
	if p.active {
		p.Start()
	}
}

func (p *ConsolePanel) stopSession() {
	p.seq++
	p.connecting = false
	console := p.console
	p.console = nil
	if p.stage != nil {
		p.stage.Detach()
	}
	if console != nil {
		go console.Close()
	}
	if p.view != nil {
		p.view.Image = image.NewRGBA(image.Rect(0, 0, 1, 1))
		p.view.Refresh()
	}
}

// Shutdown closes the console without redrawing widgets, for application exit.
func (p *ConsolePanel) Shutdown() {
	p.active = false
	p.seq++
	p.connecting = false
	console := p.console
	p.console = nil
	if p.stage != nil {
		p.stage.Detach()
	}
	if console != nil {
		_ = console.Close()
	}
}

func (p *ConsolePanel) listen(console *xo.Console, seq int) {
	go func() {
		for {
			_, ok := <-console.Updates()
			if !ok {
				err := console.Err()
				fyne.Do(func() {
					if p.seq != seq || p.console != console {
						return
					}
					p.console = nil
					if p.stage != nil {
						p.stage.Detach()
					}
					if err != nil {
						p.setStatus(xo.ToneBad, consoleError(err))
					} else {
						p.setStatus(xo.ToneNeutral, tr("Console closed"))
					}
				})
				return
			}
			frame := console.Snapshot()
			if frame == nil {
				continue
			}
			fyne.Do(func() {
				if p.seq != seq || p.console != console {
					return
				}
				p.view.Image = frame
				p.view.Refresh()
			})
		}
	}()
}

func (p *ConsolePanel) setStatus(tone xo.Tone, text string) {
	p.status.SetText(text)
	p.dot.Color = ToneColor(tone)
	p.dot.Refresh()
	p.status.Refresh()
}

func consoleError(err error) string {
	if err == nil {
		return tr("Console closed")
	}
	if err == xo.ErrConsoleNeedsToken {
		return tr("Console requires a token-based connection.")
	}
	return trf("Console unavailable: %s", xo.FriendlyError(err))
}

// consoleStage is a focusable black surface around the framebuffer. It
// captures keyboard focus and forwards keys, pointer movement and buttons to
// the attached console session.
type consoleStage struct {
	widget.BaseWidget

	background *canvas.Rectangle
	image      *canvas.Image
	message    *widget.Label
	messageBox *fyne.Container

	input             consoleInput
	fbWidth, fbHeight int
	pressed           map[fyne.KeyName]uint32
	buttons           xo.PointerButtons
	pointerX          int
	pointerY          int
	pointerValid      bool
	wheelX            float32
	wheelY            float32
	onBack            func()
}

func newConsoleStage(image *canvas.Image) *consoleStage {
	message := widget.NewLabel("")
	message.Alignment = fyne.TextAlignCenter
	message.Wrapping = fyne.TextWrapWord
	message.SizeName = theme.SizeNameSubHeadingText
	message.Importance = widget.LowImportance
	message.Hide()
	messageBox := container.NewCenter(message)
	messageBox.Hide()

	stage := &consoleStage{
		background: canvas.NewRectangle(color.Black),
		image:      image,
		message:    message,
		messageBox: messageBox,
	}
	stage.ExtendBaseWidget(stage)
	return stage
}

// SetMessage shows a centred information message over the black console
// surface. An empty message hides it.
func (s *consoleStage) SetMessage(text string) {
	if text == "" {
		s.message.SetText("")
		s.messageBox.Hide()
		s.messageBox.Refresh()
		return
	}
	s.message.SetText(text)
	s.message.Show()
	s.messageBox.Show()
	s.messageBox.Refresh()
}

func (s *consoleStage) CreateRenderer() fyne.WidgetRenderer {
	return &consoleStageRenderer{stage: s}
}

func (s *consoleStage) Focus() {
	app := fyne.CurrentApp()
	if app == nil {
		return
	}
	if canvas := app.Driver().CanvasForObject(s); canvas != nil {
		canvas.Focus(s)
	}
}

type consoleStageRenderer struct {
	stage *consoleStage
}

func (r *consoleStageRenderer) Layout(size fyne.Size) {
	r.stage.background.Move(fyne.NewPos(0, 0))
	r.stage.background.Resize(size)
	r.stage.image.Move(fyne.NewPos(0, 0))
	r.stage.image.Resize(size)
	r.stage.messageBox.Move(fyne.NewPos(0, 0))
	r.stage.messageBox.Resize(size)
}

func (r *consoleStageRenderer) MinSize() fyne.Size {
	return fyne.NewSize(1, 1)
}

func (r *consoleStageRenderer) Refresh() {
	r.Layout(r.stage.Size())
	r.stage.background.Refresh()
	r.stage.image.Refresh()
}

func (r *consoleStageRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.stage.background, r.stage.image, r.stage.messageBox}
}

func (r *consoleStageRenderer) Destroy() {}
