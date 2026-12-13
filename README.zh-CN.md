# GoTrumpet

[English](./README.md) | **简体中文**

[![CI](https://github.com/swtmaxx/GoTrumpet/actions/workflows/build.yml/badge.svg)](https://github.com/swtmaxx/GoTrumpet/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/swtmaxx/GoTrumpet)](https://github.com/swtmaxx/GoTrumpet/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)

基于纯 Go（`CGO_ENABLED=0`）+ [MyGo](https://github.com/egoist/mygo) 实现的轻量级 Windows 音量合成器与音频自动化工具，直接调用 Windows Core Audio 原生 COM 接口（`IAudioEndpointVolume`、`IAudioSessionManager2`、`IAudioMeterInformation`、`IPolicyConfig`）。

参考 **EarTrumpet**、**BetterTrumpet** 与 **Volumey** 的交互体验，无需 Electron 或 .NET 运行时，打包为约 12 MB 单文件可执行程序。

---

## 界面预览

<table>
  <tr>
    <td align="center"><b>托盘混音浮窗（深色）</b></td>
    <td align="center"><b>托盘混音浮窗（浅色）</b></td>
  </tr>
  <tr>
    <td align="center"><img src="./docs/screenshots/flyout_dark.png" width="328" alt="GoTrumpet 托盘混音浮窗（深色）"/></td>
    <td align="center"><img src="./docs/screenshots/flyout_light.png" width="328" alt="GoTrumpet 托盘混音浮窗（浅色）"/></td>
  </tr>
</table>

<p align="center">
  <img src="./docs/screenshots/main_mixer_dark.png" width="760" alt="音频混音器主界面"/><br/>
  <sub>Fluent 侧边栏音频混音器（滑块内嵌实时电平峰值条、应用音量锁定与输出设备路由）</sub>
</p>

<p align="center">
  <img src="./docs/screenshots/main_hotkeys_dark.png" width="760" alt="快捷键与托盘滚轮设置"/><br/>
  <sub>托盘滚轮步进与点击录制全局快捷键</sub>
</p>

---

## 核心特性

- **Volumey 风格 Win11 Fluent 界面**
  - **自适应高度托盘浮窗**：基于 `FitContent` 根据当前发声应用数量自动贴合高度，滑块轨道内嵌实时绿色音频电平峰值条，支持快速切换默认输出设备、单应用静音/锁定与输出设备路由。
  - **深浅色任务栏自适应托盘图标**：细线条空心 Fluent 喇叭图标（静音 / 低 / 中 / 高音量），自动识别 Windows 任务栏深浅色并切换炭黑或纯白渲染。
  - **Fluent 侧边栏主窗口**：包含「音频混音器」「应用规则」「热键与滚轮」「外观与 CLI」四个页面。
- **应用级音频自动化规则**
  - **启动初始音量**：程序首次出现音频会话时自动设定初始音量。
  - **音量锁定**：防止游戏、浏览器或播放器自行重置音量。
  - **始终静音**：检测到指定应用发声时自动强制静音。
  - **专属输出设备**：自动将指定应用（如 Discord、Chrome、游戏）路由到固定输出设备。
- **托盘滚轮、全局热键与 OSD 悬浮提示**
  - 鼠标悬停托盘图标或在任意滑块上滚动滚轮即可步进调节音量。
  - 支持点击录制的全局快捷键控件，支持弹出浮窗、静音主设备、切换下一输出设备，以及直接调节/静音当前前台窗口应用音量。
  - 使用滚轮或快捷键调音时，右下角弹出非抢占焦点的轻量化 Fluent OSD 音量条。
- **命令行与本地 IPC 联动**
  - 支持脚本或 **Quicker** 一键调用；后台托盘运行时自动经由本地 IPC 毫秒级同步并刷新界面。

---

## 安装与使用

前往 [GitHub Releases](https://github.com/swtmaxx/GoTrumpet/releases/latest) 下载最新版本：

- `gotrumpet-setup-<version>-amd64.exe`：Windows 安装包（NSIS）
- `GoTrumpet.exe`：绿色便携单文件版

常用启动参数：
- `--tray`：启动后静默驻留系统托盘（开机自启默认使用此参数）

---

## 命令行 / Quicker 指令参考

```bash
GoTrumpet.exe list                  # 列出全部输出设备与当前应用会话
GoTrumpet.exe volume master 50      # 将默认输出设备音量设为 50%
GoTrumpet.exe volume chrome 40      # 将 Chrome 音量设为 40%
GoTrumpet.exe volume foreground -10 # 将当前前台应用音量降低 10%
GoTrumpet.exe mute chrome           # 静音 Chrome
GoTrumpet.exe unmute chrome         # 取消静音 Chrome
GoTrumpet.exe toggle-mute master    # 切换默认输出设备静音状态
GoTrumpet.exe set-default "扬声器"  # 切换默认输出设备
GoTrumpet.exe next-device           # 切换到下一个输出设备
GoTrumpet.exe route discord "耳机"  # 将 Discord 输出路由到指定设备
GoTrumpet.exe lock game.exe 35      # 锁定 game.exe 音量为 35%
GoTrumpet.exe unlock game.exe       # 解锁 game.exe 音量
GoTrumpet.exe flyout                # 弹出 / 收起托盘混音浮窗
```

---

## 本地编译与打包

需要 Go 1.24+（生成 NSIS 安装包需安装 `nsis`）：

```bash
go test -race -count=1 ./...
GOOS=windows GOARCH=amd64 go vet ./...
go tool mygo build -platform windows/amd64
```

构建产物输出至 `build/windows-amd64/`。

---

## 开源协议

[MIT](./LICENSE)
