package widgets

import "fyne.io/fyne/v2"

// Component is implemented by composite widgets that expose their root canvas
// object through Widget.
type Component interface {
	Widget() fyne.CanvasObject
}

var (
	_ Component = (*StatusBar)(nil)
	_ Component = (*ConsolePanel)(nil)
	_ Component = (*ResourceList)(nil)
	_ Component = (*TopBar)(nil)
)
