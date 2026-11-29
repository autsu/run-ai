# Run:ai Local

Run:ai Local is an experimental single-process entry point for developing with one Kubernetes cluster and one project. It serves a browser UI and a subset of the Run:ai workload APIs. It stores each submitted `batch/v1 Job` in the configured namespace and reads the Job's status directly. A restart preserves the workload IDs and records in Kubernetes.

## Start locally

Run from `control-plane/workloads-manager` with the Go version in `go.mod` and a kubeconfig that can create, list and delete Jobs in the test namespace.

```bash
kubectl create namespace runai-local
go run ./cmd/runai-local --namespace runai-local --scheduler kubernetes
```

Open `http://127.0.0.1:8080`. The first command is needed once per cluster. Pass `--context` to select a kubeconfig context explicitly. The server binds to loopback and uses your kubeconfig identity.

## Scheduling backends

| `--scheduler` | Cluster requirements |
| --- | --- |
| `kubernetes` | A Kubernetes cluster with its default scheduler. This is the default. |
| `kueue-volcano` | Kueue with Job integration, a `LocalQueue`, and Volcano with its native PodGroup controller. Pass the `LocalQueue` name as `--queue`. |
| `kai` | A cluster with KAI and an existing KRM project namespace able to assign PodGroups. Pass the existing KAI project queue as `--queue`. |

For a disposable cluster with [Kueue](https://kueue.sigs.k8s.io/docs/getting-started/installation/) and [Volcano](https://volcano.sh/docs/gettingstarted/installation/) installed, create the example queues and restart the local process with the alternate backend.

```bash
kubectl apply -f cmd/runai-local/queues.yaml
go run ./cmd/runai-local --namespace runai-local --scheduler kueue-volcano --queue training
```

The example ClusterQueue has `100m` CPU quota. Submit the demo Job twice quickly to see one wait for admission while the other runs. Kueue manages the Job's `spec.suspend`, and Volcano binds its Pods. The local API reports the held Job as `Pending`. The backend setting applies to newly submitted Jobs. Existing Jobs retain the backend selected at creation.

The bundled queue example uses Kueue `v1beta2`. For GPU training, include `nvidia.com/gpu` in the resource flavor quotas and request a whole GPU from Kubernetes.

## API coverage

| Method | Path | Function |
| --- | --- | --- |
| `POST` | `/api/v2/workloads` | Accept one Kubernetes Job in `manifest` or `manifestBase64Encoded`. `?dryRun=true` uses Kubernetes server-side dry-run. |
| `GET` | `/api/v2/workloads/{id}` | Return the V2 workload and its manifests. |
| `GET` | `/api/v1/workloads` | List local workloads and observed phases. |
| `DELETE` | `/api/v2/workloads/{id}` | Delete the Job and its dependent objects. |

The original manifest is kept in a Job annotation and counts toward Kubernetes' metadata size limit. The local profile covers single-cluster submission, status and deletion. The regular Run:ai installation is the entry point for production identity, policy, asset and multi-cluster workflows.
