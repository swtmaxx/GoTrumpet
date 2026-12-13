//go:build !windows

package winutil

// Rect represents a rectangle in DIP coordinates.
type Rect struct {
	X, Y, W, H float64
}

// TrayWheelHook is a no-op stub on non-Windows platforms.
type TrayWheelHook struct{}

func NewTrayWheelHook(func(int)) *TrayWheelHook { return &TrayWheelHook{} }
func (h *TrayWheelHook) SetEnabled(bool)       {}
func (h *TrayWheelHook) UpdateBounds(Rect)     {}
func (h *TrayWheelHook) Start()                {}
func (h *TrayWheelHook) Stop()                 {}
