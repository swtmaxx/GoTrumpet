package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"strings"

	"gotrumpet/internal/app"
	"gotrumpet/internal/audio"
	"gotrumpet/internal/cli"
	"gotrumpet/internal/winutil"
)

//go:embed resources/icon.png
var appIconPNG []byte

//go:embed resources/tray_mute.png
var trayMutePNG []byte

//go:embed resources/tray_low.png
var trayLowPNG []byte

//go:embed resources/tray_mid.png
var trayMidPNG []byte

//go:embed resources/tray_high.png
var trayHighPNG []byte

func main() {
	args := os.Args[1:]
	if cli.IsCLICommand(args) {
		winutil.AttachParentConsole()
		if resp, handled := winutil.TrySendIPC(args); handled {
			if !resp.OK {
				fmt.Fprintln(os.Stderr, "错误:", resp.Error)
				os.Exit(1)
			}
			if resp.Output != "" {
				fmt.Println(resp.Output)
			}
			return
		}
		if len(args) > 0 && strings.EqualFold(args[0], "flyout") {
			fmt.Fprintln(os.Stderr, "GoTrumpet 后台托盘实例未运行，请先启动 GoTrumpet.exe --tray")
			os.Exit(1)
		}
		backend, err := audio.NewBackend()
		if err != nil {
			fmt.Fprintln(os.Stderr, "初始化音频引擎失败:", err)
			os.Exit(1)
		}
		defer backend.Close()

		out, err := cli.Execute(args, backend, nil)
		if err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			os.Exit(1)
		}
		if out != "" {
			fmt.Println(out)
		}
		return
	}

	startInTray := false
	for _, a := range args {
		if a == "--tray" || a == "-tray" {
			startInTray = true
		}
	}

	backend, err := audio.NewBackend()
	if err != nil {
		log.Fatal("初始化音频引擎失败:", err)
	}

	icons := app.TrayIcons{
		App:  appIconPNG,
		Mute: trayMutePNG,
		Low:  trayLowPNG,
		Mid:  trayMidPNG,
		High: trayHighPNG,
	}
	mixer := app.NewMixerApp(icons, backend)
	if err := mixer.Run(startInTray); err != nil {
		log.Fatal(err)
	}
}
