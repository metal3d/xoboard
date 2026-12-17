package widgets

import "fyne.io/fyne/v2"

// Theme colour names used by XOboard widgets. They are plain theme names so a
// custom theme can provide them without importing fyne-x.
const (
	// ColorNameCard is the background colour of a card.
	ColorNameCard fyne.ThemeColorName = "card"
	// ColorNameSidebar is the background colour of the navigation panel.
	ColorNameSidebar fyne.ThemeColorName = "sidebar"
	// ColorNameSidebarSelection is the background colour of a selected row.
	ColorNameSidebarSelection fyne.ThemeColorName = "sidebarSelection"
)
