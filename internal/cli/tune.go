package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/zhhc99/gpuctl/internal/ipc"
	"github.com/zhhc99/gpuctl/internal/locale"
)

var shortKeys = map[string]string{
	"power_limit":      "pl",
	"clock_offset_gpu": "cogpu",
	"clock_offset_mem": "comem",
	"clock_limit_gpu":  "clgpu",
	"fan":              "fan",
}

func normalizeKey(s string) (string, error) {
	for key, alias := range shortKeys {
		if s == key || s == alias {
			return key, nil
		}
	}
	return "", fmt.Errorf(locale.T("err.unknown_param"), s)
}

func runTune(args []string) error {
	opts, params, err := parseOptions(args)
	if err != nil {
		return err
	}
	if len(params) == 0 {
		return runTuneGet(opts)
	}
	updates, err := parseKeyValues(params)
	if err != nil {
		return err
	}
	resp, err := ipc.PostTuneSet(ipc.TuneSetRequest{Indices: opts.indices, All: opts.all, Updates: updates})
	if err != nil {
		return err
	}
	return printResults(resp.Devices, resp.Err)
}

func runTuneGet(opts options) error {
	resp, err := ipc.PostTuneGet(ipc.TuneGetRequest{Indices: opts.indices, All: opts.all})
	if err != nil {
		return err
	}
	if resp.Err != "" {
		return fmt.Errorf(locale.T("err.daemon"), resp.Err)
	}
	for _, ds := range resp.Devices {
		fmt.Printf(locale.T("msg.device_header")+"\n", ds.Index, ds.Name)
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, locale.T("msg.tune_get_header"))
		for _, row := range ds.Rows {
			fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\n",
				shortKeys[row.Key], row.Key, row.Current, row.Default, row.Min, row.Max)
		}
		w.Flush()
		fmt.Println()
	}
	return nil
}

func runTuneReset(args []string) error {
	opts, paramArgs, err := parseOptions(args)
	if err != nil {
		return err
	}
	var keys []string
	for _, arg := range paramArgs {
		k, err := normalizeKey(arg)
		if err != nil {
			return err
		}
		keys = append(keys, k)
	}
	resp, err := ipc.PostTuneReset(ipc.TuneResetRequest{Indices: opts.indices, All: opts.all, Keys: keys})
	if err != nil {
		return err
	}
	return printResults(resp.Devices, resp.Err)
}

func parseKeyValues(args []string) (map[string]int, error) {
	updates := make(map[string]int)
	for _, arg := range args {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf(locale.T("err.invalid_kv"), arg)
		}
		key, err := normalizeKey(parts[0])
		if err != nil {
			return nil, err
		}
		val, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil, fmt.Errorf(locale.T("err.invalid_param_val"), parts[0], parts[1])
		}
		updates[key] = val
	}
	return updates, nil
}
