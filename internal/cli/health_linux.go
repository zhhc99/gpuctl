//go:build linux

package cli

import (
	"fmt"
	"os/exec"

	"github.com/zhhc99/gpuctl/internal/locale"
)

func printStartupStatus() {
	if exec.Command("systemctl", "is-enabled", "--quiet", "gpuctl.service").Run() == nil {
		fmt.Println(locale.T("msg.health_boot_enabled"))
	} else {
		fmt.Println(locale.T("msg.health_boot_not_enabled"))
	}
	fmt.Println(locale.T("msg.health_details_linux"))
}
