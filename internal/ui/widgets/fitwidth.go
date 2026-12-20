package widgets

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
)

// fitWidthLayout keeps a child at its natural height while allowing it to
// shrink to the available width. It is used for charts whose desktop minimum
// width would otherwise force horizontal scrolling on narrow screens.
type fitWidthLayout struct{}

func (fitWidthLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) == 0 {
		return
	}
	objects[0].Move(fyne.NewPos(0, 0))
	objects[0].Resize(fyne.NewSize(size.Width, max(size.Height, objects[0].MinSize().Height)))
}

func (fitWidthLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) == 0 {
		return fyne.Size{}
	}
	return fyne.NewSize(1, objects[0].MinSize().Height)
}

// FitWidth wraps content so its minimum width stays small while it fills the
// width assigned by its parent.
func FitWidth(content fyne.CanvasObject) fyne.CanvasObject {
	return container.New(fitWidthLayout{}, content)
}
