//go:build windows

package cli

import (
	"fmt"

	"github.com/zhhc99/gpuctl/internal/locale"
	"golang.org/x/sys/windows/svc/mgr"
)

func printStartupStatus() {
	if m, err := mgr.Connect(); err == nil {
		defer m.Disconnect()
		if s, err := m.OpenService("gpuctl"); err == nil {
			defer s.Close()
			if cfg, err := s.Config(); err == nil {
				if cfg.StartType == mgr.StartAutomatic {
					fmt.Println(locale.T("msg.health_boot_enabled"))
				} else {
					fmt.Println(locale.T("msg.health_boot_not_enabled"))
				}
			}
			fmt.Println(locale.T("msg.health_details_windows"))
		}
	}
}
