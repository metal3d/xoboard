package widgets

import (
	"image"
	"slices"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/metal3d/xoboard/internal/xo"
)

type fakeInputEvent struct {
	kind   string
	keysym uint32
	down   bool
	mask   xo.PointerButtons
	x      int
	y      int
}

type fakeConsoleInput struct {
	events []fakeInputEvent
}

func (f *fakeConsoleInput) Key(keysym uint32, down bool) error {
	f.events = append(f.events, fakeInputEvent{kind: "key", keysym: keysym, down: down})
	return nil
}

func (f *fakeConsoleInput) Pointer(mask xo.PointerButtons, x, y int) error {
	f.events = append(f.events, fakeInputEvent{kind: "pointer", mask: mask, x: x, y: y})
	return nil
}

func newConsoleInputStage(input consoleInput, fbWidth, fbHeight int, size fyne.Size) *consoleStage {
	img := canvas.NewImageFromImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	stage := newConsoleStage(img)
	stage.Resize(size)
	stage.Attach(input, fbWidth, fbHeight)
	return stage
}

func assertInputEvents(t *testing.T, got, want []fakeInputEvent) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
}

func TestKeysymForRune(t *testing.T) {
	tests := []struct {
		name string
		r    rune
		want uint32
	}{
		{name: "lowercase letter", r: 'a', want: 0x61},
		{name: "uppercase letter", r: 'A', want: 0x41},
		{name: "space", r: ' ', want: 0x20},
		{name: "latin one accent", r: 'é', want: 0xe9},
		{name: "euro sign", r: '€', want: 0x010020ac},
		{name: "control character", r: '\n', want: 0},
		{name: "delete control", r: 0x7f, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keysymForRune(tt.r); got != tt.want {
				t.Fatalf("keysymForRune(%q) = %#x, want %#x", tt.r, got, tt.want)
			}
		})
	}
}

func TestSpecialKeySyms(t *testing.T) {
	tests := []struct {
		name string
		key  fyne.KeyName
		want uint32
	}{
		{name: "return", key: fyne.KeyReturn, want: 0xff0d},
		{name: "tab", key: fyne.KeyTab, want: 0xff09},
		{name: "backspace", key: fyne.KeyBackspace, want: 0xff08},
		{name: "escape", key: fyne.KeyEscape, want: 0xff1b},
		{name: "up arrow", key: fyne.KeyUp, want: 0xff52},
		{name: "page down", key: fyne.KeyPageDown, want: 0xff56},
		{name: "keypad enter", key: fyne.KeyEnter, want: 0xff8d},
		{name: "first function key", key: fyne.KeyF1, want: 0xffbe},
		{name: "last function key", key: fyne.KeyF12, want: 0xffc9},
		{name: "delete", key: fyne.KeyDelete, want: 0xffff},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := specialKeySyms[tt.key]; got != tt.want {
				t.Fatalf("specialKeySyms[%q] = %#x, want %#x", tt.key, got, tt.want)
			}
		})
	}
}

func TestConsoleStageKeyboard(t *testing.T) {
	tests := []struct {
		name string
		run  func(*consoleStage)
		want []fakeInputEvent
	}{
		{
			name: "plain rune press and release",
			run: func(s *consoleStage) {
				s.TypedRune('a')
			},
			want: []fakeInputEvent{
				{kind: "key", keysym: 0x61, down: true},
				{kind: "key", keysym: 0x61, down: false},
			},
		},
		{
			name: "shifted rune keeps shift state",
			run: func(s *consoleStage) {
				s.KeyDown(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
				s.TypedRune('A')
				s.KeyUp(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
			},
			want: []fakeInputEvent{
				{kind: "key", keysym: 0xffe1, down: true},
				{kind: "key", keysym: 0x41, down: true},
				{kind: "key", keysym: 0x41, down: false},
				{kind: "key", keysym: 0xffe1, down: false},
			},
		},
		{
			name: "ctrl c combo ignores typed rune and repeat",
			run: func(s *consoleStage) {
				s.KeyDown(&fyne.KeyEvent{Name: desktop.KeyControlLeft})
				s.TypedRune('x')
				s.KeyDown(&fyne.KeyEvent{Name: fyne.KeyC})
				s.KeyDown(&fyne.KeyEvent{Name: fyne.KeyC, Repeat: true})
				s.KeyUp(&fyne.KeyEvent{Name: fyne.KeyC})
				s.KeyUp(&fyne.KeyEvent{Name: desktop.KeyControlLeft})
			},
			want: []fakeInputEvent{
				{kind: "key", keysym: 0xffe3, down: true},
				{kind: "key", keysym: 0x63, down: true},
				{kind: "key", keysym: 0x63, down: false},
				{kind: "key", keysym: 0xffe3, down: false},
			},
		},
		{
			name: "ctrl shift c sends uppercase keysym",
			run: func(s *consoleStage) {
				s.KeyDown(&fyne.KeyEvent{Name: desktop.KeyControlLeft})
				s.KeyDown(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
				s.KeyDown(&fyne.KeyEvent{Name: fyne.KeyC})
				s.KeyUp(&fyne.KeyEvent{Name: fyne.KeyC})
				s.KeyUp(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
				s.KeyUp(&fyne.KeyEvent{Name: desktop.KeyControlLeft})
			},
			want: []fakeInputEvent{
				{kind: "key", keysym: 0xffe3, down: true},
				{kind: "key", keysym: 0xffe1, down: true},
				{kind: "key", keysym: 0x43, down: true},
				{kind: "key", keysym: 0x43, down: false},
				{kind: "key", keysym: 0xffe1, down: false},
				{kind: "key", keysym: 0xffe3, down: false},
			},
		},
		{
			name: "alt gr lets the composed rune through",
			run: func(s *consoleStage) {
				s.KeyDown(&fyne.KeyEvent{Name: desktop.KeyAltRight})
				s.TypedRune('@')
				s.KeyUp(&fyne.KeyEvent{Name: desktop.KeyAltRight})
			},
			want: []fakeInputEvent{
				{kind: "key", keysym: 0xfe03, down: true},
				{kind: "key", keysym: 0x40, down: true},
				{kind: "key", keysym: 0x40, down: false},
				{kind: "key", keysym: 0xfe03, down: false},
			},
		},
		{
			name: "special key ignores repeat",
			run: func(s *consoleStage) {
				s.KeyDown(&fyne.KeyEvent{Name: fyne.KeyUp})
				s.KeyDown(&fyne.KeyEvent{Name: fyne.KeyUp, Repeat: true})
				s.KeyUp(&fyne.KeyEvent{Name: fyne.KeyUp})
			},
			want: []fakeInputEvent{
				{kind: "key", keysym: 0xff52, down: true},
				{kind: "key", keysym: 0xff52, down: false},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := &fakeConsoleInput{}
			stage := newConsoleInputStage(input, 1024, 768, fyne.NewSize(800, 600))
			if !stage.AcceptsTab() {
				t.Fatal("console stage must capture Tab")
			}
			tt.run(stage)
			assertInputEvents(t, input.events, tt.want)
		})
	}
}

func TestConsoleStagePointer(t *testing.T) {
	tests := []struct {
		name string
		run  func(*consoleStage)
		want []fakeInputEvent
	}{
		{
			name: "contain mapping in letterboxed stage",
			run: func(s *consoleStage) {
				s.MouseIn(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(400, 400)}})
				s.MouseDown(&desktop.MouseEvent{
					PointEvent: fyne.PointEvent{Position: fyne.NewPos(400, 400)},
					Button:     desktop.MouseButtonPrimary,
				})
				s.MouseMoved(&desktop.MouseEvent{
					PointEvent: fyne.PointEvent{Position: fyne.NewPos(200, 200)},
					Button:     desktop.MouseButtonPrimary,
				})
				s.MouseUp(&desktop.MouseEvent{
					PointEvent: fyne.PointEvent{Position: fyne.NewPos(200, 500)},
					Button:     desktop.MouseButtonPrimary,
				})
			},
			want: []fakeInputEvent{
				{kind: "pointer", mask: 0, x: 512, y: 384},
				{kind: "pointer", mask: xo.PointerButtonLeft, x: 512, y: 384},
				{kind: "pointer", mask: xo.PointerButtonLeft, x: 256, y: 128},
				{kind: "pointer", mask: 0, x: 256, y: 512},
			},
		},
		{
			name: "secondary and middle buttons combine",
			run: func(s *consoleStage) {
				pos := fyne.NewPos(400, 400)
				s.MouseDown(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: pos}, Button: desktop.MouseButtonSecondary})
				s.MouseDown(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: pos}, Button: desktop.MouseButtonTertiary})
				s.MouseUp(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: pos}, Button: desktop.MouseButtonSecondary})
				s.MouseUp(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: pos}, Button: desktop.MouseButtonTertiary})
			},
			want: []fakeInputEvent{
				{kind: "pointer", mask: xo.PointerButtonRight, x: 512, y: 384},
				{kind: "pointer", mask: xo.PointerButtonRight | xo.PointerButtonMiddle, x: 512, y: 384},
				{kind: "pointer", mask: xo.PointerButtonMiddle, x: 512, y: 384},
				{kind: "pointer", mask: 0, x: 512, y: 384},
			},
		},
		{
			name: "click in letterbox is ignored",
			run: func(s *consoleStage) {
				pos := fyne.NewPos(400, 50)
				s.MouseDown(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: pos}, Button: desktop.MouseButtonPrimary})
				s.MouseUp(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: pos}, Button: desktop.MouseButtonPrimary})
			},
			want: nil,
		},
		{
			name: "drag moves pressed pointer and drag end releases",
			run: func(s *consoleStage) {
				s.MouseDown(&desktop.MouseEvent{
					PointEvent: fyne.PointEvent{Position: fyne.NewPos(400, 400)},
					Button:     desktop.MouseButtonPrimary,
				})
				s.Dragged(&fyne.DragEvent{
					PointEvent: fyne.PointEvent{Position: fyne.NewPos(500, 400)},
					Dragged:    fyne.NewDelta(100, 0),
				})
				s.DragEnd()
			},
			want: []fakeInputEvent{
				{kind: "pointer", mask: xo.PointerButtonLeft, x: 512, y: 384},
				{kind: "pointer", mask: xo.PointerButtonLeft, x: 640, y: 384},
				{kind: "pointer", mask: 0, x: 640, y: 384},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := &fakeConsoleInput{}
			stage := newConsoleInputStage(input, 1024, 768, fyne.NewSize(800, 800))
			tt.run(stage)
			assertInputEvents(t, input.events, tt.want)
		})
	}
}

func TestConsoleStageWheel(t *testing.T) {
	inside := fyne.PointEvent{Position: fyne.NewPos(400, 400)}
	outside := fyne.PointEvent{Position: fyne.NewPos(400, 50)}
	tests := []struct {
		name string
		run  func(*consoleStage)
		want []fakeInputEvent
	}{
		{
			name: "wheel up",
			run: func(s *consoleStage) {
				s.Scrolled(&fyne.ScrollEvent{PointEvent: inside, Scrolled: fyne.NewDelta(0, 25)})
			},
			want: []fakeInputEvent{
				{kind: "pointer", mask: xo.PointerWheelUp, x: 512, y: 384},
				{kind: "pointer", mask: 0, x: 512, y: 384},
			},
		},
		{
			name: "wheel down",
			run: func(s *consoleStage) {
				s.Scrolled(&fyne.ScrollEvent{PointEvent: inside, Scrolled: fyne.NewDelta(0, -25)})
			},
			want: []fakeInputEvent{
				{kind: "pointer", mask: xo.PointerWheelDown, x: 512, y: 384},
				{kind: "pointer", mask: 0, x: 512, y: 384},
			},
		},
		{
			name: "wheel left",
			run: func(s *consoleStage) {
				s.Scrolled(&fyne.ScrollEvent{PointEvent: inside, Scrolled: fyne.NewDelta(25, 0)})
			},
			want: []fakeInputEvent{
				{kind: "pointer", mask: xo.PointerWheelLeft, x: 512, y: 384},
				{kind: "pointer", mask: 0, x: 512, y: 384},
			},
		},
		{
			name: "wheel right",
			run: func(s *consoleStage) {
				s.Scrolled(&fyne.ScrollEvent{PointEvent: inside, Scrolled: fyne.NewDelta(-25, 0)})
			},
			want: []fakeInputEvent{
				{kind: "pointer", mask: xo.PointerWheelRight, x: 512, y: 384},
				{kind: "pointer", mask: 0, x: 512, y: 384},
			},
		},
		{
			name: "small deltas accumulate",
			run: func(s *consoleStage) {
				s.Scrolled(&fyne.ScrollEvent{PointEvent: inside, Scrolled: fyne.NewDelta(0, 10)})
				s.Scrolled(&fyne.ScrollEvent{PointEvent: inside, Scrolled: fyne.NewDelta(0, 10)})
				s.Scrolled(&fyne.ScrollEvent{PointEvent: inside, Scrolled: fyne.NewDelta(0, 5)})
			},
			want: []fakeInputEvent{
				{kind: "pointer", mask: xo.PointerWheelUp, x: 512, y: 384},
				{kind: "pointer", mask: 0, x: 512, y: 384},
			},
		},
		{
			name: "wheel in letterbox is ignored",
			run: func(s *consoleStage) {
				s.Scrolled(&fyne.ScrollEvent{PointEvent: outside, Scrolled: fyne.NewDelta(0, 25)})
			},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := &fakeConsoleInput{}
			stage := newConsoleInputStage(input, 1024, 768, fyne.NewSize(800, 800))
			tt.run(stage)
			assertInputEvents(t, input.events, tt.want)
		})
	}
}

func TestConsoleStageReleasesHeldInput(t *testing.T) {
	held := func(s *consoleStage) {
		s.KeyDown(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
		s.KeyDown(&fyne.KeyEvent{Name: fyne.KeyReturn})
		s.MouseDown(&desktop.MouseEvent{
			PointEvent: fyne.PointEvent{Position: fyne.NewPos(400, 400)},
			Button:     desktop.MouseButtonPrimary,
		})
	}
	released := []fakeInputEvent{
		{kind: "key", keysym: 0xffe1, down: false},
		{kind: "key", keysym: 0xff0d, down: false},
		{kind: "pointer", mask: 0, x: 512, y: 512},
	}
	tests := []struct {
		name    string
		release func(*consoleStage)
	}{
		{name: "focus lost", release: func(s *consoleStage) { s.FocusLost() }},
		{name: "detach", release: func(s *consoleStage) { s.Detach() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := &fakeConsoleInput{}
			stage := newConsoleInputStage(input, 1024, 768, fyne.NewSize(800, 600))
			held(stage)
			input.events = nil
			tt.release(stage)
			assertInputEvents(t, input.events, released)
		})
	}
}
