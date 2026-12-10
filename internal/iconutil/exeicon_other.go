//go:build !windows

package iconutil

import "errors"

// FromExecutable 仅在 Windows 上可用。
func FromExecutable(string) (string, error) {
	return "", errors.New("仅在 Windows 支持从 exe 提取图标")
}
