package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/zhhc99/gpuctl/internal/daemon"
	"github.com/zhhc99/gpuctl/internal/locale"
)

func Run(args []string) error {
	if len(args) == 0 {
		return runList(nil)
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "tune":
		return runTune(rest)
	case "reset":
		return runTuneReset(rest)
	case "profile":
		if len(rest) == 0 {
			return runProfile("")
		}
		if len(rest) != 1 || strings.TrimSpace(rest[0]) == "" || strings.HasPrefix(rest[0], "-") {
			return fmt.Errorf(locale.T("err.args"), cmd)
		}
		return runProfile(rest[0])
	case "help", "--help", "-h":
		if len(rest) != 0 {
			return fmt.Errorf(locale.T("err.args"), cmd)
		}
		fmt.Println(locale.T("help.root"))
		return nil
	}
	if strings.HasPrefix(cmd, "-") {
		return runList(args)
	}
	if len(rest) > 0 {
		return fmt.Errorf(locale.T("err.args"), cmd)
	}
	switch cmd {
	case "edit":
		return runEdit()
	case "reload":
		return runReload()
	case "health":
		return doHealth()
	case "version":
		return runVersion()
	case "daemon":
		return daemon.Run()
	default:
		return fmt.Errorf(locale.T("err.unknown_cmd"), cmd)
	}
}

type options struct {
	indices []int
	all     bool
}

func parseOptions(args []string) (options, []string, error) {
	var opts options
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		flag, value, hasValue := strings.Cut(arg, "=")
		switch {
		case arg == "-a" || arg == "--all":
			opts.all = true
		case flag == "-d" || flag == "--device":
			if !hasValue && i+1 < len(args) {
				i++
				value = args[i]
			}
			for _, part := range strings.Split(value, ",") {
				n, err := strconv.Atoi(strings.TrimSpace(part))
				if err != nil || n < 0 {
					return opts, nil, fmt.Errorf(locale.T("err.device_ids"), value)
				}
				opts.indices = append(opts.indices, n)
			}
		case strings.HasPrefix(arg, "-"):
			return opts, nil, fmt.Errorf(locale.T("err.unknown_flag"), arg)
		default:
			rest = append(rest, arg)
		}
	}
	if opts.all && len(opts.indices) > 0 {
		return opts, nil, errors.New(locale.T("err.devices_conflict"))
	}
	return opts, rest, nil
}
