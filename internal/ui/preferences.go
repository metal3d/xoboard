package ui

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
)

const previousAppID = "org.metal3d.xoboard"

// migrateLegacyAppIDPreferences moves Fyne preferences created under the old
// application identifier to the new tech.vates.xoboard directory. Existing
// non-empty preferences under the new identifier always win; an empty default
// file created by a first launch is replaced by the old settings.
func migrateLegacyAppIDPreferences() error {
	configRoot, err := os.UserConfigDir()
	if err != nil || configRoot == "" {
		return err
	}
	fyneRoot := filepath.Join(configRoot, "fyne")
	oldDir := filepath.Join(fyneRoot, previousAppID)
	newDir := filepath.Join(fyneRoot, appID)
	oldPrefs := filepath.Join(oldDir, "preferences.json")
	newPrefs := filepath.Join(newDir, "preferences.json")

	oldData, err := os.ReadFile(oldPrefs)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(oldData)) == 0 {
		return nil
	}

	if newData, err := os.ReadFile(newPrefs); err == nil {
		trimmed := bytes.TrimSpace(newData)
		if len(trimmed) != 0 && !bytes.Equal(trimmed, []byte("{}")) && !bytes.Equal(trimmed, []byte("null")) {
			return nil
		}
		if err := os.Remove(newPrefs); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.MkdirAll(newDir, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(newDir, 0o700)
	if err := os.Rename(oldPrefs, newPrefs); err != nil {
		return err
	}
	// Preferences can contain remembered tokens: keep the file private.
	_ = os.Chmod(newPrefs, 0o600)
	_ = os.Remove(oldDir)
	return nil
}
