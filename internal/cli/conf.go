package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/zhhc99/gpuctl/internal/config"
	"github.com/zhhc99/gpuctl/internal/gpu"
	"github.com/zhhc99/gpuctl/internal/ipc"
	"github.com/zhhc99/gpuctl/internal/locale"
)

func runEdit() error {
	path := config.ConfigPath
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		resp, err := ipc.PostList(ipc.ListRequest{All: true})
		if err != nil {
			return err
		}
		if resp.Err != "" {
			return fmt.Errorf(locale.T("err.daemon"), resp.Err)
		}
		if len(resp.Devices) == 0 {
			return errors.New(locale.T("err.no_gpus"))
		}
		var buf bytes.Buffer
		if err := configTemplate().Execute(&buf, resp.Devices); err != nil {
			return err
		}
		if err := createConfig(path, buf.Bytes()); err != nil {
			return fmt.Errorf(locale.T("err.create_config"), err)
		}
	} else if err != nil {
		return err
	}

	fmt.Println(locale.T("msg.opening_file", path))
	return openConfigEditor(path)
}

func writeTemplate(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func configTemplate() *template.Template {
	return template.Must(template.New("config").Funcs(template.FuncMap{
		"buskey": func(s gpu.Snapshot) string {
			return fmt.Sprintf("%s | %s", s.Name, s.BusID)
		},
	}).Parse(strings.Join([]string{
		"# " + locale.T("msg.conf_tpl_profiles"),
		"# " + locale.T("msg.conf_tpl_ignore"),
		"default:",
		"{{- range .}}",
		"  {{buskey . | printf \"%q\"}}:",
		"    power_limit: ~      # W",
		"    clock_offset_gpu: ~ # MHz",
		"    clock_offset_mem: ~ # MHz",
		"    clock_limit_gpu: ~  # MHz",
		"    fan_control: ~      # " + locale.T("msg.conf_tpl_fan_control"),
		"    fan_curve:          # " + locale.T("msg.conf_tpl_fan_curve"),
		"      - {temp: 40, fan: 30}",
		"      - {temp: 50, fan: 30}",
		"      - {temp: 60, fan: 45}",
		"      - {temp: 90, fan: 100}",
		"{{- end}}",
		"",
	}, "\n")))
}
