package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// AppRule defines per-application volume, mute, lock, and routing rules.
type AppRule struct {
	AppKey              string `json:"app_key"`
	LaunchVolume        int    `json:"launch_volume"`         // -1 means disabled; 0..100 sets initial volume on new session
	Locked              bool   `json:"locked"`                // continuously enforce LockVolume
	LockVolume          int    `json:"lock_volume"`           // 0..100
	AlwaysMute          bool   `json:"always_mute"`           // enforce mute whenever active
	PreferredDeviceID   string `json:"preferred_device_id"`   // optional output device ID
	PreferredDeviceName string `json:"preferred_device_name"` // cached friendly name for display
}

// HotkeysConfig holds global shortcut accelerators (MyGo accelerator syntax).
type HotkeysConfig struct {
	ToggleFlyout string `json:"toggle_flyout"`
	MuteDefault  string `json:"mute_default"`
	NextDevice   string `json:"next_device"`
	FgVolUp      string `json:"fg_vol_up"`
	FgVolDown    string `json:"fg_vol_down"`
	FgMute       string `json:"fg_mute"`
}

// Config holds persisted user preferences and app rules for GoTrumpet.
type Config struct {
	Theme                string        `json:"theme"`
	Alpha                int           `json:"alpha"`
	MinimizeToTray       bool          `json:"minimize_to_tray"`
	EnableTrayWheel      bool          `json:"enable_tray_wheel"`
	WheelStep            int           `json:"wheel_step"`
	EnableHotkeys        bool          `json:"enable_hotkeys"`
	HotkeyStep           int           `json:"hotkey_step"`
	OsdEnabled           bool          `json:"osd_enabled"`
	ShowInactiveSessions bool          `json:"show_inactive_sessions"`
	Hotkeys              HotkeysConfig `json:"hotkeys"`
	Rules                []AppRule     `json:"rules"`
}

// Default returns sensible defaults for Windows 10/11 usage.
func Default() Config {
	return Config{
		Theme:                "跟随系统",
		Alpha:                98,
		MinimizeToTray:       true,
		EnableTrayWheel:      true,
		WheelStep:            2,
		EnableHotkeys:        true,
		HotkeyStep:           5,
		OsdEnabled:           true,
		ShowInactiveSessions: false,
		Hotkeys: HotkeysConfig{
			ToggleFlyout: "Ctrl+Alt+V",
			MuteDefault:  "Ctrl+Alt+M",
			NextDevice:   "Ctrl+Alt+D",
			FgVolUp:      "Ctrl+Alt+Up",
			FgVolDown:    "Ctrl+Alt+Down",
			FgMute:       "Ctrl+Alt+N",
		},
		Rules: []AppRule{},
	}
}

// Sanitize clamps configuration fields into valid ranges.
func (c *Config) Sanitize() {
	switch strings.TrimSpace(c.Theme) {
	case "跟随系统", "深色", "浅色", "深邃黑", "午夜蓝", "简约浅色":
	default:
		c.Theme = "跟随系统"
	}
	if c.Alpha < 70 || c.Alpha > 100 {
		c.Alpha = 98
	}
	if c.WheelStep < 1 || c.WheelStep > 20 {
		c.WheelStep = 2
	}
	if c.HotkeyStep < 1 || c.HotkeyStep > 25 {
		c.HotkeyStep = 5
	}
	if c.Rules == nil {
		c.Rules = []AppRule{}
	}
	clean := make([]AppRule, 0, len(c.Rules))
	seen := make(map[string]bool, len(c.Rules))
	for _, r := range c.Rules {
		key := strings.ToLower(strings.TrimSpace(r.AppKey))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		r.AppKey = key
		if r.LaunchVolume < -1 {
			r.LaunchVolume = -1
		} else if r.LaunchVolume > 100 {
			r.LaunchVolume = 100
		}
		if r.LockVolume < 0 {
			r.LockVolume = 0
		} else if r.LockVolume > 100 {
			r.LockVolume = 100
		}
		clean = append(clean, r)
	}
	c.Rules = clean
}

// FilePath returns the path to GoTrumpet's config.json.
func FilePath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir, err = os.UserHomeDir()
		if err != nil || dir == "" {
			return "config.json"
		}
	}
	return filepath.Join(dir, "GoTrumpet", "config.json")
}

// Load reads config from disk, falling back to Default() on error.
func Load() Config {
	cfg := Default()
	data, err := os.ReadFile(FilePath())
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	cfg.Sanitize()
	return cfg
}

// Save atomically persists config to disk.
func Save(cfg Config) error {
	cfg.Sanitize()
	path := FilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// FindRule finds a rule matching the normalized app key (or without .exe suffix).
func (c *Config) FindRule(appKey string) (AppRule, int, bool) {
	k := NormalizeKey(appKey)
	if k == "" {
		return AppRule{}, -1, false
	}
	for i, r := range c.Rules {
		rk := NormalizeKey(r.AppKey)
		if rk == k || strings.TrimSuffix(rk, ".exe") == strings.TrimSuffix(k, ".exe") {
			return r, i, true
		}
	}
	return AppRule{}, -1, false
}

// UpsertRule inserts or updates a rule by AppKey.
func (c *Config) UpsertRule(rule AppRule) {
	rule.AppKey = NormalizeKey(rule.AppKey)
	if rule.AppKey == "" {
		return
	}
	if _, idx, ok := c.FindRule(rule.AppKey); ok {
		c.Rules[idx] = rule
	} else {
		c.Rules = append(c.Rules, rule)
	}
	c.Sanitize()
}

// DeleteRule removes a rule matching appKey.
func (c *Config) DeleteRule(appKey string) bool {
	_, idx, ok := c.FindRule(appKey)
	if !ok {
		return false
	}
	c.Rules = append(c.Rules[:idx], c.Rules[idx+1:]...)
	return true
}

// NormalizeKey lowercases and trims an app matching key.
func NormalizeKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
