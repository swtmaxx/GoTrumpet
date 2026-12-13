//go:build !windows

package audio

import (
	"fmt"
	"sync"
)

// MockEngine provides a deterministic in-memory audio backend on non-Windows platforms
// so unit tests and UI development work cleanly on Linux/macOS.
type MockEngine struct {
	mu   sync.Mutex
	snap Snapshot
}

// NewBackend creates a mock audio backend on non-Windows hosts.
func NewBackend() (Backend, error) {
	return &MockEngine{
		snap: Snapshot{
			DefaultDeviceID: "dev-speakers",
			Devices: []Device{
				{ID: "dev-speakers", Name: "扬声器 (Realtek Audio)", Volume: 42, Muted: false, IsDefault: true, Peak: 0.25},
				{ID: "dev-headset", Name: "耳机 (vivo TWS 3e)", Volume: 65, Muted: false, IsDefault: false, Peak: 0.0},
			},
			Sessions: []Session{
				{Key: "dev-speakers|proc:chrome.exe", DeviceID: "dev-speakers", PID: 1001, ProcessName: "chrome.exe", DisplayName: "Google Chrome", Volume: 80, Peak: 0.32, Active: true},
				{Key: "dev-speakers|proc:discord.exe", DeviceID: "dev-speakers", PID: 1002, ProcessName: "discord.exe", DisplayName: "Discord", Volume: 55, Peak: 0.14, Active: true},
				{Key: "dev-speakers|sys", DeviceID: "dev-speakers", PID: 0, ProcessName: "", DisplayName: "系统声音", Volume: 50, Active: false, IsSystem: true},
			},
		},
	}, nil
}

func (m *MockEngine) Snapshot() (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	devices := append([]Device(nil), m.snap.Devices...)
	sessions := append([]Session(nil), m.snap.Sessions...)
	return Snapshot{
		DefaultDeviceID: m.snap.DefaultDeviceID,
		Devices:         devices,
		Sessions:        sessions,
	}, nil
}

func (m *MockEngine) SetDeviceVolume(deviceID string, pct int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	pct = ClampVolume(pct)
	target := deviceID
	if target == "" {
		target = m.snap.DefaultDeviceID
	}
	for i := range m.snap.Devices {
		if m.snap.Devices[i].ID == target {
			m.snap.Devices[i].Volume = pct
			return nil
		}
	}
	return fmt.Errorf("device %q not found", deviceID)
}

func (m *MockEngine) SetDeviceMute(deviceID string, muted bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	target := deviceID
	if target == "" {
		target = m.snap.DefaultDeviceID
	}
	for i := range m.snap.Devices {
		if m.snap.Devices[i].ID == target {
			m.snap.Devices[i].Muted = muted
			return nil
		}
	}
	return fmt.Errorf("device %q not found", deviceID)
}

func (m *MockEngine) SetDefaultDevice(deviceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	for i := range m.snap.Devices {
		is := m.snap.Devices[i].ID == deviceID
		m.snap.Devices[i].IsDefault = is
		if is {
			found = true
		}
	}
	if !found {
		return fmt.Errorf("device %q not found", deviceID)
	}
	m.snap.DefaultDeviceID = deviceID
	return nil
}

func (m *MockEngine) SetSessionVolume(sessionKey string, pct int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	pct = ClampVolume(pct)
	for i := range m.snap.Sessions {
		if m.snap.Sessions[i].Key == sessionKey {
			m.snap.Sessions[i].Volume = pct
			return nil
		}
	}
	return fmt.Errorf("session %q not found", sessionKey)
}

func (m *MockEngine) SetSessionMute(sessionKey string, muted bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.snap.Sessions {
		if m.snap.Sessions[i].Key == sessionKey {
			m.snap.Sessions[i].Muted = muted
			return nil
		}
	}
	return fmt.Errorf("session %q not found", sessionKey)
}

func (m *MockEngine) SetAppDevice(pid uint32, deviceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	target := deviceID
	if target == "" {
		target = m.snap.DefaultDeviceID
	}
	for i := range m.snap.Sessions {
		if m.snap.Sessions[i].PID == pid {
			m.snap.Sessions[i].DeviceID = target
		}
	}
	return nil
}

func (m *MockEngine) GetForegroundAppPID() uint32 { return 1001 }
func (m *MockEngine) Close()                      {}
