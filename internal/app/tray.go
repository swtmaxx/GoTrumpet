package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"gotrumpet/internal/audio"
	"gotrumpet/internal/config"
	"gotrumpet/internal/winutil"
)

// Run starts the GoTrumpet GUI application, tray icon, global hotkeys, wheel hook, and IPC server.
func (a *MixerApp) Run(startInTray bool) error {
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.OnSecondInstance(func([]string, string) {
		a.ToggleFlyout()
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.cleanupForExit()
	})
	mygo.App.OnWindowAllClosed(func() {
		if a.quitting.Load() || !a.MinimizeToTray.Peek() {
			mygo.App.Quit()
		}
	})

	stopLoop := make(chan struct{})
	defer close(stopLoop)

	mygo.App.WhenReady(func() {
		a.uiReady.Store(true)
		config.SyncAutoStartPath()
		SyncMyGoTheme(a.ThemeName.Peek())
		mygo.Theme.OnUpdated(func() {
			a.SysDarkRev.Update(func(v int) int { return v + 1 })
			a.trayBucket.Store(-1)
		})

		win := mygo.NewWindow(mygo.WindowOptions{
			Title:         "GoTrumpet 音量合成器",
			Width:         860,
			Height:        600,
			MinWidth:      740,
			MinHeight:     500,
			StateKey:      "gotrumpet-main",
			TitleBarStyle: mygo.TitleBarHidden,
			Opacity:       a.AlphaPct.Peek() / 100.0,
			Hidden:        startInTray,
			Content:       ui.View(a.MainView),
		})
		if len(a.icons.App) > 0 {
			_ = win.SetIcon(a.icons.App)
		}
		win.OnClose(func(e *mygo.CloseEvent) {
			if !a.quitting.Load() && a.MinimizeToTray.Peek() && a.tray != nil {
				e.PreventDefault()
				win.Hide()
			}
		})

		a.postMu.Lock()
		a.mainWin = win
		a.postMu.Unlock()

		a.setupTray()
		a.applyWindowPrefs()
		a.registerHotkeys()

		if a.wheelHook != nil {
			a.wheelHook.Start()
		}
		if srv, err := winutil.StartIPCServer(a.handleIPC); err == nil {
			a.ipcSrv = srv
		}

		go a.startBackgroundLoops(stopLoop)
	})

	return mygo.App.Run()
}

func (a *MixerApp) setupTray() {
	icon := tintTrayIcon(a.icons.Mid, mygo.Theme.IsDark())
	if len(icon) == 0 {
		icon = a.icons.App
	}
	if len(icon) == 0 {
		return
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "gotrumpet-tray",
		Icon:           icon,
		IconIsTemplate: false,
		ToolTip:        "GoTrumpet 音量合成器",
	})
	if err != nil {
		log.Println("tray init failed:", err)
		return
	}

	a.postMu.Lock()
	a.tray = tray
	a.postMu.Unlock()

	if runtime.GOOS == "linux" {
		tray.SetMenu(a.buildTrayMenu())
	} else {
		tray.OnClick(func() { a.ToggleFlyout() })
		tray.OnRightClick(func() {
			a.postMu.Lock()
			fly := a.flyout
			a.postMu.Unlock()
			if fly != nil && !fly.IsDestroyed() {
				fly.Close()
			}
			// MyGo automatically calls PopUpMenu(t.menu) right after OnRightClick returns.
			tray.SetMenu(a.buildTrayMenu())
		})
	}
}

func (a *MixerApp) buildTrayMenu() *mygo.Menu {
	items := []*mygo.MenuItem{
		{Label: "打开混音浮窗", Click: func(*mygo.MenuItem, *mygo.Window) { a.ToggleFlyout() }},
		{Label: "规则与设置面板", Click: func(*mygo.MenuItem, *mygo.Window) { a.ShowMainWindow() }},
		mygo.Separator(),
		{Label: "静音 / 取消静音主设备", Click: func(*mygo.MenuItem, *mygo.Window) { a.ToggleDeviceMute("") }},
		{Label: "切换下一个输出设备", Click: func(*mygo.MenuItem, *mygo.Window) { a.CycleNextDevice() }},
	}

	snap := a.snapshot()
	if len(snap.Devices) > 0 {
		items = append(items, mygo.Separator())
		for _, dev := range snap.Devices {
			d := dev
			prefix := "   "
			if d.IsDefault || d.ID == snap.DefaultDeviceID {
				prefix = "✓ "
			}
			items = append(items, &mygo.MenuItem{
				Label: fmt.Sprintf("%s%s (%d%%)", prefix, d.Name, d.Volume),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					a.SetDefaultDeviceByNameOrID(d.ID)
				},
			})
		}
	}

	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{Label: "立即刷新", Click: func(*mygo.MenuItem, *mygo.Window) { go a.RefreshNow() }},
		&mygo.MenuItem{Label: "退出 GoTrumpet", Click: func(*mygo.MenuItem, *mygo.Window) { a.ForceQuit() }},
	)
	return mygo.NewMenu(items)
}

func (a *MixerApp) updateTrayAppearance(def audio.Device) {
	a.postMu.Lock()
	tray := a.tray
	a.postMu.Unlock()
	if tray == nil {
		return
	}

	state := "正常"
	if def.Muted {
		state = "已静音"
	}
	tray.SetToolTip(fmt.Sprintf("%s: %d%% (%s)", def.Name, def.Volume, state))

	var bucket int32
	var icon []byte
	switch {
	case def.Muted || def.Volume == 0:
		bucket = 0
		icon = a.icons.Mute
	case def.Volume <= 33:
		bucket = 1
		icon = a.icons.Low
	case def.Volume <= 66:
		bucket = 2
		icon = a.icons.Mid
	default:
		bucket = 3
		icon = a.icons.High
	}
	if len(icon) > 0 && a.trayBucket.Swap(bucket) != bucket {
		_ = tray.SetIcon(tintTrayIcon(icon, tray.Dark()), false)
	}
}

func tintTrayIcon(pngData []byte, sysDark bool) []byte {
	if sysDark || len(pngData) == 0 {
		return pngData
	}
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return pngData
	}
	b := img.Bounds()
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			out.SetNRGBA(x, y, color.NRGBA{R: 0x18, G: 0x18, B: 0x1B, A: c.A})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return pngData
	}
	return buf.Bytes()
}

// ShowMainWindow brings the primary rules & settings window to the front.
func (a *MixerApp) ShowMainWindow() {
	a.postMu.Lock()
	win := a.mainWin
	fly := a.flyout
	a.postMu.Unlock()

	if fly != nil && !fly.IsDestroyed() {
		fly.Close()
	}
	if win == nil || win.IsDestroyed() {
		return
	}
	if win.IsMinimized() {
		win.Restore()
	}
	win.Show()
	win.Focus()
}

// ToggleFlyout opens or closes the compact EarTrumpet-style tray flyout.
func (a *MixerApp) ToggleFlyout() {
	a.postMu.Lock()
	fly := a.flyout
	tray := a.tray
	win := a.mainWin
	a.postMu.Unlock()

	if fly != nil && !fly.IsDestroyed() {
		fly.Close()
		return
	}

	go a.RefreshNow()

	opts := mygo.FlyoutOptions{
		Placement:  mygo.PlacementBottom,
		Gap:        8,
		Width:      328,
		Height:     180,
		FitContent: true,
		MinWidth:   328,
		MaxWidth:   328,
		MinHeight:  110,
		MaxHeight:  460,
		Focusable:  true,
		Shadow:     true,
		Popover:    true,
		Content:    ui.View(a.FlyoutView),
	}
	if tray != nil {
		opts.Tray = tray
	} else if win != nil && !win.IsDestroyed() {
		opts.Parent = win
		opts.Anchor = mygo.Rectangle{X: 20, Y: 20, Width: 80, Height: 30}
	}

	f := mygo.NewFlyout(opts)
	f.SetOpacity(a.AlphaPct.Peek() / 100.0)
	f.OnClosed(func() {
		a.postMu.Lock()
		if a.flyout == f {
			a.flyout = nil
		}
		a.postMu.Unlock()
	})
	a.postMu.Lock()
	a.flyout = f
	a.postMu.Unlock()
}

func (a *MixerApp) cleanupForExit() {
	a.quitting.Store(true)
	a.uiReady.Store(false)
	a.cleanupOnce.Do(func() {
		a.postMu.Lock()
		tr := a.tray
		a.tray = nil
		win := a.mainWin
		fly := a.flyout
		osd := a.osdWin
		a.osdGen++
		if a.osdTimer != nil {
			a.osdTimer.Stop()
			a.osdTimer = nil
		}
		a.postMu.Unlock()

		if tr != nil {
			tr.Destroy()
		}
		for _, w := range []*mygo.Window{fly, win, osd} {
			if w != nil && !w.IsDestroyed() && w.IsVisible() {
				w.Hide()
			}
		}

		var wg sync.WaitGroup
		runStop := func(fn func()) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				fn()
			}()
		}
		runStop(func() { mygo.GlobalShortcut.UnregisterAll() })
		if a.wheelHook != nil {
			runStop(func() { a.wheelHook.Stop() })
		}
		if a.ipcSrv != nil {
			runStop(func() { a.ipcSrv.Close() })
		}
		if a.backend != nil {
			runStop(func() { a.backend.Close() })
		}
		done := make(chan struct{})
		go func() {
			wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(100 * time.Millisecond):
		}
	})
}

// ForceQuit exits GoTrumpet immediately after cleaning up tray, hooks, and IPC.
func (a *MixerApp) ForceQuit() {
	a.cleanupForExit()
	mygo.App.Exit(0)
}
