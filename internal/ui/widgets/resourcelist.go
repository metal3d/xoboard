package widgets

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/xo"
)

// Filter is the search field used by resource lists. It embeds a Fyne Entry
// and composes a clear action around it.
type Filter struct {
	*widget.Entry
	clear *widget.Button
	root  fyne.CanvasObject
}

var (
	_ fyne.Widget = (*Filter)(nil)
	_ Component   = (*Filter)(nil)
)

// NewFilter creates a filter entry. The clear action is hidden while the field
// is empty.
func NewFilter(placeholder string, onChanged func(string)) *Filter {
	entry := widget.NewEntry()
	entry.SetPlaceHolder(placeholder)

	filter := &Filter{Entry: entry}
	filter.clear = widget.NewButtonWithIcon("", theme.CancelIcon(), func() {
		entry.SetText("")
	})
	filter.clear.Importance = widget.LowImportance
	filter.clear.Hide()

	entry.OnChanged = func(text string) {
		if text == "" {
			filter.clear.Hide()
		} else {
			filter.clear.Show()
		}
		filter.clear.Refresh()
		if onChanged != nil {
			onChanged(text)
		}
	}
	filter.root = container.NewBorder(nil, nil, nil, filter.clear, entry)
	return filter
}

// Widget returns the filter root, including its clear action.
func (f *Filter) Widget() fyne.CanvasObject {
	return f.root
}

// Clear empties the filter.
func (f *Filter) Clear() {
	f.SetText("")
}

// tableCell is one rendered value in the resource table.
type tableCell struct {
	widget.BaseWidget
	bg       *canvas.Rectangle
	dot      *canvas.Text
	label    *widget.Label
	selected bool
}

var (
	_ fyne.Widget         = (*tableCell)(nil)
	_ fyne.WidgetRenderer = (*tableCellRenderer)(nil)
	_ fyne.Widget         = (*tableHeaderCell)(nil)
	_ fyne.WidgetRenderer = (*tableHeaderRenderer)(nil)
)

type tableCellRenderer struct {
	cell *tableCell
}

func (c *tableCell) CreateRenderer() fyne.WidgetRenderer {
	c.ExtendBaseWidget(c)
	c.bg = canvas.NewRectangle(color.Transparent)
	c.bg.CornerRadius = 4
	return &tableCellRenderer{cell: c}
}

func (r *tableCellRenderer) Layout(size fyne.Size) {
	cell := r.cell
	cell.bg.Move(fyne.NewPos(0, 0))
	cell.bg.Resize(size)
	height := float32(20)
	y := max((size.Height-height)/2, 0)
	dotSize := float32(9)
	cell.dot.Resize(fyne.NewSize(dotSize, dotSize))
	cell.dot.Move(fyne.NewPos(9, (size.Height-dotSize)/2))
	x := float32(9)
	if cell.dot.Visible() {
		x = 23
	}
	cell.label.Resize(fyne.NewSize(size.Width-x-4, height))
	cell.label.Move(fyne.NewPos(x, y))
}

func (r *tableCellRenderer) MinSize() fyne.Size {
	return fyne.NewSize(24, 30)
}

func (r *tableCellRenderer) Refresh() {
	th := fyne.CurrentApp().Settings().Theme()
	variant := fyne.CurrentApp().Settings().ThemeVariant()
	if r.cell.selected {
		r.cell.bg.FillColor = th.Color(theme.ColorNameSelection, variant)
	} else {
		r.cell.bg.FillColor = color.Transparent
	}
	r.Layout(r.cell.Size())
	r.cell.bg.Refresh()
	r.cell.label.Refresh()
	r.cell.dot.Refresh()
}

func (r *tableCellRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.cell.bg, r.cell.label, r.cell.dot}
}

func (r *tableCellRenderer) Destroy() {}

type tableHeaderCell struct {
	widget.BaseWidget
	label *widget.Label
}

type tableHeaderRenderer struct {
	cell *tableHeaderCell
}

func (c *tableHeaderCell) CreateRenderer() fyne.WidgetRenderer {
	c.ExtendBaseWidget(c)
	return &tableHeaderRenderer{cell: c}
}

func (r *tableHeaderRenderer) Layout(size fyne.Size) {
	height := float32(18)
	r.cell.label.Resize(fyne.NewSize(size.Width-13, height))
	r.cell.label.Move(fyne.NewPos(9, (size.Height-height)/2))
}

func (r *tableHeaderRenderer) MinSize() fyne.Size {
	return fyne.NewSize(24, 30)
}

func (r *tableHeaderRenderer) Refresh() {
	r.cell.label.Refresh()
}

func (r *tableHeaderRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.cell.label}
}

func (r *tableHeaderRenderer) Destroy() {}

// ResourceTable is the table widget used by resource lists. It embeds a Fyne
// Table and owns columns, rows, filtering visibility and selection.
type ResourceTable struct {
	*widget.Table

	columns        []xo.Column
	rows           []xo.Row
	visible        []xo.Row
	selected       string
	suppressSelect bool
	onOpen         func(xo.Row)
}

var _ fyne.Widget = (*ResourceTable)(nil)

// NewResourceTable creates an empty resource table.
func NewResourceTable(onOpen func(xo.Row)) *ResourceTable {
	t := &ResourceTable{onOpen: onOpen}
	t.Table = widget.NewTable(
		func() (int, int) { return len(t.visible), len(t.columns) },
		newTableCell,
		t.updateCell,
	)
	t.ShowHeaderRow = true
	t.HideSeparators = true
	t.CreateHeader = func() fyne.CanvasObject {
		label := widget.NewLabel("")
		label.TextStyle = fyne.TextStyle{Bold: true}
		label.SizeName = theme.SizeNameCaptionText
		label.Importance = widget.MediumImportance
		cell := &tableHeaderCell{label: label}
		cell.ExtendBaseWidget(cell)
		return cell
	}
	t.UpdateHeader = func(id widget.TableCellID, obj fyne.CanvasObject) {
		cell, ok := obj.(*tableHeaderCell)
		if !ok {
			return
		}
		if id.Row < 0 && id.Col >= 0 && id.Col < len(t.columns) {
			cell.label.SetText(strings.ToUpper(t.columns[id.Col].Title))
			cell.label.Refresh()
		}
	}
	t.OnSelected = func(id widget.TableCellID) {
		if t.suppressSelect || id.Row < 0 || id.Row >= len(t.visible) {
			return
		}
		row := t.visible[id.Row]
		t.selected = row.ID
		t.Refresh()
		t.open(row)
	}
	t.SetRowHeight(-1, 34)
	return t
}

// SetData replaces the columns and rows. Visibility is applied separately by
// the owning ResourceList with SetVisible.
func (t *ResourceTable) SetData(columns []xo.Column, rows []xo.Row) {
	t.columns = columns
	t.rows = rows
	for index, column := range columns {
		t.SetColumnWidth(index, column.Width)
	}
	t.Refresh()
}

// SetVisible sets the filtered rows and restores the selected row if it is
// still present.
func (t *ResourceTable) SetVisible(rows []xo.Row) {
	t.visible = rows
	t.restoreSelection()
	t.Refresh()
}

// SetSelected highlights one row without opening it.
func (t *ResourceTable) SetSelected(id string) {
	t.selected = id
	t.restoreSelection()
}

// ClearSelection removes the current selection.
func (t *ResourceTable) ClearSelection() {
	t.selected = ""
	t.suppressSelect = true
	t.UnselectAll()
	t.suppressSelect = false
	t.Refresh()
}

// SelectByName opens the first visible row with this exact name.
func (t *ResourceTable) SelectByName(name string) bool {
	for _, row := range t.visible {
		if strings.EqualFold(row.Name, name) {
			t.selected = row.ID
			t.restoreSelection()
			t.open(row)
			return true
		}
	}
	return false
}

// SelectByID opens the visible row with this identifier.
func (t *ResourceTable) SelectByID(id string) bool {
	for _, row := range t.visible {
		if row.ID == id {
			t.selected = id
			t.restoreSelection()
			t.open(row)
			return true
		}
	}
	return false
}

func (t *ResourceTable) open(row xo.Row) {
	if t.onOpen != nil {
		t.onOpen(row)
	}
}

func (t *ResourceTable) restoreSelection() {
	if t.selected == "" {
		return
	}
	for index, row := range t.visible {
		if row.ID != t.selected {
			continue
		}
		t.suppressSelect = true
		t.Select(widget.TableCellID{Row: index, Col: 0})
		t.suppressSelect = false
		t.Refresh()
		return
	}
	t.suppressSelect = true
	t.UnselectAll()
	t.suppressSelect = false
	t.Refresh()
}

func (t *ResourceTable) updateCell(id widget.TableCellID, obj fyne.CanvasObject) {
	cell, ok := obj.(*tableCell)
	if !ok {
		return
	}
	if id.Row < 0 {
		return
	}
	if id.Row >= len(t.visible) || id.Col >= len(t.columns) {
		cell.label.SetText("")
		cell.dot.Hide()
		return
	}
	row := t.visible[id.Row]
	if id.Col >= len(row.Cells) {
		cell.label.SetText("")
		cell.dot.Hide()
		return
	}
	value := row.Cells[id.Col]
	text := value.Text
	if id.Col == 0 {
		text = MiddleTruncate(text, 38)
	}
	cell.label.SetText(text)
	cell.label.Importance = ImportanceForTone(value.Tone)
	selected := t.selected != "" && row.ID == t.selected
	cell.selected = selected
	if id.Col == 0 && selected {
		cell.label.Importance = widget.HighImportance
	}
	if value.Bold {
		cell.label.TextStyle = fyne.TextStyle{Bold: true}
	} else {
		cell.label.TextStyle = fyne.TextStyle{}
	}
	if value.Dot {
		cell.dot.Show()
		cell.dot.Color = ToneColor(value.Tone)
	} else {
		cell.dot.Hide()
	}
	cell.Refresh()
}

// ResourceList composes a title toolbar, a Filter and a ResourceTable.
type ResourceList struct {
	root fyne.CanvasObject

	table    *ResourceTable
	filter   *Filter
	title    *widget.Label
	count    *widget.Label
	problem  *widget.Button
	action   *widget.Button
	refresh  *widget.Button
	empty    *widget.Label
	emptyBox *fyne.Container

	rows         []xo.Row
	summary      string
	filterText   string
	problemsOnly bool
	lastFilter   string
	lastProblems bool

	onRefresh func()

	visibleCount int
}

var _ Component = (*ResourceList)(nil)

// NewResourceList creates a filterable resource list.
func NewResourceList(onOpen func(xo.Row), onRefresh func()) *ResourceList {
	v := &ResourceList{onRefresh: onRefresh}

	v.title = widget.NewLabel("")
	v.title.SizeName = theme.SizeNameSubHeadingText
	v.title.TextStyle = fyne.TextStyle{Bold: true}
	v.count = widget.NewLabel("")
	v.count.SizeName = theme.SizeNameCaptionText
	v.count.Importance = widget.LowImportance
	v.count.Wrapping = fyne.TextWrapWord

	v.filter = NewFilter(tr("Filter…"), func(text string) {
		v.filterText = text
		v.applyFilter()
	})
	filterWrap := container.New(layout.NewGridWrapLayout(fyne.NewSize(180, 34)), v.filter.Widget())

	v.problem = widget.NewButtonWithIcon(tr("Problems"), theme.WarningIcon(), func() {
		v.problemsOnly = !v.problemsOnly
		v.updateProblemButton()
		v.applyFilter()
	})
	v.problem.Importance = widget.LowImportance

	v.action = widget.NewButtonWithIcon("", theme.ContentAddIcon(), nil)
	v.action.Importance = widget.LowImportance
	v.action.Hide()

	v.refresh = widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		if v.onRefresh != nil {
			v.onRefresh()
		}
	})
	v.refresh.Importance = widget.LowImportance

	v.table = NewResourceTable(onOpen)

	titleRow := container.NewBorder(nil, nil, v.title, container.NewHBox(v.action, v.problem, v.refresh))
	filterRow := container.NewBorder(nil, nil, filterWrap, nil, v.count)
	toolbar := container.NewVBox(titleRow, filterRow)

	v.empty = widget.NewLabel("")
	v.empty.Wrapping = fyne.TextWrapWord
	v.empty.Importance = widget.LowImportance
	v.empty.Alignment = fyne.TextAlignCenter
	v.emptyBox = container.NewCenter(container.New(layout.NewGridWrapLayout(fyne.NewSize(300, 60)), v.empty))
	v.emptyBox.Hide()

	content := container.NewStack(v.table, v.emptyBox)
	header := container.NewVBox(
		container.New(layout.NewCustomPaddedLayout(10, 10, 14, 10), toolbar),
		Hairline(),
	)
	v.root = container.NewBorder(header, nil, nil, nil, content)
	return v
}

func (v *ResourceList) Widget() fyne.CanvasObject {
	return v.root
}

// SetAction shows an optional primary action in the list toolbar. An empty
// label gives an icon-only button.
func (v *ResourceList) SetAction(label string, icon fyne.Resource, onTap func()) {
	v.action.Text = label
	v.action.Icon = icon
	v.action.OnTapped = onTap
	v.action.Show()
	v.action.Refresh()
}

// ClearAction hides the optional primary action.
func (v *ResourceList) ClearAction() {
	v.action.Hide()
	v.action.Refresh()
}

func (v *ResourceList) SetTitle(title, subtitle string) {
	v.title.SetText(title)
	v.count.SetText(subtitle)
	if len(v.rows) == 0 {
		v.empty.SetText(tr("Loading…"))
		v.emptyBox.Show()
	}
}

func (v *ResourceList) SetData(data xo.Table) {
	v.rows = data.Rows
	v.summary = data.Summary
	v.table.SetData(data.Columns, data.Rows)
	v.applyFilter()
}

// VisibleCount returns the number of rows currently passing the filter.
func (v *ResourceList) VisibleCount() int {
	if v == nil {
		return 0
	}
	return v.visibleCount
}

// FilterText returns the current text filter.
func (v *ResourceList) FilterText() string {
	if v == nil {
		return ""
	}
	return v.filterText
}

func (v *ResourceList) SetFilter(text string) {
	if v == nil || v.filter == nil {
		return
	}
	v.filter.SetText(strings.TrimSpace(text))
}

func (v *ResourceList) ResetFilter() {
	v.problemsOnly = false
	v.filterText = ""
	v.filter.SetText("")
	v.updateProblemButton()
	v.applyFilter()
	v.table.ScrollToTop()
}

func (v *ResourceList) SetSelected(id string) {
	v.table.SetSelected(id)
}

func (v *ResourceList) ClearSelection() {
	v.table.ClearSelection()
}

func (v *ResourceList) SelectByName(name string) bool {
	return v.table.SelectByName(name)
}

func (v *ResourceList) SelectByID(id string) bool {
	return v.table.SelectByID(id)
}

func (v *ResourceList) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(v.filterText))
	visible := make([]xo.Row, 0, len(v.rows))
	for _, row := range v.rows {
		if v.problemsOnly && row.Tone.Severity() < xo.ToneWarn.Severity() {
			continue
		}
		if query != "" && !rowMatches(row, query) {
			continue
		}
		visible = append(visible, row)
	}
	criteriaChanged := v.filterText != v.lastFilter || v.problemsOnly != v.lastProblems
	v.lastFilter = v.filterText
	v.lastProblems = v.problemsOnly

	v.visibleCount = len(visible)
	v.table.SetVisible(visible)
	if criteriaChanged {
		v.table.ScrollToTop()
	}
	v.updateProblemButton()

	total := len(v.rows)
	count := len(visible)
	text := trf("%d items", count)
	if query != "" || v.problemsOnly {
		text = trf("%d of %d", count, total)
	}
	if v.summary != "" {
		text += " · " + v.summary
	}
	v.count.SetText(text)

	if count == 0 {
		switch {
		case total == 0:
			v.empty.SetText(tr("Nothing here yet."))
		case query != "":
			v.empty.SetText(trf("No resource matches %q.", v.filterText))
		case v.problemsOnly:
			v.empty.SetText(tr("No problem detected. Nice."))
		default:
			v.empty.SetText(tr("Nothing to show."))
		}
		v.emptyBox.Show()
	} else {
		v.emptyBox.Hide()
	}
}

func rowMatches(row xo.Row, query string) bool {
	var text strings.Builder
	text.WriteString(row.Name)
	if row.SearchText != "" {
		text.WriteByte(' ')
		text.WriteString(row.SearchText)
	}
	for _, cell := range row.Cells {
		text.WriteByte(' ')
		text.WriteString(cell.Text)
	}
	return matchesSearch(text.String(), query)
}

func (v *ResourceList) updateProblemButton() {
	count := 0
	for _, row := range v.rows {
		if row.Tone.Severity() >= xo.ToneWarn.Severity() {
			count++
		}
	}
	label := tr("Problems")
	if count > 0 {
		label = trf("Problems · %d", count)
	}
	v.problem.SetText(label)
	if v.problemsOnly {
		v.problem.Importance = widget.HighImportance
	} else {
		v.problem.Importance = widget.LowImportance
	}
	v.problem.Refresh()
}

func (v *ResourceList) SetLoading(loading bool) {
	if loading && len(v.rows) == 0 {
		v.empty.SetText(tr("Loading…"))
		v.emptyBox.Show()
	}
}

func (v *ResourceList) SetError(err error) {
	if len(v.rows) > 0 {
		return
	}
	v.empty.SetText(xo.FriendlyError(err))
	v.emptyBox.Show()
}

func newTableCell() fyne.CanvasObject {
	dot := canvas.NewText("●", color.White)
	dot.TextSize = 9
	dot.Hide()
	label := widget.NewLabel("")
	label.Truncation = fyne.TextTruncateEllipsis
	label.Wrapping = fyne.TextWrapOff
	cell := &tableCell{dot: dot, label: label}
	cell.ExtendBaseWidget(cell)
	return cell
}
