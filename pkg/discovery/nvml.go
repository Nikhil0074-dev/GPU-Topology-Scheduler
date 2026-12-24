//go:build nvml

package discovery

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/NVIDIA/go-nvml/pkg/nvml"

	"gpu-topology-scheduler/pkg/topology"
)

func busID(p nvml.PciInfo) string {
	var b []byte
	for _, c := range p.BusId {
		if c == 0 {
			break
		}
		b = append(b, byte(c))
	}
	// NVML uses an 8-digit PCI domain, sysfs uses 4.
	return strings.TrimPrefix(strings.ToLower(string(b)), "0000")
}

func numa(bus string) int {
	raw, err := os.ReadFile("/sys/bus/pci/devices/" + bus + "/numa_node")
	if err != nil {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return -1
	}
	return n
}

// NVML reads the GPUs of this host.
func NVML() ([]topology.GPU, error) {
	if r := nvml.Init(); r != nvml.SUCCESS {
		return nil, fmt.Errorf("nvml init: %s", nvml.ErrorString(r))
	}
	defer nvml.Shutdown()
	count, r := nvml.DeviceGetCount()
	if r != nvml.SUCCESS {
		return nil, fmt.Errorf("device count: %s", nvml.ErrorString(r))
	}
	out := make([]topology.GPU, count)
	devs := make([]nvml.Device, count)
	index := map[string]int{}
	for i := range out {
		d, r := nvml.DeviceGetHandleByIndex(i)
		if r != nvml.SUCCESS {
			return nil, fmt.Errorf("gpu %d: %s", i, nvml.ErrorString(r))
		}
		uuid, r1 := d.GetUUID()
		pci, r2 := d.GetPciInfo()
		temp, r3 := d.GetTemperature(nvml.TEMPERATURE_GPU)
		limit, r4 := d.GetTemperatureThreshold(nvml.TEMPERATURE_THRESHOLD_SLOWDOWN)
		ok := r1 == nvml.SUCCESS && r2 == nvml.SUCCESS && r3 == nvml.SUCCESS && r4 == nvml.SUCCESS
		// Uncorrected ECC errors mark the GPU unhealthy; unsupported ECC is ignored.
		if ecc, r := d.GetTotalEccErrors(nvml.MEMORY_ERROR_TYPE_UNCORRECTED, nvml.VOLATILE_ECC); r == nvml.SUCCESS && ecc > 0 {
			ok = false
		}
		name, _ := d.GetName()
		power, _ := d.GetPowerUsage()
		gen, _ := d.GetCurrPcieLinkGeneration()
		bus := busID(pci)
		devs[i], index[bus] = d, i
		out[i] = topology.GPU{UUID: uuid, Model: name, TempC: float64(temp), LimitC: float64(limit),
			PowerW: float64(power) / 1000, Healthy: ok, PCIBus: bus, PCIeGen: gen, NUMA: numa(bus)}
	}
	for i, d := range devs {
		seen := map[int]bool{}
		for link := 0; link < nvml.NVLINK_MAX_LINKS; link++ {
			state, r := d.GetNvLinkState(link)
			if r != nvml.SUCCESS || state != nvml.FEATURE_ENABLED {
				continue
			}
			out[i].NVLink = true
			if kind, r := d.GetNvLinkRemoteDeviceType(link); r == nvml.SUCCESS && kind == nvml.NVLINK_DEVICE_TYPE_SWITCH {
				out[i].Switch = true
				continue
			}
			if remote, r := d.GetNvLinkRemotePciInfo(link); r == nvml.SUCCESS {
				if j, found := index[busID(remote)]; found && !seen[j] {
					seen[j] = true
					out[i].Peers = append(out[i].Peers, j)
				}
			}
		}
	}
	return out, nil
}
