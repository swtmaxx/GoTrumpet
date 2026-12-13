//go:build windows

package config

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const (
	hkeyCurrentUser = 0x80000001
	keyRead         = 0x20019
	keyWrite        = 0x20006
	regSZ           = 1
	runSubKey       = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName    = "GoTrumpet"
)

var (
	advapi32            = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW   = advapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueEx = advapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
	procRegCloseKey     = advapi32.NewProc("RegCloseKey")
)

// IsAutoStartEnabled reports whether GoTrumpet is registered to launch at Windows sign-in.
func IsAutoStartEnabled() bool {
	return getAutoStartValue() != ""
}

func getAutoStartValue() string {
	sub, _ := syscall.UTF16PtrFromString(runSubKey)
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(sub)), 0, keyRead, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return ""
	}
	defer procRegCloseKey.Call(hKey)

	valName, _ := syscall.UTF16PtrFromString(runValueName)
	var buf [512]uint16
	dataLen := uint32(len(buf) * 2)
	var valType uint32
	rQ, _, _ := procRegQueryValueEx.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, uintptr(unsafe.Pointer(&valType)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&dataLen)))
	if rQ != 0 || dataLen == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:dataLen/2])
}

// SyncAutoStartPath updates the registry Run entry if the executable moved.
func SyncAutoStartPath() {
	curr := getAutoStartValue()
	if curr == "" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	expected := fmt.Sprintf(`"%s" --tray`, exe)
	if !strings.EqualFold(strings.TrimSpace(curr), expected) {
		_ = SetAutoStart(true)
	}
}

// SetAutoStart enables or disables sign-in auto-start in HKCU Run.
func SetAutoStart(enabled bool) error {
	sub, _ := syscall.UTF16PtrFromString(runSubKey)
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(sub)), 0, keyWrite, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return fmt.Errorf("打开注册表启动项失败 (错误码 %d)", r)
	}
	defer procRegCloseKey.Call(hKey)

	valName, _ := syscall.UTF16PtrFromString(runValueName)
	if !enabled {
		rDel, _, _ := procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(valName)))
		if rDel != 0 && rDel != 2 {
			return fmt.Errorf("移除开机自启失败 (错误码 %d)", rDel)
		}
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := fmt.Sprintf(`"%s" --tray`, exe)
	cmdUTF16, _ := syscall.UTF16FromString(cmd)
	byteLen := uint32(len(cmdUTF16) * 2)
	rSet, _, _ := procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valName)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&cmdUTF16[0])),
		uintptr(byteLen),
	)
	if rSet != 0 {
		return fmt.Errorf("写入开机自启失败 (错误码 %d)", rSet)
	}
	return nil
}
