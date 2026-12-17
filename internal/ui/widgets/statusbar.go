package widgets

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/xo"
)

type StatusBar struct {
	root     fyne.CanvasObject
	dot      *canvas.Text
	server   *widget.Label
	user     *widget.Label
	readonly *widget.Label
	live     *widget.Label
	message  *widget.Label
	updated  *widget.Label
}

func NewStatusBar() *StatusBar {
	s := &StatusBar{}
	s.dot = canvas.NewText("●", ToneColor(xo.ToneNeutral))
	s.dot.TextSize = 8
	s.server = widget.NewLabel(tr("not connected"))
	s.server.SizeName = theme.SizeNameCaptionText
	s.server.TextStyle = fyne.TextStyle{Bold: true}
	s.readonly = widget.NewLabel(tr("read-only"))
	s.readonly.SizeName = theme.SizeNameCaptionText
	s.readonly.Importance = widget.SuccessImportance
	s.live = widget.NewLabel("")
	s.live.SizeName = theme.SizeNameCaptionText
	s.live.Importance = widget.LowImportance
	s.message = widget.NewLabel("")
	s.message.SizeName = theme.SizeNameCaptionText
	s.updated = widget.NewLabel("")
	s.updated.SizeName = theme.SizeNameCaptionText
	s.updated.Importance = widget.LowImportance

	sep := widget.NewLabel("·")
	sep.SizeName = theme.SizeNameCaptionText
	sep.Importance = widget.LowImportance

	left := container.NewHBox(s.dot, s.server, s.readonly)
	right := container.NewHBox(s.message, s.live, s.updated)
	line := container.NewHBox(left, layout.NewSpacer(), right)
	content := container.New(layout.NewCustomPaddedLayout(4, 5, 14, 12), line)
	// No opaque background: the window background already paints the theme
	// colour, and a rectangle would square off the rounded bottom corners of
	// the Wayland client-side decorations.
	s.root = container.NewBorder(Hairline(), nil, nil, nil, content)
	return s
}

func (s *StatusBar) Widget() fyne.CanvasObject {
	return s.root
}

// SetConnection updates the server indicator.
func (s *StatusBar) SetConnection(ok bool, server string) {
	s.server.SetText(server)
	if ok {
		s.dot.Color = ToneColor(xo.ToneOK)
	} else {
		s.dot.Color = ToneColor(xo.ToneBad)
	}
	s.dot.Refresh()
}

// SetWatch updates the live-update indicator.
func (s *StatusBar) SetWatch(status xo.WatchStatus) {
	switch {
	case status.Mode == "events" && status.Connected:
		s.live.SetText(tr("live"))
		s.live.Importance = widget.SuccessImportance
	case status.Mode == "polling":
		s.live.SetText(tr("polling · 15s"))
		s.live.Importance = widget.WarningImportance
	case status.Mode == "stopped":
		s.live.SetText("")
		s.live.Importance = widget.LowImportance
	default:
		s.live.SetText(status.Message)
		s.live.Importance = widget.LowImportance
	}
	s.live.Refresh()
}

// SetMessage shows a transient state or error message.
func (s *StatusBar) SetMessage(text string, tone xo.Tone) {
	s.message.SetText(text)
	switch tone {
	case xo.ToneBad:
		s.message.Importance = widget.DangerImportance
	case xo.ToneWarn:
		s.message.Importance = widget.WarningImportance
	case xo.ToneOK:
		s.message.Importance = widget.SuccessImportance
	default:
		s.message.Importance = widget.LowImportance
	}
	s.message.Refresh()
}

// SetUpdated records the time of the last successful inventory load.
func (s *StatusBar) SetUpdated(t time.Time) {
	if t.IsZero() {
		s.updated.SetText("")
		return
	}
	s.updated.SetText("· " + t.Format("15:04"))
}

// SetRefreshHint restores the default keyboard hint.
func (s *StatusBar) SetRefreshHint() {
	s.updated.SetText("Ctrl K / Ctrl J / Ctrl R")
}
