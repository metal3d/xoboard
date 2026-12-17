package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
)

const (
	clusterStoreVersion = 1
	clusterPrefKey      = "clusters"
)

// clusterProfile is one saved Xen Orchestra connection. The token is only
// filled when the user asked to remember it for this cluster.
type clusterProfile struct {
	Name     string `json:"name,omitempty"`
	Server   string `json:"server"`
	Username string `json:"username,omitempty"`
	Insecure bool   `json:"insecure,omitempty"`
	Token    string `json:"token,omitempty"`
	Remember bool   `json:"remember,omitempty"`
}

// clusterStore is the saved list of clusters, stored as JSON in Fyne's
// application preferences alongside the other settings.
type clusterStore struct {
	Version  int              `json:"version"`
	Active   string           `json:"active,omitempty"`
	Clusters []clusterProfile `json:"clusters"`
}

// legacyConfigDir is the standalone config directory used by older versions.
// It is only read to migrate existing installations.
func legacyConfigDir() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "xoboard")
}

func legacyClusterStorePath() string {
	return filepath.Join(legacyConfigDir(), "clusters.json")
}

func loadClusterStore(prefs fyne.Preferences) (clusterStore, error) {
	store := clusterStore{Version: clusterStoreVersion}
	raw := strings.TrimSpace(prefs.String(clusterPrefKey))
	if raw == "" {
		return store, nil
	}
	if err := json.Unmarshal([]byte(raw), &store); err != nil {
		return store, fmt.Errorf("parse saved clusters: %w", err)
	}
	store.Version = clusterStoreVersion
	return store, nil
}

func saveClusterStore(prefs fyne.Preferences, store clusterStore) error {
	store.Version = clusterStoreVersion
	data, err := json.Marshal(store)
	if err != nil {
		return err
	}
	prefs.SetString(clusterPrefKey, string(data))
	return nil
}

// loadLegacyClusterStore reads the standalone clusters.json file used by older
// versions. It is only used when Fyne preferences have no saved clusters yet.
func loadLegacyClusterStore() (clusterStore, bool) {
	data, err := os.ReadFile(legacyClusterStorePath())
	if err != nil || len(data) == 0 {
		return clusterStore{}, false
	}
	var store clusterStore
	if err := json.Unmarshal(data, &store); err != nil {
		log.Printf("cannot migrate saved clusters: %v", err)
		return clusterStore{}, false
	}
	store.Version = clusterStoreVersion
	if len(store.Clusters) == 0 {
		return clusterStore{}, false
	}
	return store, true
}

func removeLegacyClusterStore() error {
	err := os.Remove(legacyClusterStorePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func removeLegacyConfigDir() {
	// Only removes the directory when it is empty.
	_ = os.Remove(legacyConfigDir())
}

// profile returns the saved profile matching a server URL.
func (s clusterStore) profile(server string) (clusterProfile, bool) {
	key := clusterKey(server)
	if key == "" {
		return clusterProfile{}, false
	}
	for _, profile := range s.Clusters {
		if clusterKey(profile.Server) == key {
			return profile, true
		}
	}
	return clusterProfile{}, false
}

func (s clusterStore) activeProfile() (clusterProfile, bool) {
	return s.profile(s.Active)
}

// put inserts or replaces a profile. The server URL is the profile identity.
func (s *clusterStore) put(profile clusterProfile) {
	profile.Server = normalizeClusterServer(profile.Server)
	if profile.Server == "" {
		return
	}
	if strings.TrimSpace(profile.Name) == "" {
		profile.Name = serverLabel(profile.Server)
	}
	key := clusterKey(profile.Server)
	for index := range s.Clusters {
		if clusterKey(s.Clusters[index].Server) == key {
			s.Clusters[index] = profile
			return
		}
	}
	s.Clusters = append(s.Clusters, profile)
}

func (s *clusterStore) remove(server string) bool {
	key := clusterKey(server)
	if key == "" {
		return false
	}
	for index, profile := range s.Clusters {
		if clusterKey(profile.Server) != key {
			continue
		}
		s.Clusters = append(s.Clusters[:index], s.Clusters[index+1:]...)
		if clusterKey(s.Active) == key {
			s.Active = ""
		}
		return true
	}
	return false
}

// choices returns unique labels for the settings selector and the server URL
// behind each label.
func (s clusterStore) choices() ([]string, map[string]string) {
	labels := make([]string, 0, len(s.Clusters))
	byLabel := make(map[string]string, len(s.Clusters))
	for _, profile := range s.Clusters {
		label := strings.TrimSpace(profile.Name)
		if label == "" {
			label = serverLabel(profile.Server)
		}
		base := label
		for number := 2; ; number++ {
			if _, exists := byLabel[label]; !exists {
				break
			}
			label = fmt.Sprintf("%s (%d)", base, number)
		}
		labels = append(labels, label)
		byLabel[label] = profile.Server
	}
	slices.Sort(labels)
	return labels, byLabel
}

// normalizeClusterServer makes URLs comparable: scheme and host are
// lower-cased, a missing scheme defaults to https and trailing slashes are
// removed.
func normalizeClusterServer(server string) string {
	server = strings.TrimSpace(server)
	if server == "" {
		return ""
	}
	if !strings.Contains(server, "://") {
		server = "https://" + server
	}
	parsed, err := url.Parse(server)
	if err != nil || parsed.Host == "" {
		return strings.TrimRight(server, "/")
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed.String()
}

func clusterKey(server string) string {
	return strings.ToLower(normalizeClusterServer(server))
}

// saveClusterProfiles persists the saved clusters in Fyne's preferences.
func (a *App) saveClusterProfiles() error {
	if a.fyneApp == nil {
		return errors.New("no Fyne application")
	}
	return saveClusterStore(a.fyneApp.Preferences(), a.clusters)
}

// loadClusterProfiles loads the saved clusters from Fyne preferences and
// migrates the standalone files used by older XOboard versions.
func (a *App) loadClusterProfiles() {
	if a.fyneApp == nil {
		return
	}
	prefs := a.fyneApp.Preferences()
	store, err := loadClusterStore(prefs)
	if err != nil {
		log.Printf("cannot load saved clusters: %v", err)
		store = clusterStore{Version: clusterStoreVersion}
	}
	migrated := false
	if len(store.Clusters) == 0 {
		if legacy, ok := loadLegacyClusterStore(); ok {
			store = legacy
			migrated = true
		} else if legacy, ok := a.migrateLegacyCluster(); ok {
			store = legacy
			migrated = true
		}
	}
	if migrated {
		if err := saveClusterStore(prefs, store); err != nil {
			log.Printf("cannot save the migrated clusters: %v", err)
		} else {
			if err := removeLegacyClusterStore(); err != nil {
				log.Printf("cannot remove the legacy cluster file: %v", err)
			}
			if err := clearLegacyToken(); err != nil {
				log.Printf("cannot remove the legacy token: %v", err)
			}
			removeLegacyConfigDir()
		}
	}
	a.clusters = store
}

func (a *App) migrateLegacyCluster() (clusterStore, bool) {
	server := a.prefString("server")
	if server == "" {
		return clusterStore{}, false
	}
	token := loadLegacyToken()
	store := clusterStore{Version: clusterStoreVersion}
	store.put(clusterProfile{
		Server:   server,
		Username: a.prefString("username"),
		Insecure: a.prefBool("insecure"),
		Token:    token,
		Remember: token != "",
	})
	if len(store.Clusters) == 0 {
		return clusterStore{}, false
	}
	store.Active = store.Clusters[0].Server
	return store, true
}
