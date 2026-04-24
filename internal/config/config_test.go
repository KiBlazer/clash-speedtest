package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := Default()
	if cfg.Clash.Proxy != "http://127.0.0.1:7890" {
		t.Fatalf("proxy = %q", cfg.Clash.Proxy)
	}
	if cfg.Clash.Controller != "http://127.0.0.1:9090" {
		t.Fatalf("controller = %q", cfg.Clash.Controller)
	}
	openai := cfg.Targets[0]
	for _, want := range []int{200, 401, 403} {
		found := false
		for _, got := range openai.ExpectStatus {
			found = found || got == want
		}
		if !found {
			t.Fatalf("openai statuses = %v, missing %d", openai.ExpectStatus, want)
		}
	}
}

func TestWriteDefaultAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := WriteDefault(path); err != nil {
		t.Fatalf("WriteDefault: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Targets) == 0 {
		t.Fatalf("expected targets")
	}
	if err := WriteDefault(path); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second WriteDefault err = %v", err)
	}
}

func TestValidateRejectsInvalidTargetKind(t *testing.T) {
	cfg := Default()
	cfg.Targets[0].Kind = "tcp"
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "unsupported target kind") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadMissingUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if cfg.Clash.Proxy == "" {
		t.Fatalf("expected default proxy")
	}
}

func TestDefaultPathUsesHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	got := DefaultPath()
	want := filepath.Join(home, ".config", "clash-speedtest", "config.toml")
	if got != want {
		t.Fatalf("DefaultPath = %q, want %q", got, want)
	}
}

func TestWriteDefaultCreatesPrivateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.toml")
	if err := WriteDefault(path); err != nil {
		t.Fatalf("WriteDefault: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
}
