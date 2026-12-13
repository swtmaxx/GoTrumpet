package audio

import (
	"testing"

	"gotrumpet/internal/config"
)

func TestParseVolumeExpr(t *testing.T) {
	tests := []struct {
		expr    string
		cur     int
		want    int
		wantErr bool
	}{
		{"45", 20, 45, false},
		{"120%", 20, 100, false},
		{"+15", 80, 95, false},
		{"+30", 85, 100, false},
		{"-25", 10, 0, false},
		{"-5%", 40, 35, false},
		{"abc", 50, 0, true},
		{"", 50, 0, true},
	}
	for _, tc := range tests {
		got, err := ParseVolumeExpr(tc.expr, tc.cur)
		if (err != nil) != tc.wantErr {
			t.Fatalf("ParseVolumeExpr(%q, %d) err=%v wantErr=%v", tc.expr, tc.cur, err, tc.wantErr)
		}
		if !tc.wantErr && got != tc.want {
			t.Fatalf("ParseVolumeExpr(%q, %d) = %d, want %d", tc.expr, tc.cur, got, tc.want)
		}
	}
}

func TestScalarRoundTrip(t *testing.T) {
	for pct := 0; pct <= 100; pct++ {
		if got := ScalarToPct(PctToScalar(pct)); got != pct {
			t.Fatalf("roundtrip %d -> %d", pct, got)
		}
	}
}

func TestMatchSessionAndNextDevice(t *testing.T) {
	s := Session{PID: 4321, ProcessName: "chrome.exe", DisplayName: "Google Chrome"}
	if !MatchSession(s, "chrome") || !MatchSession(s, "CHROME.EXE") || !MatchSession(s, "4321") || !MatchSession(s, "Google") {
		t.Fatal("expected MatchSession to match proc/display/pid")
	}
	if MatchSession(s, "firefox") {
		t.Fatal("unexpected match for firefox")
	}

	devs := []Device{
		{ID: "d1", Name: "Speakers", IsDefault: true},
		{ID: "d2", Name: "Headset", IsDefault: false},
	}
	next, ok := NextDevice(devs, "d1")
	if !ok || next.ID != "d2" {
		t.Fatalf("NextDevice got %+v ok=%v", next, ok)
	}
	next2, ok := NextDevice(devs, "d2")
	if !ok || next2.ID != "d1" {
		t.Fatalf("NextDevice wrap got %+v ok=%v", next2, ok)
	}
}

func TestEvaluateRules(t *testing.T) {
	snap := Snapshot{
		DefaultDeviceID: "d1",
		Devices: []Device{
			{ID: "d1", Name: "Speakers", IsDefault: true},
			{ID: "d2", Name: "Headset", IsDefault: false},
		},
		Sessions: []Session{
			{Key: "d1|proc:chrome.exe", DeviceID: "d1", PID: 101, ProcessName: "chrome.exe", Volume: 100},
			{Key: "d1|proc:discord.exe", DeviceID: "d1", PID: 102, ProcessName: "discord.exe", Volume: 80, Muted: false},
			{Key: "d1|sys", DeviceID: "d1", IsSystem: true, Volume: 50},
		},
	}
	rules := []config.AppRule{
		{AppKey: "chrome.exe", LaunchVolume: 35, Locked: false},
		{AppKey: "discord", LaunchVolume: -1, Locked: true, LockVolume: 40, AlwaysMute: true, PreferredDeviceID: "d2"},
	}
	seen := make(map[string]bool)

	acts := EvaluateRules(snap, rules, seen)
	if len(acts) != 2 {
		t.Fatalf("expected 2 actions on first pass, got %d", len(acts))
	}
	if acts[0].SetVolume != 35 {
		t.Fatalf("chrome launch volume want 35, got %d", acts[0].SetVolume)
	}
	if acts[1].SetVolume != 40 || acts[1].SetMute == nil || !*acts[1].SetMute || acts[1].RouteToDeviceID != "d2" {
		t.Fatalf("unexpected discord action: %+v", acts[1])
	}

	// Second pass: chrome was already seen and is NOT locked, so even if user changed it to 70, launch volume shouldn't override!
	snap.Sessions[0].Volume = 70
	snap.Sessions[1].Volume = 40
	snap.Sessions[1].Muted = true
	snap.Sessions[1].DeviceID = "d2"
	acts2 := EvaluateRules(snap, rules, seen)
	if len(acts2) != 0 {
		t.Fatalf("expected 0 actions on second pass, got %+v", acts2)
	}

	// Third pass: chrome closes (disappears from snapshot) and restarts at 100 -> launch volume applies again.
	snapClosed := Snapshot{DefaultDeviceID: snap.DefaultDeviceID, Devices: snap.Devices, Sessions: snap.Sessions[1:]}
	_ = EvaluateRules(snapClosed, rules, seen)
	snap.Sessions[0].Volume = 100
	acts3 := EvaluateRules(snap, rules, seen)
	if len(acts3) != 1 || acts3[0].SetVolume != 35 {
		t.Fatalf("expected chrome launch volume 35 after restart, got %+v", acts3)
	}
}
