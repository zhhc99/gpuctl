//go:build linux

package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func createConfig(path string, data []byte) error {
	if os.Geteuid() == 0 {
		return writeTemplate(path, data)
	}
	// Elevate only the initial, no-clobber write. The editor runs as the caller.
	cmd := exec.Command("sudo", "sh", "-C", "-c", `umask 022 && mkdir -p "$1" && cat > "$2"`, "gpuctl", filepath.Dir(path), path)
	cmd.Stdin, cmd.Stderr = bytes.NewReader(data), os.Stderr
	return cmd.Run()
}

func openConfigEditor(path string) error {
	cmd := exec.Command("sudo", "-e", path)
	if os.Geteuid() == 0 {
		editor := strings.Fields(os.Getenv("EDITOR"))
		if len(editor) == 0 {
			editor = []string{"vi"}
		}
		cmd = exec.Command(editor[0], append(editor[1:], path)...)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
