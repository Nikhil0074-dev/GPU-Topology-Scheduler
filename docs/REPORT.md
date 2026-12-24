# GPU Topology Scheduler: Project Report

## Aim
Place GPU pods using health, thermal headroom, NVLink, InfiniBand leaf and MIG information, not GPU count alone.

## Architecture
    mock or NVML exporter -> node annotation -> scheduler plugin -> pod binding
                                             -> advisor (events only)
                                             -> API, simulator, dashboard

Scheduler stages: QueueSort, PreFilter (requirements, gang size, quota), Filter (hard rules),
PreScore (leaf locality), Score, Reserve, Permit (gang), PostBind (explanation).

## Scoring
Single node: (0.35 NVLink + 0.20 thermal + 0.15 packing) / 0.70.
With a pod group: (0.30 NVLink + 0.35 locality + 0.15 thermal + 0.10 packing) / 0.90.
Thermal score is 5 x headroom, limited to 0..100.

## Screenshots (simulated data)
![Dashboard with fault simulation](images/dashboard-login.png)

## Evidence
- Unit tests cover scoring, hard rules, victim selection and the simulator.
- [Scheduling run](e2e-results.txt): single, MIG, gang and quota cases on a real API server with fake nodes.
- [Advisor run](advisor-results.txt): preemption advice given, nothing evicted. Fake pods, so no containers ran.

## Not tested
Kubelets and containers, Helm chart and RBAC, Docker image, hack/deps.sh, NVML code, real GPUs.
No performance measurements exist.

## Not built
policy editing in the Next.js frontend, Redis, user accounts and roles (there is one shared API token), Grafana testing, alert delivery, fair sharing,
most policy CRDs, rail-aware scoring (only a required-rail check), congestion scoring, chaos tests.

## Likely viva questions
- Does the plugin choose physical GPUs? No. The device plugin does; this chooses the node.
- How is a partial gang prevented? Pods wait at Permit holding capacity; on timeout the group is released.
- Is it faster for training? Not measured. That needs GPU hardware and NCCL benchmarks.
