package daemon

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/zhhc99/gpuctl/internal/config"
	"github.com/zhhc99/gpuctl/internal/ipc"
	"github.com/zhhc99/gpuctl/internal/locale"
)

func (h *daemonHandler) loadOnStart() {
	if _, err := os.Stat(h.path); os.IsNotExist(err) {
		return
	}
	resp := h.HandleLoad()
	printDeviceResults(resp.Devices)
	if resp.Err != "" {
		fmt.Fprintf(os.Stderr, "daemon: %s\n", resp.Err)
	}
}

func (h *daemonHandler) HandleLoad() ipc.LoadResponse {
	h.mu.Lock()
	defer h.mu.Unlock()
	name, err := config.Active(h.path)
	if err != nil {
		return ipc.LoadResponse{Err: err.Error()}
	}
	profiles, err := config.Load(h.path)
	if err != nil {
		return ipc.LoadResponse{Err: err.Error()}
	}
	profile, err := profiles.Lookup(name)
	if err != nil {
		return ipc.LoadResponse{Err: err.Error()}
	}
	return h.applyProfile(name, profile)
}

func (h *daemonHandler) HandleProfile(req ipc.ProfileRequest) ipc.ProfileResponse {
	h.mu.Lock()
	defer h.mu.Unlock()
	var resp ipc.ProfileResponse
	profiles, err := config.Load(h.path)
	if err != nil {
		resp.Err = err.Error()
		return resp
	}
	if req.Name == "" {
		resp.Profiles = slices.Sorted(maps.Keys(profiles))
		resp.Active, err = config.Active(h.path)
		if err != nil {
			resp.Err = err.Error()
		}
		return resp
	}

	profile, err := profiles.Lookup(req.Name)
	if err != nil {
		resp.Err = err.Error()
		return resp
	}
	if err := config.SaveActive(h.path, req.Name); err != nil {
		resp.Err = locale.T("err.save_profile", err)
		return resp
	}
	resp.Active = req.Name
	resp.LoadResponse = h.applyProfile(req.Name, profile)
	return resp
}

func (h *daemonHandler) applyProfile(name string, profile config.Profile) ipc.LoadResponse {
	if h.stopped {
		return ipc.LoadResponse{Err: locale.T("err.service_not_running")}
	}
	if h.backendErr != nil {
		return ipc.LoadResponse{Err: fmt.Sprintf("backend unavailable: %s", h.backendErr)}
	}
	var resp ipc.LoadResponse
	var errs []error
	for i, dev := range devices {
		node, ok := profile[dev.Name()+" | "+dev.PCIBusID()]
		if !ok {
			continue
		}
		p, err := config.DecodeDevice(node)
		if err != nil {
			errs = append(errs, fmt.Errorf("GPU %d: %w", i, err))
		}
		dr := ipc.DeviceResult{Index: i, Name: dev.Name()}
		add := func(field string, err error) {
			f := ipc.FieldResult{Field: field}
			if err != nil {
				f.Err = err.Error()
			}
			dr.Fields = append(dr.Fields, f)
		}
		for _, key := range tuningKeys {
			v, present := p.Values[key]
			param := paramNames[key]
			switch {
			case !present && err == nil: // A typo must not trigger implicit resets.
				add("reset "+param[0], h.reset(i, key))
			case v != nil:
				add(fmt.Sprintf("%s (%d%s)", param[0], *v, param[1]), h.set(i, key, *v))
			}
		}
		switch {
		case p.FanControl != nil && *p.FanControl:
			curve, err := p.FanCurve()
			if err == nil {
				h.trackFan(i, curve)
				err = applyCurve(i, curve)
			}
			add("FanCurve", err)
		case p.FanControl != nil:
			add("Fan (auto)", h.reset(i, keyFan))
		}
		resp.Devices = append(resp.Devices, dr)
	}
	if len(errs) != 0 {
		resp.Err = errors.Join(errs...).Error()
	} else if len(resp.Devices) == 0 {
		resp.Err = locale.T("err.no_match", name)
	}
	return resp
}

func (h *daemonHandler) trackFan(i int, curve []config.FanCurvePoint) {
	if h.fans == nil {
		h.fans = make(map[int][]config.FanCurvePoint)
	}
	h.fans[i] = curve
}

func applyCurve(i int, curve []config.FanCurvePoint) error {
	temp, err := devices[i].Temperature()
	if err != nil {
		return err
	}
	return devices[i].SetFanSpeed(config.InterpolateFan(curve, temp))
}

func (h *daemonHandler) runFanLoop(quit <-chan struct{}) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-quit:
			return
		case <-ticker.C:
			h.adjustFans()
		}
	}
}

func (h *daemonHandler) adjustFans() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return
	}
	for i, curve := range h.fans {
		if curve != nil {
			_ = applyCurve(i, curve)
		}
	}
}

func (h *daemonHandler) stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stopped = true
	for i := range h.fans {
		if err := h.reset(i, keyFan); err != nil {
			fmt.Fprintf(os.Stderr, "GPU %d: reset fan: %v\n", i, err)
		}
	}
}
