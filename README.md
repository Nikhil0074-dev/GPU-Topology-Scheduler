# GPU Topology Scheduler

GPU Topology Scheduler is a Kubernetes scheduler plugin and supporting toolset for placing GPU workloads using more than aggregate GPU count. It considers GPU health and thermal headroom, NVLink connectivity, MIG resources, InfiniBand/topology locality, and workload constraints. The repository also includes a GPU inventory exporter, an advisor that emits Kubernetes events, a simulation API and dashboard, and example manifests.

## Capabilities

- **Topology-aware placement:** scores candidate nodes using NVLink, thermal headroom, packing, and group locality.
- **Hard placement checks:** can reject nodes with stale telemetry, insufficient headroom, unhealthy or mismatched GPUs, missing required NVLink, or no active InfiniBand port when required.
- **MIG resources:** supports Kubernetes device-plugin resource names such as `nvidia.com/mig-1g.10gb` when the cluster advertises those resources.
- **Gang scheduling:** PodGroup support allows group members to wait together for the configured minimum and releases the group after timeout.
- **Queue quotas:** QueuePolicy resources define a GPU quota; pods select a queue with a label. This is quota enforcement, not proportional fair sharing.
- **Advisor events:** reports thermal throttle risk, topology changes, and possible preemption candidates. It provides advice only; it does not evict pods.
- **Simulation:** injects overheating or GPU faults, compares plugin placement with a first-fit baseline, and reports capacity and fragmentation.
- **Metrics:** the exporter exposes GPU temperature, power, thermal headroom, and NVLink status in Prometheus format.

## How scheduling works

The exporter publishes an inventory snapshot as a Kubernetes node annotation. The scheduler plugin reads this inventory as part of scheduling and uses Kubernetes scheduling extension points, including queue ordering, filtering, scoring, reservation, permit, and post-bind explanation.

A simplified flow is:

```text
Mock or NVML exporter
        │
        ├── node inventory annotation
        └── Prometheus metrics
                 │
                 ▼
       GPU Topology scheduler plugin
                 │
                 ├── hard constraint checks
                 ├── node scoring and selection
                 └── placement events/explanations

Advisor ── emits Kubernetes warning events; never evicts
API/dashboard ── reads live cluster data or simulated data
```

Default single-pod scores use NVLink, thermal, and packing terms, renormalized across available weights. Pod-group scoring also uses locality. For groups, the topology scoring helper prefers a leaf with already-placed peers; peers on another leaf under the same spine contribute partial locality. The plugin configuration defaults `minHeadroomC` to `12`.

The scheduler chooses a **node**, not individual physical GPU devices. The NVIDIA device plugin and its runtime handle device allocation inside the scheduled pod.

## Components

| Component | Location | Purpose |
|---|---|---|
| Scheduler binary | `cmd/scheduler/` | Starts Kubernetes scheduler with the `GPUTopology` plugin registered |
| Exporter | `cmd/exporter/` | Publishes simulated or NVML GPU inventory and Prometheus metrics |
| Advisor | `cmd/controller/` | Emits thermal, topology-drift, and preemption-advice events |
| API and dashboard | `cmd/api/`, `pkg/api/` | Serves topology, simulation, placement history, settings, and UI |
| Scheduling plugin | `pkg/plugins/` | Kubernetes scheduler extension points and queue/group behavior |
| Topology model | `pkg/topology/` | Inventory parsing, hard checks, scoring, and locality helpers |
| Simulator | `pkg/simulator/` | Simulated placement, baseline comparison, capacity, and fragmentation |
| History | `pkg/history/` | JSONL placement log or optional PostgreSQL-backed storage |
| Web frontend | `frontend/` | Next.js pages for topology, jobs, MIG, network, placements, policies, simulator, and thermal views |
| Kubernetes resources | `deploy/` | CRDs, exporter manifest, Helm chart, and monitoring configuration |

## Requirements

For the Go code and mock-cluster walkthrough:

- Go 1.22 or newer.
- Docker, kind, and kubectl.
- Bash, curl, and sed for `hack/deps.sh` (Linux, macOS, or WSL is convenient).
- Network access for Go module and container image downloads.

For the frontend, use Node.js/npm. For real GPU discovery, use Linux GPU worker nodes configured with the NVIDIA GPU Operator/device plugin and the permissions/runtime required by NVML. For PostgreSQL placement history, provide a PostgreSQL URL through `DATABASE_URL`.

The dependency preparation script adds Kubernetes staging-module replacements for Kubernetes 1.31.4 and fetches the NVML and PostgreSQL Go modules before tidying dependencies. Run it before building or testing from a clean checkout:

```bash
bash hack/deps.sh
```

## Build and test

Prepare Go dependencies first:

```bash
bash hack/deps.sh
```

Run unit tests and static analysis:

```bash
go test ./...
go vet ./...
```

Build all command binaries locally:

```bash
go build ./cmd/...
```

The Dockerfile uses a multi-stage build and compiles with the `nvml` build tag. The repository report says the Docker image build has not been verified, so treat an image build as a check to perform in your environment rather than an established result.

Run the frontend locally:

```bash
cd frontend
npm ci
npm run dev
```

The package also defines `npm run build` and `npm start`. No frontend test script is declared in `frontend/package.json`.

## Run a mock kind cluster

These commands are for a Bash-compatible shell. The sample scheduler config contains `/tmp/gts.kubeconfig`; if you are not running in an environment where that path exists, update `config/scheduler-config.yaml` to point to the kubeconfig you create.

### 1. Prepare dependencies and create the cluster

```bash
bash hack/deps.sh
go test ./pkg/topology/
kind create cluster --name gts --config config/kind.yaml
kind get kubeconfig --name gts > /tmp/gts.kubeconfig
export KUBECONFIG=/tmp/gts.kubeconfig
```

`config/kind.yaml` defines one control-plane node and four workers. Re-export `KUBECONFIG` in each new terminal that runs `kubectl` or a component that uses the client-go defaults.

### 2. Install the custom resources

```bash
kubectl apply -f deploy/crds/
```

### 3. Start the mock exporter and scheduler

In separate terminals, with `KUBECONFIG` set in both:

```bash
go run ./cmd/exporter -mode=mock
```

```bash
go run ./cmd/scheduler --config=config/scheduler-config.yaml
```

The mock exporter annotates worker nodes with synthetic GPU data and advertises simulated resource capacity. One simulated worker is assigned a high temperature so the scheduler can demonstrate thermal rejection. This does not represent a physical GPU or a running training workload.

### 4. Submit a sample pod

In another terminal with the same `KUBECONFIG`:

```bash
kubectl apply -f examples/train.yaml
kubectl get pod train-8gpu -o wide
kubectl describe pod train-8gpu
```

The pod requests eight `nvidia.com/gpu` resources and selects `gpu-topology-scheduler`. Inspect its Events for placement or rejection explanations. In a mock cluster, scheduling behavior is a control-plane simulation; the pause container does not perform GPU work.

To remove the cluster after testing:

```bash
kind delete cluster --name gts
```

## GPU workload requirements

The scheduler reads requirements from Kubernetes resource requests/limits and the pod's labels and annotations. Examples in this repository include:

| Requirement | Example | Meaning |
|---|---|---|
| Scheduler selection | `spec.schedulerName: gpu-topology-scheduler` | Sends the pod to this scheduler profile |
| Whole GPUs | `nvidia.com/gpu: 8` | Requests eight GPU resources from Kubernetes |
| MIG instance | `nvidia.com/mig-1g.10gb: 1` | Requests one advertised MIG profile |
| GPU model | `gpu.topology/model: H100` | Requires a matching model string |
| NVLink | `gpu.topology/require-nvlink: "true"` | Requires NVLink when the workload needs multiple GPUs |
| Minimum thermal headroom | `gpu.topology/min-headroom: "15"` | Overrides the minimum required temperature margin in Celsius |
| Active InfiniBand | `gpu.topology/require-infiniband: "true"` | Requires an active InfiniBand port |
| Required rails | `gpu.topology/require-rails: "0,1"` | Requires listed rails to be available in topology metadata |
| Pod group | `scheduling.example.com/pod-group: <group>` | Associates a pod with a PodGroup |
| Queue | `scheduling.example.com/queue: <queue>` | Associates a pod with a QueuePolicy quota |

Example GPU pod:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: train-8gpu
  annotations:
    gpu.topology/model: H100
    gpu.topology/require-nvlink: "true"
    gpu.topology/min-headroom: "15"
spec:
  schedulerName: gpu-topology-scheduler
  containers:
    - name: worker
      image: registry.k8s.io/pause:3.10
      resources:
        limits:
          nvidia.com/gpu: 8
```

The example uses a pause image for scheduler demonstration; replace it with an appropriate workload image for a real GPU deployment and configure the NVIDIA runtime/device plugin accordingly.

For real NVML mode, label each GPU node with topology data expected by the exporter. The current exporter reads `gpu.topology/leaf`, `gpu.topology/spine`, and `gpu.topology/rails` node labels; it detects active InfiniBand ports from the host. For example:

```bash
kubectl label node <gpu-node> gpu.topology/leaf=leaf-01
kubectl label node <gpu-node> gpu.topology/spine=spine-01
kubectl label node <gpu-node> gpu.topology/rails=0.1.2.3
```

The exporter DaemonSet manifest also assumes the NVIDIA runtime and GPU Operator labels. Review `deploy/kubernetes/exporter.yaml` and its RBAC before applying it to a cluster.

## Gang scheduling and queues

The CRD definitions are in `deploy/crds/`:

- **PodGroup** is namespaced and includes `minAvailable` and optional scheduling timeout fields.
- **QueuePolicy** is cluster-scoped and defines `gpuQuota`.

A gang example is in `examples/gang.yaml`. It creates a PodGroup and a two-worker Job whose pods use the group's label. Apply it after installing the CRDs and starting the scheduler:

```bash
kubectl apply -f examples/gang.yaml
kubectl get podgroups,pods
```

For quota scheduling, create a QueuePolicy and label workloads with the corresponding queue name. Inspect `examples/` and `deploy/crds/` for the resource shapes. Quota tracking is not a full fair-sharing implementation; proportional fair sharing is listed as not built in the project report.

## Dashboard and simulation

### Demo mode

Demo mode uses a virtual set of nodes and does not need a Kubernetes cluster:

```bash
go run ./cmd/api -demo
```

Open `http://localhost:8080`. The dashboard includes simulated topology, placement explanations, fault injection, first-fit comparison, fragmentation/capacity results, and planning/history features. Simulation output is not a real scheduling benchmark.

### Live-cluster mode

With `KUBECONFIG` pointing at a cluster and suitable read permissions:

```bash
go run ./cmd/api
```

For remote access, configure a token and listen address explicitly:

```bash
export GTS_TOKEN="$(openssl rand -hex 16)"
go run ./cmd/api -addr 0.0.0.0:8080
```

Enter the same token in the dashboard. The API requires a bearer token for API routes when `GTS_TOKEN` is set, and refuses a non-loopback listen address if no token is configured. The built-in server does not provide TLS. Put it behind a properly configured TLS proxy before exposing it beyond a trusted network. The token is shared; the project does not implement user accounts, roles, or per-user permissions.

The API flags include:

- `-demo`: use simulated nodes instead of the live Kubernetes API.
- `-addr`: HTTP listen address, default `127.0.0.1:8080`.
- `-history`: JSONL placement-history file, default `placements.jsonl`.

If `DATABASE_URL` is set, the API uses PostgreSQL-backed placement history instead of the JSONL file. In a container, mount persistent storage if using a file-backed history that must survive restarts.

## Monitoring and placement history

The exporter serves Prometheus metrics on port `9500`, at `/metrics`:

```bash
curl http://localhost:9500/metrics | grep -E 'gpu_|nvlink_'
```

Prometheus configuration and an example Grafana dashboard are in `deploy/monitoring/`. The repository report says the Grafana dashboard has not been tested in Grafana and alert delivery is not implemented.

The API stores live placement events and exposes them at `/api/v1/placements`. By default, file-backed history is written to `placements.jsonl`; set `-history` to change the path or set `DATABASE_URL` to use PostgreSQL.

## Build and deploy

### Build the container image

Run the dependency preparation script before building:

```bash
bash hack/deps.sh
docker build -t gpu-topology:0.8.0 .
```

The image build and NVML runtime path are not documented as verified. Check the build and runtime on a compatible Linux host before relying on them.

### Deploy exporter to GPU nodes

Install the NVIDIA GPU Operator/device plugin and review the permissions and node selectors in `deploy/kubernetes/exporter.yaml`. Update the image reference to your registry, then apply the manifest:

```bash
kubectl apply -f deploy/kubernetes/exporter.yaml
```

This manifest deploys the exporter DaemonSet; it does not install the scheduler, NVIDIA GPU Operator, or GPU drivers.

### Install the Helm chart

The chart is located at `deploy/helm/gpu-topology-scheduler/`. Example mock-mode installation for kind:

```bash
docker build -t gpu-topology:0.8.0 .
kind load docker-image gpu-topology:0.8.0 --name gts
helm install gts deploy/helm/gpu-topology-scheduler \
  --namespace gts --create-namespace \
  --set mockExporter=true
kubectl -n gts port-forward deploy/gts-api 8080
```

Chart defaults are in `values.yaml`. Helm/RBAC deployment is listed as unverified in `docs/REPORT.md`; validate rendered manifests and permissions in a test cluster before production use.

## Configuration reference

| Setting | Location | Purpose |
|---|---|---|
| `minHeadroomC` | `config/scheduler-config.yaml` and Helm values | Minimum thermal headroom in Celsius; current default is `12` |
| `weights` | `GPUTopology` plugin args | Optional scoring weights for NVLink, locality, thermal, and packing |
| `KUBECONFIG` | Environment | Kubernetes client configuration for exporter, scheduler, controller, and live API |
| `NODE_NAME` | Exporter environment | Node inspected by the exporter in NVML mode |
| `GTS_TOKEN` | API environment | Shared bearer token for API routes and protection of non-loopback listening |
| `DATABASE_URL` | API environment | Optional PostgreSQL storage for placement history |
| `-mode` | Exporter flag | `mock` or `nvml`; default is `mock` |
| `-demo` | API flag | Run without a Kubernetes cluster using virtual nodes |
| `-history` | API flag | Select JSONL history path when PostgreSQL is not configured |

Scoring weights can be customized in the plugin arguments in `config/scheduler-config.yaml`. Example values:

```yaml
args:
  minHeadroomC: 12
  weights:
    nvlink: 20
    locality: 50
    thermal: 25
    packing: 5
```

Check the configuration schema and chart templates before applying changes; the dashboard's custom weights operate in simulation and do not modify the running scheduler.

## Limitations and safety notes

- Mock inventory is simulated; it does not establish GPU health, device allocation, training, or inference behavior on hardware.
- Real kubelet/container execution and real GPU scheduling have not been verified in the project report.
- The NVML code path, Docker build, Helm chart/RBAC, and Grafana dashboard are listed as untested. Performance measurements do not exist.
- Rail support currently checks a required-rail constraint; rail-aware scoring and congestion scoring are not implemented.
- Fair sharing, user accounts/roles, policy editing in the frontend, and alert delivery are not implemented according to the report.
- Advisor output is advice through events only. It never evicts workloads.
- The API server has no built-in TLS. A shared token is not a substitute for user identity or role-based authorization.
- The scheduler selects nodes; Kubernetes' device plugin performs physical device allocation.
- The sample `pause` workload is only for scheduling demonstrations and performs no GPU work.
- Do not treat synthetic results or the included benchmark script as performance claims. The benchmark includes kubectl timing and first removes pods labeled `bench=1` in the selected cluster.

Read [`docs/REPORT.md`](docs/REPORT.md) for project evidence, implemented scope, and untested areas.

## Repository layout

```text
.
├── cmd/
│   ├── api/          # Dashboard/API server
│   ├── controller/   # Advisor event loop
│   ├── exporter/     # Mock/NVML inventory and metrics exporter
│   └── scheduler/    # Kubernetes scheduler entrypoint
├── config/           # kind and scheduler configuration
├── deploy/
│   ├── crds/         # PodGroup and QueuePolicy CRDs
│   ├── helm/         # Helm chart
│   ├── kubernetes/   # Exporter RBAC and DaemonSet
│   └── monitoring/   # Prometheus config, alerts, Grafana dashboard
├── docs/             # Project report and evidence files
├── examples/         # GPU pod, gang, MIG, and training manifests
├── frontend/         # Next.js dashboard pages
├── hack/             # Dependency setup script
├── pkg/
│   ├── advisor/      # Thermal/drift/preemption advice
│   ├── discovery/    # Mock and NVML discovery
│   ├── history/      # File/PostgreSQL placement history
│   ├── plugins/      # Scheduler plugin and queue/gang logic
│   ├── simulator/    # Simulated placement and comparisons
│   └── topology/     # Inventory and scoring logic
└── scripts/          # Benchmark helper
```
