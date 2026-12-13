package app

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"gotrumpet/internal/audio"
	"gotrumpet/internal/cli"
	"gotrumpet/internal/config"
	"gotrumpet/internal/winutil"
)

// TrayIcons holds embedded PNG assets for dynamic tray icon states.
type TrayIcons struct {
	App  []byte
	Mute []byte
	Low  []byte
	Mid  []byte
	High []byte
}

// MixerApp manages reactive UI signals, Core Audio backend, rules, hotkeys, and IPC.
type MixerApp struct {
	icons   TrayIcons
	backend audio.Backend

	postMu       sync.Mutex
	mainWin      *mygo.Window
	flyout       *mygo.Window
	osdWin       *mygo.Window
	osdTimer     *time.Timer
	osdGen       uint64
	tray         *mygo.Tray
	uiReady      atomic.Bool
	quitting     atomic.Bool
	cleanupOnce  sync.Once
	hotkeyPaused atomic.Bool

	cfgMu sync.RWMutex
	cfg   config.Config

	refreshMu    sync.Mutex
	seenSessions map[string]bool
	lastDragMu   sync.Mutex
	lastDragAt   map[string]time.Time

	wheelHook *winutil.TrayWheelHook
	ipcSrv    *winutil.IPCServer

	trayBucket atomic.Int32 // -1 unset, 0 mute, 1 low, 2 mid, 3 high

	snapMu   sync.RWMutex
	lastSnap audio.Snapshot

	// Top-level reactive signals
	ActiveTab              *ui.Signal[int]
	StatusMsg              *ui.Signal[string]
	ErrorMsg               *ui.Signal[string]
	SnapVersion            *ui.Signal[int]
	StructKey              *ui.Signal[string]
	SysDarkRev             *ui.Signal[int]
	DefaultDeviceNameSig   *ui.Signal[string]
	DefaultDeviceSelectSig *ui.Signal[string]
	FlyoutShowAllDevices   *ui.Signal[bool]

	// OSD overlay signals
	OsdEnabled *ui.Signal[bool]
	OsdLabel   *ui.Signal[string]
	OsdValue   *ui.Signal[int]
	OsdMuted   *ui.Signal[bool]

	// Per-device / per-session leaf signals (so sliders never rebuild on peak updates)
	leafMu        sync.Mutex
	devVol        map[string]*ui.Signal[float64]
	devMute       map[string]*ui.Signal[bool]
	devPeak       map[string]*ui.Signal[float64]
	sessVol       map[string]*ui.Signal[float64]
	sessMute      map[string]*ui.Signal[bool]
	sessPeak      map[string]*ui.Signal[float64]
	sessActive    map[string]*ui.Signal[bool]
	sessRouteName map[string]*ui.Signal[string]
	sessLocked    map[string]*ui.Signal[bool]

	// Settings signals
	ThemeName            *ui.Signal[string]
	AlphaPct             *ui.Signal[float64]
	MinimizeToTray       *ui.Signal[bool]
	AutoStart            *ui.Signal[bool]
	EnableTrayWheel      *ui.Signal[bool]
	WheelStep            *ui.Signal[float64]
	EnableHotkeys        *ui.Signal[bool]
	HotkeyStep           *ui.Signal[float64]
	ShowInactiveSessions *ui.Signal[bool]

	HkToggleFlyout *ui.Signal[string]
	HkMuteDefault  *ui.Signal[string]
	HkNextDevice   *ui.Signal[string]
	HkFgVolUp      *ui.Signal[string]
	HkFgVolDown    *ui.Signal[string]
	HkFgMute       *ui.Signal[string]

	// Rule editor signals
	RuleAppKey     *ui.Signal[string]
	RuleLaunchVol  *ui.Signal[string] // "-1" or "0..100"
	RuleLocked     *ui.Signal[bool]
	RuleLockVol    *ui.Signal[float64]
	RuleAlwaysMute *ui.Signal[bool]
	RuleDeviceName *ui.Signal[string]
	RulesVersion   *ui.Signal[int]
}

// NewMixerApp constructs a MixerApp from persisted config and embedded icons.
func NewMixerApp(icons TrayIcons, backend audio.Backend) *MixerApp {
	cfg := config.Load()
	a := &MixerApp{
		icons:                icons,
		backend:              backend,
		cfg:                  cfg,
		seenSessions:         make(map[string]bool),
		lastDragAt:           make(map[string]time.Time),
		ActiveTab:              ui.NewSignal(0),
		StatusMsg:              ui.NewSignal("就绪"),
		ErrorMsg:               ui.NewSignal(""),
		SnapVersion:            ui.NewSignal(0),
		StructKey:              ui.NewSignal(""),
		SysDarkRev:             ui.NewSignal(0),
		DefaultDeviceNameSig:   ui.NewSignal("系统默认"),
		DefaultDeviceSelectSig: ui.NewSignal("系统默认"),
		FlyoutShowAllDevices:   ui.NewSignal(false),
		OsdEnabled:             ui.NewSignal(cfg.OsdEnabled),
		OsdLabel:               ui.NewSignal("主音量"),
		OsdValue:               ui.NewSignal(0),
		OsdMuted:               ui.NewSignal(false),
		devVol:               make(map[string]*ui.Signal[float64]),
		devMute:              make(map[string]*ui.Signal[bool]),
		devPeak:              make(map[string]*ui.Signal[float64]),
		sessVol:              make(map[string]*ui.Signal[float64]),
		sessMute:             make(map[string]*ui.Signal[bool]),
		sessPeak:             make(map[string]*ui.Signal[float64]),
		sessActive:           make(map[string]*ui.Signal[bool]),
		sessRouteName:        make(map[string]*ui.Signal[string]),
		sessLocked:           make(map[string]*ui.Signal[bool]),
		ThemeName:            ui.NewSignal(cfg.Theme),
		AlphaPct:             ui.NewSignal(float64(cfg.Alpha)),
		MinimizeToTray:       ui.NewSignal(cfg.MinimizeToTray),
		AutoStart:            ui.NewSignal(config.IsAutoStartEnabled()),
		EnableTrayWheel:      ui.NewSignal(cfg.EnableTrayWheel),
		WheelStep:            ui.NewSignal(float64(cfg.WheelStep)),
		EnableHotkeys:        ui.NewSignal(cfg.EnableHotkeys),
		HotkeyStep:           ui.NewSignal(float64(cfg.HotkeyStep)),
		ShowInactiveSessions: ui.NewSignal(cfg.ShowInactiveSessions),
		HkToggleFlyout:       ui.NewSignal(cfg.Hotkeys.ToggleFlyout),
		HkMuteDefault:        ui.NewSignal(cfg.Hotkeys.MuteDefault),
		HkNextDevice:         ui.NewSignal(cfg.Hotkeys.NextDevice),
		HkFgVolUp:            ui.NewSignal(cfg.Hotkeys.FgVolUp),
		HkFgVolDown:          ui.NewSignal(cfg.Hotkeys.FgVolDown),
		HkFgMute:             ui.NewSignal(cfg.Hotkeys.FgMute),
		RuleAppKey:           ui.NewSignal(""),
		RuleLaunchVol:        ui.NewSignal("-1"),
		RuleLocked:           ui.NewSignal(false),
		RuleLockVol:          ui.NewSignal(50.0),
		RuleAlwaysMute:       ui.NewSignal(false),
		RuleDeviceName:       ui.NewSignal("系统默认"),
		RulesVersion:         ui.NewSignal(1),
	}
	a.trayBucket.Store(-1)
	a.wheelHook = winutil.NewTrayWheelHook(a.handleTrayWheel)
	a.wheelHook.SetEnabled(cfg.EnableTrayWheel)
	return a
}

func (a *MixerApp) runOnUI(fn func()) {
	a.postMu.Lock()
	win := a.mainWin
	fly := a.flyout
	a.postMu.Unlock()

	if win != nil && !win.IsDestroyed() {
		win.Update(fn)
		if fly != nil && !fly.IsDestroyed() {
			fly.Update(func() {})
		}
		return
	}
	if fly != nil && !fly.IsDestroyed() {
		fly.Update(fn)
		return
	}
	fn()
}

func (a *MixerApp) currentConfig() config.Config {
	a.cfgMu.RLock()
	defer a.cfgMu.RUnlock()
	cp := a.cfg
	cp.Rules = append([]config.AppRule(nil), a.cfg.Rules...)
	return cp
}

func (a *MixerApp) saveSettingsFromSignals() {
	a.cfgMu.Lock()
	a.cfg.Theme = a.ThemeName.Peek()
	a.cfg.Alpha = int(a.AlphaPct.Peek() + 0.5)
	a.cfg.MinimizeToTray = a.MinimizeToTray.Peek()
	a.cfg.EnableTrayWheel = a.EnableTrayWheel.Peek()
	a.cfg.WheelStep = int(a.WheelStep.Peek() + 0.5)
	a.cfg.EnableHotkeys = a.EnableHotkeys.Peek()
	a.cfg.HotkeyStep = int(a.HotkeyStep.Peek() + 0.5)
	a.cfg.ShowInactiveSessions = a.ShowInactiveSessions.Peek()
	a.cfg.OsdEnabled = a.OsdEnabled.Peek()
	a.cfg.Hotkeys = config.HotkeysConfig{
		ToggleFlyout: strings.TrimSpace(a.HkToggleFlyout.Peek()),
		MuteDefault:  strings.TrimSpace(a.HkMuteDefault.Peek()),
		NextDevice:   strings.TrimSpace(a.HkNextDevice.Peek()),
		FgVolUp:      strings.TrimSpace(a.HkFgVolUp.Peek()),
		FgVolDown:    strings.TrimSpace(a.HkFgVolDown.Peek()),
		FgMute:       strings.TrimSpace(a.HkFgMute.Peek()),
	}
	a.cfg.Sanitize()
	cfg := a.cfg
	a.cfgMu.Unlock()

	if a.wheelHook != nil {
		a.wheelHook.SetEnabled(cfg.EnableTrayWheel)
	}
	_ = config.Save(cfg)
	a.applyWindowPrefs()
}

func (a *MixerApp) applyWindowPrefs() {
	a.postMu.Lock()
	win := a.mainWin
	fly := a.flyout
	a.postMu.Unlock()

	alpha := a.AlphaPct.Peek() / 100.0
	if alpha < 0.7 {
		alpha = 0.7
	} else if alpha > 1.0 {
		alpha = 1.0
	}
	SyncMyGoTheme(a.ThemeName.Peek())
	if win != nil && !win.IsDestroyed() {
		win.SetOpacity(alpha)
	}
	if fly != nil && !fly.IsDestroyed() {
		fly.SetOpacity(alpha)
	}
}

func (a *MixerApp) isUIVisible() bool {
	a.postMu.Lock()
	win := a.mainWin
	fly := a.flyout
	a.postMu.Unlock()

	if fly != nil && !fly.IsDestroyed() {
		return true
	}
	if win != nil && !win.IsDestroyed() && win.IsVisible() && !win.IsMinimized() {
		return true
	}
	return false
}

func (a *MixerApp) markDragged(id string) {
	a.lastDragMu.Lock()
	a.lastDragAt[id] = time.Now()
	a.lastDragMu.Unlock()
}

func (a *MixerApp) recentlyDragged(id string) bool {
	a.lastDragMu.Lock()
	t, ok := a.lastDragAt[id]
	a.lastDragMu.Unlock()
	return ok && time.Since(t) < 450*time.Millisecond
}

func (a *MixerApp) deviceSignals(id string, d audio.Device) (*ui.Signal[float64], *ui.Signal[bool], *ui.Signal[float64]) {
	a.leafMu.Lock()
	defer a.leafMu.Unlock()
	v, ok := a.devVol[id]
	if !ok {
		v = ui.NewSignal(float64(d.Volume))
		a.devVol[id] = v
	}
	m, ok := a.devMute[id]
	if !ok {
		m = ui.NewSignal(d.Muted)
		a.devMute[id] = m
	}
	p, ok := a.devPeak[id]
	if !ok {
		p = ui.NewSignal(d.Peak)
		a.devPeak[id] = p
	}
	return v, m, p
}

func (a *MixerApp) sessionSignals(s audio.Session, devName string, locked bool) (*ui.Signal[float64], *ui.Signal[bool], *ui.Signal[float64], *ui.Signal[bool], *ui.Signal[string], *ui.Signal[bool]) {
	a.leafMu.Lock()
	defer a.leafMu.Unlock()
	v, ok := a.sessVol[s.Key]
	if !ok {
		v = ui.NewSignal(float64(s.Volume))
		a.sessVol[s.Key] = v
	}
	m, ok := a.sessMute[s.Key]
	if !ok {
		m = ui.NewSignal(s.Muted)
		a.sessMute[s.Key] = m
	}
	p, ok := a.sessPeak[s.Key]
	if !ok {
		p = ui.NewSignal(s.Peak)
		a.sessPeak[s.Key] = p
	}
	act, ok := a.sessActive[s.Key]
	if !ok {
		act = ui.NewSignal(s.Active)
		a.sessActive[s.Key] = act
	}
	rn, ok := a.sessRouteName[s.Key]
	if !ok {
		rn = ui.NewSignal(devName)
		a.sessRouteName[s.Key] = rn
	}
	lk, ok := a.sessLocked[s.Key]
	if !ok {
		lk = ui.NewSignal(locked)
		a.sessLocked[s.Key] = lk
	}
	return v, m, p, act, rn, lk
}

// RefreshNow polls audio state, enforces AppRules, and updates UI/tray signals.
func (a *MixerApp) RefreshNow() {
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()

	snap, err := a.backend.Snapshot()
	if err != nil {
		a.runOnUI(func() { a.ErrorMsg.Set(err.Error()) })
		return
	}

	cfg := a.currentConfig()
	actions := audio.EvaluateRules(snap, cfg.Rules, a.seenSessions)
	if len(actions) > 0 {
		for _, act := range actions {
			if act.SetVolume >= 0 {
				_ = a.backend.SetSessionVolume(act.Session.Key, act.SetVolume)
			}
			if act.SetMute != nil {
				_ = a.backend.SetSessionMute(act.Session.Key, *act.SetMute)
			}
			if act.RouteToDeviceID != "" && act.Session.PID > 0 {
				_ = a.backend.SetAppDevice(act.Session.PID, act.RouteToDeviceID)
			}
		}
		if updated, err2 := a.backend.Snapshot(); err2 == nil {
			snap = updated
		}
	}

	a.runOnUI(func() {
		a.applySnapshotOnUI(snap, cfg)
	})
}

func (a *MixerApp) snapshot() audio.Snapshot {
	a.snapMu.RLock()
	defer a.snapMu.RUnlock()
	return a.lastSnap
}

func (a *MixerApp) applySnapshotOnUI(snap audio.Snapshot, cfg config.Config) {
	a.snapMu.Lock()
	a.lastSnap = snap
	a.snapMu.Unlock()
	a.SnapVersion.Set(a.SnapVersion.Peek() + 1)

	devNameByID := make(map[string]string, len(snap.Devices))
	var defDev audio.Device
	var hasDef bool
	var devKeys []string

	for _, d := range snap.Devices {
		devNameByID[d.ID] = d.Name
		devKeys = append(devKeys, d.ID)
		if d.IsDefault || d.ID == snap.DefaultDeviceID {
			defDev = d
			hasDef = true
		}
		v, m, p := a.deviceSignals(d.ID, d)
		if !a.recentlyDragged("dev:" + d.ID) {
			v.Set(float64(d.Volume))
		}
		m.Set(d.Muted)
		p.Set(d.Peak)
	}
	if !hasDef && len(snap.Devices) > 0 {
		defDev = snap.Devices[0]
		hasDef = true
	}
	if hasDef {
		a.DefaultDeviceNameSig.Set(defDev.Name)
		a.DefaultDeviceSelectSig.Set(defDev.Name)
		a.updateTrayAppearance(defDev)
	}

	showInactive := a.ShowInactiveSessions.Peek()
	var sessKeys []string
	for _, s := range snap.Sessions {
		if !showInactive && !s.Active && !s.IsSystem {
			// Still keep recently audible or locked sessions visible if desired; for clean EarTrumpet UX,
			// show active + system, or all when ShowInactiveSessions is enabled.
			if rule, _, ok := cfg.FindRule(audio.AppRuleKey(s)); !ok || (!rule.Locked && !rule.AlwaysMute) {
				continue
			}
		}
		sessKeys = append(sessKeys, s.Key)
		rule, _, hasRule := cfg.FindRule(audio.AppRuleKey(s))
		locked := hasRule && rule.Locked
		dName := devNameByID[s.DeviceID]
		if dName == "" {
			dName = "系统默认"
		}
		v, m, p, act, rn, lk := a.sessionSignals(s, dName, locked)
		if !a.recentlyDragged("sess:" + s.Key) {
			v.Set(float64(s.Volume))
		}
		m.Set(s.Muted)
		p.Set(s.Peak)
		act.Set(s.Active)
		rn.Set(dName)
		lk.Set(locked)
	}

	key := fmt.Sprintf("def=%s|devs=%s|sess=%s|allDev=%v",
		snap.DefaultDeviceID,
		strings.Join(devKeys, ","),
		strings.Join(sessKeys, ","),
		a.FlyoutShowAllDevices.Peek(),
	)
	a.StructKey.Set(key)
	a.ErrorMsg.Set("")
}

func (a *MixerApp) SetDeviceVolume(deviceID string, pct int) {
	pct = audio.ClampVolume(pct)
	a.markDragged("dev:" + deviceID)
	go func() {
		if err := a.backend.SetDeviceVolume(deviceID, pct); err != nil {
			a.runOnUI(func() { a.ErrorMsg.Set(err.Error()) })
			return
		}
		a.RefreshNow()
	}()
}

func (a *MixerApp) ToggleDeviceMute(deviceID string) {
	a.toggleDeviceMute(deviceID, false)
}

func (a *MixerApp) toggleDeviceMute(deviceID string, showOSD bool) {
	go func() {
		snap, err := a.backend.Snapshot()
		if err != nil {
			return
		}
		for _, d := range snap.Devices {
			if d.ID == deviceID || (deviceID == "" && (d.IsDefault || d.ID == snap.DefaultDeviceID)) {
				nextMute := !d.Muted
				_ = a.backend.SetDeviceMute(d.ID, nextMute)
				if showOSD {
					a.ShowOSD(d.Name, d.Volume, nextMute)
				}
				break
			}
		}
		a.RefreshNow()
	}()
}

// StepDeviceVolume adjusts a device's volume relative to its current signal value (for wheel scrolling).
func (a *MixerApp) StepDeviceVolume(deviceID string, delta int) {
	a.leafMu.Lock()
	sig := a.devVol[deviceID]
	a.leafMu.Unlock()
	if sig == nil {
		return
	}
	next := audio.ClampVolume(int(sig.Peek()+0.5) + delta)
	sig.Set(float64(next))
	a.SetDeviceVolume(deviceID, next)
}

// StepSessionVolume adjusts a session's volume relative to its current signal value (for wheel scrolling).
func (a *MixerApp) StepSessionVolume(s audio.Session, delta int) {
	a.leafMu.Lock()
	sig := a.sessVol[s.Key]
	a.leafMu.Unlock()
	if sig == nil {
		return
	}
	next := audio.ClampVolume(int(sig.Peek()+0.5) + delta)
	sig.Set(float64(next))
	a.SetSessionVolume(s, next)
}

func (a *MixerApp) SetDefaultDeviceByNameOrID(nameOrID string) {
	go func() {
		snap := a.snapshot()
		for _, d := range snap.Devices {
			if d.ID == nameOrID || d.Name == nameOrID {
				if err := a.backend.SetDefaultDevice(d.ID); err != nil {
					a.runOnUI(func() { a.ErrorMsg.Set(err.Error()) })
				} else {
					a.runOnUI(func() { a.StatusMsg.Set("已切换默认输出：" + d.Name) })
				}
				break
			}
		}
		a.RefreshNow()
	}()
}

func (a *MixerApp) CycleNextDevice() {
	go func() {
		snap, err := a.backend.Snapshot()
		if err != nil {
			return
		}
		next, ok := audio.NextDevice(snap.Devices, snap.DefaultDeviceID)
		if !ok {
			return
		}
		if err := a.backend.SetDefaultDevice(next.ID); err != nil {
			a.runOnUI(func() { a.ErrorMsg.Set(err.Error()) })
		} else {
			a.runOnUI(func() { a.StatusMsg.Set("输出设备已切换：" + next.Name) })
			a.ShowOSD(next.Name, next.Volume, next.Muted)
		}
		a.RefreshNow()
	}()
}

func (a *MixerApp) SetSessionVolume(s audio.Session, pct int) {
	pct = audio.ClampVolume(pct)
	a.markDragged("sess:" + s.Key)
	go func() {
		// If this session is locked in rules, update the lock target too when user manually drags it.
		appKey := audio.AppRuleKey(s)
		a.cfgMu.Lock()
		if r, idx, ok := a.cfg.FindRule(appKey); ok && r.Locked {
			a.cfg.Rules[idx].LockVolume = pct
			_ = config.Save(a.cfg)
		}
		a.cfgMu.Unlock()

		if err := a.backend.SetSessionVolume(s.Key, pct); err != nil {
			a.runOnUI(func() { a.ErrorMsg.Set(err.Error()) })
			return
		}
		a.RefreshNow()
	}()
}

func (a *MixerApp) ToggleSessionMute(s audio.Session) {
	go func() {
		if err := a.backend.SetSessionMute(s.Key, !s.Muted); err != nil {
			a.runOnUI(func() { a.ErrorMsg.Set(err.Error()) })
			return
		}
		a.RefreshNow()
	}()
}

func (a *MixerApp) ToggleSessionLock(s audio.Session) {
	appKey := audio.AppRuleKey(s)
	if appKey == "" || s.IsSystem {
		return
	}
	a.cfgMu.Lock()
	r, _, ok := a.cfg.FindRule(appKey)
	if !ok {
		r = config.AppRule{
			AppKey:       appKey,
			LaunchVolume: -1,
			Locked:       true,
			LockVolume:   s.Volume,
		}
	} else {
		r.Locked = !r.Locked
		if r.Locked {
			r.LockVolume = s.Volume
		}
	}
	if !r.Locked && r.LaunchVolume < 0 && !r.AlwaysMute && r.PreferredDeviceID == "" {
		a.cfg.DeleteRule(appKey)
	} else {
		a.cfg.UpsertRule(r)
	}
	cfg := a.cfg
	a.cfgMu.Unlock()
	_ = config.Save(cfg)

	a.runOnUI(func() {
		a.RulesVersion.Set(a.RulesVersion.Peek() + 1)
		if r.Locked {
			a.StatusMsg.Set(fmt.Sprintf("已锁定 %s 音量为 %d%%", s.Label(), r.LockVolume))
		} else {
			a.StatusMsg.Set(fmt.Sprintf("已解锁 %s 音量", s.Label()))
		}
	})
	go a.RefreshNow()
}

func (a *MixerApp) RouteSessionToDeviceName(s audio.Session, deviceName string) {
	if s.PID == 0 {
		return
	}
	go func() {
		var targetID string
		if deviceName != "" && deviceName != "系统默认" {
			snap := a.snapshot()
			for _, d := range snap.Devices {
				if d.Name == deviceName || d.ID == deviceName {
					targetID = d.ID
					break
				}
			}
		}
		if err := a.backend.SetAppDevice(s.PID, targetID); err != nil {
			a.runOnUI(func() { a.ErrorMsg.Set(err.Error()) })
		} else {
			label := deviceName
			if label == "" {
				label = "系统默认"
			}
			a.runOnUI(func() { a.StatusMsg.Set(fmt.Sprintf("%s 已输出至 %s", s.Label(), label)) })
		}
		a.RefreshNow()
	}()
}

func (a *MixerApp) AdjustForegroundVolume(delta int) {
	go func() {
		pid := a.backend.GetForegroundAppPID()
		if pid == 0 {
			return
		}
		snap, err := a.backend.Snapshot()
		if err != nil {
			return
		}
		for _, s := range snap.Sessions {
			if s.PID == pid {
				next := audio.ClampVolume(s.Volume + delta)
				_ = a.backend.SetSessionVolume(s.Key, next)
				a.ShowOSD(s.Label(), next, s.Muted)
				a.runOnUI(func() {
					a.StatusMsg.Set(fmt.Sprintf("前台应用 %s: %d%%", s.Label(), next))
				})
			}
		}
		a.RefreshNow()
	}()
}

func (a *MixerApp) ToggleForegroundMute() {
	go func() {
		pid := a.backend.GetForegroundAppPID()
		if pid == 0 {
			return
		}
		snap, err := a.backend.Snapshot()
		if err != nil {
			return
		}
		for _, s := range snap.Sessions {
			if s.PID == pid {
				nextMute := !s.Muted
				_ = a.backend.SetSessionMute(s.Key, nextMute)
				a.ShowOSD(s.Label(), s.Volume, nextMute)
				a.runOnUI(func() {
					state := "取消静音"
					if nextMute {
						state = "静音"
					}
					a.StatusMsg.Set(fmt.Sprintf("前台应用 %s: 已%s", s.Label(), state))
				})
			}
		}
		a.RefreshNow()
	}()
}

func (a *MixerApp) handleTrayWheel(notches int) {
	if notches == 0 {
		return
	}
	step := int(a.WheelStep.Peek() + 0.5)
	if step <= 0 {
		step = 2
	}
	snap, err := a.backend.Snapshot()
	if err != nil {
		return
	}
	for _, d := range snap.Devices {
		if d.IsDefault || d.ID == snap.DefaultDeviceID {
			next := audio.ClampVolume(d.Volume + notches*step)
			muted := d.Muted
			if d.Muted && notches > 0 {
				_ = a.backend.SetDeviceMute(d.ID, false)
				muted = false
			}
			_ = a.backend.SetDeviceVolume(d.ID, next)
			a.ShowOSD(d.Name, next, muted)
			break
		}
	}
	a.RefreshNow()
}

func (a *MixerApp) handleIPC(args []string) winutil.IPCResponse {
	if len(args) > 0 && strings.EqualFold(args[0], "flyout") {
		a.runOnUI(func() { a.ToggleFlyout() })
		return winutil.IPCResponse{OK: true, Output: "已切换飞出混音面板"}
	}
	out, err := cli.Execute(args, a.backend, func(newCfg config.Config) {
		a.cfgMu.Lock()
		a.cfg = newCfg
		a.cfgMu.Unlock()
		a.runOnUI(func() { a.RulesVersion.Set(a.RulesVersion.Peek() + 1) })
	})
	if err != nil {
		return winutil.IPCResponse{OK: false, Error: err.Error()}
	}
	go a.RefreshNow()
	return winutil.IPCResponse{OK: true, Output: out}
}

// PauseHotkeysForRecording temporarily unregisters global hotkeys while recording a new shortcut.
func (a *MixerApp) PauseHotkeysForRecording() {
	a.hotkeyPaused.Store(true)
	mygo.GlobalShortcut.UnregisterAll()
}

// ResumeHotkeysIfPaused clears the recording pause flag; call registerHotkeys afterwards if needed.
func (a *MixerApp) ResumeHotkeysIfPaused() {
	a.hotkeyPaused.Store(false)
}

func (a *MixerApp) registerHotkeys() {
	mygo.GlobalShortcut.UnregisterAll()
	if a.hotkeyPaused.Load() || !a.EnableHotkeys.Peek() {
		return
	}
	register := func(acc string, fn func()) {
		acc = strings.TrimSpace(acc)
		if acc == "" {
			return
		}
		if err := mygo.GlobalShortcut.Register(acc, fn); err != nil {
			a.StatusMsg.Set(fmt.Sprintf("热键注册失败 (%s): %v", acc, err))
		}
	}
	register(a.HkToggleFlyout.Peek(), func() { a.ToggleFlyout() })
	register(a.HkMuteDefault.Peek(), func() { a.toggleDeviceMute("", true) })
	register(a.HkNextDevice.Peek(), func() { a.CycleNextDevice() })
	register(a.HkFgVolUp.Peek(), func() {
		step := int(a.HotkeyStep.Peek() + 0.5)
		if step <= 0 {
			step = 5
		}
		a.AdjustForegroundVolume(step)
	})
	register(a.HkFgVolDown.Peek(), func() {
		step := int(a.HotkeyStep.Peek() + 0.5)
		if step <= 0 {
			step = 5
		}
		a.AdjustForegroundVolume(-step)
	})
	register(a.HkFgMute.Peek(), func() { a.ToggleForegroundMute() })
}

func (a *MixerApp) startBackgroundLoops(stop <-chan struct{}) {
	a.RefreshNow()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	idleTick := 0
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if a.isUIVisible() {
				idleTick = 0
				a.updateTrayBoundsForWheel()
				a.RefreshNow()
				continue
			}
			idleTick++
			if idleTick >= 6 { // ~1.5s when hidden in tray
				idleTick = 0
				a.updateTrayBoundsForWheel()
				a.RefreshNow()
			}
		}
	}
}

func (a *MixerApp) updateTrayBoundsForWheel() {
	a.postMu.Lock()
	tray := a.tray
	a.postMu.Unlock()
	if tray == nil || a.wheelHook == nil {
		return
	}
	b := tray.Bounds()
	a.wheelHook.UpdateBounds(winutil.Rect{
		X: float64(b.X),
		Y: float64(b.Y),
		W: float64(b.Width),
		H: float64(b.Height),
	})
}
