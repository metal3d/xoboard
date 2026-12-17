package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateLegacyAppIDPreferencesMovesSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	fyneRoot := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "fyne")
	oldDir := filepath.Join(fyneRoot, previousAppID)
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := `{"clusters":"{\"clusters\":[{\"server\":\"https://xo.example.org\",\"token\":\"secret\"}]}"}`
	if err := os.WriteFile(filepath.Join(oldDir, "preferences.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := migrateLegacyAppIDPreferences(); err != nil {
		t.Fatal(err)
	}
	newPrefs := filepath.Join(fyneRoot, appID, "preferences.json")
	data, err := os.ReadFile(newPrefs)
	if err != nil {
		t.Fatalf("migrated preferences missing: %v", err)
	}
	if string(data) != legacy {
		t.Fatalf("migrated preferences = %q", data)
	}
	if info, err := os.Stat(newPrefs); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("migrated permissions = %v, err = %v, want 0600", info, err)
	}
	if _, err := os.Stat(filepath.Join(oldDir, "preferences.json")); !os.IsNotExist(err) {
		t.Fatalf("legacy preferences still present: %v", err)
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("empty legacy directory still present: %v", err)
	}
}

func TestMigrateLegacyAppIDPreferencesReplacesEmptyNewFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	fyneRoot := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "fyne")
	oldDir := filepath.Join(fyneRoot, previousAppID)
	newDir := filepath.Join(fyneRoot, appID)
	for _, dir := range []string{oldDir, newDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(oldDir, "preferences.json"), []byte(`{"pool":"pool-lab"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "preferences.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := migrateLegacyAppIDPreferences(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(newDir, "preferences.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"pool":"pool-lab"}` {
		t.Fatalf("preferences after replacing empty file = %q", data)
	}
}

func TestMigrateLegacyAppIDPreferencesKeepsExistingSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	fyneRoot := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "fyne")
	oldDir := filepath.Join(fyneRoot, previousAppID)
	newDir := filepath.Join(fyneRoot, appID)
	for _, dir := range []string{oldDir, newDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(oldDir, "preferences.json"), []byte(`{"pool":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "preferences.json"), []byte(`{"pool":"new"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := migrateLegacyAppIDPreferences(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(newDir, "preferences.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"pool":"new"}` {
		t.Fatalf("existing settings overwritten: %q", data)
	}
	if _, err := os.Stat(filepath.Join(oldDir, "preferences.json")); err != nil {
		t.Fatalf("legacy file should be left untouched when new settings exist: %v", err)
	}
}

func TestMigrateLegacyAppIDPreferencesNoOpWithoutOldFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := migrateLegacyAppIDPreferences(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "fyne", appID)); !os.IsNotExist(err) {
		t.Fatalf("new preferences directory should not be created: %v", err)
	}
}
