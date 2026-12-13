package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ThemeColors defines Win11 / WPF-UI (Volumey-inspired) Fluent semantic colors.
type ThemeColors struct {
	IsDark         bool
	Bg             s.Color
	TitleBg        s.Color
	SidebarBg      s.Color
	Surface        s.Color
	SurfaceAlt     s.Color
	SurfaceHover   s.Color
	SurfacePressed s.Color
	Border         s.Color
	BorderStrong   s.Color
	Text           s.Color
	Muted          s.Color
	Accent         s.Color
	AccentHover    s.Color
	AccentText     s.Color
	AccentSoft     s.Color
	AccentBorder   s.Color
	Peak           s.Color
	Danger         s.Color
	DangerSoft     s.Color
	TrackBg        s.Color
	TrackMuted     s.Color
	ThumbFill      s.Color
	ThumbBorder    s.Color
}

var darkFluent = ThemeColors{
	IsDark:         true,
	Bg:             s.RGB(0x1C, 0x1C, 0x1C),
	TitleBg:        s.RGB(0x20, 0x20, 0x20),
	SidebarBg:      s.RGB(0x20, 0x20, 0x20),
	Surface:        s.RGB(0x2B, 0x2B, 0x2B),
	SurfaceAlt:     s.RGB(0x34, 0x34, 0x34),
	SurfaceHover:   s.RGB(0x3E, 0x3E, 0x3E),
	SurfacePressed: s.RGB(0x2F, 0x2F, 0x2F),
	Border:         s.RGBA(0xFF, 0xFF, 0xFF, 0.08),
	BorderStrong:   s.RGBA(0xFF, 0xFF, 0xFF, 0.16),
	Text:           s.RGB(0xF5, 0xF5, 0xF5),
	Muted:          s.RGB(0x9E, 0x9E, 0x9E),
	Accent:         s.RGB(0x60, 0xCD, 0xFF),
	AccentHover:    s.RGB(0x7A, 0xD6, 0xFF),
	AccentText:     s.RGB(0x00, 0x26, 0x3A),
	AccentSoft:     s.RGBA(0x60, 0xCD, 0xFF, 0.16),
	AccentBorder:   s.RGBA(0x60, 0xCD, 0xFF, 0.42),
	Peak:           s.RGB(0x4A, 0xDE, 0x80),
	Danger:         s.RGB(0xFF, 0x6B, 0x6B),
	DangerSoft:     s.RGBA(0xFF, 0x6B, 0x6B, 0.14),
	TrackBg:        s.RGBA(0xFF, 0xFF, 0xFF, 0.16),
	TrackMuted:     s.RGBA(0xFF, 0xFF, 0xFF, 0.32),
	ThumbFill:      s.RGB(0x3A, 0x3A, 0x3A),
	ThumbBorder:    s.RGBA(0xFF, 0xFF, 0xFF, 0.24),
}

var lightFluent = ThemeColors{
	IsDark:         false,
	Bg:             s.RGB(0xF3, 0xF3, 0xF3),
	TitleBg:        s.RGB(0xEE, 0xEE, 0xEE),
	SidebarBg:      s.RGB(0xF3, 0xF3, 0xF3),
	Surface:        s.RGB(0xFF, 0xFF, 0xFF),
	SurfaceAlt:     s.RGB(0xF0, 0xF2, 0xF5),
	SurfaceHover:   s.RGB(0xE6, 0xE8, 0xEC),
	SurfacePressed: s.RGB(0xDC, 0xDF, 0xE4),
	Border:         s.RGBA(0x00, 0x00, 0x00, 0.08),
	BorderStrong:   s.RGBA(0x00, 0x00, 0x00, 0.16),
	Text:           s.RGB(0x18, 0x18, 0x1B),
	Muted:          s.RGB(0x60, 0x64, 0x6C),
	Accent:         s.RGB(0x00, 0x67, 0xC0),
	AccentHover:    s.RGB(0x00, 0x5A, 0xA6),
	AccentText:     s.RGB(0xFF, 0xFF, 0xFF),
	AccentSoft:     s.RGBA(0x00, 0x67, 0xC0, 0.11),
	AccentBorder:   s.RGBA(0x00, 0x67, 0xC0, 0.36),
	Peak:           s.RGB(0x16, 0xA3, 0x4A),
	Danger:         s.RGB(0xC4, 0x2B, 0x1C),
	DangerSoft:     s.RGBA(0xC4, 0x2B, 0x1C, 0.11),
	TrackBg:        s.RGBA(0x00, 0x00, 0x00, 0.14),
	TrackMuted:     s.RGBA(0x00, 0x00, 0x00, 0.30),
	ThumbFill:      s.RGB(0xFF, 0xFF, 0xFF),
	ThumbBorder:    s.RGBA(0x00, 0x00, 0x00, 0.18),
}

// IsDarkTheme resolves whether the selected theme should render dark mode.
func IsDarkTheme(name string) bool {
	switch strings.TrimSpace(name) {
	case "浅色", "简约浅色", "light":
		return false
	case "深色", "深邃黑", "午夜蓝", "dark":
		return true
	default:
		if mygo.Theme != nil {
			return mygo.Theme.IsDark()
		}
		return true
	}
}

// PaletteFor returns the Fluent palette for the selected theme name.
func PaletteFor(name string) ThemeColors {
	if IsDarkTheme(name) {
		return darkFluent
	}
	return lightFluent
}

// SyncMyGoTheme updates MyGo's native light/dark appearance source.
func SyncMyGoTheme(name string) {
	if mygo.Theme == nil {
		return
	}
	switch strings.TrimSpace(name) {
	case "浅色", "简约浅色", "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "深色", "深邃黑", "午夜蓝", "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func buildLightUITheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = lightFluent.Bg
	t.Surface = lightFluent.Surface
	t.SurfaceHover = lightFluent.SurfaceHover
	t.SurfacePressed = lightFluent.SurfacePressed
	t.Border = lightFluent.Border
	t.Text = lightFluent.Text
	t.TextMuted = lightFluent.Muted
	t.Accent = lightFluent.Accent
	t.AccentHover = lightFluent.AccentHover
	t.AccentText = lightFluent.AccentText
	t.Danger = lightFluent.Danger
	t.Radius = 6
	t.TooltipDelay = 300 * time.Millisecond
	return t
}

func buildDarkUITheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = darkFluent.Bg
	t.Surface = darkFluent.Surface
	t.SurfaceHover = darkFluent.SurfaceHover
	t.SurfacePressed = darkFluent.SurfacePressed
	t.Border = darkFluent.Border
	t.Text = darkFluent.Text
	t.TextMuted = darkFluent.Muted
	t.Accent = darkFluent.Accent
	t.AccentHover = darkFluent.AccentHover
	t.AccentText = darkFluent.AccentText
	t.Danger = darkFluent.Danger
	t.Radius = 6
	t.TooltipDelay = 300 * time.Millisecond
	return t
}

// ConfigureContextThemes binds MyGo's built-in widget themes (Select/Switch/TextInput)
// to match GoTrumpet's Fluent dark/light palette dynamically.
func ConfigureContextThemes(a *MixerApp, c *ui.Context) {
	if c == nil {
		return
	}
	light := buildLightUITheme()
	dark := buildDarkUITheme()
	c.SetThemes(light, dark)
	if a == nil {
		return
	}
	ui.Effect(func() {
		name := a.ThemeName.Get()
		_ = a.SysDarkRev.Get()
		if IsDarkTheme(name) {
			c.SetTheme(dark)
		} else {
			c.SetTheme(light)
		}
	})
}
