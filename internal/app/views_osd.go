package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ShowOSD pops up a sleek, non-focusable Volumey-style corner volume notification pill.
func (a *MixerApp) ShowOSD(label string, value int, muted bool) {
	if !a.uiReady.Load() || !a.OsdEnabled.Peek() || a.quitting.Load() {
		return
	}
	if value < 0 {
		value = 0
	} else if value > 100 {
		value = 100
	}

	mygo.RunOnMain(func() {
		if a.quitting.Load() {
			return
		}
		a.OsdLabel.Set(label)
		a.OsdValue.Set(value)
		a.OsdMuted.Set(muted)

		const osdW, osdH = 264, 66
		var x, y int
		if wa, ok := primaryWorkArea(); ok {
			x = wa.X + wa.Width - osdW - 18
			y = wa.Y + wa.Height - osdH - 18
		}

		a.postMu.Lock()
		win := a.osdWin
		a.osdGen++
		gen := a.osdGen
		if a.osdTimer != nil {
			a.osdTimer.Stop()
		}
		a.osdTimer = time.AfterFunc(1400*time.Millisecond, func() {
			if !a.uiReady.Load() || a.quitting.Load() {
				return
			}
			mygo.RunOnMain(func() {
				a.postMu.Lock()
				if a.osdGen != gen {
					a.postMu.Unlock()
					return
				}
				w := a.osdWin
				a.postMu.Unlock()
				if w != nil && !w.IsDestroyed() {
					w.Hide()
				}
			})
		})
		a.postMu.Unlock()

		if win != nil && !win.IsDestroyed() {
			win.SetPosition(x, y)
			win.Show()
			return
		}

		w := mygo.NewWindow(mygo.WindowOptions{
			Title:             "GoTrumpet OSD",
			Width:             osdW,
			Height:            osdH,
			X:                 x,
			Y:                 y,
			Frameless:         true,
			Transparent:       true,
			DisableShadow:     true,
			IgnoreMouseEvents: true,
			AlwaysOnTop:       true,
			Panel:             true,
			SkipTaskbar:       true,
			Content:           ui.View(a.OsdView),
		})
		a.postMu.Lock()
		a.osdWin = w
		a.postMu.Unlock()
	})
}

// OsdView renders the compact corner volume OSD pill.
func (a *MixerApp) OsdView() {
	c := ui.Current()
	ConfigureContextThemes(a, c)

	ui.Column().Style(s.Dynamic(func() s.Attr {
		p := a.pal()
		return s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(10, 14),
			s.Justify(s.Center),
			s.Gap(7),
			s.Background(p.Surface),
			s.BorderWidth(1),
			s.BorderColor(p.BorderStrong),
			s.Radius(12),
		)
	})).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(func() *ui.SVG {
				return speakerIcon(a.OsdMuted.Get(), a.OsdValue.Get())
			}).Style(s.Dynamic(func() s.Attr {
				p := a.pal()
				fg := p.Accent
				if a.OsdMuted.Get() {
					fg = p.Danger
				}
				return s.Of(s.Width(15), s.Height(15), s.TextColor(fg))
			}))
			ui.Text(func() string { return a.OsdLabel.Get() }).Style(s.Dynamic(func() s.Attr {
				p := a.pal()
				return s.Of(s.Grow(1), s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true), s.TextColor(p.Text))
			}))
			ui.Text(func() string {
				if a.OsdMuted.Get() {
					return "静音"
				}
				return fmt.Sprintf("%d", a.OsdValue.Get())
			}).Style(s.Dynamic(func() s.Attr {
				p := a.pal()
				fg := p.Accent
				if a.OsdMuted.Get() {
					fg = p.Danger
				}
				return s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(fg))
			}))
		})

		bar := ui.Box().Style(s.Width(s.Fill), s.Height(4))
		bar.Draw(func(pt *ui.Painter, r ui.Rect) {
			p := PaletteFor(a.ThemeName.Peek())
			pt.Fill(r, p.TrackBg, r.H/2)
			v := a.OsdValue.Peek()
			fillW := r.W * float32(v) / 100.0
			if fillW > 0 {
				col := p.Accent
				if a.OsdMuted.Peek() {
					col = p.TrackMuted
				}
				pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, col, r.H/2)
			}
		})
		ui.Effect(func() {
			a.OsdValue.Get()
			a.OsdMuted.Get()
			a.ThemeName.Get()
			a.SysDarkRev.Get()
			bar.Repaint()
		})
	})
}
