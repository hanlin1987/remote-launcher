//go:build !windows

package process

import (
	"errors"

	"github.com/local/remote-launcher/internal/model"
)

type Record struct{}

type SnapshotItem struct {
	State    model.State
	PID      int
	External bool
}

type Registry struct{}

func New(onExit func(string)) *Registry { return &Registry{} }

func (r *Registry) Mark(id string, state model.State, pid int) {}

func (r *Registry) Adopt(id string, pid int) {}

func (r *Registry) Clear(id string) {}

func (r *Registry) Start(e model.Entry) (int, error) {
	return 0, errors.New("process launcher requires windows")
}

func (r *Registry) Stop(id string) error { return nil }

func (r *Registry) State(id string) model.State { return model.StateStopped }

func (r *Registry) Snapshot() map[string]SnapshotItem { return nil }

func (r *Registry) CloseAll() error { return nil }
