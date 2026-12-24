//go:build !nvml

package discovery

import (
	"errors"

	"gpu-topology-scheduler/pkg/topology"
)

func NVML() ([]topology.GPU, error) { return nil, errors.New("build with -tags nvml") }
