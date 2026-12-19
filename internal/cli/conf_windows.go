//go:build windows

package cli

import (
	"errors"
	"os/exec"

	"github.com/zhhc99/gpuctl/internal/locale"
	"golang.org/x/sys/windows"
)

func createConfig(path string, data []byte) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New(locale.T("err.need_admin"))
	}
	return writeTemplate(path, data)
}

func openConfigEditor(path string) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New(locale.T("err.need_admin"))
	}
	return exec.Command("notepad", path).Run()
}
