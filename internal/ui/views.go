package ui

import "github.com/metal3d/xoboard/internal/xo"

// viewDef describes a browsable collection.
type viewDef struct {
	Key        string
	Label      string
	Title      string
	Collection string
}

var viewDefs = []viewDef{
	{Key: "overview", Label: "Overview", Title: "Infrastructure overview"},
	{Key: "vms", Label: "Virtual machines", Title: "Virtual machines", Collection: "vms"},
	{Key: "hosts", Label: "Hosts", Title: "Hosts", Collection: "hosts"},
	{Key: "pools", Label: "Pools", Title: "Pools", Collection: "pools"},
	{Key: "srs", Label: "Storage", Title: "Storage repositories", Collection: "srs"},
	{Key: "networks", Label: "Networks", Title: "Networks", Collection: "networks"},
	{Key: "tasks", Label: "Tasks", Title: "Tasks", Collection: "tasks"},
}

func viewByKey(key string) (viewDef, bool) {
	for _, def := range viewDefs {
		if def.Key == key {
			return def, true
		}
	}
	return viewDef{}, false
}

func viewByCollection(collection string) (viewDef, bool) {
	for _, def := range viewDefs {
		if def.Collection == collection {
			return def, true
		}
	}
	return viewDef{}, false
}

// tableFor builds the table of a collection from the inventory.
func tableFor(key string, inv *xo.Inventory, poolID string) (viewDef, xo.Table, bool) {
	def, ok := viewByKey(key)
	if !ok || def.Collection == "" {
		return def, xo.Table{}, false
	}
	filter := xo.TableFilter{PoolID: poolID}
	switch key {
	case "vms":
		return def, xo.VMsTable(inv, filter), true
	case "hosts":
		return def, xo.HostsTable(inv, filter), true
	case "pools":
		return def, xo.PoolsTable(inv, filter), true
	case "srs":
		return def, xo.SRsTable(inv, filter), true
	case "networks":
		return def, xo.NetworksTable(inv, filter), true
	case "tasks":
		return def, xo.TasksTable(inv, filter), true
	default:
		return def, xo.Table{}, false
	}
}

// displayLabel returns the localised sidebar label of the view.
func (d viewDef) displayLabel() string {
	return tr(d.Label)
}

// displayTitle returns the localised page title of the view.
func (d viewDef) displayTitle() string {
	return tr(d.Title)
}
