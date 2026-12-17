package ui

import (
	"encoding/json"
	"os"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/metal3d/xoboard/internal/xo"
)

func TestClusterStoreRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := test.NewApp()
	defer app.Quit()

	store := clusterStore{Version: clusterStoreVersion}
	store.put(clusterProfile{
		Name:     "Lab",
		Server:   "xo.example.org",
		Username: "admin",
		Insecure: true,
		Token:    "secret",
		Remember: true,
	})
	store.Active = store.Clusters[0].Server
	if err := saveClusterStore(app.Preferences(), store); err != nil {
		t.Fatal(err)
	}
	if app.Preferences().String(clusterPrefKey) == "" {
		t.Fatal("saved clusters were not stored in Fyne preferences")
	}
	if _, err := os.Stat(legacyClusterStorePath()); !os.IsNotExist(err) {
		t.Fatalf("legacy cluster file should not be created: %v", err)
	}

	loaded, err := loadClusterStore(app.Preferences())
	if err != nil {
		t.Fatal(err)
	}
	profile, ok := loaded.profile("https://xo.example.org")
	if !ok {
		t.Fatal("saved profile not found")
	}
	if profile.Name != "Lab" || profile.Username != "admin" || !profile.Insecure ||
		profile.Token != "secret" || !profile.Remember {
		t.Fatalf("profile = %+v", profile)
	}
	if profile.Server != "https://xo.example.org" {
		t.Fatalf("normalized server = %q", profile.Server)
	}
	if active, ok := loaded.activeProfile(); !ok || active.Server != profile.Server {
		t.Fatalf("active profile = %+v, %v", active, ok)
	}
}

func TestLegacyClusterFileMigration(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := test.NewApp()
	defer app.Quit()

	legacy := clusterStore{Version: clusterStoreVersion}
	legacy.put(clusterProfile{
		Name:     "Legacy",
		Server:   "https://legacy.example.org",
		Username: "admin",
		Insecure: true,
		Token:    "legacy-secret",
		Remember: true,
	})
	legacy.Active = legacy.Clusters[0].Server
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(legacyConfigDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyClusterStorePath(), data, 0o600); err != nil {
		t.Fatal(err)
	}

	a := &App{fyneApp: app}
	a.loadClusterProfiles()

	profile, ok := a.clusters.profile("https://legacy.example.org")
	if !ok {
		t.Fatal("legacy cluster was not migrated")
	}
	if profile.Token != "legacy-secret" || !profile.Remember || !profile.Insecure {
		t.Fatalf("migrated profile = %+v", profile)
	}
	if _, err := os.Stat(legacyClusterStorePath()); !os.IsNotExist(err) {
		t.Fatalf("legacy cluster file still exists: %v", err)
	}
	if _, err := os.Stat(legacyConfigDir()); !os.IsNotExist(err) {
		t.Fatalf("legacy config directory still exists: %v", err)
	}

	// A second App instance reloads the migrated clusters from preferences.
	b := &App{fyneApp: app}
	b.loadClusterProfiles()
	reloaded, ok := b.clusters.profile("https://legacy.example.org")
	if !ok || reloaded.Token != "legacy-secret" {
		t.Fatalf("reloaded profile = %+v, %v", reloaded, ok)
	}
}

func TestLegacyTokenMigration(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := test.NewApp()
	defer app.Quit()

	app.Preferences().SetString("server", "https://xo.example.org")
	app.Preferences().SetBool("insecure", true)
	if err := os.MkdirAll(legacyConfigDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyTokenFilePath(), []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	a := &App{fyneApp: app}
	a.loadClusterProfiles()

	profile, ok := a.clusters.profile("https://xo.example.org")
	if !ok {
		t.Fatal("legacy cluster was not migrated")
	}
	if profile.Token != "secret" || !profile.Insecure || !profile.Remember {
		t.Fatalf("migrated profile = %+v", profile)
	}
	if a.clusters.Active == "" {
		t.Fatal("migrated cluster is not active")
	}
	if _, err := os.Stat(legacyTokenFilePath()); !os.IsNotExist(err) {
		t.Fatalf("legacy token still exists: %v", err)
	}

	// Saving the connection keeps the migrated preferences intact.
	a.saveConnectionPreferences(xo.Config{Server: "https://xo.example.org", Token: "secret"}, nil)
	if _, err := os.Stat(legacyTokenFilePath()); !os.IsNotExist(err) {
		t.Fatalf("legacy token still exists: %v", err)
	}
}

func TestInsecurePreferenceSurvivesRestart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := test.NewApp()
	defer app.Quit()

	a := &App{fyneApp: app}
	a.loadClusterProfiles()
	cfg := xo.Config{Server: "https://xo.example.org", Token: "secret", Insecure: true}
	remember := true
	a.saveConnectionPreferences(cfg, &remember)

	// A new App instance re-reads the store, like a restart.
	b := &App{fyneApp: app}
	b.loadClusterProfiles()
	got, ok := b.resolveConfig(Options{})
	if !ok {
		t.Fatal("configuration should be usable")
	}
	if !got.Insecure {
		t.Fatal("skip TLS was not restored")
	}
	if got.Token != "secret" || got.Server != "https://xo.example.org" {
		t.Fatalf("config = %+v", got)
	}

	// Turning it off must persist too.
	cfg.Insecure = false
	a.saveConnectionPreferences(cfg, &remember)
	c := &App{fyneApp: app}
	c.loadClusterProfiles()
	got, _ = c.resolveConfig(Options{})
	if got.Insecure {
		t.Fatal("skip TLS should be off after the second save")
	}
}

func TestClusterTokenSurvivesAutoConnect(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := test.NewApp()
	defer app.Quit()

	a := &App{fyneApp: app}
	cfg := xo.Config{Server: "https://xo.example.org", Token: "secret"}
	remember := true
	a.saveConnectionPreferences(cfg, &remember)

	// Automatic reconnection passes nil and must keep the stored token.
	a.saveConnectionPreferences(cfg, nil)
	profile, ok := a.clusters.profile(cfg.Server)
	if !ok || profile.Token != "secret" || !profile.Remember {
		t.Fatalf("profile after reconnect = %+v, %v", profile, ok)
	}

	remember = false
	a.saveConnectionPreferences(cfg, &remember)
	profile, _ = a.clusters.profile(cfg.Server)
	if profile.Token != "" || profile.Remember {
		t.Fatalf("profile after uncheck = %+v", profile)
	}

	remember = true
	a.saveConnectionPreferences(cfg, &remember)
	profile, _ = a.clusters.profile(cfg.Server)
	if profile.Token != "secret" || !profile.Remember {
		t.Fatalf("profile after check = %+v", profile)
	}
}

func TestResolveConfigUsesSavedCluster(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := test.NewApp()
	defer app.Quit()

	a := &App{fyneApp: app}
	a.clusters.put(clusterProfile{
		Name: "Lab", Server: "https://xo.example.org", Username: "admin",
		Insecure: true, Token: "secret", Remember: true,
	})
	a.clusters.Active = a.clusters.Clusters[0].Server

	cfg, ok := a.resolveConfig(Options{})
	if !ok {
		t.Fatal("configuration should be usable")
	}
	if cfg.Server != "https://xo.example.org" || cfg.Token != "secret" || !cfg.Insecure {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestClusterChoicesAreUnique(t *testing.T) {
	store := clusterStore{}
	store.put(clusterProfile{Name: "Lab", Server: "https://a.example.org"})
	store.put(clusterProfile{Name: "Lab", Server: "https://b.example.org"})

	labels, byLabel := store.choices()
	if len(labels) != 2 {
		t.Fatalf("labels = %v", labels)
	}
	if byLabel[labels[0]] == byLabel[labels[1]] {
		t.Fatalf("duplicate server for labels %v", labels)
	}
	if labels[0] != "Lab" || labels[1] != "Lab (2)" {
		t.Fatalf("labels = %v", labels)
	}
}

func TestSettingsDraftUsesSavedCluster(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := test.NewApp()
	defer app.Quit()

	a := &App{fyneApp: app}
	a.clusters.put(clusterProfile{
		Name: "Lab", Server: "https://xo.example.org", Username: "admin",
		Insecure: true, Token: "secret", Remember: true,
	})
	a.clusters.Active = a.clusters.Clusters[0].Server

	draft := a.settingsDraft()
	if draft.Name != "Lab" || draft.Server != "https://xo.example.org" {
		t.Fatalf("draft identity = %+v", draft)
	}
	if draft.Token != "secret" || draft.Username != "admin" || !draft.Insecure || !draft.Remember {
		t.Fatalf("draft connection = %+v", draft)
	}
	if draft.Mode != "Token" {
		t.Fatalf("draft mode = %q", draft.Mode)
	}
}

func TestClusterNameSurvivesAutoConnect(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := test.NewApp()
	defer app.Quit()

	a := &App{fyneApp: app}
	a.connectDraft.Name = "Lab"
	cfg := xo.Config{Server: "https://xo.example.org", Token: "secret"}
	remember := true
	a.saveConnectionPreferences(cfg, &remember)

	a.connectDraft.Name = ""
	a.saveConnectionPreferences(cfg, nil)
	profile, _ := a.clusters.profile(cfg.Server)
	if profile.Name != "Lab" {
		t.Fatalf("name after auto-connect = %q", profile.Name)
	}
}
