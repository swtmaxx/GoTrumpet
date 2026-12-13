//go:build !windows

package config

// IsAutoStartEnabled is a no-op stub on non-Windows platforms.
func IsAutoStartEnabled() bool { return false }

// SyncAutoStartPath is a no-op stub on non-Windows platforms.
func SyncAutoStartPath() {}

// SetAutoStart is a no-op stub on non-Windows platforms.
func SetAutoStart(bool) error { return nil }
