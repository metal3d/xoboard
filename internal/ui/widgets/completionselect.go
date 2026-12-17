package widgets

import (
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	xwidget "fyne.io/x/fyne/widget"
)

// CompletionSelect is an editable select with type-ahead completion. The
// wrapped entry is the actual Fyne widget; the component keeps the selected
// value separate from the text so a partial query does not look like a valid
// selection.
type CompletionSelect struct {
	entry *xwidget.CompletionEntry
	clear *widget.Button

	all      []string
	selected string
	suppress bool

	onSelected func(string)
	onFiltered func(matches int)
}

var _ Component = (*CompletionSelect)(nil)

// NewCompletionSelect creates a completion select. onSelected is called with
// the exact option, or with an empty string when the text no longer matches
// one.
func NewCompletionSelect(options []string, onSelected func(string)) *CompletionSelect {
	c := &CompletionSelect{
		all:        slices.Clone(options),
		onSelected: onSelected,
	}
	c.entry = xwidget.NewCompletionEntry(slices.Clone(options))
	c.entry.SetPlaceHolder(tr("Search…"))
	c.entry.CustomCreate = func() fyne.CanvasObject {
		label := widget.NewLabel("")
		label.Truncation = fyne.TextTruncateEllipsis
		label.Wrapping = fyne.TextWrapOff
		return label
	}
	c.entry.CustomUpdate = func(id widget.ListItemID, object fyne.CanvasObject) {
		label, ok := object.(*widget.Label)
		if !ok {
			return
		}
		if id >= 0 && id < len(c.entry.Options) {
			label.SetText(c.entry.Options[id])
		}
	}

	c.clear = widget.NewButtonWithIcon("", theme.CancelIcon(), func() {
		c.entry.SetText("")
	})
	c.clear.Importance = widget.LowImportance
	c.clear.Hide()
	c.entry.ActionItem = c.clear

	c.entry.OnChanged = c.textChanged
	return c
}

// Widget returns the underlying completion entry.
func (c *CompletionSelect) Widget() fyne.CanvasObject {
	return c.entry
}

// SetSelected sets the visible text without opening the completion menu.
func (c *CompletionSelect) SetSelected(option string) {
	c.suppress = true
	c.entry.SetText(option)
	c.suppress = false
	c.selected = option
	c.entry.HideCompletion()
	c.updateClear()
	c.notify(option)
}

// SetOnFiltered registers a callback receiving the number of matching options.
func (c *CompletionSelect) SetOnFiltered(fn func(matches int)) {
	c.onFiltered = fn
}

// SetPlaceHolder sets the placeholder shown while the entry is empty.
func (c *CompletionSelect) SetPlaceHolder(text string) {
	c.entry.SetPlaceHolder(text)
}

// Disable makes the entry and its clear action non-interactive.
func (c *CompletionSelect) Disable() {
	c.entry.Disable()
	c.clear.Disable()
}

// Enable makes the entry and its clear action interactive again.
func (c *CompletionSelect) Enable() {
	c.entry.Enable()
	c.clear.Enable()
}

// SetOptions replaces the available options. A selection that is no longer
// present is cleared.
func (c *CompletionSelect) SetOptions(options []string) {
	c.all = slices.Clone(options)
	c.entry.SetOptions(c.all)
	if c.selected != "" && !slices.Contains(c.all, c.selected) {
		c.suppress = true
		c.entry.SetText("")
		c.suppress = false
		c.selected = ""
		c.notify("")
		c.updateClear()
	}
}

// SetText simulates typing in the entry, filtering the completion menu.
func (c *CompletionSelect) SetText(text string) {
	c.entry.SetText(text)
}

// Text returns the current entry text, which may be a partial query.
func (c *CompletionSelect) Text() string {
	return c.entry.Text
}

// Selected returns the last exact option, or an empty string for a partial
// query.
func (c *CompletionSelect) Selected() string {
	return c.selected
}

func (c *CompletionSelect) textChanged(text string) {
	if c.suppress {
		return
	}
	matches := filterStrings(c.all, text)
	c.entry.SetOptions(matches)
	c.entry.ShowCompletion()
	c.updateClear()
	if c.onFiltered != nil {
		c.onFiltered(len(matches))
	}

	if slices.Contains(c.all, text) {
		c.selected = text
		c.notify(text)
		return
	}
	if c.selected != "" {
		c.selected = ""
		c.notify("")
	}
}

func (c *CompletionSelect) notify(option string) {
	if c.onSelected != nil {
		c.onSelected(option)
	}
}

func (c *CompletionSelect) updateClear() {
	if c.entry.Text == "" {
		c.clear.Hide()
	} else {
		c.clear.Show()
	}
	c.clear.Refresh()
}

func filterStrings(options []string, query string) []string {
	matches := make([]string, 0, len(options))
	for _, option := range options {
		if matchesSearch(option, query) {
			matches = append(matches, option)
		}
	}
	return matches
}
