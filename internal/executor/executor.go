package executor

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/local/remote-launcher/internal/model"
	"github.com/local/remote-launcher/internal/process"
)

func Start(e model.Entry, reg *process.Registry) (int, error) {
	if !e.Enabled {
		return 0, errors.New("entry disabled")
	}
	if err := Verify(e); err != nil {
		return 0, err
	}
	switch e.Kind {
	case model.KindEXE:
		return reg.Start(e)
	case model.KindFile, model.KindFolder:
		return openTarget(e, reg)
	default:
		return 0, fmt.Errorf("unknown entry kind: %s", e.Kind)
	}
}

func Verify(e model.Entry) error {
	info, err := os.Stat(e.Path)
	if err != nil {
		return err
	}
	if info.IsDir() && e.Kind != model.KindFolder {
		return errors.New("path is a directory")
	}
	if e.SHA256 == "" {
		return nil
	}
	f, err := os.Open(e.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != e.SHA256 {
		return errors.New("sha256 mismatch")
	}
	return nil
}
