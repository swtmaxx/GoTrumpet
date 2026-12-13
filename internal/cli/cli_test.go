package cli

import (
	"strings"
	"testing"

	"gotrumpet/internal/audio"
)

func TestCLICommands(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("APPDATA", tmp)

	be, err := audio.NewBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer be.Close()

	out, err := Execute([]string{"list"}, be, nil)
	if err != nil || !strings.Contains(out, "Google Chrome") {
		t.Fatalf("list failed: out=%q err=%v", out, err)
	}

	if _, err := Execute([]string{"volume", "chrome", "33"}, be, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute([]string{"volume", "foreground", "-3"}, be, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute([]string{"next-device"}, be, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute([]string{"route", "discord", "TWS"}, be, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute([]string{"lock", "chrome", "30"}, be, nil); err != nil {
		t.Fatal(err)
	}
	rulesOut, err := Execute([]string{"rules"}, be, nil)
	if err != nil || !strings.Contains(rulesOut, "chrome") {
		t.Fatalf("rules failed: %q err=%v", rulesOut, err)
	}

	snap, _ := be.Snapshot()
	if snap.DefaultDeviceID != "dev-headset" {
		t.Fatalf("expected default switched to dev-headset, got %s", snap.DefaultDeviceID)
	}
	for _, s := range snap.Sessions {
		if s.ProcessName == "chrome.exe" && s.Volume != 30 {
			t.Fatalf("expected chrome volume 30, got %d", s.Volume)
		}
		if s.ProcessName == "discord.exe" && s.DeviceID != "dev-headset" {
			t.Fatalf("expected discord routed to dev-headset, got %s", s.DeviceID)
		}
	}
}
