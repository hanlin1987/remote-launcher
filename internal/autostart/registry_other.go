//go:build !windows

package autostart

func Enable(exePath string) error { return nil }

func Disable() error { return nil }
