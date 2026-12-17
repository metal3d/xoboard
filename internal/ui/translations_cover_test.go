package ui

import (
	"testing"

	"github.com/metal3d/xoboard/internal/ai"
	"github.com/metal3d/xoboard/internal/i18n"
)

func TestDynamicLabelsHaveFrenchTranslations(t *testing.T) {
	keys := []string{
		"Overview", "Infrastructure overview", "Virtual machines", "Hosts", "Pools", "Storage",
		"Storage repositories", "Networks", "Tasks", "Connection…", "Read-only · no actions",
		"Infrastructure", "Activity", "Assistant",
		authModeToken, authModePassword,
		installModeNoConfig, installModeSSHKey, installModeCustom, installModeISO, installModePXE,
		"Default behavior", "default", "VM", "Host", "Pool", "SR", "Network", "Task",
		"What needs attention?", "Summarize the VMs", "Review recent failed tasks", "Check storage usage",
		"Inspect the Xen Orchestra overview and recent failed tasks, then explain what is wrong and what I should look at next.",
		"List the virtual machines and give me a concise summary of their power state, resources and anything unusual.",
		"Review the recent Xen Orchestra tasks, highlight failures, and explain their likely causes.",
		"Check storage repositories usage and highlight anything close to full or in maintenance.",
		"Running", "Halted", "Paused", "Suspended", "running", "halted", "paused", "suspended",
		"success", "failure", "pending", "interrupted", "Success", "Failure", "Pending", "Interrupted",
		"ready", "maintenance", "unknown", "attached", "detached", "enabled", "disabled",
		"private", "bonded", "automatic", "read-only", "missing", "yes", "no",
		"unknown user", "all pools", "pool %s",
	}
	for _, key := range keys {
		if !i18n.Has(key) {
			t.Errorf("dynamic label %q has no French translation", key)
		}
	}
	if !i18n.Has(assistantProviderLabel(ai.ProviderOpenAI)) && !i18n.Has("OpenAI-compatible") {
		t.Error("assistant provider label has no French translation")
	}
}

func TestViewDefinitionsHaveFrenchTranslations(t *testing.T) {
	for _, def := range viewDefs {
		if !i18n.Has(def.Label) {
			t.Errorf("view %q label %q has no French translation", def.Key, def.Label)
		}
		if !i18n.Has(def.Title) {
			t.Errorf("view %q title %q has no French translation", def.Key, def.Title)
		}
	}
}
