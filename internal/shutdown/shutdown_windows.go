//go:build windows

// Package shutdown 提供 Windows 端的「计划关机」能力。
// 只做计划，不强制杀进程：留一段宽限时间，用户还能在本机取消。
package shutdown

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const createNoWindow = 0x08000000 // CREATE_NO_WINDOW：别闪命令行黑框

// Schedule 让 Windows 在 graceSeconds 秒后关机。
// shutdown.exe /s /t N 只是登记一个关机计划，进程立刻返回，
// 因此 HTTP 响应能先发回手机，不会被关机流程拖住。
// 宽限期内用户可在本机执行 `shutdown /a` 取消，作为最后一道防误操作保险。
func Schedule(graceSeconds int) error {
	if graceSeconds < 0 || graceSeconds > 315360000 {
		graceSeconds = 10
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	exe := filepath.Join(root, "System32", "shutdown.exe")
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("找不到 shutdown.exe: %w", err)
	}
	cmd := exec.Command(exe, "/s", "/t", fmt.Sprint(graceSeconds))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("shutdown.exe 执行失败: %w (%s)", err, string(out))
	}
	return nil
}
