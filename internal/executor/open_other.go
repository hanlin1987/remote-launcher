//go:build !windows

package executor

import (
	"errors"

	"github.com/local/remote-launcher/internal/model"
	"github.com/local/remote-launcher/internal/process"
)

func openTarget(e model.Entry, reg *process.Registry) (int, error) {
	return 0, errors.New("opening files requires windows")
}
