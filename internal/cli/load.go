package cli

import (
	"errors"
	"fmt"

	"github.com/zhhc99/gpuctl/internal/ipc"
	"github.com/zhhc99/gpuctl/internal/locale"
)

func runReload() error {
	resp, err := ipc.PostLoad()
	if err != nil {
		return err
	}
	return printResults(resp.Devices, resp.Err)
}

func runProfile(name string) error {
	resp, err := ipc.PostProfile(ipc.ProfileRequest{Name: name})
	if err != nil {
		return err
	}
	if name != "" && resp.Active != "" {
		fmt.Println(locale.T("msg.selected", resp.Active))
	}
	for _, profile := range resp.Profiles {
		mark := " "
		if profile == resp.Active {
			mark = "*"
		}
		fmt.Println(mark, profile)
	}
	return printResults(resp.Devices, resp.Err)
}

func printResults(devices []ipc.DeviceResult, daemonErr string) error {
	failed := false
	for _, dr := range devices {
		fmt.Println(locale.T("msg.device_header", dr.Index, dr.Name))
		for _, f := range dr.Fields {
			if f.Err != "" {
				failed = true
				fmt.Println(locale.T("msg.field_err", f.Field, f.Err))
			} else {
				fmt.Println(locale.T("msg.field_ok", f.Field))
			}
		}
	}
	if daemonErr != "" {
		return fmt.Errorf(locale.T("err.daemon"), daemonErr)
	}
	if failed {
		return errors.New(locale.T("err.partial"))
	}
	return nil
}
