package widgets

import (
	"maps"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/driver/mobile"

	"github.com/metal3d/xoboard/internal/xo"
)

// consoleWheelStep matches Fyne's default scroll speed, so one wheel notch
// produces one RFB wheel click.
const consoleWheelStep = float32(25)

// consoleInput is the input surface of a connected console session.
type consoleInput interface {
	Key(keysym uint32, down bool) error
	Pointer(buttons xo.PointerButtons, x, y int) error
}

var (
	_ fyne.Widget         = (*consoleStage)(nil)
	_ fyne.Focusable      = (*consoleStage)(nil)
	_ fyne.Shortcutable   = (*consoleStage)(nil)
	_ fyne.Tabbable       = (*consoleStage)(nil)
	_ fyne.Tappable       = (*consoleStage)(nil)
	_ fyne.Draggable      = (*consoleStage)(nil)
	_ fyne.Scrollable     = (*consoleStage)(nil)
	_ desktop.Keyable     = (*consoleStage)(nil)
	_ desktop.Mouseable   = (*consoleStage)(nil)
	_ desktop.Hoverable   = (*consoleStage)(nil)
	_ fyne.WidgetRenderer = (*consoleStageRenderer)(nil)
	_ consoleInput        = (*xo.Console)(nil)
)

// X11 keysyms used by the RFB KeyEvent message.
const (
	keysymShiftLeft      = 0xffe1
	keysymShiftRight     = 0xffe2
	keysymControlLeft    = 0xffe3
	keysymControlRight   = 0xffe4
	keysymCapsLock       = 0xffe5
	keysymAltLeft        = 0xffe9
	keysymISOLevel3Shift = 0xfe03
	keysymSuperLeft      = 0xffeb
	keysymSuperRight     = 0xffec

	keysymBackSpace = 0xff08
	keysymTab       = 0xff09
	keysymReturn    = 0xff0d
	keysymEscape    = 0xff1b
	keysymHome      = 0xff50
	keysymLeft      = 0xff51
	keysymUp        = 0xff52
	keysymRight     = 0xff53
	keysymDown      = 0xff54
	keysymPageUp    = 0xff55
	keysymPageDown  = 0xff56
	keysymEnd       = 0xff57
	keysymPrint     = 0xff61
	keysymInsert    = 0xff63
	keysymMenu      = 0xff67
	keysymKPEnter   = 0xff8d
	keysymF1        = 0xffbe
	keysymF12       = 0xffc9
	keysymDelete    = 0xffff
)

var modifierKeySyms = map[fyne.KeyName]uint32{
	desktop.KeyShiftLeft:    keysymShiftLeft,
	desktop.KeyShiftRight:   keysymShiftRight,
	desktop.KeyControlLeft:  keysymControlLeft,
	desktop.KeyControlRight: keysymControlRight,
	desktop.KeyAltLeft:      keysymAltLeft,
	// Right Alt is AltGr on most layouts: send ISO_Level3_Shift and let
	// TypedRune deliver the composed character.
	desktop.KeyAltRight:   keysymISOLevel3Shift,
	desktop.KeySuperLeft:  keysymSuperLeft,
	desktop.KeySuperRight: keysymSuperRight,
}

var specialKeySyms = map[fyne.KeyName]uint32{
	fyne.KeyEscape:         keysymEscape,
	fyne.KeyReturn:         keysymReturn,
	fyne.KeyTab:            keysymTab,
	fyne.KeyBackspace:      keysymBackSpace,
	fyne.KeyInsert:         keysymInsert,
	fyne.KeyDelete:         keysymDelete,
	fyne.KeyRight:          keysymRight,
	fyne.KeyLeft:           keysymLeft,
	fyne.KeyDown:           keysymDown,
	fyne.KeyUp:             keysymUp,
	fyne.KeyPageUp:         keysymPageUp,
	fyne.KeyPageDown:       keysymPageDown,
	fyne.KeyHome:           keysymHome,
	fyne.KeyEnd:            keysymEnd,
	fyne.KeyF1:             keysymF1,
	fyne.KeyF2:             keysymF1 + 1,
	fyne.KeyF3:             keysymF1 + 2,
	fyne.KeyF4:             keysymF1 + 3,
	fyne.KeyF5:             keysymF1 + 4,
	fyne.KeyF6:             keysymF1 + 5,
	fyne.KeyF7:             keysymF1 + 6,
	fyne.KeyF8:             keysymF1 + 7,
	fyne.KeyF9:             keysymF1 + 8,
	fyne.KeyF10:            keysymF1 + 9,
	fyne.KeyF11:            keysymF1 + 10,
	fyne.KeyF12:            keysymF12,
	fyne.KeyEnter:          keysymKPEnter,
	desktop.KeyCapsLock:    keysymCapsLock,
	desktop.KeyPrintScreen: keysymPrint,
	desktop.KeyMenu:        keysymMenu,
}

// Attach connects the stage to a console session and its framebuffer size.
// Any previous input state is released first.
func (s *consoleStage) Attach(input consoleInput, width, height int) {
	s.Detach()
	if input == nil || width <= 0 || height <= 0 {
		return
	}
	s.input = input
	s.fbWidth = width
	s.fbHeight = height
	s.pressed = make(map[fyne.KeyName]uint32)
}

// Detach releases held keys and pointer buttons, then forgets the session.
func (s *consoleStage) Detach() {
	s.releaseInput()
	s.input = nil
	s.fbWidth = 0
	s.fbHeight = 0
	s.pressed = nil
	s.pointerValid = false
	s.wheelX = 0
	s.wheelY = 0
}

func (s *consoleStage) releaseInput() {
	if s.input == nil {
		return
	}
	for _, name := range slices.Sorted(maps.Keys(s.pressed)) {
		s.sendKey(s.pressed[name], false)
	}
	clear(s.pressed)
	s.releaseButtons()
}

func (s *consoleStage) releaseButtons() {
	if s.input == nil || s.buttons == 0 {
		return
	}
	s.buttons = 0
	s.sendPointer(0, s.pointerX, s.pointerY)
}

func (s *consoleStage) sendKey(keysym uint32, down bool) {
	if s.input == nil {
		return
	}
	_ = s.input.Key(keysym, down)
}

func (s *consoleStage) sendPointer(buttons xo.PointerButtons, x, y int) {
	if s.input == nil {
		return
	}
	_ = s.input.Pointer(buttons, x, y)
	s.pointerX = x
	s.pointerY = y
	s.pointerValid = true
}

// framebufferPoint maps a position in the stage to framebuffer coordinates,
// following the contain fit used by the framebuffer canvas image.
func (s *consoleStage) framebufferPoint(pos fyne.Position) (x, y int, inside bool) {
	if s.fbWidth <= 0 || s.fbHeight <= 0 {
		return 0, 0, false
	}
	size := s.Size()
	if size.Width <= 0 || size.Height <= 0 {
		return 0, 0, false
	}
	scale := min(size.Width/float32(s.fbWidth), size.Height/float32(s.fbHeight))
	width := float32(s.fbWidth) * scale
	height := float32(s.fbHeight) * scale
	left := (size.Width - width) / 2
	top := (size.Height - height) / 2
	inside = pos.X >= left && pos.X < left+width && pos.Y >= top && pos.Y < top+height
	frameX := (pos.X - left) / width * float32(s.fbWidth)
	frameY := (pos.Y - top) / height * float32(s.fbHeight)
	x = min(max(int(frameX), 0), s.fbWidth-1)
	y = min(max(int(frameY), 0), s.fbHeight-1)
	return x, y, inside
}

func (s *consoleStage) pointerMove(pos fyne.Position) {
	if s.input == nil {
		return
	}
	x, y, inside := s.framebufferPoint(pos)
	if !inside && s.buttons == 0 {
		return
	}
	if s.pointerValid && s.pointerX == x && s.pointerY == y {
		return
	}
	s.sendPointer(s.buttons, x, y)
}

func pointerButton(button desktop.MouseButton) (xo.PointerButtons, bool) {
	switch button {
	case desktop.MouseButtonPrimary:
		return xo.PointerButtonLeft, true
	case desktop.MouseButtonSecondary:
		return xo.PointerButtonRight, true
	case desktop.MouseButtonTertiary:
		return xo.PointerButtonMiddle, true
	default:
		return 0, false
	}
}

func (s *consoleStage) Tapped(*fyne.PointEvent) {
	s.Focus()
}

func (s *consoleStage) FocusGained() {}

func (s *consoleStage) FocusLost() {
	s.releaseInput()
	s.wheelX = 0
	s.wheelY = 0
}

func (s *consoleStage) AcceptsTab() bool {
	return true
}

// TypedShortcut swallows application shortcuts while the console is focused so
// combinations such as Ctrl+R or Ctrl+K reach the VM instead of the shell.
func (s *consoleStage) TypedShortcut(fyne.Shortcut) {}

func (s *consoleStage) TypedKey(*fyne.KeyEvent) {}

func (s *consoleStage) TypedRune(r rune) {
	if s.input == nil || s.commandModifierHeld() {
		return
	}
	keysym := keysymForRune(r)
	if keysym == 0 {
		return
	}
	s.sendKey(keysym, true)
	s.sendKey(keysym, false)
}

func (s *consoleStage) KeyDown(ev *fyne.KeyEvent) {
	if ev == nil {
		return
	}
	if ev.Name == mobile.KeyBack {
		if s.onBack != nil {
			s.onBack()
		}
		return
	}
	if s.input == nil || ev.Name == "" {
		return
	}
	if keysym, ok := modifierKeySyms[ev.Name]; ok {
		if _, held := s.pressed[ev.Name]; held || ev.Repeat {
			return
		}
		s.pressed[ev.Name] = keysym
		s.sendKey(keysym, true)
		return
	}
	if keysym, ok := specialKeySyms[ev.Name]; ok {
		if _, held := s.pressed[ev.Name]; held || ev.Repeat {
			return
		}
		s.pressed[ev.Name] = keysym
		s.sendKey(keysym, true)
		return
	}
	if !s.commandModifierHeld() || ev.Repeat {
		return
	}
	if _, held := s.pressed[ev.Name]; held {
		return
	}
	keysym, ok := comboKeysym(ev.Name, s.shiftHeld())
	if !ok {
		return
	}
	s.pressed[ev.Name] = keysym
	s.sendKey(keysym, true)
}

func (s *consoleStage) KeyUp(ev *fyne.KeyEvent) {
	if s.input == nil || ev == nil {
		return
	}
	keysym, ok := s.pressed[ev.Name]
	if !ok {
		return
	}
	delete(s.pressed, ev.Name)
	s.sendKey(keysym, false)
}

func (s *consoleStage) keyHeld(name fyne.KeyName) bool {
	_, ok := s.pressed[name]
	return ok
}

func (s *consoleStage) shiftHeld() bool {
	return s.keyHeld(desktop.KeyShiftLeft) || s.keyHeld(desktop.KeyShiftRight)
}

func (s *consoleStage) commandModifierHeld() bool {
	return s.keyHeld(desktop.KeyControlLeft) ||
		s.keyHeld(desktop.KeyControlRight) ||
		s.keyHeld(desktop.KeyAltLeft) ||
		s.keyHeld(desktop.KeySuperLeft) ||
		s.keyHeld(desktop.KeySuperRight)
}

// comboKeysym maps a key name received while a command modifier is held.
// Fyne reports letter key names in upper case; the keysym follows Shift.
func comboKeysym(name fyne.KeyName, shift bool) (uint32, bool) {
	if name == fyne.KeySpace {
		return ' ', true
	}
	runes := []rune(name)
	if len(runes) != 1 {
		return 0, false
	}
	r := runes[0]
	if r >= 'A' && r <= 'Z' && !shift {
		r += 'a' - 'A'
	}
	keysym := keysymForRune(r)
	return keysym, keysym != 0
}

// keysymForRune maps a Unicode code point to its X11 keysym.
func keysymForRune(r rune) uint32 {
	if (r >= 0x20 && r <= 0x7e) || (r >= 0xa0 && r <= 0xff) {
		return uint32(r)
	}
	if r < 0x20 || r == 0x7f || r > 0x10ffff || (r >= 0xd800 && r <= 0xdfff) {
		return 0
	}
	return 0x01000000 | uint32(r)
}

func (s *consoleStage) MouseIn(ev *desktop.MouseEvent) {
	if ev != nil {
		s.pointerMove(ev.Position)
	}
}

func (s *consoleStage) MouseMoved(ev *desktop.MouseEvent) {
	if ev != nil {
		s.pointerMove(ev.Position)
	}
}

func (s *consoleStage) MouseOut() {}

func (s *consoleStage) MouseDown(ev *desktop.MouseEvent) {
	s.Focus()
	if s.input == nil || ev == nil {
		return
	}
	button, ok := pointerButton(ev.Button)
	if !ok {
		return
	}
	x, y, inside := s.framebufferPoint(ev.Position)
	if !inside {
		return
	}
	s.buttons |= button
	s.sendPointer(s.buttons, x, y)
}

func (s *consoleStage) MouseUp(ev *desktop.MouseEvent) {
	if s.input == nil || ev == nil {
		return
	}
	button, ok := pointerButton(ev.Button)
	if !ok || s.buttons&button == 0 {
		return
	}
	x, y, _ := s.framebufferPoint(ev.Position)
	s.buttons &^= button
	s.sendPointer(s.buttons, x, y)
}

func (s *consoleStage) Dragged(ev *fyne.DragEvent) {
	if ev != nil {
		s.pointerMove(ev.Position)
	}
}

func (s *consoleStage) DragEnd() {
	s.releaseButtons()
}

func (s *consoleStage) Scrolled(ev *fyne.ScrollEvent) {
	if s.input == nil || ev == nil {
		return
	}
	x, y, inside := s.framebufferPoint(ev.Position)
	if !inside {
		return
	}
	var stepsX, stepsY int
	s.wheelY, stepsY = consumeWheelScroll(s.wheelY, ev.Scrolled.DY)
	s.wheelX, stepsX = consumeWheelScroll(s.wheelX, ev.Scrolled.DX)
	if stepsY > 0 {
		for range stepsY {
			s.sendWheel(xo.PointerWheelUp, x, y)
		}
	} else {
		for range -stepsY {
			s.sendWheel(xo.PointerWheelDown, x, y)
		}
	}
	if stepsX > 0 {
		for range stepsX {
			s.sendWheel(xo.PointerWheelLeft, x, y)
		}
	} else {
		for range -stepsX {
			s.sendWheel(xo.PointerWheelRight, x, y)
		}
	}
}

func consumeWheelScroll(accumulated, delta float32) (float32, int) {
	total := accumulated + delta
	steps := int(total / consoleWheelStep)
	if steps == 0 {
		return total, 0
	}
	return total - float32(steps)*consoleWheelStep, steps
}

func (s *consoleStage) sendWheel(button xo.PointerButtons, x, y int) {
	s.sendPointer(s.buttons|button, x, y)
	s.sendPointer(s.buttons, x, y)
}
