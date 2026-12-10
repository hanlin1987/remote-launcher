//go:build windows

package singleinstance

import "golang.org/x/sys/windows"

func Acquire(name string) (func(), bool, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, false, err
	}
	h, err := windows.CreateMutex(nil, false, p)
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	release := func() {
		_ = windows.ReleaseMutex(h)
		windows.CloseHandle(h)
	}
	return release, true, nil
}
