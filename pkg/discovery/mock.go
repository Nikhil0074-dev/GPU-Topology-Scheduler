package discovery

import (
	"fmt"

	"gpu-topology-scheduler/pkg/topology"
)

// Mock returns 8 simulated H100 GPUs behind an NVSwitch.
func Mock(node string, temp float64) []topology.GPU {
	var out []topology.GPU
	for i := 0; i < 8; i++ {
		out = append(out, topology.GPU{
			UUID: fmt.Sprintf("GPU-%s-%d", node, i), Model: "H100 (simulated)",
			TempC: temp, LimitC: 83, PowerW: 300, Healthy: true,
			NVLink: true, Switch: true, PCIeGen: 5, NUMA: i / 4,
		})
	}
	return out
}
