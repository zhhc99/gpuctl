package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/zhhc99/gpuctl/internal/gpu"
	"github.com/zhhc99/gpuctl/internal/ipc"
	"github.com/zhhc99/gpuctl/internal/locale"
)

// Embedding Device makes an unexpected driver call fail the test.
type testDevice struct {
	gpu.Device
	index                     int
	name, bus                 string
	fan, power                int
	core, memory, limit       int
	tempErr, fanErr, powerErr error
}

func (d *testDevice) Index() int                     { return d.index }
func (d *testDevice) Name() string                   { return d.name }
func (d *testDevice) PCIBusID() string               { return d.bus }
func (d *testDevice) Temperature() (int, error)      { return 60, d.tempErr }
func (d *testDevice) Clocks() (int, int, error)      { return 1000, gpu.Unavailable, nil }
func (d *testDevice) Utilization() (int, int, error) { return 10, 20, nil }
func (d *testDevice) Memory() (int, int, int, error) { return 10, 3, 7, nil }
func (d *testDevice) Power() (int, error)            { return 30, nil }
func (d *testDevice) FanSpeed() (int, int, error)    { return d.fan, 0, nil }
func (d *testDevice) SetFanSpeed(v int) error {
	if d.fanErr != nil {
		return d.fanErr
	}
	d.fan = v
	return nil
}
func (d *testDevice) ResetFanSpeed() error { d.fan = -1; return nil }
func (d *testDevice) SetPowerLimit(v int) error {
	if d.powerErr != nil {
		return d.powerErr
	}
	d.power = v
	return nil
}
func (d *testDevice) ResetPowerLimit() error { d.power = 0; return nil }

func (d *testDevice) ResetClockOffsetGPU() error    { d.core = -1; return nil }
func (d *testDevice) ResetClockOffsetMem() error    { d.memory = -1; return nil }
func (d *testDevice) ResetClockLimitGPU() error     { d.limit = -1; return nil }
func (d *testDevice) SetClockLimitGPU(v int) error  { d.limit = v; return nil }
func (d *testDevice) SetClockOffsetGPU(v int) error { d.core = v; return nil }
func (d *testDevice) SetClockOffsetMem(v int) error { d.memory = v; return nil }

func testHandler(t *testing.T, devs ...gpu.Device) *daemonHandler {
	t.Helper()
	locale.Init()
	old := devices
	devices = devs
	t.Cleanup(func() { devices = old })
	h := &daemonHandler{path: filepath.Join(t.TempDir(), "profiles.yaml")}
	if err := os.WriteFile(h.path, []byte(testProfiles), 0600); err != nil {
		t.Fatal(err)
	}
	return h
}

const testProfiles = `default:
  "A | 01": {power_limit: 100}
gaming:
  "A | 01":
    power_limit: 120
    fan_control: true
    fan_curve: [{temp: 40, fan: 30}, {temp: 80, fan: 70}]
invalid:
  "A | 01": {power_limit: 150, fan_control: true}
absent:
  "Other | 10": {power_limit: 140}
`

func TestDeviceSelection(t *testing.T) {
	// PCI order differs from NVML's, which may also contain gaps.
	a := &testDevice{index: 2, name: "A", bus: "01"}
	b := &testDevice{index: 0, name: "B", bus: "02"}
	h := testHandler(t, a, b)
	list := h.HandleList(ipc.ListRequest{})
	if len(list.Devices) != 2 || list.Devices[0].Index != 0 || list.Devices[1].Index != 1 {
		t.Fatal(list)
	}
	if h.HandleTuneSet(ipc.TuneSetRequest{Updates: map[string]int{keyFan: 80}}).Err == "" || h.HandleTuneReset(ipc.TuneResetRequest{}).Err == "" {
		t.Fatal("untargeted write to multiple devices")
	}
	ids := []int{list.Devices[0].Index}
	h.HandleTuneSet(ipc.TuneSetRequest{Indices: ids, Updates: map[string]int{keyFan: 70}})
	if a.fan != 70 || b.fan != 0 {
		t.Fatal("list and tune use different IDs")
	}
	h.HandleTuneReset(ipc.TuneResetRequest{Indices: ids, Keys: []string{keyFan}})
	if a.fan != -1 || b.fan != 0 {
		t.Fatal("wrong reset target")
	}
}

func TestProfileLifecycle(t *testing.T) {
	a := &testDevice{name: "A", bus: "01"}
	h := testHandler(t, a)
	list := h.HandleProfile(ipc.ProfileRequest{})
	if list.Active != "default" || !slices.IsSorted(list.Profiles) || len(list.Profiles) != 4 || a.power != 0 {
		t.Fatal(list)
	}
	h.loadOnStart()
	if a.power != 100 {
		t.Fatal("default not applied")
	}
	resp := h.HandleProfile(ipc.ProfileRequest{Name: "gaming"})
	if resp.Err != "" || a.power != 120 || a.fan != 50 {
		t.Fatal(resp)
	}
	h.HandleTuneSet(ipc.TuneSetRequest{Updates: map[string]int{keyFan: 70, keyPowerLimit: 110}})
	h.adjustFans()
	if a.fan != 70 || a.power != 110 {
		t.Fatal("curve overwrote manual settings")
	}
	h.HandleLoad()
	if a.fan != 50 || a.power != 120 {
		t.Fatal("reload ignored selection")
	}
	h.HandleTuneReset(ipc.TuneResetRequest{Keys: []string{keyFan, keyPowerLimit}})
	h.adjustFans()
	if a.fan != -1 || a.power != 0 {
		t.Fatal("reset did not hold")
	}
	h.stop()
	h = &daemonHandler{path: h.path}
	h.loadOnStart()
	if a.fan != 50 || a.power != 120 {
		t.Fatal("selection did not survive restart")
	}
	h.HandleProfile(ipc.ProfileRequest{Name: "default"})
	if a.fan != -1 || a.power != 100 {
		t.Fatal("fan was not returned to automatic control")
	}
	data, err := os.ReadFile(h.path)
	if err != nil || string(data) != testProfiles {
		t.Fatal("profile definitions changed")
	}
}

func TestProfileSelection(t *testing.T) {
	a := &testDevice{name: "A", bus: "01"}
	h := testHandler(t, a)
	if r := h.HandleProfile(ipc.ProfileRequest{Name: "missing"}); r.Err == "" || a.power != 0 || a.fan != 0 || h.HandleProfile(ipc.ProfileRequest{}).Active != "default" {
		t.Fatal(r)
	}

	// The driver rejects one field. Later fields and the selection still apply.
	a.powerErr = errors.New("rejected")
	resp := h.HandleProfile(ipc.ProfileRequest{Name: "gaming"})
	if resp.Active != "gaming" || resp.Devices[0].Fields[0].Err == "" || a.fan != 50 {
		t.Fatal(resp)
	}
	h.stop()
	a.powerErr = nil
	h = &daemonHandler{path: h.path}
	h.loadOnStart()
	if a.power != 120 || a.fan != 50 {
		t.Fatal("startup did not retry selected profile")
	}
}

func TestBadCurveOnlyFailsFan(t *testing.T) {
	a := &testDevice{name: "A", bus: "01"}
	h := testHandler(t, a)
	h.HandleProfile(ipc.ProfileRequest{Name: "gaming"})
	r := h.HandleProfile(ipc.ProfileRequest{Name: "invalid"})
	if r.Active != "invalid" || a.power != 150 || a.fan != 50 || len(r.Devices) != 1 {
		t.Fatal(r, a)
	}
	fields := r.Devices[0].Fields
	if len(fields) != 5 || fields[4].Err == "" || fields[0].Err != "" {
		t.Fatal(fields)
	}
	a.power, a.fan = 0, 30
	h.HandleLoad()
	h.adjustFans()
	if a.power != 150 || a.fan != 50 {
		t.Fatal("selection lost or previous curve disabled")
	}
}

func TestUnusedProfileDoesNotBlockOthers(t *testing.T) {
	a := &testDevice{name: "A", bus: "01"}
	h := testHandler(t, a)
	data := testProfiles + "broken:\n  \"A | 01\": {power_limit: oops, unknown: 1}\n"
	if err := os.WriteFile(h.path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if r := h.HandleProfile(ipc.ProfileRequest{}); r.Err != "" || !slices.Contains(r.Profiles, "gaming") {
		t.Fatal(r)
	}
	h.loadOnStart()
	if a.power != 100 {
		t.Fatal("unrelated profile blocked startup")
	}
	if r := h.HandleProfile(ipc.ProfileRequest{Name: "gaming"}); r.Err != "" || a.power != 120 {
		t.Fatal(r)
	}
}

func TestProfileLeavesOtherGPUsAlone(t *testing.T) {
	a := &testDevice{name: "A", bus: "01"}
	b := &testDevice{name: "B", bus: "02"}
	h := testHandler(t, a, b)
	h.HandleTuneSet(ipc.TuneSetRequest{Indices: []int{1}, Updates: map[string]int{keyFan: 65}})
	r := h.HandleProfile(ipc.ProfileRequest{Name: "gaming"})
	if r.Err != "" || len(r.Devices) != 1 || a.fan != 50 || b.fan != 65 {
		t.Fatal(r, a, b)
	}
}

func TestSelectProfileWithoutDevice(t *testing.T) {
	h := testHandler(t)
	resp := h.HandleProfile(ipc.ProfileRequest{Name: "gaming"})
	if resp.Err == "" || h.HandleProfile(ipc.ProfileRequest{}).Active != "gaming" {
		t.Fatal(resp)
	}
}

func TestFanCurveRetry(t *testing.T) {
	a := &testDevice{name: "A", bus: "01", fan: 30, tempErr: errors.New("no sample")}
	h := testHandler(t, a)
	h.HandleProfile(ipc.ProfileRequest{Name: "gaming"})
	if a.fan != 30 {
		t.Fatal("initial read failure changed fan speed")
	}
	a.tempErr = nil
	h.adjustFans()
	if a.fan != 50 {
		t.Fatal("first tick did not retry the curve")
	}
	a.fan = 30
	a.tempErr = errors.New("no sample")
	h.adjustFans()
	if a.fan != 30 {
		t.Fatal("read failure changed fan speed")
	}
	a.tempErr = nil
	a.fanErr = errors.New("write failed")
	h.adjustFans()
	if a.fan != 30 {
		t.Fatal("write failure reset the fan")
	}
	a.fanErr = nil
	h.adjustFans()
	if a.fan != 50 {
		t.Fatal("curve did not resume after transient errors")
	}
	h.stop()
	if a.fan != -1 {
		t.Fatal("stop left curve control enabled")
	}
}

func TestManualFanRelease(t *testing.T) {
	a := &testDevice{name: "A", bus: "01"}
	h := testHandler(t, a)
	h.HandleTuneSet(ipc.TuneSetRequest{Updates: map[string]int{keyFan: 60}})
	h.stop()
	if a.fan != -1 {
		t.Fatal("stop left manual control enabled")
	}
}

func TestProfileOmittedNullAndZero(t *testing.T) {
	a := &testDevice{name: "A", bus: "01"}
	h := testHandler(t, a)
	const profiles = `default:
  "A | 01":
    power_limit: 130
    clock_offset_gpu: 240
    clock_offset_mem: 2000
    clock_limit_gpu: 2460
    fan_control: true
    fan_curve: [{temp: 40, fan: 30}, {temp: 80, fan: 70}]
keep:
  "A | 01": {power_limit: null, clock_offset_gpu: ~, clock_offset_mem: null, clock_limit_gpu: ~, fan_control: null}
silent:
  "A | 01": {power_limit: 85}
zero:
  "A | 01": {power_limit: ~, clock_offset_gpu: 0, clock_offset_mem: 0, clock_limit_gpu: 0, fan_control: ~}
defaults:
  "A | 01": {}
`
	if err := os.WriteFile(h.path, []byte(profiles), 0600); err != nil {
		t.Fatal(err)
	}
	apply := func(name string, fields int) {
		t.Helper()
		r := h.HandleProfile(ipc.ProfileRequest{Name: name})
		if r.Err != "" || len(r.Devices) != 1 || len(r.Devices[0].Fields) != fields {
			t.Fatalf("%s: %+v", name, r)
		}
		for _, f := range r.Devices[0].Fields {
			if f.Err != "" {
				t.Fatal(f)
			}
		}
	}
	apply("default", 5)
	apply("keep", 0)
	a.fan = 0
	h.adjustFans()
	if a.power != 130 || a.core != 240 || a.memory != 2000 || a.limit != 2460 || a.fan != 50 {
		t.Fatalf("null did not preserve settings: %+v", a)
	}
	apply("silent", 5)
	h.adjustFans()
	if a.power != 85 || a.core != -1 || a.memory != -1 || a.limit != -1 || a.fan != -1 {
		t.Fatalf("omitted fields did not reset: %+v", a)
	}
	h.HandleTuneSet(ipc.TuneSetRequest{Updates: map[string]int{keyFan: 60}})
	apply("zero", 3)
	if a.power != 85 || a.core != 0 || a.memory != 0 || a.limit != 0 || a.fan != 60 {
		t.Fatalf("zero or manual fan changed semantics: %+v", a)
	}
	apply("defaults", 5)
	if a.power != 0 || a.core != -1 || a.memory != -1 || a.limit != -1 || a.fan != -1 {
		t.Fatalf("empty mapping did not reset all: %+v", a)
	}
}

func TestInvalidDeviceSettingsDoNotReset(t *testing.T) {
	a := &testDevice{name: "A", bus: "01", power: 123, core: 240, fan: 40}
	h := testHandler(t, a)
	for _, body := range []string{"null", "{clock_offest_gpu: 0}", "{fan_control: broken}", "{power_limit: abc}"} {
		if err := os.WriteFile(h.path, []byte("default:\n  \"A | 01\": "+body+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if r := h.HandleLoad(); r.Err == "" || a.power != 123 || a.core != 240 || a.fan != 40 {
			t.Fatalf("bad settings %q: %+v %+v", body, r, a)
		}
	}
}
