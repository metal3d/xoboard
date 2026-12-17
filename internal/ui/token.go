package ui

import (
	"os"
	"path/filepath"
	"strings"
)

// legacyTokenFilePath is the single-cluster token cache used before saved
// clusters. It is only read to migrate existing installations.
func legacyTokenFilePath() string {
	return filepath.Join(legacyConfigDir(), "token")
}

func loadLegacyToken() string {
	data, err := os.ReadFile(legacyTokenFilePath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func clearLegacyToken() error {
	err := os.Remove(legacyTokenFilePath())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
