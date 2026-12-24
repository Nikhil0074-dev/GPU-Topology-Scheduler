#!/usr/bin/env bash
# k8s.io/kubernetes needs a replace line for every staging module
set -euo pipefail
V=1.31.4
for m in $(curl -fsSL https://raw.githubusercontent.com/kubernetes/kubernetes/v$V/go.mod |
  sed -n 's|.*k8s.io/\([a-z0-9-]*\) => ./staging.*|\1|p'); do
  go mod edit -replace "k8s.io/$m=k8s.io/$m@v0.${V#1.}"
done
go mod edit -require "k8s.io/kubernetes@v$V"
go get github.com/NVIDIA/go-nvml@v0.12.4-1
go get github.com/lib/pq@v1.10.9
go mod tidy
