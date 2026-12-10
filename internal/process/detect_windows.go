//go:build windows

package process

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// normalizePath 统一路径用于比较：绝对路径、小写、反斜杠、去掉长路径前缀。
func normalizePath(path string) string {
	if path == "" {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	abs = filepath.Clean(abs)
	abs = strings.TrimPrefix(abs, `\\?\`)
	abs = strings.ReplaceAll(abs, "/", `\`)
	return strings.ToLower(abs)
}

// FindByPath 在系统进程快照里查找「可执行文件完整路径」与 path 一致的进程 PID。
// 用于识别用户手动打开、或服务端重启前就已存在的进程，避免重复启动导致单实例程序自杀。
func FindByPath(path string) []int {
	target := normalizePath(path)
	if target == "" {
		return nil
	}
	name := filepath.Base(target)

	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)

	self := uint32(os.Getpid())
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := windows.Process32First(snapshot, &pe); err != nil {
		return nil
	}

	var out []int
	for {
		pid := pe.ProcessID
		if pid != 0 && pid != self {
			// 先用快照短名快速过滤，避免对每个进程都 OpenProcess
			short := strings.ToLower(windows.UTF16ToString(pe.ExeFile[:]))
			if short == name {
				if h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); e == nil {
					buf := make([]uint16, windows.MAX_PATH)
					size := uint32(len(buf))
					if e2 := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); e2 == nil {
						full := normalizePath(windows.UTF16ToString(buf[:size]))
						if full == target {
							out = append(out, int(pid))
						}
					}
					windows.CloseHandle(h)
				}
			}
		}
		if err := windows.Process32Next(snapshot, &pe); err != nil {
			break
		}
	}
	return out
}

// KillPID 终止指定 PID 的进程（用于关闭「手动打开、服务端未启动」的进程）。
func KillPID(pid int) error {
	if pid <= 0 {
		return syscall.EINVAL
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}
