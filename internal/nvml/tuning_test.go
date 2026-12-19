package nvml

import (
	"testing"

	"github.com/zhhc99/gpuctl/internal/gpu"
)

func TestPowerLimitSemantics(t *testing.T) {
	var requested uint32
	lib := &NvmlLib{
		DeviceGetEnforcedPowerLimit: func(_ DeviceHandle, value *uint32) Return {
			*value = 95000
			return SUCCESS
		},
		DeviceGetPowerManagementLimit: func(_ DeviceHandle, value *uint32) Return {
			*value = 120000
			return SUCCESS
		},
		DeviceSetPowerManagementLimit: func(_ DeviceHandle, value uint32) Return {
			requested = value
			return SUCCESS
		},
	}
	d := &Device{lib: lib}
	if err := d.SetPowerLimit(123); err != nil || requested != 123000 {
		t.Fatal(requested, err)
	}
	if v, err := d.PowerLimit(); err != nil || v != 95 {
		t.Fatalf("expected enforced power, got %d W (%v)", v, err)
	}
	// Keep the existing laptop guard, even when a setter symbol is available.
	lib.DeviceGetPowerManagementLimit = func(DeviceHandle, *uint32) Return { return ERROR_NOT_SUPPORTED }
	if err := d.SetPowerLimit(150); err == nil || requested != 123000 {
		t.Fatal("power setter called without a usable management limit")
	}
}

func TestClockRequests(t *testing.T) {
	var offsets []ClockOffset
	var minMHz, maxMHz uint32
	var reset bool
	d := &Device{lib: &NvmlLib{
		DeviceSetClockOffsets: func(_ DeviceHandle, co *ClockOffset) Return {
			offsets = append(offsets, *co)
			return SUCCESS
		},
		DeviceSetGpuLockedClocks: func(_ DeviceHandle, min, max uint32) Return {
			minMHz, maxMHz = min, max
			return SUCCESS
		},
		DeviceResetGpuLockedClocks: func(DeviceHandle) Return { reset = true; return SUCCESS },
	}}
	if err := d.SetClockOffsetGPU(-10); err != nil {
		t.Fatal(err)
	}
	if err := d.SetClockOffsetMem(2000); err != nil {
		t.Fatal(err)
	}
	if len(offsets) != 2 || offsets[0].Type != CLOCK_GRAPHICS || offsets[0].ClockOffsetMHz != -10 ||
		offsets[1].Type != CLOCK_MEM || offsets[1].ClockOffsetMHz != 2000 {
		t.Fatal(offsets)
	}
	if err := d.SetClockLimitGPU(2460); err != nil || minMHz != 0 || maxMHz != 2460 {
		t.Fatal(err, minMHz, maxMHz)
	}
	if v, err := d.ClockLimitGPU(); err == nil || v != gpu.Unavailable {
		t.Fatal("fabricated readback", v)
	}
	if err := d.ResetClockLimitGPU(); err != nil || !reset {
		t.Fatal("did not use driver reset", err)
	}
}

func TestMissingResetFunctions(t *testing.T) {
	d := &Device{lib: &NvmlLib{
		DeviceGetPowerManagementLimit: func(DeviceHandle, *uint32) Return { return SUCCESS },
		DeviceSetPowerManagementLimit: func(DeviceHandle, uint32) Return { return SUCCESS },
	}}
	for _, reset := range []func() error{d.ResetPowerLimit, d.ResetClockOffsetGPU, d.ResetClockOffsetMem, d.ResetClockLimitGPU, d.ResetFanSpeed} {
		if err := reset(); err == nil {
			t.Fatal("missing reset function reported success")
		}
	}
}
