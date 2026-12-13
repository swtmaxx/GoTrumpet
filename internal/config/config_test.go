package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigSanitizeAndRules(t *testing.T) {
	cfg := Default()
	cfg.Alpha = 10
	cfg.WheelStep = 99
	cfg.Theme = "unknown"
	cfg.UpsertRule(AppRule{AppKey: " Chrome.exe ", LaunchVolume: 150, LockVolume: -5, Locked: true})
	cfg.UpsertRule(AppRule{AppKey: "chrome.exe", LaunchVolume: 45, LockVolume: 30, Locked: true})
	cfg.Sanitize()

	if cfg.Alpha != 98 || cfg.WheelStep != 2 || cfg.Theme != "跟随系统" {
		t.Fatalf("unexpected sanitized config: %+v", cfg)
	}
	if len(cfg.Rules) != 1 {
		t.Fatalf("expected deduplicated 1 rule, got %d", len(cfg.Rules))
	}
	r, _, ok := cfg.FindRule("chrome")
	if !ok || r.LockVolume != 30 || r.LaunchVolume != 45 {
		t.Fatalf("FindRule mismatch: %+v ok=%v", r, ok)
	}
	if !cfg.DeleteRule("CHROME.EXE") || len(cfg.Rules) != 0 {
		t.Fatal("DeleteRule failed")
	}
}

func TestConfigSaveAndLoad(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("APPDATA", tmp)

	cfg := Default()
	cfg.WheelStep = 5
	cfg.UpsertRule(AppRule{AppKey: "discord.exe", LaunchVolume: 40, Locked: true, LockVolume: 40})
	if err := Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "GoTrumpet", "config.json")); err != nil {
		t.Fatalf("config.json not written at expected dir: %v", err)
	}
	loaded := Load()
	if loaded.WheelStep != 5 || len(loaded.Rules) != 1 || loaded.Rules[0].AppKey != "discord.exe" {
		t.Fatalf("loaded mismatch: %+v", loaded)
	}
}
