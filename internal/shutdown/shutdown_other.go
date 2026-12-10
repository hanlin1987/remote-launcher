//go:build !windows

package shutdown

import "errors"

// Schedule 在非 Windows 平台上不可用（网关跑在 Linux，不下发关机命令）。
func Schedule(int) error {
	return errors.New("远程关机仅支持 Windows 电脑")
}
