#!/usr/bin/env bash
# Seconds to schedule N one-GPU pods. Usage: benchmark.sh [scheduler] [N]
set -euo pipefail
S=${1:-gpu-topology-scheduler}; N=${2:-20}
kubectl delete pod -l bench=1 --wait >/dev/null
start=$(date +%s.%N)
for i in $(seq "$N"); do
cat <<Y
apiVersion: v1
kind: Pod
metadata: {name: bench-$i, labels: {bench: "1"}}
spec:
  schedulerName: $S
  containers:
    - {name: c, image: "registry.k8s.io/pause:3.10", resources: {limits: {nvidia.com/gpu: 1}}}
---
Y
done | kubectl apply -f - >/dev/null
kubectl wait pod -l bench=1 --for=condition=PodScheduled --timeout=120s >/dev/null
echo "$S: $N pods in $(echo "$(date +%s.%N) - $start" | bc) s (includes kubectl time)"
