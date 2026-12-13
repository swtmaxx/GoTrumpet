package app

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"image"
	_ "image/png"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func decodeBitmap(pngData []byte) *ui.Bitmap {
	if len(pngData) == 0 {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(pngData))
	if err != nil {
		return nil
	}
	return ui.NewBitmap(img)
}

func primaryWorkArea() (mygo.Rectangle, bool) {
	d := mygo.Screen.PrimaryDisplay()
	if d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
		return d.WorkArea, true
	}
	if d.Bounds.Width > 0 && d.Bounds.Height > 0 {
		return d.Bounds, true
	}
	return mygo.Rectangle{}, false
}

func speakerIcon(muted bool, vol int) *ui.SVG {
	if muted || vol <= 0 {
		return iconSpeakerMute
	}
	if vol < 40 {
		return iconSpeakerLow
	}
	return iconSpeakerHigh
}

// volumeySlider draws a Win11 Fluent slider with Volumey-style integrated live audio peak meter.
func volumeySlider(a *MixerApp, value *ui.Signal[float64], muted *ui.Signal[bool], peak *ui.Signal[float64], label string) ui.Element {
	sl := ui.SliderBase(value, 0, 100, ui.SliderOptions{Step: 1, LargeStep: 10}).Label(label)
	sl.Style(s.Grow(1), s.Height(24), s.Padding(0, 9), s.Cursor(s.CursorPointer))

	sl.Draw(func(pt *ui.Painter, r ui.Rect) {
		p := PaletteFor(a.ThemeName.Peek())
		pad := float32(9)
		trackW := r.W - 2*pad
		if trackW < 1 {
			trackW = 1
		}

		t := float32(value.Peek() / 100.0)
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		isMuted := muted != nil && muted.Peek()
		pk := float32(0)
		if peak != nil && !isMuted {
			pk = float32(peak.Peek())
			if pk < 0 {
				pk = 0
			} else if pk > 1 {
				pk = 1
			}
		}

		trackH := float32(4)
		trackY := r.Y + (r.H-trackH)/2
		pt.Fill(ui.Rect{X: r.X + pad, Y: trackY, W: trackW, H: trackH}, p.TrackBg, 2)

		fillW := trackW * t
		if fillW > 0 {
			fillColor := p.Accent
			if isMuted {
				fillColor = p.TrackMuted
			} else if pt.Hovered() || pt.Pressed() {
				fillColor = p.AccentHover
			}
			pt.Fill(ui.Rect{X: r.X + pad, Y: trackY, W: fillW, H: trackH}, fillColor, 2)
		}

		// Live peak meter inside the active volume track (Volumey signature visual).
		if pk > 0.01 && fillW > 2 {
			meterW := fillW * pk
			if meterW > fillW {
				meterW = fillW
			}
			pt.Fill(ui.Rect{X: r.X + pad, Y: trackY, W: meterW, H: trackH}, p.Peak, 2)
		}

		cx := r.X + pad + fillW
		cy := r.Y + r.H/2
		outer := ui.Rect{X: cx - 8.5, Y: cy - 8.5, W: 17, H: 17}
		pt.Fill(outer, p.ThumbFill, 8.5)
		pt.Border(outer, p.ThumbBorder, 1, 8.5)

		dotR := float32(4.5)
		if pt.Pressed() {
			dotR = 3.5
		} else if pt.Hovered() {
			dotR = 5.5
		}
		dotColor := p.Accent
		if isMuted {
			dotColor = p.Muted
		} else if pt.Hovered() {
			dotColor = p.AccentHover
		}
		pt.Fill(ui.Rect{X: cx - dotR, Y: cy - dotR, W: dotR * 2, H: dotR * 2}, dotColor, dotR)
	})

	ui.Effect(func() {
		value.Get()
		if muted != nil {
			muted.Get()
		}
		if peak != nil {
			peak.Get()
		}
		a.ThemeName.Get()
		a.SysDarkRev.Get()
		sl.Repaint()
	})
	return sl
}

// fluentStepSlider draws a clean Fluent slider for integer settings values.
func fluentStepSlider(a *MixerApp, value *ui.Signal[float64], lo, hi float64, label string) ui.Element {
	sl := ui.SliderBase(value, lo, hi, ui.SliderOptions{Step: 1, LargeStep: 5}).Label(label)
	sl.Style(s.Grow(1), s.Height(24), s.Padding(0, 9), s.Cursor(s.CursorPointer))

	sl.Draw(func(pt *ui.Painter, r ui.Rect) {
		p := PaletteFor(a.ThemeName.Peek())
		pad := float32(9)
		trackW := r.W - 2*pad
		if trackW < 1 {
			trackW = 1
		}
		span := hi - lo
		t := float32(0)
		if span > 0 {
			t = float32((value.Peek() - lo) / span)
		}
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		trackH := float32(4)
		trackY := r.Y + (r.H-trackH)/2
		pt.Fill(ui.Rect{X: r.X + pad, Y: trackY, W: trackW, H: trackH}, p.TrackBg, 2)

		fillW := trackW * t
		if fillW > 0 {
			col := p.Accent
			if pt.Hovered() || pt.Pressed() {
				col = p.AccentHover
			}
			pt.Fill(ui.Rect{X: r.X + pad, Y: trackY, W: fillW, H: trackH}, col, 2)
		}

		cx := r.X + pad + fillW
		cy := r.Y + r.H/2
		outer := ui.Rect{X: cx - 8.5, Y: cy - 8.5, W: 17, H: 17}
		pt.Fill(outer, p.ThumbFill, 8.5)
		pt.Border(outer, p.ThumbBorder, 1, 8.5)

		dotR := float32(4.5)
		if pt.Pressed() {
			dotR = 3.5
		} else if pt.Hovered() {
			dotR = 5.5
		}
		pt.Fill(ui.Rect{X: cx - dotR, Y: cy - dotR, W: dotR * 2, H: dotR * 2}, p.Accent, dotR)
	})

	ui.Effect(func() {
		value.Get()
		a.ThemeName.Get()
		a.SysDarkRev.Get()
		sl.Repaint()
	})
	return sl
}

func iconButton(a *MixerApp, icon any, tooltip string, active func() bool, danger func() bool, onClick func()) ui.Element {
	return ui.ButtonBase().
		Label(tooltip).
		Tooltip(tooltip).
		Style(s.Dynamic(func() s.Attr {
			p := a.pal()
			isActive := active != nil && active()
			isDanger := danger != nil && danger()
			bg := s.RGBA(0, 0, 0, 0)
			bd := s.RGBA(0, 0, 0, 0)
			fg := p.Text
			hoverBg := p.SurfaceHover
			pressedBg := p.SurfacePressed
			if isDanger {
				bg = p.DangerSoft
				fg = p.Danger
				hoverBg = p.DangerSoft
			} else if isActive {
				bg = p.AccentSoft
				bd = p.AccentBorder
				fg = p.Accent
				hoverBg = p.AccentSoft
			}
			return s.Of(
				s.Width(28),
				s.Height(28),
				s.Radius(6),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(bd),
				s.TextColor(fg),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(hoverBg)),
				s.Pressed(s.Background(pressedBg)),
			)
		})).
		OnClick(onClick).
		Children(func() {
			switch v := icon.(type) {
			case *ui.SVG:
				ui.Icon(v).Style(s.Width(14), s.Height(14))
			case func() *ui.SVG:
				ui.Icon(v).Style(s.Width(14), s.Height(14))
			}
		})
}

var badgePalette = []s.Color{
	s.RGB(0x3B, 0x82, 0xF6),
	s.RGB(0x8B, 0x5C, 0xF6),
	s.RGB(0x10, 0xB9, 0x81),
	s.RGB(0xF5, 0x9E, 0x0B),
	s.RGB(0xEC, 0x48, 0x99),
	s.RGB(0x06, 0xB6, 0xD4),
}

func badgeColorFor(name string) s.Color {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(name)))
	return badgePalette[int(h.Sum32())%len(badgePalette)]
}

func appBadge(a *MixerApp, label string, isSystem bool) ui.Element {
	if isSystem {
		return ui.Box().Style(s.Dynamic(func() s.Attr {
			p := a.pal()
			return s.Of(
				s.Width(28),
				s.Height(28),
				s.Radius(7),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(p.SurfaceAlt),
				s.BorderWidth(1),
				s.BorderColor(p.Border),
				s.TextColor(p.Muted),
			)
		})).Children(func() {
			ui.Icon(iconSliders).Style(s.Width(14), s.Height(14))
		})
	}
	ch := "?"
	for _, r := range strings.TrimSpace(label) {
		ch = strings.ToUpper(string(r))
		break
	}
	col := badgeColorFor(label)
	return ui.Box().Style(s.Of(
		s.Width(28),
		s.Height(28),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.RGBA(col.R, col.G, col.B, 0.22)),
		s.BorderWidth(1),
		s.BorderColor(s.RGBA(col.R, col.G, col.B, 0.45)),
		s.TextColor(col),
	)).Children(func() {
		ui.Text(ch).Style(s.FontSize(12), s.FontWeight(s.Bold))
	})
}

func hotkeyRecorder(a *MixerApp, value *ui.Signal[string]) ui.Element {
	recording := ui.NewSignal(false)
	btn := ui.ButtonBase().Focusable().
		Style(s.Dynamic(func() s.Attr {
			p := a.pal()
			isRec := recording.Get()
			bg := p.SurfaceAlt
			bd := p.Border
			fg := p.Text
			hoverBg := p.SurfaceHover
			if isRec {
				bg = p.AccentSoft
				bd = p.AccentBorder
				fg = p.Accent
				hoverBg = p.AccentSoft
			}
			return s.Of(
				s.MinWidth(156),
				s.Padding(5, 12),
				s.Radius(6),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(bd),
				s.TextColor(fg),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(hoverBg)),
			)
		}))
	btn.OnClick(func() {
		if !recording.Peek() {
			a.PauseHotkeysForRecording()
			recording.Set(true)
		}
		btn.Focus()
	})
	btn.OnFocus(func(focused bool) {
		if !focused && recording.Peek() {
			recording.Set(false)
			a.ResumeHotkeysIfPaused()
		}
	})
	btn.OnKey(func(ev ui.KeyEvent) bool {
		if !recording.Peek() {
			return false
		}
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			recording.Set(false)
			a.ResumeHotkeysIfPaused()
			return true
		}
		if (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && ev.Mods == 0 {
			value.Set("")
			recording.Set(false)
			a.ResumeHotkeysIfPaused()
			a.saveSettingsFromSignals()
			a.registerHotkeys()
			return true
		}
		if ev.Key == ui.KeyUnknown && ev.Code == ui.CodeUnknown {
			return true
		}
		if isModifierCode(ev.Code) && ev.Key == ui.KeyUnknown {
			return true
		}
		if ev.Mods == 0 && !isFunctionKey(ev.Key, ev.Code) {
			a.StatusMsg.Set("请使用组合键（如 Ctrl+Alt+M）或功能键 F1-F12")
			return true
		}
		if combo, ok := formatCapturedKey(ev.Mods, ev.Key, ev.Code); ok {
			value.Set(combo)
			recording.Set(false)
			a.ResumeHotkeysIfPaused()
			a.saveSettingsFromSignals()
			a.registerHotkeys()
			a.StatusMsg.Set("已更新快捷键：" + combo)
		}
		return true
	})
	return btn.Children(func() {
		ui.Text(func() string {
			if recording.Get() {
				return "请按下快捷键..."
			}
			cur := strings.TrimSpace(value.Get())
			if cur == "" {
				return "未设置（点击录制）"
			}
			return cur
		}).Style(s.FontSize(12), s.FontWeight(s.Semibold))
	})
}

func isModifierCode(code ui.KeyCode) bool {
	switch code {
	case ui.CodeControlLeft, ui.CodeControlRight,
		ui.CodeShiftLeft, ui.CodeShiftRight,
		ui.CodeAltLeft, ui.CodeAltRight,
		ui.CodeSuperLeft, ui.CodeSuperRight:
		return true
	}
	return false
}

func isFunctionKey(k ui.Key, code ui.KeyCode) bool {
	if k >= ui.KeyF1 && k <= ui.KeyF12 {
		return true
	}
	return (code >= ui.CodeF1 && code <= ui.CodeF12) || (code >= ui.CodeF13 && code <= ui.CodeF24)
}

func formatCapturedKey(mods ui.Modifiers, k ui.Key, code ui.KeyCode) (string, bool) {
	keyName, ok := keyTokenName(k, code)
	if !ok {
		return "", false
	}
	var parts []string
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if mods&ui.Super != 0 {
		parts = append(parts, "Win")
	}
	parts = append(parts, keyName)
	return strings.Join(parts, "+"), true
}

func keyTokenName(k ui.Key, code ui.KeyCode) (string, bool) {
	switch k {
	case ui.KeyUp:
		return "Up", true
	case ui.KeyDown:
		return "Down", true
	case ui.KeyLeft:
		return "Left", true
	case ui.KeyRight:
		return "Right", true
	case ui.KeySpace:
		return "Space", true
	case ui.KeyEnter:
		return "Enter", true
	case ui.KeyPageUp:
		return "PgUp", true
	case ui.KeyPageDown:
		return "PgDn", true
	case ui.KeyHome:
		return "Home", true
	case ui.KeyEnd:
		return "End", true
	case ui.KeyTab:
		return "Tab", true
	}
	if k >= ui.KeyF1 && k <= ui.KeyF12 {
		return fmt.Sprintf("F%d", int(k-ui.KeyF1)+1), true
	}
	if k >= ui.KeyA && k <= ui.KeyZ {
		return string(rune('A' + int(k-ui.KeyA))), true
	}
	if k >= ui.Key0 && k <= ui.Key9 {
		return string(rune('0' + int(k-ui.Key0))), true
	}
	switch code {
	case ui.CodeInsert:
		return "Insert", true
	case ui.CodeDelete:
		return "Delete", true
	case ui.CodePrintScreen:
		return "PrintScreen", true
	case ui.CodeMinus:
		return "-", true
	case ui.CodeEqual:
		return "=", true
	case ui.CodeBracketLeft:
		return "[", true
	case ui.CodeBracketRight:
		return "]", true
	case ui.CodeBackslash:
		return `\`, true
	case ui.CodeSemicolon:
		return ";", true
	case ui.CodeQuote:
		return "'", true
	case ui.CodeBackquote:
		return "`", true
	case ui.CodeComma:
		return ",", true
	case ui.CodePeriod:
		return ".", true
	case ui.CodeSlash:
		return "/", true
	}
	if code >= ui.CodeF13 && code <= ui.CodeF24 {
		return fmt.Sprintf("F%d", int(code-ui.CodeF13)+13), true
	}
	return "", false
}
