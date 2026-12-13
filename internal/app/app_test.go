package app

import (
	"strings"
	"testing"

	"gotrumpet/internal/audio"
)

func TestMixerAppHeadlessFlows(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("APPDATA", tmp)

	be, err := audio.NewBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer be.Close()

	m := NewMixerApp(TrayIcons{}, be)
	m.RefreshNow()

	snap := m.snapshot()
	if len(snap.Devices) != 2 || m.DefaultDeviceNameSig.Peek() == "" {
		t.Fatalf("unexpected snapshot after RefreshNow: %+v", snap)
	}

	// Wheel up 2 notches at default step 2 => 42 + 4 = 46
	m.handleTrayWheel(2)
	snap2 := m.snapshot()
	if snap2.Devices[0].Volume != 46 {
		t.Fatalf("expected master volume 46 after wheel up, got %d", snap2.Devices[0].Volume)
	}

	// Lock chrome session at current volume 80
	var chrome audio.Session
	for _, s := range snap2.Sessions {
		if s.ProcessName == "chrome.exe" {
			chrome = s
			break
		}
	}
	m.ToggleSessionLock(chrome)
	cfg := m.currentConfig()
	r, _, ok := cfg.FindRule("chrome.exe")
	if !ok || !r.Locked || r.LockVolume != 80 {
		t.Fatalf("expected locked rule for chrome.exe at 80, got %+v ok=%v", r, ok)
	}

	// IPC command adjusts volume and returns formatted output
	resp := m.handleIPC([]string{"volume", "discord", "25"})
	if !resp.OK || !strings.Contains(resp.Output, "25%") {
		t.Fatalf("unexpected IPC response: %+v", resp)
	}
}
