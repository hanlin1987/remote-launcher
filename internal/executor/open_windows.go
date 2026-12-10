//go:build windows

package executor

import (
	"os"
	"path/filepath"

	"github.com/local/remote-launcher/internal/model"
	"github.com/local/remote-launcher/internal/process"
)

func openTarget(e model.Entry, reg *process.Registry) (int, error) {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	wrapped := e
	wrapped.Path = filepath.Join(root, "System32", "rundll32.exe")
	wrapped.Args = []string{"url.dll,FileProtocolHandler", e.Path}
	wrapped.Kind = model.KindEXE
	wrapped.HideWindow = true
	wrapped.ClosePolicy = e.ClosePolicy
	return reg.Start(wrapped)
}
