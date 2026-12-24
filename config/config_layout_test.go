package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLayoutConfigAndOverrides(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))

	path := filepath.Join(home, ".config", "cliamp", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte("layout = \"classic\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Layout != "classic" {
		t.Fatalf("Layout = %q, want classic", cfg.Layout)
	}

	spotify := "spotify"
	Overrides{Layout: &spotify}.Apply(&cfg)
	if cfg.Layout != "spotify" {
		t.Fatalf("after override Layout = %q, want spotify", cfg.Layout)
	}
}
