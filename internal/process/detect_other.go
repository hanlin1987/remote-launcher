//go:build !windows

package process

import "errors"

// FindByPath 在非 Windows 平台不可用。
func FindByPath(path string) []int { return nil }

// KillPID 在非 Windows 平台不可用。
func KillPID(pid int) error { return errors.New("process detection requires windows") }
