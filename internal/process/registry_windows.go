//go:build windows

package process

import (
	"errors"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/local/remote-launcher/internal/model"
)

const (
	createNoWindow  = 0x08000000
	detachedProcess = 0x00000008
)

type jobObjectExtendedLimitInformation struct {
	BasicLimitInformation windows.JOBOBJECT_BASIC_LIMIT_INFORMATION
	IoInfo                windows.IO_COUNTERS
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

type Record struct {
	Cmd      *exec.Cmd
	Job      windows.Handle
	PID      int
	State    model.State
	External bool // true = 通过进程探测认领的、非本服务启动的进程
}

type SnapshotItem struct {
	State    model.State
	PID      int
	External bool
}

type Registry struct {
	mu     sync.Mutex
	records map[string]*Record
	sem    chan struct{}
	onExit func(string)
}

func New(onExit func(string)) *Registry {
	return &Registry{
		records: make(map[string]*Record),
		sem:     make(chan struct{}, 4),
		onExit:  onExit,
	}
}

func (r *Registry) Mark(id string, state model.State, pid int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec, ok := r.records[id]; ok {
		rec.State = state
		if pid > 0 {
			rec.PID = pid
		}
		return
	}
	r.records[id] = &Record{State: state, PID: pid}
}

// Adopt 认领一个已经存在的外部进程：记上 PID 但没有 Job/Cmd 托管。
// 用于「用户手动打开、或服务端重启前就存在」的进程，避免重复启动单实例程序导致自杀。
func (r *Registry) Adopt(id string, pid int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records[id] = &Record{State: model.StateRunning, PID: pid, External: true}
}

// Clear 删除条目记录（外部进程退出后调用，避免残留的 Running 记录挡住下次启动）。
func (r *Registry) Clear(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.records, id)
}

func (r *Registry) Start(e model.Entry) (int, error) {
	select {
	case r.sem <- struct{}{}:
		defer func() { <-r.sem }()
	default:
		return 0, errors.New("too many concurrent entries")
	}

	r.mu.Lock()
	if rec, ok := r.records[e.ID]; ok && rec.State == model.StateRunning {
		r.mu.Unlock()
		return rec.PID, nil
	}
	r.records[e.ID] = &Record{State: model.StateStarting}
	r.mu.Unlock()

	cmd := exec.Command(e.Path, e.Args...)
	cmd.Dir = e.WorkDir
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    e.HideWindow,
		CreationFlags: createNoWindow | detachedProcess,
	}

	if err := cmd.Start(); err != nil {
		r.Mark(e.ID, model.StateError, 0)
		return 0, err
	}
	pid := cmd.Process.Pid

	job, err := createJob()
	if err != nil {
		cmd.Process.Kill()
		r.Mark(e.ID, model.StateError, 0)
		return 0, err
	}

	ph, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		windows.CloseHandle(job)
		cmd.Process.Kill()
		r.Mark(e.ID, model.StateError, 0)
		return 0, err
	}
	err = windows.AssignProcessToJobObject(job, ph)
	windows.CloseHandle(ph)
	if err != nil {
		windows.CloseHandle(job)
		cmd.Process.Kill()
		r.Mark(e.ID, model.StateError, 0)
		return 0, err
	}

	rec := &Record{Cmd: cmd, Job: job, PID: pid, State: model.StateRunning}
	r.mu.Lock()
	r.records[e.ID] = rec
	r.mu.Unlock()

	go r.watch(e.ID, rec)
	return pid, nil
}

func createJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := jobObjectExtendedLimitInformation{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func (r *Registry) watch(id string, rec *Record) {
	_ = rec.Cmd.Wait()

	r.mu.Lock()
	if cur, ok := r.records[id]; ok && cur == rec {
		cur.State = model.StateStopped
		cur.PID = 0
		if cur.Job != 0 {
			windows.CloseHandle(cur.Job)
			cur.Job = 0
		}
	}
	r.mu.Unlock()

	<-r.sem
	if r.onExit != nil {
		r.onExit(id)
	}
}

func (r *Registry) Stop(id string) error {
	r.mu.Lock()
	rec, ok := r.records[id]
	if !ok || rec.State == model.StateStopped {
		r.mu.Unlock()
		return nil
	}
	rec.State = model.StateStopping
	job := rec.Job
	pid := rec.PID
	external := rec.External
	cmd := rec.Cmd
	r.mu.Unlock()

	if job != 0 {
		return windows.TerminateJobObject(job, 1)
	}
	if cmd != nil && cmd.Process != nil {
		return cmd.Process.Kill()
	}
	// 外部认领的进程（手动打开或服务端重启前就存在）：没有 Job 托管，按 PID 终止
	if external && pid > 0 {
		return KillPID(pid)
	}
	return nil
}

func (r *Registry) State(id string) model.State {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec, ok := r.records[id]; ok {
		return rec.State
	}
	return model.StateStopped
}

func (r *Registry) Snapshot() map[string]SnapshotItem {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]SnapshotItem, len(r.records))
	for id, rec := range r.records {
		out[id] = SnapshotItem{State: rec.State, PID: rec.PID, External: rec.External}
	}
	return out
}

func (r *Registry) CloseAll() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rec := range r.records {
		if rec.Job != 0 {
			_ = windows.TerminateJobObject(rec.Job, 1)
			windows.CloseHandle(rec.Job)
			rec.Job = 0
		}
		rec.State = model.StateStopped
	}
	return nil
}
