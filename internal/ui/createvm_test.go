package ui

import (
	"strings"
	"testing"

	"github.com/metal3d/xoboard/internal/xo"
)

func TestTemplateOptionsUnique(t *testing.T) {
	templates := []xo.VM{
		{ID: "tpl-aaaaaaaa", Name: "AlmaLinux 10", Pool: "pool-a"},
		{ID: "tpl-bbbbbbbb", Name: "AlmaLinux 10", Pool: "pool-a"},
	}
	labels, byLabel := templateOptions(templates, func(string) string { return "Lab" })
	if len(labels) != 2 || len(byLabel) != 2 {
		t.Fatalf("labels = %v, byLabel = %d", labels, len(byLabel))
	}
	if labels[0] == labels[1] {
		t.Fatalf("duplicate labels: %v", labels)
	}
	for _, label := range labels {
		if _, ok := byLabel[label]; !ok {
			t.Fatalf("missing template for %q", label)
		}
	}
}

func TestTemplateOptionsUsePoolThenID(t *testing.T) {
	templates := []xo.VM{
		{ID: "tpl-aaaaaaaa", Name: "AlmaLinux 10", Pool: "pool-a"},
		{ID: "tpl-bbbbbbbb", Name: "AlmaLinux 10", Pool: "pool-b"},
	}
	labels, _ := templateOptions(templates, func(id string) string {
		switch id {
		case "pool-a":
			return "Pool A"
		case "pool-b":
			return "Pool B"
		}
		return ""
	})
	if !strings.Contains(labels[0], "Pool A") || !strings.Contains(labels[1], "Pool B") {
		t.Fatalf("labels = %v", labels)
	}
}
