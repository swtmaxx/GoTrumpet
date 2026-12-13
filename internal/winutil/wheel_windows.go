//go:build windows

package winutil

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	whMouseLL    = 14
	wmMouseWheel = 0x020A
	wmQuit       = 0x0012
	monitorDef   = 0x00000002
)

var (
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modShcore   = windows.NewLazySystemDLL("shcore.dll")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procSetWindowsHookExW   = modUser32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = modUser32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = modUser32.NewProc("CallNextHookEx")
	procGetMessageW         = modUser32.NewProc("GetMessageW")
	procPostThreadMessageW  = modUser32.NewProc("PostThreadMessageW")
	procMonitorFromPoint    = modUser32.NewProc("MonitorFromPoint")
	procGetDpiForMonitor    = modShcore.NewProc("GetDpiForMonitor")
	procGetCurrentThreadId  = modKernel32.NewProc("GetCurrentThreadId")
)

// Rect represents a rectangle in DIP coordinates (matches mygo.Rectangle).
type Rect struct {
	X, Y, W, H float64
}

type point struct {
	X, Y int32
}

type msllHookStruct struct {
	Pt        point
	MouseData uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

type msgStruct struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

// TrayWheelHook intercepts mouse wheel scrolling over the tray icon bounds
// and emits +1 (up) or -1 (down) notches without blocking the Windows mouse hook.
type TrayWheelHook struct {
	enabled atomic.Bool
	rectVal atomic.Value // stores Rect (DIPs)
	wheelCh chan int

	mu       sync.Mutex
	threadID uint32
	started  bool
}

// NewTrayWheelHook creates a TrayWheelHook delivering wheel deltas to onWheel.
func NewTrayWheelHook(onWheel func(notches int)) *TrayWheelHook {
	h := &TrayWheelHook{
		wheelCh: make(chan int, 16),
	}
	h.rectVal.Store(Rect{})
	go func() {
		for n := range h.wheelCh {
			if onWheel != nil {
				onWheel(n)
			}
		}
	}()
	return h
}

// SetEnabled enables or disables scroll interception.
func (h *TrayWheelHook) SetEnabled(v bool) {
	h.enabled.Store(v)
}

// UpdateBounds updates the cached tray icon bounds in DIP coordinates.
func (h *TrayWheelHook) UpdateBounds(r Rect) {
	h.rectVal.Store(r)
}

// Start installs the low-level Windows mouse hook on a dedicated thread.
func (h *TrayWheelHook) Start() {
	h.mu.Lock()
	if h.started {
		h.mu.Unlock()
		return
	}
	h.started = true
	h.mu.Unlock()

	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		tid, _, _ := procGetCurrentThreadId.Call()
		h.mu.Lock()
		h.threadID = uint32(tid)
		h.mu.Unlock()

		var hookHandle uintptr
		cb := syscall.NewCallback(func(nCode int32, wParam uintptr, lParam uintptr) uintptr {
			if nCode >= 0 && wParam == wmMouseWheel && h.enabled.Load() && lParam != 0 {
				info := (*msllHookStruct)(*(*unsafe.Pointer)(unsafe.Pointer(&lParam)))
				if h.pointInTray(info.Pt) {
					delta := int16(uint32(info.MouseData) >> 16)
					notches := int(delta) / 120
					if notches == 0 {
						if delta > 0 {
							notches = 1
						} else if delta < 0 {
							notches = -1
						}
					}
					if notches != 0 {
						select {
						case h.wheelCh <- notches:
						default:
						}
						return 1 // consume wheel event over tray icon
					}
				}
			}
			r, _, _ := procCallNextHookEx.Call(hookHandle, uintptr(nCode), wParam, lParam)
			return r
		})

		hookHandle, _, _ = procSetWindowsHookExW.Call(whMouseLL, cb, 0, 0)
		close(ready)
		if hookHandle == 0 {
			return
		}
		defer procUnhookWindowsHookEx.Call(hookHandle)

		var msg msgStruct
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
		}
	}()
	<-ready
}

// Stop removes the low-level mouse hook and stops its message loop.
func (h *TrayWheelHook) Stop() {
	h.mu.Lock()
	tid := h.threadID
	started := h.started
	h.started = false
	h.mu.Unlock()

	if started && tid != 0 {
		_, _, _ = procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
	}
}

func (h *TrayWheelHook) pointInTray(pt point) bool {
	r, _ := h.rectVal.Load().(Rect)
	if r.W <= 0 || r.H <= 0 {
		return false
	}
	scale := dpiScaleAt(pt)
	dipX := float64(pt.X) / scale
	dipY := float64(pt.Y) / scale
	// Allow a small 2px tolerance around the tray icon bounds.
	const pad = 2.0
	return dipX >= r.X-pad && dipX <= r.X+r.W+pad && dipY >= r.Y-pad && dipY <= r.Y+r.H+pad
}

func dpiScaleAt(pt point) float64 {
	if err := modShcore.Load(); err != nil {
		return 1.0
	}
	// POINT passed by value on x64: (uint64(uint32(pt.Y)) << 32) | uint64(uint32(pt.X))
	packedPt := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
	mon, _, _ := procMonitorFromPoint.Call(packedPt, monitorDef)
	if mon == 0 {
		return 1.0
	}
	var dpiX, dpiY uint32
	hr, _, _ := procGetDpiForMonitor.Call(mon, 0, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
	if int32(uint32(hr)) < 0 || dpiX == 0 {
		return 1.0
	}
	return float64(dpiX) / 96.0
}
