# GoTrumpet

A lightweight, pure-Go (`CGO_ENABLED=0`) Windows volume mixer and audio automation tool built with [MyGo](https://github.com/egoist/mygo) and Windows Core Audio COM (`IAudioEndpointVolume`, `IAudioSessionManager2`, `IAudioMeterInformation`, `IPolicyConfig`).

## Features
- **Compact Win11 Fluent Tray Flyout**: Auto-sized (`FitContent`) tray mixer with live green audio peak meters, default output device switcher, per-app mute/lock, and per-app output device routing.
- **Fluent Main Window**: Sidebar navigation for Audio Mixer, App Automation Rules (launch volume, locked volume, always-mute, preferred device), Hotkeys & Tray Wheel, and Appearance / OSD / CLI.
- **Tray Wheel & Global Hotkeys**: Scroll over the tray icon to adjust master volume; click-to-record global hotkeys for flyout toggle, master mute, device switching, and foreground app volume control.
- **Corner OSD Overlay**: Non-focusable bottom-right volume pill on wheel or hotkey adjustments.
- **CLI & Local IPC**: Automatable from scripts or Quicker (`list`, `volume`, `mute`, `unmute`, `toggle-mute`, `set-default`, `next-device`, `route`, `lock`, `unlock`, `flyout`), forwarding live commands over local TCP IPC when running in the tray.

## Build (Windows amd64)

```bash
go test -race -count=1 ./...
GOOS=windows GOARCH=amd64 go vet ./...
go tool mygo build -platform windows/amd64
```
