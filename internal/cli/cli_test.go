package cli

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zhhc99/gpuctl/internal/config"
	"github.com/zhhc99/gpuctl/internal/gpu"
	"github.com/zhhc99/gpuctl/internal/ipc"
	"github.com/zhhc99/gpuctl/internal/locale"
)

func TestOptions(t *testing.T) {
	locale.Init()
	o, rest, err := parseOptions([]string{"--device=0,2"})
	if err != nil || len(rest) != 0 || !slices.Equal(o.indices, []int{0, 2}) {
		t.Fatal(o, err)
	}
	o, args, err := parseOptions([]string{"cogpu=-10", "-d", "1", "power_limit=120"})
	if err != nil || !slices.Equal(o.indices, []int{1}) {
		t.Fatal(o, err)
	}
	params, err := parseKeyValues(args)
	if err != nil || params["clock_offset_gpu"] != -10 || params["power_limit"] != 120 {
		t.Fatal(params, err)
	}
	for _, cmd := range []string{"--typo", "tune set pl=120", "tune pl=120W", "tune help", "reset -d 0 -a", "-d 0 stray", "-d -1", "-d", "profile a b", "edit arg", "reload -d 1"} {
		if err := Run(strings.Fields(cmd)); err == nil {
			t.Errorf("accepted %s", cmd)
		}
	}
	if err := printResults([]ipc.DeviceResult{{Fields: []ipc.FieldResult{{Err: "rejected"}}}}, ""); err == nil {
		t.Fatal("partial failure reported as success")
	}
}

func TestHelpAndTemplate(t *testing.T) {
	for lang, title := range map[string]string{"en_US": "Usage", "zh_CN": "用法"} {
		t.Setenv("LC_ALL", lang)
		locale.Init()
		help := locale.T("help.root")
		for _, part := range []string{title, "tune", "reset", "profile", "edit", "reload", "--device", "health", "version"} {
			if !strings.Contains(help, part) {
				t.Errorf("%s help missing %q", lang, part)
			}
		}
		var buf bytes.Buffer
		if err := configTemplate().Execute(&buf, []gpu.Snapshot{{Name: "A", BusID: "01"}, {Name: "B", BusID: "02"}}); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "profiles.yaml")
		if err := writeTemplate(path, buf.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err := writeTemplate(path, nil); err == nil {
			t.Fatal("overwrote existing file")
		}
		cfg, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		profile, err := cfg.Lookup("default")
		if err != nil || len(profile) != 2 {
			t.Fatal(profile, err)
		}
		dev, err := config.DecodeDevice(profile["A | 01"])
		if err != nil {
			t.Fatal(err)
		}
		if len(dev.Values) != 4 || dev.FanControl != nil {
			t.Fatalf("template must leave all settings unchanged: %+v", dev)
		}
		for key, v := range dev.Values {
			if v != nil {
				t.Fatalf("template unexpectedly sets %s", key)
			}
		}
	}
}
