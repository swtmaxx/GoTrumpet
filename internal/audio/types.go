package audio

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gotrumpet/internal/config"
)

// Device represents an active Windows audio render endpoint.
type Device struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Volume    int     `json:"volume"`
	Muted     bool    `json:"muted"`
	IsDefault bool    `json:"is_default"`
	Peak      float64 `json:"peak"`
}

// Session represents an application audio session on a render device.
type Session struct {
	Key         string  `json:"key"`       // unique key: deviceID + "|" + sessionInstanceID
	DeviceID    string  `json:"device_id"` // parent device ID
	PID         uint32  `json:"pid"`
	ProcessName string  `json:"process_name"` // e.g. chrome.exe
	DisplayName string  `json:"display_name"`
	ExePath     string  `json:"exe_path,omitempty"`
	Volume      int     `json:"volume"`
	Muted       bool    `json:"muted"`
	Peak        float64 `json:"peak"`
	Active      bool    `json:"active"`
	IsSystem    bool    `json:"is_system"`
}

// Snapshot is a consistent point-in-time view of all render devices and sessions.
type Snapshot struct {
	DefaultDeviceID string    `json:"default_device_id"`
	Devices         []Device  `json:"devices"`
	Sessions        []Session `json:"sessions"`
}

// RuleAction describes an adjustment computed from AppRules for a live session.
type RuleAction struct {
	Session         Session
	SetVolume       int  // -1 if no volume change
	SetMute         *bool
	RouteToDeviceID string // non-empty if session should be moved to another output device
}

// Backend abstracts Core Audio operations for Windows and mock/test environments.
type Backend interface {
	Snapshot() (Snapshot, error)
	SetDeviceVolume(deviceID string, pct int) error
	SetDeviceMute(deviceID string, muted bool) error
	SetDefaultDevice(deviceID string) error
	SetSessionVolume(sessionKey string, pct int) error
	SetSessionMute(sessionKey string, muted bool) error
	SetAppDevice(pid uint32, deviceID string) error
	GetForegroundAppPID() uint32
	Close()
}

// ClampVolume constrains a percentage to [0, 100].
func ClampVolume(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// ScalarToPct converts a Core Audio float scalar [0.0, 1.0] to integer percent [0, 100].
func ScalarToPct(s float32) int {
	return ClampVolume(int(math.Round(float64(s) * 100)))
}

// PctToScalar converts integer percent [0, 100] to Core Audio float scalar [0.0, 1.0].
func PctToScalar(pct int) float32 {
	return float32(ClampVolume(pct)) / 100.0
}

// ParseVolumeExpr parses "50", "+10", or "-5" against current volume.
func ParseVolumeExpr(expr string, current int) (int, error) {
	s := strings.TrimSpace(strings.TrimSuffix(expr, "%"))
	if s == "" {
		return 0, fmt.Errorf("音量参数不能为空")
	}
	if strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		delta, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("无效音量增量 %q: %w", expr, err)
		}
		return ClampVolume(current + delta), nil
	}
	val, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("无效音量值 %q: %w", expr, err)
	}
	return ClampVolume(val), nil
}

// AppRuleKey returns the canonical matching key for a session (lowercase exe name or display name).
func AppRuleKey(s Session) string {
	if s.ProcessName != "" {
		return strings.ToLower(strings.TrimSpace(s.ProcessName))
	}
	return strings.ToLower(strings.TrimSpace(s.DisplayName))
}

// Label returns a clean display label for UI lists.
func (s Session) Label() string {
	if s.IsSystem {
		return "系统声音"
	}
	name := strings.TrimSpace(s.DisplayName)
	if name != "" && !strings.HasPrefix(name, "@") {
		return name
	}
	if s.ProcessName != "" {
		return strings.TrimSuffix(s.ProcessName, ".exe")
	}
	return fmt.Sprintf("PID %d", s.PID)
}

// MatchSession reports whether query matches a session's process name, display name, or PID.
func MatchSession(s Session, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return false
	}
	proc := strings.ToLower(s.ProcessName)
	procBase := strings.TrimSuffix(proc, ".exe")
	disp := strings.ToLower(s.DisplayName)
	qBase := strings.TrimSuffix(q, ".exe")

	if proc == q || procBase == qBase || disp == q {
		return true
	}
	if strings.Contains(proc, q) || strings.Contains(disp, q) {
		return true
	}
	if pid, err := strconv.ParseUint(q, 10, 32); err == nil && uint32(pid) == s.PID {
		return true
	}
	return false
}

// MatchDevice reports whether query matches a device's ID or friendly name.
func MatchDevice(d Device, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return false
	}
	if strings.EqualFold(d.ID, q) || strings.EqualFold(d.Name, q) {
		return true
	}
	return strings.Contains(strings.ToLower(d.Name), q)
}

// NextDevice returns the next device after the current default device in round-robin order.
func NextDevice(devices []Device, currentDefaultID string) (Device, bool) {
	if len(devices) == 0 {
		return Device{}, false
	}
	if len(devices) == 1 {
		return devices[0], true
	}
	if currentDefaultID != "" {
		for i, d := range devices {
			if d.ID == currentDefaultID {
				return devices[(i+1)%len(devices)], true
			}
		}
	}
	for i, d := range devices {
		if d.IsDefault {
			return devices[(i+1)%len(devices)], true
		}
	}
	return devices[0], true
}

// EvaluateRules computes volume/mute/routing enforcement actions for live sessions.
// seenSessionKeys tracks currently live sessions that have already received their
// one-time launch volume; keys no longer present in snap.Sessions are pruned so
// restarted apps receive their launch volume again.
func EvaluateRules(snap Snapshot, rules []config.AppRule, seenSessionKeys map[string]bool) []RuleAction {
	liveKeys := make(map[string]bool, len(snap.Sessions))
	for _, s := range snap.Sessions {
		liveKeys[s.Key] = true
	}
	for k := range seenSessionKeys {
		if !liveKeys[k] {
			delete(seenSessionKeys, k)
		}
	}

	if len(rules) == 0 || len(snap.Sessions) == 0 {
		return nil
	}
	devExists := make(map[string]bool, len(snap.Devices))
	for _, d := range snap.Devices {
		devExists[d.ID] = true
	}

	var actions []RuleAction
	for _, s := range snap.Sessions {
		if s.IsSystem {
			continue
		}
		rule, ok := findMatchingRule(s, rules)
		if !ok {
			continue
		}
		act := RuleAction{Session: s, SetVolume: -1}
		isNew := !seenSessionKeys[s.Key]
		seenSessionKeys[s.Key] = true

		if rule.Locked {
			if s.Volume != rule.LockVolume {
				act.SetVolume = rule.LockVolume
			}
		} else if isNew && rule.LaunchVolume >= 0 && s.Volume != rule.LaunchVolume {
			act.SetVolume = rule.LaunchVolume
		}

		if rule.AlwaysMute && !s.Muted {
			t := true
			act.SetMute = &t
		}

		if rule.PreferredDeviceID != "" && devExists[rule.PreferredDeviceID] && s.DeviceID != rule.PreferredDeviceID && s.PID > 0 {
			act.RouteToDeviceID = rule.PreferredDeviceID
		}

		if act.SetVolume >= 0 || act.SetMute != nil || act.RouteToDeviceID != "" {
			actions = append(actions, act)
		}
	}
	return actions
}

func findMatchingRule(s Session, rules []config.AppRule) (config.AppRule, bool) {
	proc := strings.ToLower(strings.TrimSpace(s.ProcessName))
	procBase := strings.TrimSuffix(proc, ".exe")
	disp := strings.ToLower(strings.TrimSpace(s.DisplayName))

	for _, r := range rules {
		rk := config.NormalizeKey(r.AppKey)
		if rk == "" {
			continue
		}
		rkBase := strings.TrimSuffix(rk, ".exe")
		if rk == proc || (procBase != "" && rkBase == procBase) || (disp != "" && rk == disp) {
			return r, true
		}
	}
	return config.AppRule{}, false
}
