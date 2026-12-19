package gpu

const Unavailable int = -0x7FFFFFFF

type Snapshot struct {
	Index int
	Name  string
	BusID string

	UtilizationGPU int
	UtilizationMem int
	ClockGpu       int // MHz
	ClockMem       int // MHz
	MemTotal       int // Byte
	MemUsed        int // Byte
	Power          int // Watt
	Temperature    int // Celsius
	FanPct         int
	FanRPM         int
}

func (d *Snapshot) Capture(index int, dev Device) {
	d.Index = index
	d.Name = dev.Name()
	d.BusID = dev.PCIBusID()
	d.UtilizationGPU, d.UtilizationMem, _ = dev.Utilization()
	d.ClockGpu, d.ClockMem, _ = dev.Clocks()
	d.MemTotal, _, d.MemUsed, _ = dev.Memory()
	d.Power, _ = dev.Power()
	d.Temperature, _ = dev.Temperature()
	d.FanPct, d.FanRPM, _ = dev.FanSpeed()
}
