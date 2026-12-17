package widgets

import (
	"strconv"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/metal3d/xoboard/internal/xo"
)

func testTable() xo.Table {
	return xo.Table{
		Columns: []xo.Column{
			{Title: "Name", Width: 200},
			{Title: "State", Width: 100},
		},
		Rows: []xo.Row{
			{ID: "vm-web", Name: "web", Cells: []xo.Cell{{Text: "web"}, {Text: "Running"}}},
			{ID: "vm-db", Name: "db", Cells: []xo.Cell{{Text: "db"}, {Text: "Running"}}},
			{ID: "vm-test", Name: "test", Cells: []xo.Cell{{Text: "test"}, {Text: "Halted"}}, Tone: xo.ToneWarn},
		},
	}
}

func TestResourceListFiltersAndSelects(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	var opened xo.Row
	list := NewResourceList(func(row xo.Row) { opened = row }, nil)
	list.SetData(testTable())

	if got := len(list.table.visible); got != 3 {
		t.Fatalf("visible rows = %d, want 3", got)
	}
	list.filter.SetText("web")
	if got := len(list.table.visible); got != 1 {
		t.Fatalf("filtered rows = %d, want 1", got)
	}
	if rows, _ := list.table.Length(); rows != 1 {
		t.Fatalf("table length = %d, want 1", rows)
	}
	list.filter.Clear()
	if got := len(list.table.visible); got != 3 {
		t.Fatalf("cleared rows = %d, want 3", got)
	}
	if !list.SelectByName("db") {
		t.Fatal("db should be selectable")
	}
	if opened.Name != "db" {
		t.Fatalf("opened row = %q", opened.Name)
	}
	list.ClearSelection()
}

func TestFilterClear(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	filter := NewFilter("Filter…", nil)
	filter.SetText("web")
	if filter.Text != "web" {
		t.Fatalf("filter text = %q", filter.Text)
	}
	filter.Clear()
	if filter.Text != "" {
		t.Fatalf("cleared filter text = %q", filter.Text)
	}
}

func TestFilterRender(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	filter := NewFilter("Filter…", nil)
	window := test.NewWindow(container.NewCenter(filter.Widget()))
	defer window.Close()
	window.Resize(fyne.NewSize(320, 100))
	window.Canvas().Content().Refresh()
	capture(t, "filter", window.Canvas().Capture())
}

func TestResourceListFilteredRender(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	list := NewResourceList(nil, nil)
	list.SetData(testTable())

	window := test.NewWindow(list.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(720, 320))
	window.Canvas().Content().Refresh()

	list.filter.SetText("web")
	window.Canvas().Content().Refresh()
	capture(t, "resource-list", window.Canvas().Capture())
}

func TestResourceListLargeFilterRender(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	table := xo.Table{
		Columns: []xo.Column{{Title: "Name", Width: 300}, {Title: "State", Width: 100}},
	}
	for i := range 352 {
		name := "vm-" + strconv.Itoa(i)
		if i == 42 {
			name = "jvr-target"
		}
		table.Rows = append(table.Rows, xo.Row{
			ID: name, Name: name, Cells: []xo.Cell{{Text: name}, {Text: "Running"}},
		})
	}
	list := NewResourceList(nil, nil)
	list.SetData(table)

	window := test.NewWindow(list.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(720, 600))
	window.Canvas().Content().Refresh()

	list.filter.SetText("jvr")
	window.Canvas().Content().Refresh()
	capture(t, "resource-list-large", window.Canvas().Capture())
}

func TestResourceListFilterAfterScroll(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	table := xo.Table{Columns: []xo.Column{{Title: "Name", Width: 300}, {Title: "State", Width: 100}}}
	for i := range 352 {
		name := "vm-" + strconv.Itoa(i)
		if i == 42 {
			name = "jvr-target"
		}
		table.Rows = append(table.Rows, xo.Row{
			ID: name, Name: name, Cells: []xo.Cell{{Text: name}, {Text: "Running"}},
		})
	}
	list := NewResourceList(nil, nil)
	list.SetData(table)

	window := test.NewWindow(list.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(720, 600))
	window.Canvas().Content().Refresh()

	list.table.ScrollToBottom()
	window.Canvas().Content().Refresh()
	capture(t, "scrolled", window.Canvas().Capture())

	list.filter.SetText("jvr")
	window.Canvas().Content().Refresh()
	capture(t, "scrolled-filtered", window.Canvas().Capture())

	if rows, _ := list.table.Length(); rows != 1 {
		t.Fatalf("filtered rows = %d, want 1", rows)
	}
}

func TestRowMatchesFlexible(t *testing.T) {
	row := xo.Row{
		Name:  "web-01",
		Cells: []xo.Cell{{Text: "Running"}, {Text: "AlmaLinux 9 Cloud-init"}},
	}
	if !rowMatches(row, "web run") {
		t.Fatal("web run should match web-01 Running")
	}
	if !rowMatches(row, "alma 9 cloud") {
		t.Fatal("alma 9 cloud should match AlmaLinux 9 Cloud-init")
	}
	if rowMatches(row, "alma 8") {
		t.Fatal("alma 8 should not match AlmaLinux 9")
	}
}
