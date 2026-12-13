package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gotrumpet/internal/audio"
	"gotrumpet/internal/config"
)

func (a *MixerApp) pageTitle(title, subtitle string, right func()) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(34, 22, 10, 22), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Semibold))
			if subtitle != "" {
				mutedText(a, subtitle)
			}
		})
		if right != nil {
			right()
		}
	})
}

func (a *MixerApp) sectionTitle(title string) ui.Element {
	return ui.Text(title).Style(s.Dynamic(func() s.Attr {
		return s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(a.pal().Text))
	}))
}

func (a *MixerApp) switchRow(title, desc string, sig *ui.Signal[bool], label string, onChange func()) ui.Element {
	var sw ui.Element
	ui.Row().Style(s.Width(s.Fill), s.Padding(2, 0), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium))
			if desc != "" {
				mutedText(a, desc).Style(s.FontSize(11))
			}
		})
		sw = ui.Switch(sig, "").Label(label)
		if onChange != nil {
			sw.OnChange(onChange)
		}
	})
	return sw
}

// MainView renders the Volumey-inspired Win11 Fluent sidebar navigation window.
func (a *MixerApp) MainView() {
	c := ui.Current()
	ConfigureContextThemes(a, c)
	c.Root().Style(s.Dynamic(func() s.Attr {
		p := a.pal()
		return s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(p.Bg),
			s.TextColor(p.Text),
		)
	}))

	appBmp := decodeBitmap(a.icons.App)

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Left Fluent Navigation Rail
		ui.Column().Style(s.Dynamic(func() s.Attr {
			p := a.pal()
			return s.Of(
				s.Width(204),
				s.Height(s.Fill),
				s.Background(p.SidebarBg),
				s.BorderWidth(0, 1, 0, 0),
				s.BorderColor(p.Border),
				s.Padding(14, 10, 12, 10),
				s.Gap(6),
				s.NoShrink(true),
			)
		})).Children(func() {
			// Brand Header
			ui.Row().Style(s.Width(s.Fill), s.Padding(4, 6, 10, 6), s.Align(s.Center), s.Gap(10)).Children(func() {
				if appBmp != nil {
					ui.Image(appBmp).Style(s.Width(24), s.Height(24), s.NoShrink(true))
				}
				ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
					ui.Text("GoTrumpet").Style(s.FontSize(14), s.FontWeight(s.Semibold))
					mutedText(a, "Fluent 混音器").Style(s.FontSize(11))
				})
			})

			navItems := []struct {
				idx  int
				icon *ui.SVG
				name string
			}{
				{0, iconSliders, "音频混音器"},
				{1, iconShield, "应用规则"},
				{2, iconKeyboard, "热键与滚轮"},
				{3, iconPalette, "外观与 CLI"},
			}
			for _, item := range navItems {
				it := item
				ui.ButtonBase().Label(it.name).Style(s.Dynamic(func() s.Attr {
					p := a.pal()
					active := a.ActiveTab.Get() == it.idx
					bg := s.Transparent
					if active {
						bg = p.AccentSoft
					}
					return s.Of(
						s.Width(s.Fill),
						s.Height(36),
						s.Padding(0, 10, 0, 10),
						s.Radius(6),
						s.Align(s.Center),
						s.Justify(s.Start),
						s.Gap(10),
						s.Background(bg),
						s.TextColor(p.Text),
						s.FontSize(13),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(p.SurfaceHover)),
						s.Pressed(s.Background(p.SurfacePressed)),
					)
				})).OnClick(func() {
					a.ActiveTab.Set(it.idx)
				}).Children(func() {
					// Left Win11 active indicator pill
					ui.Box().Style(s.Dynamic(func() s.Attr {
						p := a.pal()
						col := s.Transparent
						if a.ActiveTab.Get() == it.idx {
							col = p.Accent
						}
						return s.Of(s.Width(3), s.Height(16), s.Radius(2), s.Background(col), s.NoShrink(true))
					}))
					ui.Icon(it.icon).Style(s.Dynamic(func() s.Attr {
						p := a.pal()
						col := p.Muted
						if a.ActiveTab.Get() == it.idx {
							col = p.Accent
						}
						return s.Of(s.Width(16), s.Height(16), s.TextColor(col), s.NoShrink(true))
					}))
					ui.Text(it.name).Style(s.Dynamic(func() s.Attr {
						w := s.Regular
						if a.ActiveTab.Get() == it.idx {
							w = s.Semibold
						}
						return s.Of(s.FontSize(13), s.FontWeight(w), s.SingleLine(true))
					}))
				})
			}

			ui.Spacer()

			// Bottom Status / Quick Actions in Sidebar
			ui.Column().Style(s.Dynamic(func() s.Attr {
				p := a.pal()
				return s.Of(
					s.Width(s.Fill),
					s.Padding(10),
					s.Gap(8),
					s.Radius(8),
					s.Background(p.Surface),
					s.BorderWidth(1),
					s.BorderColor(p.Border),
				)
			})).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(iconHeadphones).Style(s.Dynamic(func() s.Attr {
						return s.Of(s.Width(13), s.Height(13), s.TextColor(a.pal().Accent), s.NoShrink(true))
					}))
					mutedText(a, "当前默认输出").Style(s.FontSize(11))
				})
				ui.Text(a.DefaultDeviceNameSig).Style(s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Semibold))
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Button("打开混音浮窗").Style(s.Grow(1), s.Padding(5, 8), s.FontSize(11.5), s.Radius(6)).OnClick(func() {
						a.ToggleFlyout()
					})
					iconButton(a, iconRefresh, "立即刷新设备与会话", nil, nil, func() {
						go a.RefreshNow()
					})
				})
			})

			ui.DynamicOn(func() string {
				if err := a.ErrorMsg.Get(); err != "" {
					return "E:" + err
				}
				return "S:" + a.StatusMsg.Get()
			}, func(_ string) {
				if err := a.ErrorMsg.Peek(); err != "" {
					ui.Text(err).Style(s.Dynamic(func() s.Attr {
						return s.Of(s.FontSize(11), s.TextColor(a.pal().Danger), s.Padding(2, 4, 0, 4))
					}))
				} else if st := a.StatusMsg.Peek(); st != "" && st != "就绪" {
					ui.Text(st).Style(s.Dynamic(func() s.Attr {
						return s.Of(s.FontSize(11), s.TextColor(a.pal().Muted), s.Padding(2, 4, 0, 4))
					}))
				}
			})
		})

		// Right Main Content Area
		ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			ui.DynamicOn(a.ActiveTab.Get, func(tab int) {
				switch tab {
				case 0:
					a.mixerPageView()
				case 1:
					a.rulesPageView()
				case 2:
					a.hotkeysPageView()
				default:
					a.appearanceCliPageView()
				}
			})
		})
	})
}

func (a *MixerApp) mixerPageView() {
	a.pageTitle("音频混音器", "独立调节设备输出与各应用音量，实时显示音频电平峰值", func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			mutedText(a, "显示静音/非活动应用").Style(s.FontSize(12))
			ui.Switch(a.ShowInactiveSessions, "").Label("显示非活动应用").OnChange(func() {
				a.saveSettingsFromSignals()
				go a.RefreshNow()
			})
		})
	})

	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 22, 22, 22), s.Gap(14)).Children(func() {
			ui.DynamicOn(a.StructKey.Get, func(_ string) {
				snap := a.snapshot()
				if len(snap.Devices) == 0 {
					a.card(func() {
						ui.Text("未检测到音频输出设备").Style(s.FontSize(13), s.FontWeight(s.Semibold))
						mutedText(a, "请确认 Windows 音频服务正常运行，或点击左下角刷新。")
					})
					return
				}

				a.sectionTitle("输出设备")
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for _, dev := range snap.Devices {
						d := dev
						a.renderMainDeviceCard(d)
					}
				})

				devNames := make([]string, 0, len(snap.Devices)+1)
				devNames = append(devNames, "系统默认")
				for _, d := range snap.Devices {
					devNames = append(devNames, d.Name)
				}

				var visible []audio.Session
				showInactive := a.ShowInactiveSessions.Peek()
				cfg := a.currentConfig()
				for _, sess := range snap.Sessions {
					if sess.IsSystem && sess.DeviceID != snap.DefaultDeviceID {
						continue
					}
					if !showInactive && !sess.Active && !sess.IsSystem {
						if rule, _, ok := cfg.FindRule(audio.AppRuleKey(sess)); !ok || (!rule.Locked && !rule.AlwaysMute) {
							continue
						}
					}
					visible = append(visible, sess)
				}

				a.sectionTitle(fmt.Sprintf("应用音频会话 (%d)", len(visible)))
				if len(visible) == 0 {
					a.card(func() {
						mutedText(a, "当前暂无活动音频会话。可开启右上角「显示静音/非活动应用」查看所有后台会话。")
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
						s.Padding(8, 14),
						s.Gap(4),
					)
				})).Children(func() {
					for idx, sess := range visible {
						if idx > 0 {
							ui.Box().Style(s.Dynamic(func() s.Attr {
								return s.Of(s.Width(s.Fill), s.Height(1), s.Margin(4, 0), s.Background(a.pal().Border))
							}))
						}
						a.renderMainSessionRow(sess, devNames)
					}
				})
			})
		})
	})
}

func (a *MixerApp) renderMainDeviceCard(d audio.Device) {
	vSig, mSig, pSig := a.deviceSignals(d.ID, d)
	ui.Column().Style(s.Dynamic(func() s.Attr {
		p := a.pal()
		bc := p.Border
		if d.IsDefault {
			bc = p.AccentBorder
		}
		return s.Of(
			s.Width(s.Fill),
			s.Padding(12, 14),
			s.Gap(8),
			s.Radius(8),
			s.Background(p.Surface),
			s.BorderWidth(1),
			s.BorderColor(bc),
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
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				p := a.pal()
				bg := p.SurfaceAlt
				fg := p.Muted
				if d.IsDefault {
					bg = p.AccentSoft
					fg = p.Accent
				}
				return s.Of(
					s.Width(26),
					s.Height(26),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(bg),
					s.TextColor(fg),
					s.NoShrink(true),
				)
			})).Children(func() {
				ui.Icon(iconHeadphones).Style(s.Width(14), s.Height(14))
			})

			ui.Text(d.Name).Style(s.Grow(1), s.SingleLine(true), s.FontSize(13.5), s.FontWeight(s.Semibold))
			if d.IsDefault {
				ui.Text("默认输出").Style(s.Dynamic(func() s.Attr {
					p := a.pal()
					return s.Of(
						s.Padding(3, 8),
						s.Radius(4),
						s.FontSize(11),
						s.FontWeight(s.Semibold),
						s.Background(p.AccentSoft),
						s.TextColor(p.Accent),
						s.NoShrink(true),
					)
				}))
			} else {
				iconButton(a, iconCheck, "设为默认输出设备", nil, nil, func() {
					a.SetDefaultDeviceByNameOrID(d.ID)
				})
			}
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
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

			a.tabVolumeText(vSig, mSig, 34)
		})
	})
}

func (a *MixerApp) renderMainSessionRow(sSess audio.Session, devNames []string) {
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

	ui.Row().Style(s.Width(s.Fill), s.Padding(6, 0), s.Align(s.Center), s.Gap(12)).Children(func() {
		// Left identity column
		ui.Row().Style(s.Width(210), s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			appBadge(a, sSess.Label(), sSess.IsSystem)
			ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
				ui.Text(sSess.Label()).Style(s.Dynamic(func() s.Attr {
					p := a.pal()
					col := p.Text
					if !actSig.Get() && !sSess.IsSystem {
						col = p.Muted
					}
					return s.Of(s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(col))
				}))
				sub := "系统音效"
					if !sSess.IsSystem {
						if sSess.ProcessName != "" {
							sub = fmt.Sprintf("%s · PID %d", sSess.ProcessName, sSess.PID)
						} else {
							sub = fmt.Sprintf("PID %d", sSess.PID)
						}
					}
				mutedText(a, sub).Style(s.SingleLine(true), s.FontSize(11))
			})
		})

		// Middle peak-meter slider column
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

		a.tabVolumeText(vSig, mSig, 34)

		// Fixed-width trailing controls slot so all session sliders & numbers align vertically
		trailingW := float32(28)
		if len(devNames) > 2 {
			trailingW = 160
		}
		ui.Row().Style(s.Width(trailingW), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.NoShrink(true)).Children(func() {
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

				if sSess.PID > 0 && len(devNames) > 2 {
					sel := ui.Select(rnSig, devNames).
						Label("输出设备").
						Style(s.Width(124), s.Padding(3, 8), s.FontSize(11.5))
					sel.OnChange(func() {
						a.RouteSessionToDeviceName(sSess, rnSig.Peek())
					})
				}
			}
		})
	})
}

func (a *MixerApp) rulesPageView() {
	a.pageTitle("应用自动化规则", "为指定进程设置启动初始音量、锁定音量防止被重置、始终静音及专属输出设备", nil)

	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 22, 22, 22), s.Gap(14)).Children(func() {
			a.card(func() {
				a.sectionTitle("编辑或新增应用规则")

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text("应用名").Style(s.Width(96), s.FontSize(12.5))
					ui.TextInput(a.RuleAppKey).Placeholder("例如 chrome.exe、cloudmusic.exe、discord").Style(s.Grow(1))
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text("启动音量").Style(s.Width(96), s.FontSize(12.5))
					ui.TextInput(a.RuleLaunchVol).Placeholder("-1（不修改）或 0~100").Style(s.Width(160))
					mutedText(a, "仅在程序新启动出现音频会话时应用一次")
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text("锁定音量").Style(s.Width(96), s.FontSize(12.5))
					ui.Switch(a.RuleLocked, "").Label("锁定音量")
					fluentStepSlider(a, a.RuleLockVol, 0, 100, "锁定音量百分比")
					ui.Text(func() string {
						return fmt.Sprintf("%d%%", int(a.RuleLockVol.Get()+0.5))
					}).Style(s.Width(38), s.TextAlign(s.End), s.FontSize(12.5), s.FontWeight(s.Semibold))
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text("始终静音").Style(s.Width(96), s.FontSize(12.5))
					ui.Switch(a.RuleAlwaysMute, "").Label("始终静音")
					mutedText(a, "只要检测到该应用发声，自动强制静音")
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text("默认输出").Style(s.Width(96), s.FontSize(12.5))
					ui.DynamicOn(a.StructKey.Get, func(_ string) {
						snap := a.snapshot()
						opts := []string{"系统默认"}
						for _, d := range snap.Devices {
							opts = append(opts, d.Name)
						}
						ui.Select(a.RuleDeviceName, opts).Style(s.Width(240), s.Padding(4, 10), s.FontSize(12))
					})
					ui.Spacer()
					ui.PrimaryButton("保存规则").Style(s.Padding(7, 16), s.FontSize(12.5), s.Radius(6)).OnClick(func() {
						a.saveRuleFromEditor()
					})
				})
			})

			a.card(func() {
				a.sectionTitle("从当前运行应用快速填入")
				ui.DynamicOn(a.StructKey.Get, func(_ string) {
					snap := a.snapshot()
					seen := map[string]bool{}
					var btns []audio.Session
					for _, sess := range snap.Sessions {
						if sess.IsSystem {
							continue
						}
						k := audio.AppRuleKey(sess)
						if k == "" || seen[k] {
							continue
						}
						seen[k] = true
						btns = append(btns, sess)
					}
					if len(btns) == 0 {
						mutedText(a, "当前暂无正在运行的应用会话。")
						return
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
						for _, sess := range btns {
							item := sess
							ui.ButtonBase().Label(item.Label()).Style(s.Dynamic(func() s.Attr {
								p := a.pal()
								return s.Of(
									s.Padding(5, 10),
									s.Gap(6),
									s.Align(s.Center),
									s.Radius(6),
									s.Background(p.SurfaceAlt),
									s.BorderWidth(1),
									s.BorderColor(p.Border),
									s.FontSize(12),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(p.SurfaceHover)),
								)
							})).OnClick(func() {
								a.RuleAppKey.Set(audio.AppRuleKey(item))
								a.RuleLockVol.Set(float64(item.Volume))
								a.RuleLaunchVol.Set(strconv.Itoa(item.Volume))
							}).Children(func() {
								appBadge(a, item.Label(), false)
								ui.Text(fmt.Sprintf("%s · %d%%", item.Label(), item.Volume)).Style(s.FontSize(12))
							})
						}
					})
				})
			})

			a.card(func() {
				a.sectionTitle("已保存规则")
				ui.DynamicOn(a.RulesVersion.Get, func(_ int) {
					cfg := a.currentConfig()
					if len(cfg.Rules) == 0 {
						mutedText(a, "尚未添加任何规则。")
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						for _, r := range cfg.Rules {
							rule := r
							ui.Row().Style(s.Dynamic(func() s.Attr {
								p := a.pal()
								return s.Of(
									s.Width(s.Fill),
									s.Padding(8, 12),
									s.Align(s.Center),
									s.Gap(10),
									s.Radius(6),
									s.Background(p.SurfaceAlt),
									s.BorderWidth(1),
									s.BorderColor(p.Border),
								)
							})).Children(func() {
								appBadge(a, rule.AppKey, false)
								ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
									ui.Text(rule.AppKey).Style(s.FontSize(13), s.FontWeight(s.Semibold))
									var parts []string
									if rule.Locked {
										parts = append(parts, fmt.Sprintf("锁定 %d%%", rule.LockVolume))
									}
									if rule.LaunchVolume >= 0 {
										parts = append(parts, fmt.Sprintf("启动 %d%%", rule.LaunchVolume))
									}
									if rule.AlwaysMute {
										parts = append(parts, "始终静音")
									}
									if rule.PreferredDeviceName != "" {
										parts = append(parts, "输出至 "+rule.PreferredDeviceName)
									}
									if len(parts) == 0 {
										parts = append(parts, "仅记录")
									}
									mutedText(a, strings.Join(parts, " · "))
								})

								iconButton(a, iconEdit, "加载此规则到编辑器", nil, nil, func() {
									a.RuleAppKey.Set(rule.AppKey)
									a.RuleLaunchVol.Set(strconv.Itoa(rule.LaunchVolume))
									a.RuleLocked.Set(rule.Locked)
									a.RuleLockVol.Set(float64(rule.LockVolume))
									a.RuleAlwaysMute.Set(rule.AlwaysMute)
									if rule.PreferredDeviceName != "" {
										a.RuleDeviceName.Set(rule.PreferredDeviceName)
									} else {
										a.RuleDeviceName.Set("系统默认")
									}
								})
								iconButton(a, iconTrash, "删除此规则", nil, func() bool { return true }, func() {
									a.cfgMu.Lock()
									a.cfg.DeleteRule(rule.AppKey)
									saved := a.cfg
									a.cfgMu.Unlock()
									_ = config.Save(saved)
									a.RulesVersion.Set(a.RulesVersion.Peek() + 1)
									a.StatusMsg.Set("已删除规则：" + rule.AppKey)
								})
							})
						}
					})
				})
			})
		})
	})
}

func (a *MixerApp) saveRuleFromEditor() {
	key := config.NormalizeKey(a.RuleAppKey.Peek())
	if key == "" {
		a.ErrorMsg.Set("请先填写应用名（例如 chrome.exe 或 discord）")
		return
	}
	launchVol := -1
	if raw := strings.TrimSpace(a.RuleLaunchVol.Peek()); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			a.ErrorMsg.Set("启动音量格式无效，请填写 -1（不修改）或 0~100 的整数")
			return
		}
		if v < 0 {
			launchVol = -1
		} else {
			launchVol = audio.ClampVolume(v)
		}
	}
	devName := a.RuleDeviceName.Peek()
	var devID string
	if devName != "" && devName != "系统默认" {
		snap := a.snapshot()
		for _, d := range snap.Devices {
			if d.Name == devName {
				devID = d.ID
				break
			}
		}
	} else {
		devName = ""
	}

	rule := config.AppRule{
		AppKey:              key,
		LaunchVolume:        launchVol,
		Locked:              a.RuleLocked.Peek(),
		LockVolume:          audio.ClampVolume(int(a.RuleLockVol.Peek() + 0.5)),
		AlwaysMute:          a.RuleAlwaysMute.Peek(),
		PreferredDeviceID:   devID,
		PreferredDeviceName: devName,
	}

	a.cfgMu.Lock()
	a.cfg.UpsertRule(rule)
	saved := a.cfg
	a.cfgMu.Unlock()
	if err := config.Save(saved); err != nil {
		a.ErrorMsg.Set("保存规则失败：" + err.Error())
		return
	}
	a.ErrorMsg.Set("")
	a.RulesVersion.Set(a.RulesVersion.Peek() + 1)
	a.StatusMsg.Set("已保存规则：" + rule.AppKey)
	go a.RefreshNow()
}

func (a *MixerApp) hotkeysPageView() {
	a.pageTitle("快捷键与托盘滚轮", "点击快捷键录制框直接按下组合键，支持前台游戏内一键调音", nil)

	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 22, 22, 22), s.Gap(14)).Children(func() {
			a.card(func() {
				a.sectionTitle("常规与托盘滚轮")
				a.switchRow("关闭窗口时最小化到系统托盘", "关闭主窗口后保持后台混音、热键与自动化规则运行", a.MinimizeToTray, "最小化到托盘", func() {
					a.saveSettingsFromSignals()
				})
				a.switchRow("开机自启动（以 --tray 后台静默启动）", "随 Windows 登录后自动驻留右下角托盘", a.AutoStart, "开机自启动", func() {
					enabled := a.AutoStart.Peek()
					if err := config.SetAutoStart(enabled); err != nil {
						a.ErrorMsg.Set(err.Error())
					} else if enabled {
						a.StatusMsg.Set("已启用开机自启 (--tray)")
					} else {
						a.StatusMsg.Set("已关闭开机自启")
					}
				})
				a.switchRow("鼠标悬停托盘图标时滚轮调节主音量", "在任务栏 GoTrumpet 图标上滚动鼠标滚轮即可调节默认输出音量", a.EnableTrayWheel, "托盘滚轮调音", func() {
					a.saveSettingsFromSignals()
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text("滚轮单格步进").Style(s.Width(120), s.FontSize(12.5))
					sl := fluentStepSlider(a, a.WheelStep, 1, 10, "滚轮步进")
					sl.OnChange(func() {
						a.saveSettingsFromSignals()
					})
					ui.Text(func() string {
						return fmt.Sprintf("%d%%", int(a.WheelStep.Get()+0.5))
					}).Style(s.Width(38), s.TextAlign(s.End), s.FontSize(12.5), s.FontWeight(s.Semibold))
				})
			})

			a.card(func() {
				a.sectionTitle("全局快捷键")
				a.switchRow("启用全局快捷键", "关闭后将临时注销全部热键（不影响命令行控制）", a.EnableHotkeys, "启用全局快捷键", func() {
					a.saveSettingsFromSignals()
					a.registerHotkeys()
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text("前台调音步进").Style(s.Width(120), s.FontSize(12.5))
					sl := fluentStepSlider(a, a.HotkeyStep, 1, 20, "快捷键步进")
					sl.OnChange(func() {
						a.saveSettingsFromSignals()
					})
					ui.Text(func() string {
						return fmt.Sprintf("%d%%", int(a.HotkeyStep.Get()+0.5))
					}).Style(s.Width(38), s.TextAlign(s.End), s.FontSize(12.5), s.FontWeight(s.Semibold))
				})

				hkRow := func(label string, sig *ui.Signal[string]) {
					ui.Row().Style(s.Width(s.Fill), s.Padding(2, 0), s.Align(s.Center), s.Gap(12)).Children(func() {
						ui.Text(label).Style(s.Grow(1), s.FontSize(13))
						hotkeyRecorder(a, sig)
					})
				}
				hkRow("弹出 / 收起混音浮窗", a.HkToggleFlyout)
				hkRow("静音 / 恢复默认设备", a.HkMuteDefault)
				hkRow("切换下一个输出设备", a.HkNextDevice)
				hkRow("调高当前前台应用音量", a.HkFgVolUp)
				hkRow("调低当前前台应用音量", a.HkFgVolDown)
				hkRow("静音当前前台应用", a.HkFgMute)
			})
		})
	})
}

func (a *MixerApp) appearanceCliPageView() {
	a.pageTitle("外观、OSD 与命令行", "配置 Win11 Fluent 主题、右上角/右下角音量悬浮提示以及 Quicker IPC 集成", nil)

	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 22, 22, 22), s.Gap(14)).Children(func() {
			a.card(func() {
				a.sectionTitle("外观与窗口设置")
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text("界面主题").Style(s.FontSize(13), s.FontWeight(s.Medium))
						mutedText(a, "支持跟随 Windows 11 系统深浅色自动切换").Style(s.FontSize(11))
					})
					ui.Select(a.ThemeName, []string{"跟随系统", "深色", "浅色"}).
						Style(s.Width(150), s.Padding(4, 10), s.FontSize(12.5)).
						OnChange(func() {
							a.saveSettingsFromSignals()
						})
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text("窗口透明度").Style(s.Width(110), s.FontSize(13), s.FontWeight(s.Medium))
					sl := fluentStepSlider(a, a.AlphaPct, 70, 100, "窗口透明度")
					sl.OnChange(func() {
						a.saveSettingsFromSignals()
					})
					ui.Text(func() string {
						return fmt.Sprintf("%d%%", int(a.AlphaPct.Get()+0.5))
					}).Style(s.Width(40), s.TextAlign(s.End), s.FontSize(12.5), s.FontWeight(s.Semibold))
				})

				a.switchRow("调节音量时显示悬浮 OSD 提示", "在使用托盘滚轮或全局热键调音时，于屏幕右下角显示轻量化音量条", a.OsdEnabled, "启用 OSD 悬浮提示", func() {
					a.saveSettingsFromSignals()
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Spacer()
					ui.Button("预览 OSD 效果").Style(s.Padding(5, 12), s.FontSize(12), s.Radius(6)).OnClick(func() {
						a.ShowOSD("扬声器 (预览)", 68, false)
					})
				})
			})

			a.card(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(iconTerminal).Style(s.Dynamic(func() s.Attr {
						return s.Of(s.Width(16), s.Height(16), s.TextColor(a.pal().Accent), s.NoShrink(true))
					}))
					a.sectionTitle("命令行 / Quicker 自动化指令")
					ui.Spacer()
					iconButton(a, iconCopy, "复制全部命令示例", nil, nil, func() {
						mygo.Clipboard.WriteText(cliExamplesText)
						a.StatusMsg.Set("已复制 CLI 命令示例到剪贴板")
					})
				})

				ui.Text(cliExamplesText).Style(s.Dynamic(func() s.Attr {
					p := a.pal()
					return s.Of(
						s.Width(s.Fill),
						s.Padding(12),
						s.Radius(6),
						s.Background(p.SurfaceAlt),
						s.BorderWidth(1),
						s.BorderColor(p.Border),
						s.FontSize(12),
					)
				}))

				mutedText(a, "当 GoTrumpet 已在后台托盘运行时，通过命令行调用会自动经由本地 Named Pipe 秒级生效并同步刷新界面。")
			})
		})
	})
}

const cliExamplesText = `GoTrumpet.exe list
GoTrumpet.exe volume chrome 40
GoTrumpet.exe volume foreground -10
GoTrumpet.exe toggle-mute master
GoTrumpet.exe next-device
GoTrumpet.exe route discord "耳机"
GoTrumpet.exe lock game.exe 35
GoTrumpet.exe flyout`
