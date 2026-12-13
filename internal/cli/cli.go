package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"gotrumpet/internal/audio"
	"gotrumpet/internal/config"
)

// IsCLICommand reports whether argv invokes a CLI subcommand rather than GUI mode.
func IsCLICommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	for _, a := range args {
		switch a {
		case "--tray", "-tray":
			return false
		case "-h", "--help", "help":
			return true
		}
	}
	switch strings.ToLower(args[0]) {
	case "list", "status", "volume", "vol", "mute", "unmute", "toggle-mute",
		"set-default", "next-device", "route", "lock", "unlock", "rules", "flyout":
		return true
	}
	return false
}

// HelpText returns CLI usage instructions.
func HelpText() string {
	return `GoTrumpet — 轻量纯 Go Windows 音量合成器

用法:
  GoTrumpet.exe [--tray]                    启动托盘常驻面板 (--tray 不弹出主窗口)
  GoTrumpet.exe list [--json]               列出所有输出设备与当前应用音频会话
  GoTrumpet.exe volume <目标> <值|+N|-N>    设置音量 (如 volume master 40, volume chrome -10, volume foreground +5)
  GoTrumpet.exe mute <目标>                 静音 (目标支持 master/default/foreground/应用名/PID)
  GoTrumpet.exe unmute <目标>               取消静音
  GoTrumpet.exe toggle-mute <目标>          切换静音状态
  GoTrumpet.exe set-default <设备关键词>    切换系统默认输出设备
  GoTrumpet.exe next-device                 轮换切换到下一个输出设备
  GoTrumpet.exe route <应用> <设备|default> 将指定应用路由到指定输出设备 (default 恢复默认)
  GoTrumpet.exe lock <应用> <0-100>         添加或更新音量锁定规则
  GoTrumpet.exe unlock <应用>               取消该应用的音量锁定规则
  GoTrumpet.exe rules                       查看已保存的应用规则
  GoTrumpet.exe flyout                      唤醒托盘混音浮窗 (仅后台运行时有效)
`
}

// Execute runs a CLI subcommand using the provided audio backend and config hooks.
// reloadCfg is optional and called whenever config rules are modified.
func Execute(args []string, backend audio.Backend, reloadCfg func(config.Config)) (string, error) {
	if len(args) == 0 {
		return HelpText(), nil
	}
	cmd := strings.ToLower(args[0])
	rest := args[1:]

	switch cmd {
	case "-h", "--help", "help":
		return HelpText(), nil

	case "list", "status":
		asJSON := len(rest) > 0 && (rest[0] == "--json" || rest[0] == "-json")
		snap, err := backend.Snapshot()
		if err != nil {
			return "", err
		}
		if asJSON {
			b, err := json.MarshalIndent(snap, "", "  ")
			return string(b), err
		}
		return formatSnapshot(snap), nil

	case "volume", "vol":
		if len(rest) < 2 {
			return "", fmt.Errorf("用法: volume <master|foreground|应用名> <0-100|+N|-N>")
		}
		return handleVolume(backend, rest[0], rest[1])

	case "mute":
		if len(rest) < 1 {
			return "", fmt.Errorf("用法: mute <master|foreground|应用名>")
		}
		return handleMute(backend, rest[0], func(bool) bool { return true })

	case "unmute":
		if len(rest) < 1 {
			return "", fmt.Errorf("用法: unmute <master|foreground|应用名>")
		}
		return handleMute(backend, rest[0], func(bool) bool { return false })

	case "toggle-mute":
		target := "master"
		if len(rest) >= 1 {
			target = rest[0]
		}
		return handleMute(backend, target, func(cur bool) bool { return !cur })

	case "set-default":
		if len(rest) < 1 {
			return "", fmt.Errorf("用法: set-default <设备名称或ID>")
		}
		query := strings.Join(rest, " ")
		snap, err := backend.Snapshot()
		if err != nil {
			return "", err
		}
		dev, ok := findDevice(snap.Devices, query)
		if !ok {
			return "", fmt.Errorf("未找到匹配输出设备: %s", query)
		}
		if err := backend.SetDefaultDevice(dev.ID); err != nil {
			return "", err
		}
		return fmt.Sprintf("已将默认输出设备切换为: %s", dev.Name), nil

	case "next-device":
		snap, err := backend.Snapshot()
		if err != nil {
			return "", err
		}
		next, ok := audio.NextDevice(snap.Devices, snap.DefaultDeviceID)
		if !ok {
			return "", fmt.Errorf("未检测到可用输出设备")
		}
		if err := backend.SetDefaultDevice(next.ID); err != nil {
			return "", err
		}
		return fmt.Sprintf("已切换输出设备: %s", next.Name), nil

	case "route":
		if len(rest) < 2 {
			return "", fmt.Errorf("用法: route <应用名|PID> <设备关键词|default>")
		}
		appQuery := rest[0]
		devQuery := strings.Join(rest[1:], " ")
		snap, err := backend.Snapshot()
		if err != nil {
			return "", err
		}
		matches := matchSessions(snap, appQuery)
		if len(matches) == 0 {
			return "", fmt.Errorf("未找到匹配应用会话: %s", appQuery)
		}
		var targetID, targetName string
		if strings.EqualFold(devQuery, "default") || strings.EqualFold(devQuery, "reset") {
			targetID = ""
			targetName = "系统默认"
		} else {
			dev, ok := findDevice(snap.Devices, devQuery)
			if !ok {
				return "", fmt.Errorf("未找到匹配输出设备: %s", devQuery)
			}
			targetID = dev.ID
			targetName = dev.Name
		}
		seenPID := make(map[uint32]bool)
		var routed []string
		for _, s := range matches {
			if s.PID == 0 || seenPID[s.PID] {
				continue
			}
			seenPID[s.PID] = true
			if err := backend.SetAppDevice(s.PID, targetID); err != nil {
				return "", err
			}
			routed = append(routed, fmt.Sprintf("%s(PID:%d)", s.Label(), s.PID))
		}
		if len(routed) == 0 {
			return "", fmt.Errorf("匹配到的会话无有效进程 PID")
		}
		return fmt.Sprintf("已将 %s 输出路由至: %s", strings.Join(routed, ", "), targetName), nil

	case "lock":
		if len(rest) < 2 {
			return "", fmt.Errorf("用法: lock <应用名> <0-100>")
		}
		appKey := config.NormalizeKey(rest[0])
		vol, err := audio.ParseVolumeExpr(rest[1], 50)
		if err != nil {
			return "", err
		}
		cfg := config.Load()
		rule, _, ok := cfg.FindRule(appKey)
		if !ok {
			rule = config.AppRule{
				AppKey:       appKey,
				LaunchVolume: -1,
			}
		}
		rule.Locked = true
		rule.LockVolume = vol
		cfg.UpsertRule(rule)
		if err := config.Save(cfg); err != nil {
			return "", err
		}
		if reloadCfg != nil {
			reloadCfg(cfg)
		}
		// Apply immediately if session is active.
		if snap, err := backend.Snapshot(); err == nil {
			for _, s := range matchSessions(snap, appKey) {
				_ = backend.SetSessionVolume(s.Key, vol)
			}
		}
		return fmt.Sprintf("已锁定 %s 音量为 %d%%", rule.AppKey, vol), nil

	case "unlock":
		if len(rest) < 1 {
			return "", fmt.Errorf("用法: unlock <应用名>")
		}
		appKey := config.NormalizeKey(rest[0])
		cfg := config.Load()
		rule, _, ok := cfg.FindRule(appKey)
		if !ok {
			return "", fmt.Errorf("未找到规则: %s", appKey)
		}
		rule.Locked = false
		if rule.LaunchVolume < 0 && !rule.AlwaysMute && rule.PreferredDeviceID == "" {
			cfg.DeleteRule(appKey)
		} else {
			cfg.UpsertRule(rule)
		}
		if err := config.Save(cfg); err != nil {
			return "", err
		}
		if reloadCfg != nil {
			reloadCfg(cfg)
		}
		return fmt.Sprintf("已解除 %s 的音量锁定", appKey), nil

	case "rules":
		cfg := config.Load()
		if len(cfg.Rules) == 0 {
			return "当前没有保存任何应用音量规则。", nil
		}
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("已配置规则 (%d 条):\n", len(cfg.Rules)))
		for _, r := range cfg.Rules {
			dev := r.PreferredDeviceName
			if dev == "" {
				dev = "默认"
			}
			sb.WriteString(fmt.Sprintf("  - %-20s | 锁定=%v(%d%%) | 启动音量=%d%% | 始终静音=%v | 输出=%s\n",
				r.AppKey, r.Locked, r.LockVolume, r.LaunchVolume, r.AlwaysMute, dev))
		}
		return strings.TrimRight(sb.String(), "\n"), nil

	default:
		return "", fmt.Errorf("未知子命令 %q，请运行 --help 查看用法", cmd)
	}
}

func handleVolume(backend audio.Backend, target, expr string) (string, error) {
	snap, err := backend.Snapshot()
	if err != nil {
		return "", err
	}
	if isMasterTarget(target) {
		dev, ok := findDefaultDevice(snap)
		if !ok {
			return "", fmt.Errorf("未找到默认输出设备")
		}
		nextVol, err := audio.ParseVolumeExpr(expr, dev.Volume)
		if err != nil {
			return "", err
		}
		if err := backend.SetDeviceVolume(dev.ID, nextVol); err != nil {
			return "", err
		}
		return fmt.Sprintf("主音量 (%s): %d%%", dev.Name, nextVol), nil
	}

	if dev, ok := findDeviceExact(snap.Devices, target); ok {
		nextVol, err := audio.ParseVolumeExpr(expr, dev.Volume)
		if err != nil {
			return "", err
		}
		if err := backend.SetDeviceVolume(dev.ID, nextVol); err != nil {
			return "", err
		}
		return fmt.Sprintf("设备音量 (%s): %d%%", dev.Name, nextVol), nil
	}

	sessions := resolveTargetSessions(backend, snap, target)
	if len(sessions) == 0 {
		return "", fmt.Errorf("未找到匹配应用或设备: %s", target)
	}
	var lines []string
	for _, s := range sessions {
		nextVol, err := audio.ParseVolumeExpr(expr, s.Volume)
		if err != nil {
			return "", err
		}
		if err := backend.SetSessionVolume(s.Key, nextVol); err != nil {
			return "", err
		}
		lines = append(lines, fmt.Sprintf("%s: %d%%", s.Label(), nextVol))
	}
	return strings.Join(lines, "\n"), nil
}

func handleMute(backend audio.Backend, target string, nextState func(bool) bool) (string, error) {
	snap, err := backend.Snapshot()
	if err != nil {
		return "", err
	}
	if isMasterTarget(target) {
		dev, ok := findDefaultDevice(snap)
		if !ok {
			return "", fmt.Errorf("未找到默认输出设备")
		}
		muted := nextState(dev.Muted)
		if err := backend.SetDeviceMute(dev.ID, muted); err != nil {
			return "", err
		}
		return fmt.Sprintf("主设备 %s: %s", dev.Name, muteWord(muted)), nil
	}
	sessions := resolveTargetSessions(backend, snap, target)
	if len(sessions) == 0 {
		return "", fmt.Errorf("未找到匹配应用: %s", target)
	}
	var lines []string
	for _, s := range sessions {
		muted := nextState(s.Muted)
		if err := backend.SetSessionMute(s.Key, muted); err != nil {
			return "", err
		}
		lines = append(lines, fmt.Sprintf("%s: %s", s.Label(), muteWord(muted)))
	}
	return strings.Join(lines, "\n"), nil
}

func resolveTargetSessions(backend audio.Backend, snap audio.Snapshot, target string) []audio.Session {
	if strings.EqualFold(target, "foreground") || strings.EqualFold(target, "fg") {
		pid := backend.GetForegroundAppPID()
		if pid == 0 {
			return nil
		}
		var out []audio.Session
		for _, s := range snap.Sessions {
			if s.PID == pid {
				out = append(out, s)
			}
		}
		return out
	}
	return matchSessions(snap, target)
}

func matchSessions(snap audio.Snapshot, query string) []audio.Session {
	var out []audio.Session
	for _, s := range snap.Sessions {
		if audio.MatchSession(s, query) {
			out = append(out, s)
		}
	}
	return out
}

func findDefaultDevice(snap audio.Snapshot) (audio.Device, bool) {
	for _, d := range snap.Devices {
		if d.ID == snap.DefaultDeviceID || d.IsDefault {
			return d, true
		}
	}
	if len(snap.Devices) > 0 {
		return snap.Devices[0], true
	}
	return audio.Device{}, false
}

func findDevice(devices []audio.Device, query string) (audio.Device, bool) {
	for _, d := range devices {
		if strings.EqualFold(d.ID, query) || strings.EqualFold(d.Name, query) {
			return d, true
		}
	}
	for _, d := range devices {
		if audio.MatchDevice(d, query) {
			return d, true
		}
	}
	return audio.Device{}, false
}

func findDeviceExact(devices []audio.Device, query string) (audio.Device, bool) {
	for _, d := range devices {
		if strings.EqualFold(d.ID, query) || strings.EqualFold(d.Name, query) {
			return d, true
		}
	}
	return audio.Device{}, false
}

func isMasterTarget(target string) bool {
	t := strings.ToLower(strings.TrimSpace(target))
	return t == "" || t == "master" || t == "default" || t == "main"
}

func muteWord(muted bool) string {
	if muted {
		return "已静音"
	}
	return "已取消静音"
}

func formatSnapshot(snap audio.Snapshot) string {
	var sb strings.Builder
	sb.WriteString("=== 输出设备 ===\n")
	for _, d := range snap.Devices {
		mark := " "
		if d.IsDefault {
			mark = "*"
		}
		muteTag := ""
		if d.Muted {
			muteTag = " [静音]"
		}
		sb.WriteString(fmt.Sprintf(" %s %3d%%%s  %s\n", mark, d.Volume, muteTag, d.Name))
	}
	sb.WriteString("\n=== 应用会话 ===\n")
	devNames := make(map[string]string, len(snap.Devices))
	for _, d := range snap.Devices {
		devNames[d.ID] = d.Name
	}
	for _, s := range snap.Sessions {
		state := "待机"
		if s.Active {
			state = "播放"
		}
		muteTag := ""
		if s.Muted {
			muteTag = " [静音]"
		}
		sb.WriteString(fmt.Sprintf("  [%s] %3d%%%s  %-22s  pid=%-6d  (%s)\n",
			state, s.Volume, muteTag, s.Label(), s.PID, devNames[s.DeviceID]))
	}
	return strings.TrimRight(sb.String(), "\n")
}
