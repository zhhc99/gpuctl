package daemon

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"

	"github.com/zhhc99/gpuctl/internal/config"
	"github.com/zhhc99/gpuctl/internal/gpu"
	"github.com/zhhc99/gpuctl/internal/ipc"
	"github.com/zhhc99/gpuctl/internal/locale"
	"github.com/zhhc99/gpuctl/internal/nvml"
)

var (
	backend gpu.Backend
	devices []gpu.Device
)

func Run() error {
	return runDaemon()
}

func initBackend() error {
	var err error
	backend, err = nvml.NewBackend()
	if err != nil {
		return fmt.Errorf("nvml unavailable: %w", err)
	}
	if err := backend.Init(); err != nil {
		return fmt.Errorf("nvml init failed: %w", err)
	}
	devs, err := backend.GPUs()
	if err != nil {
		return fmt.Errorf("failed to list GPUs: %w", err)
	}
	sort.Slice(devs, func(i, j int) bool {
		return devs[i].PCIBusID() < devs[j].PCIBusID()
	})
	devices = devs
	return nil
}

func printDeviceResults(results []ipc.DeviceResult) {
	for _, dr := range results {
		fmt.Printf(locale.T("msg.loading_config")+"\n", dr.Index, dr.Name)
		for _, f := range dr.Fields {
			if f.Err != "" {
				fmt.Printf(locale.T("msg.field_err")+"\n", f.Field, f.Err)
			} else {
				fmt.Printf(locale.T("msg.field_ok")+"\n", f.Field)
			}
		}
	}
}

const (
	keyPowerLimit     = "power_limit"
	keyClockOffsetGPU = "clock_offset_gpu"
	keyClockOffsetMem = "clock_offset_mem"
	keyClockLimitGPU  = "clock_limit_gpu"
	keyFan            = "fan"
)

var tuningKeys = []string{keyPowerLimit, keyClockOffsetGPU, keyClockOffsetMem, keyClockLimitGPU}
var orderedKeys = append(tuningKeys, keyFan)

var paramNames = map[string][2]string{
	keyPowerLimit:     {"PowerLimit", "W"},
	keyClockOffsetGPU: {"ClockOffsetGPU", "MHz"},
	keyClockOffsetMem: {"ClockOffsetMem", "MHz"},
	keyClockLimitGPU:  {"ClockLimitGPU", "MHz"},
	keyFan:            {"Fan", "%"},
}

type daemonHandler struct {
	backendErr error
	path       string
	// Serialize profile changes, manual overrides and fan ticks.
	mu      sync.Mutex
	fans    map[int][]config.FanCurvePoint // present with nil curve = manual speed
	stopped bool
}

func (h *daemonHandler) HandleVersion() ipc.VersionResponse {
	if h.backendErr != nil {
		return ipc.VersionResponse{Err: fmt.Sprintf("backend unavailable: %s", h.backendErr)}
	}
	return ipc.VersionResponse{
		BackendName:    backend.Name(),
		BackendVersion: backend.Version(),
		DriverVersion:  backend.DriverVersion(),
	}
}

func (h *daemonHandler) HandleList(req ipc.ListRequest) ipc.ListResponse {
	if h.backendErr != nil {
		return ipc.ListResponse{Err: fmt.Sprintf("backend unavailable: %s", h.backendErr)}
	}
	targets, err := resolveIndices(req.Indices, req.All)
	if err != nil {
		return ipc.ListResponse{Err: err.Error()}
	}
	snaps := make([]gpu.Snapshot, 0, len(targets))
	for _, i := range targets {
		var s gpu.Snapshot
		s.Capture(i, devices[i])
		snaps = append(snaps, s)
	}
	return ipc.ListResponse{Devices: snaps}
}

func (h *daemonHandler) HandleTuneGet(req ipc.TuneGetRequest) ipc.TuneGetResponse {
	if h.backendErr != nil {
		return ipc.TuneGetResponse{Err: fmt.Sprintf("backend unavailable: %s", h.backendErr)}
	}
	targets, err := resolveIndices(req.Indices, req.All)
	if err != nil {
		return ipc.TuneGetResponse{Err: err.Error()}
	}
	var result []ipc.DeviceSpec
	for _, i := range targets {
		dev := devices[i]
		spec := ipc.DeviceSpec{Index: i, Name: dev.Name()}
		for _, k := range orderedKeys {
			spec.Rows = append(spec.Rows, buildSpecRow(dev, k))
		}
		result = append(result, spec)
	}
	return ipc.TuneGetResponse{Devices: result}
}

func (h *daemonHandler) HandleTuneSet(req ipc.TuneSetRequest) ipc.TuneSetResponse {
	if h.backendErr != nil {
		return ipc.TuneSetResponse{Err: fmt.Sprintf("backend unavailable: %s", h.backendErr)}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return ipc.TuneSetResponse{Err: locale.T("err.service_not_running")}
	}
	targets, err := resolveSetIndices(req.Indices, req.All)
	if err != nil {
		return ipc.TuneSetResponse{Err: err.Error()}
	}
	var result []ipc.DeviceResult
	for _, i := range targets {
		dev := devices[i]
		dr := ipc.DeviceResult{Index: i, Name: dev.Name()}
		for _, k := range orderedKeys {
			v, ok := req.Updates[k]
			if !ok {
				continue
			}
			p := paramNames[k]
			fr := ipc.FieldResult{Field: fmt.Sprintf("%s (%d%s)", p[0], v, p[1])}
			if err := h.set(i, k, v); err != nil {
				fr.Err = err.Error()
			}
			dr.Fields = append(dr.Fields, fr)
		}
		result = append(result, dr)
	}
	return ipc.TuneSetResponse{Devices: result}
}

func (h *daemonHandler) HandleTuneReset(req ipc.TuneResetRequest) ipc.TuneResetResponse {
	if h.backendErr != nil {
		return ipc.TuneResetResponse{Err: fmt.Sprintf("backend unavailable: %s", h.backendErr)}
	}
	keys := req.Keys
	if len(keys) == 0 {
		keys = orderedKeys
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return ipc.TuneResetResponse{Err: locale.T("err.service_not_running")}
	}
	targets, err := resolveSetIndices(req.Indices, req.All)
	if err != nil {
		return ipc.TuneResetResponse{Err: err.Error()}
	}
	var result []ipc.DeviceResult
	for _, i := range targets {
		dev := devices[i]
		dr := ipc.DeviceResult{Index: i, Name: dev.Name()}
		for _, k := range keys {
			fr := ipc.FieldResult{Field: fmt.Sprintf("reset %s", paramNames[k][0])}
			if err := h.reset(i, k); err != nil {
				fr.Err = err.Error()
			}
			dr.Fields = append(dr.Fields, fr)
		}
		result = append(result, dr)
	}
	return ipc.TuneResetResponse{Devices: result}
}

func resolveIndices(indices []int, all bool) ([]int, error) {
	if all && len(indices) > 0 {
		return nil, errors.New(locale.T("err.devices_conflict"))
	}
	if all || len(indices) == 0 {
		out := make([]int, len(devices))
		for i := range devices {
			out[i] = i
		}
		return out, nil
	}
	for _, i := range indices {
		if i < 0 || i >= len(devices) {
			return nil, fmt.Errorf(locale.T("err.device_range"), i, len(devices)-1)
		}
	}
	return indices, nil
}

func resolveSetIndices(indices []int, all bool) ([]int, error) {
	if len(devices) == 0 {
		return nil, errors.New(locale.T("err.no_gpus"))
	}
	if len(devices) > 1 && !all && len(indices) == 0 {
		return nil, errors.New(locale.T("err.multi_gpu"))
	}
	return resolveIndices(indices, all)
}

const na = "N/A"

func fv(v int, err error) string {
	if err != nil || v == gpu.Unavailable {
		return na
	}
	return strconv.Itoa(v)
}

func fs(v int, err error) string {
	if err != nil || v == gpu.Unavailable {
		return na
	}
	return fmt.Sprintf("%+d", v)
}

func addUnit(s, unit string) string {
	if s == na || s == "auto" {
		return s
	}
	return s + unit
}

func buildSpecRow(dev gpu.Device, key string) ipc.SpecRow {
	row := ipc.SpecRow{Key: key}
	unit := paramNames[key][1]
	switch key {
	case keyPowerLimit:
		row.Current = fv(dev.PowerLimit())
		row.Default = fv(dev.PowerLimitDefault())
		mn, mx, err := dev.PowerLimitRange()
		row.Min, row.Max = fv(mn, err), fv(mx, err)
	case keyClockOffsetGPU:
		row.Current = fs(dev.ClockOffsetGPU())
		row.Default = "+0"
		mn, mx, err := dev.ClockOffsetGPURange()
		row.Min, row.Max = fs(mn, err), fs(mx, err)
	case keyClockOffsetMem:
		row.Current = fs(dev.ClockOffsetMem())
		row.Default = "+0"
		mn, mx, err := dev.ClockOffsetMemRange()
		row.Min, row.Max = fs(mn, err), fs(mx, err)
	case keyClockLimitGPU:
		row.Current = fv(dev.ClockLimitGPU())
		mn, mx, err := dev.ClockLimitGPURange()
		row.Min, row.Max = fv(mn, err), fv(mx, err)
		row.Default = "auto" // ResetGpuLockedClocks removes the lock.
	case keyFan:
		pct, _, err := dev.FanSpeed()
		row.Current = fv(pct, err)
		row.Default, row.Min, row.Max = "auto", "0", "100"
	}
	row.Current = addUnit(row.Current, unit)
	row.Default = addUnit(row.Default, unit)
	row.Min = addUnit(row.Min, unit)
	row.Max = addUnit(row.Max, unit)
	return row
}

func (h *daemonHandler) set(i int, key string, val int) error {
	dev := devices[i]
	switch key {
	case keyPowerLimit:
		return dev.SetPowerLimit(val)
	case keyClockOffsetGPU:
		return dev.SetClockOffsetGPU(val)
	case keyClockOffsetMem:
		return dev.SetClockOffsetMem(val)
	case keyClockLimitGPU:
		return dev.SetClockLimitGPU(val)
	case keyFan:
		if val < 0 || val > 100 {
			return fmt.Errorf(locale.T("err.fan_range"), val)
		}
		if err := dev.SetFanSpeed(val); err != nil {
			return err
		}
		h.trackFan(i, nil)
		return nil
	default:
		return fmt.Errorf(locale.T("err.unknown_param"), key)
	}
}

func (h *daemonHandler) reset(i int, key string) error {
	dev := devices[i]
	switch key {
	case keyPowerLimit:
		return dev.ResetPowerLimit()
	case keyClockOffsetGPU:
		return dev.ResetClockOffsetGPU()
	case keyClockOffsetMem:
		return dev.ResetClockOffsetMem()
	case keyClockLimitGPU:
		return dev.ResetClockLimitGPU()
	case keyFan:
		if err := dev.ResetFanSpeed(); err != nil {
			return err
		}
		delete(h.fans, i)
		return nil
	default:
		return fmt.Errorf(locale.T("err.unknown_param"), key)
	}
}
