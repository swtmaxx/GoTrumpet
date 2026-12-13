//go:build windows

package winutil

import (
	"os"

	"golang.org/x/sys/windows"
)

const attachParentProcess = ^uint32(0) // (DWORD)-1

var procAttachConsole = modKernel32.NewProc("AttachConsole")

// AttachParentConsole attaches to the parent cmd/PowerShell console so CLI
// subcommands print output even when compiled with -H windowsgui.
func AttachParentConsole() {
	r, _, _ := procAttachConsole.Call(uintptr(attachParentProcess))
	if r == 0 {
		return
	}
	if out, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = out
		os.Stderr = out
		_ = windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(out.Fd()))
		_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(out.Fd()))
	}
}
