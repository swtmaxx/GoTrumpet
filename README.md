# GoTrumpet

**English** | [简体中文](./README.zh-CN.md)

[![CI](https://github.com/swtmaxx/GoTrumpet/actions/workflows/build.yml/badge.svg)](https://github.com/swtmaxx/GoTrumpet/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/swtmaxx/GoTrumpet)](https://github.com/swtmaxx/GoTrumpet/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)

A lightweight, pure-Go (`CGO_ENABLED=0`) Windows volume mixer and audio automation utility built with [MyGo](https://github.com/egoist/mygo) and native Windows Core Audio COM (`IAudioEndpointVolume`, `IAudioSessionManager2`, `IAudioMeterInformation`, `IPolicyConfig`).

Inspired by **EarTrumpet**, **BetterTrumpet**, and **Volumey** — ships as a standalone ~12 MB executable with no Electron or .NET runtime required.

---

## Screenshots

<table>
  <tr>
    <td align="center"><b>Tray Flyout (Dark)</b></td>
    <td align="center"><b>Tray Flyout (Light)</b></td>
  </tr>
  <tr>
    <td align="center"><img src="./docs/screenshots/flyout_dark.png" width="328" alt="GoTrumpet Tray Flyout (Dark)"/></td>
    <td align="center"><img src="./docs/screenshots/flyout_light.png" width="328" alt="GoTrumpet Tray Flyout (Light)"/></td>
  </tr>
</table>

<p align="center">
  <img src="./docs/screenshots/main_mixer_dark.png" width="760" alt="Audio Mixer Window"/><br/>
  <sub>Win11 Fluent sidebar mixer with live green audio peak meters, volume locking, and per-app output routing</sub>
</p>

<p align="center">
  <img src="./docs/screenshots/main_hotkeys_dark.png" width="760" alt="Hotkey & Tray Wheel Settings"/><br/>
  <sub>Tray wheel stepping and click-to-record global hotkeys</sub>
</p>

---

## Features

- **Volumey-Style Win11 Fluent UI**
  - **Auto-sizing Tray Flyout**: Uses `FitContent` to shrink or expand dynamically with active audio sessions, featuring live green audio peak meters inside every slider track, default output device switcher, per-app mute/lock, and per-app output device routing.
  - **Adaptive Tray Icon**: Crisp hollow Fluent speaker icon (`mute`, `low`, `mid`, `high`) that automatically tints dark or white to match the Windows taskbar theme.
  - **Sidebar Navigation Window**: Clean Fluent settings & mixer window for managing all output devices, active/inactive sessions, automation rules, global hotkeys, and appearance.
- **Per-App Audio Automation Rules**
  - **Launch Volume**: Set an initial volume the first time an app's audio session appears.
  - **Volume Lock**: Prevent games or media players from resetting their own volume.
  - **Always Mute**: Automatically mute noisy apps on sight.
  - **Preferred Output Device**: Route specific apps (e.g. Discord, Chrome, games) to a dedicated audio endpoint automatically.
- **Tray Wheel, Global Hotkeys & Corner OSD**
  - Scroll the mouse wheel directly over the tray icon or any slider to adjust volume.
  - Click-to-record global hotkey widget supporting flyout toggle, master mute, next output device, and foreground app volume/mute control.
  - Non-focusable bottom-right Fluent OSD pill when adjusting volume via wheel or hotkeys.
- **CLI & Local IPC Automation**
  - Automatable from scripts or **Quicker**; when GoTrumpet is running in the tray, CLI invocations forward commands over local TCP IPC and update the UI in real time.

---

## Installation

Download the latest release from [GitHub Releases](https://github.com/swtmaxx/GoTrumpet/releases/latest):

- `gotrumpet-setup-<version>-amd64.exe` — Windows installer (NSIS)
- `GoTrumpet.exe` — Portable single-file executable

Launch flags:
- `--tray` — Start minimized in the system tray

---

## CLI Usage

```bash
GoTrumpet.exe list                       # List devices and active app sessions
GoTrumpet.exe volume master 50           # Set default device volume to 50%
GoTrumpet.exe volume chrome 40           # Set Chrome volume to 40%
GoTrumpet.exe volume foreground -10      # Decrease foreground app volume by 10%
GoTrumpet.exe mute chrome                # Mute Chrome
GoTrumpet.exe unmute chrome              # Unmute Chrome
GoTrumpet.exe toggle-mute master         # Toggle default device mute
GoTrumpet.exe set-default "Speakers"     # Switch default output device
GoTrumpet.exe next-device                # Cycle to next output device
GoTrumpet.exe route discord "Headphones" # Route Discord to Headphones
GoTrumpet.exe lock game.exe 35           # Lock game.exe volume at 35%
GoTrumpet.exe unlock game.exe            # Unlock game.exe volume
GoTrumpet.exe flyout                     # Toggle tray mixer flyout
```

---

## Build from Source

Cross-compilation from Linux (or native build on Windows) with Go 1.24+:

```bash
go test -race -count=1 ./...
GOOS=windows GOARCH=amd64 go vet ./...
go tool mygo build -platform windows/amd64
```

Outputs are generated in `build/windows-amd64/` (`GoTrumpet.exe` and `gotrumpet-setup-*-amd64.exe`; NSIS `makensis` is required for the installer).

---

## License

[MIT](./LICENSE)
