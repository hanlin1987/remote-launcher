//go:build windows

package process

import (
	"os/exec"
	"testing"
	"time"
)

func TestFindByPathDetectsRunningProcess(t *testing.T) {
	// 用 notepad 作为测试目标（系统自带，启动后保持运行）
	path := `C:/Windows/System32/notepad.exe`
	cmd := exec.Command(path)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start notepad: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	time.Sleep(500 * time.Millisecond)

	pids := FindByPath(path)
	if len(pids) == 0 {
		t.Fatalf("FindByPath 未能探测到运行中的 notepad（应返回至少一个 PID）")
	}
	found := false
	for _, pid := range pids {
		if pid == cmd.Process.Pid {
			found = true
		}
	}
	if !found {
		t.Fatalf("FindByPath 返回的 PID %v 中不含启动的 notepad PID %d", pids, cmd.Process.Pid)
	}
	t.Logf("成功探测到 notepad PID=%d", cmd.Process.Pid)
}

func TestFindByPathNoMatch(t *testing.T) {
	pids := FindByPath(`C:/__definitely_not_exists__/fake.exe`)
	if len(pids) != 0 {
		t.Fatalf("不存在的路径不应匹配到进程，实际返回 %v", pids)
	}
}
