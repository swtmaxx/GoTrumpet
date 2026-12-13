package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gotrumpet/internal/audio"
)

func (a *MixerApp) pal() ThemeColors {
	_ = a.SysDarkRev.Get()
	return PaletteFor(a.ThemeName.Get())
}

func (a *MixerApp) card(children func()) ui.Element {
	return ui.Column().Style(s.Dynamic(func() s.Attr {
		p := a.pal()
		return s.Of(
			s.Width(s.Fill),
			s.Padding(12),
			s.Gap(8),
			s.Radius(8),
			s.Background(p.Surface),
			s.BorderWidth(1),
			s.BorderColor(p.Border),
		)
	})).Children(children)
}

func mutedText[V ui.StringValue](a *MixerApp, text V) ui.Element {
	return ui.Text(text).Style(s.Dynamic(func() s.Attr {
		return s.Of(s.FontSize(12), s.TextColor(a.pal().Muted))
	}))
}

func (a *MixerApp) tabVolumeText(vSig *ui.Signal[float64], mSig *ui.Signal[bool], width float32) ui.Element {
	return ui.Text(func() string {
		return fmt.Sprintf("%d", int(vSig.Get()+0.5))
	}).Style(s.Dynamic(func() s.Attr {
		p := a.pal()
		col := p.Text
		if mSig != nil && mSig.Get() {
			col = p.Muted
		}
		return s.Of(
			s.Width(width),
			s.TextAlign(s.End),
			s.FontSize(12.5),
			s.FontWeight(s.Semibold),
			s.TextColor(col),
			s.NoShrink(true),
		)
	}))
}

// FlyoutView renders the compact, minimalist Volumey-style tray mixer popup.
func (a *MixerApp) FlyoutView() {
	c := ui.Current()
	ConfigureContextThemes(a, c)
	c.Root().Style(s.Dynamic(func() s.Attr {
		p := a.pal()
		return s.Of(
			s.Width(328),
			s.Background(p.Bg),
			s.TextColor(p.Text),
		)
	}))

	ui.ScrollView().Style(s.Width(328)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10), s.Gap(8)).Children(func() {
			ui.DynamicOn(a.StructKey.Get, func(_ string) {
				snap := a.snapshot()
				if len(snap.Devices) == 0 {
					a.card(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text("未检测到音频输出设备").Style(s.FontSize(12.5), s.Grow(1))
							iconButton(a, iconSettings, "打开设置", nil, nil, func() {
								a.ShowMainWindow()
							})
						})
					})
					return
				}

				var defDev audio.Device
				var hasDef bool
				var extraDevs []audio.Device
				devOnlyNames := make([]string, 0, len(snap.Devices))
				devNames := make([]string, 0, len(snap.Devices)+1)
				devNames = append(devNames, "系统默认")
				for _, d := range snap.Devices {
					devOnlyNames = append(devOnlyNames, d.Name)
					devNames = append(devNames, d.Name)
					if d.IsDefault || d.ID == snap.DefaultDeviceID {
						defDev = d
						hasDef = true
					} else {
						extraDevs = append(extraDevs, d)
					}
				}
				if !hasDef {
					defDev = snap.Devices[0]
					extraDevs = snap.Devices[1:]
				}

				// Master Output Card (compact, no redundant title bar)
				a.renderMasterDeviceCard(defDev, devOnlyNames, len(extraDevs) > 0)

				// Secondary output devices (when expanded)
				if a.FlyoutShowAllDevices.Get() && len(extraDevs) > 0 {
					for _, d := range extraDevs {
						a.renderSecondaryDeviceCard(d)
					}
				}

				// Active Sessions List
				var visible []audio.Session
				showInactive := a.ShowInactiveSessions.Peek()
				cfg := a.currentConfig()
				for _, sSess := range snap.Sessions {
					if sSess.IsSystem && sSess.DeviceID != defDev.ID {
						continue
					}
					if !showInactive && !sSess.Active && !sSess.IsSystem {
						if rule, _, ok := cfg.FindRule(audio.AppRuleKey(sSess)); !ok || (!rule.Locked && !rule.AlwaysMute) {
							continue
						}
					}
					visible = append(visible, sSess)
				}

				if len(visible) == 0 {
					ui.Box().Style(s.Width(s.Fill), s.Padding(12, 8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						mutedText(a, "暂无正在发声的应用").Style(s.FontSize(11.5))
					})
					return
				}

				ui.Column().Style(s.Dynamic(func() s.Attr {
					p := a.pal()
					return s.Of(
						s.Width(s.Fill),
						s.Radius(8),
						s.Background(p.Surface),
						s.BorderWidth(1),
						s.BorderColor(p.Border),
						s.Padding(4, 10),
						s.Gap(2),
					)
				})).Children(func() {
					for _, sSess := range visible {
						a.renderFlyoutSessionRow(sSess, devNames)
					}
				})
			})
		})
	})
}

func (a *MixerApp) renderMasterDeviceCard(d audio.Device, devOnlyNames []string, hasExtra bool) {
	vSig, mSig, pSig := a.deviceSignals(d.ID, d)
	ui.Column().Style(s.Dynamic(func() s.Attr {
		p := a.pal()
		return s.Of(
			s.Width(s.Fill),
			s.Padding(8, 10),
			s.Gap(4),
			s.Radius(8),
			s.Background(p.Surface),
			s.BorderWidth(1),
			s.BorderColor(p.Border),
		)
	})).OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY == 0 {
			return false
		}
		delta := 2
		if ev.DY < 0 {
			delta = -2
		}
		a.StepDeviceVolume(d.ID, delta)
		return true
	}).Children(func() {
		// Row 1: Device selector + compact action icons (expand devices, settings)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			if len(devOnlyNames) > 1 {
				sel := ui.Select(a.DefaultDeviceSelectSig, devOnlyNames).
					Label("默认输出设备").
					Style(s.Grow(1), s.MinWidth(100), s.Padding(3, 8), s.FontSize(12), s.FontWeight(s.Semibold))
				sel.OnChange(func() {
					picked := a.DefaultDeviceSelectSig.Peek()
					if picked != "" && picked != d.Name {
						a.SetDefaultDeviceByNameOrID(picked)
					}
				})
			} else {
				ui.Text(d.Name).Style(s.Grow(1), s.SingleLine(true), s.FontSize(12.5), s.FontWeight(s.Semibold))
			}

			if hasExtra {
				iconButton(a, iconSwap, "显示或收起其他输出设备", func() bool {
					return a.FlyoutShowAllDevices.Get()
				}, nil, func() {
					a.FlyoutShowAllDevices.Set(!a.FlyoutShowAllDevices.Peek())
					a.RefreshNow()
				})
			}
			iconButton(a, iconSettings, "打开设置与规则", nil, nil, func() {
				a.ShowMainWindow()
			})
		})

		// Row 2: Mute + live peak slider + volume
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			iconButton(a, func() *ui.SVG {
				return speakerIcon(mSig.Get(), int(vSig.Get()+0.5))
			}, "静音 / 取消静音", nil, func() bool {
				return mSig.Get()
			}, func() {
				a.ToggleDeviceMute(d.ID)
			})

			sl := volumeySlider(a, vSig, mSig, pSig, d.Name)
			sl.OnChange(func() {
				a.SetDeviceVolume(d.ID, int(vSig.Peek()+0.5))
			})

			a.tabVolumeText(vSig, mSig, 28)
		})
	})
}

func (a *MixerApp) renderSecondaryDeviceCard(d audio.Device) {
	vSig, mSig, pSig := a.deviceSignals(d.ID, d)
	ui.Column().Style(s.Dynamic(func() s.Attr {
		p := a.pal()
		return s.Of(
			s.Width(s.Fill),
			s.Padding(6, 10),
			s.Gap(4),
			s.Radius(8),
			s.Background(p.Surface),
			s.BorderWidth(1),
			s.BorderColor(p.Border),
		)
	})).OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY == 0 {
			return false
		}
		delta := 2
		if ev.DY < 0 {
			delta = -2
		}
		a.StepDeviceVolume(d.ID, delta)
		return true
	}).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(d.Name).Style(s.Grow(1), s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Medium))
			iconButton(a, iconCheck, "设为默认输出设备", nil, nil, func() {
				a.SetDefaultDeviceByNameOrID(d.ID)
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			iconButton(a, func() *ui.SVG {
				return speakerIcon(mSig.Get(), int(vSig.Get()+0.5))
			}, "静音 / 取消静音", nil, func() bool {
				return mSig.Get()
			}, func() {
				a.ToggleDeviceMute(d.ID)
			})
			sl := volumeySlider(a, vSig, mSig, pSig, d.Name)
			sl.OnChange(func() {
				a.SetDeviceVolume(d.ID, int(vSig.Peek()+0.5))
			})
			a.tabVolumeText(vSig, mSig, 28)
		})
	})
}

func (a *MixerApp) renderFlyoutSessionRow(sSess audio.Session, devNames []string) {
	snap := a.snapshot()
	dName := "系统默认"
	for _, d := range snap.Devices {
		if d.ID == sSess.DeviceID {
			dName = d.Name
			break
		}
	}
	cfg := a.currentConfig()
	rule, _, hasRule := cfg.FindRule(audio.AppRuleKey(sSess))
	vSig, mSig, pSig, actSig, rnSig, lkSig := a.sessionSignals(sSess, dName, hasRule && rule.Locked)

	ui.Column().Style(s.Width(s.Fill), s.Padding(4, 0), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			appBadge(a, sSess.Label(), sSess.IsSystem)

			ui.Text(sSess.Label()).Style(s.Dynamic(func() s.Attr {
				p := a.pal()
				col := p.Text
				if !actSig.Get() && !sSess.IsSystem {
					col = p.Muted
				}
				return s.Of(
					s.Grow(1),
					s.SingleLine(true),
					s.FontSize(12),
					s.FontWeight(s.Medium),
					s.TextColor(col),
				)
			}))

			if !sSess.IsSystem {
				iconButton(a, func() *ui.SVG {
					if lkSig.Get() {
						return iconLockClosed
					}
					return iconLockOpen
				}, "锁定 / 解锁该应用音量", func() bool {
					return lkSig.Get()
				}, nil, func() {
					a.ToggleSessionLock(sSess)
				})

				if len(devNames) > 2 && sSess.PID > 0 {
					sel := ui.Select(rnSig, devNames).
						Label("输出设备").
						Style(s.MinWidth(72), s.MaxWidth(104), s.Padding(2, 6), s.FontSize(11))
					sel.OnChange(func() {
						a.RouteSessionToDeviceName(sSess, rnSig.Peek())
					})
				}
			}
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			iconButton(a, func() *ui.SVG {
				return speakerIcon(mSig.Get(), int(vSig.Get()+0.5))
			}, "静音 / 取消静音", nil, func() bool {
				return mSig.Get()
			}, func() {
				a.ToggleSessionMute(sSess)
			})

			sl := volumeySlider(a, vSig, mSig, pSig, sSess.Label())
			sl.OnChange(func() {
				a.SetSessionVolume(sSess, int(vSig.Peek()+0.5))
			}).OnScroll(func(ev ui.ScrollEvent) bool {
				if ev.DY == 0 {
					return false
				}
				delta := 2
				if ev.DY < 0 {
					delta = -2
				}
				a.StepSessionVolume(sSess, delta)
				return true
			})

			a.tabVolumeText(vSig, mSig, 28)
		})
	})
}
