# Combined control-plane binary

The experimental binary runs the original `workloads`, `workloads-manager`,
`workloads-helper`, `temp-backend-settings`, `org-unit-service`, `cluster-service`,
`authorization`, `policy-service`, `tenants-manager`, `bff-service` and their helper jobs
on one HTTP listener.
It applies the embedded PostgreSQL
migrations to the `workloads`, `workloads_manager`, `backend`,
`org_unit_service`, `cluster_service`, `authorization`, `policies` and
`tenants_manager` and `bff_service` schemas.
Use a disposable database when testing the binary.

Build from this directory with Go 1.27.4, Node.js 22+ and npm 10+.
The build embeds the original Vue frontend and serves it on the API listener.

```sh
make build BINARY=/tmp/runai
python3 smoke_test.py /tmp/runai --with-frontend
```

For an API-only build, run `go build -o /tmp/runai .`.

The smoke test uses `initdb`, `pg_ctl` and `psql` in the directory reported
by `pg_config --bindir`. Pass `--pg-bin` to select another PostgreSQL
installation. The test submits a Kubernetes Job manifest through the original
HTTP API, exercises the Agent polling and receipt API, and checks the task in
all three PostgreSQL workload tables. The original project and cluster APIs
read the project, department, cluster, node pool and tenant seeded in PostgreSQL.
The test checks a denied request, an administrator submission, a policy lookup
and an Agent receipt through the original services. With `--with-frontend`
it also reads the original index, a JavaScript asset and a browser route
from the binary. The browser API returns boot configuration and persists tenant UI
settings in PostgreSQL.

Set `KEYCLOAK_HOST` to the Keycloak base URL to enable the original
`identity-manager` routes and the `identity_manager` PostgreSQL schema.
Provide `KEYCLOAK_ADMIN_USERNAME` and `KEYCLOAK_ADMIN_PASSWORD` as files
under `SECRETS_MOUNT_PATH`. For an existing local realm, set
`RUNAI_IDENTITY_REALM` and `APP_URL`. Use `NOTIFY_ENABLED=false` when
running the local experiment without the notification service. To exercise
OIDC discovery in the smoke test, create a temporary `smoke` realm in the
configured Keycloak instance and add `--with-identity`.

To run against an existing PostgreSQL instance, set `DB_HOST`, `DB_USER` and
the usual connection options `DB_NAME`, `DB_PORT`, `DB_PASSWORD` and
`DB_SSL_MODE`. The default database name is `backend`. Provide the original
service URLs for the remaining dependencies and configure the event bus with
`PUBSUB_TYPE` and `PUBSUB_URL`.

The listener defaults to `127.0.0.1:8080`. Set `RUNAI_LISTEN_ADDRESS` to
change the trusted loopback address or port used for service-to-service calls.
Set `RUNAI_PUBLIC_LISTEN_ADDRESS` to a second loopback address and use it for
browser traffic and external API clients. This listener uses the original
`gateway-hub` to validate Keycloak access tokens and populate the API identity
headers. It exposes the configured identity and workload routes and serves the
embedded frontend.

The gateway smoke test uses a test realm named `smoke` with a confidential
OpenID Connect client that supports the password grant and includes
`tenant_id=1` in access tokens. To run it, add `--with-identity` and
`--gateway-credentials <file>` to the smoke command. Use a temporary user and
pass `client_id`, `client_secret`, `username`, and `password` in the JSON file.

## Workload dispatch in the same process

Point `KUBECONFIG` at the worker cluster, or use the pod's in-cluster credentials.
Set `RUNAI_AGENT_SECRET_FILE` to the Agent JSON secret containing `CLUSTER_ID`,
`CLIENT_NAME`, and `CLIENT_SECRET`. The embedded Agent obtains a token from the
configured Keycloak realm through the public listener. With `RUNAI_DROMOS_CERT_DIR`
set, the same process also runs the original `anyworkload-controller` with Dromos.
Set `CERT_DIR` for the Agent project webhook. Those directories must contain
`tls.crt` and `tls.key`. The embedded controller uses webhook port 9444 and
metrics port 9401. Apply the original `WorkloadRunner` CRD, and apply
`RestartRequest` when restart support is enabled. Apply the Workload-Map
`Karta` CRD at the version pinned by the Run:ai cluster chart. Set
`RUNAI_EMBED_KARTA=true` to run the original Workload-Map operator in the same
binary, or use the standalone operator supplied by the chart. Use the
Workload-Map operator's Kubernetes permissions for the embedded instance.
Dromos waits for a ready Karta definition for the submitted workload kind.

For a worker cluster managed separately, the same executable provides
`runai agent` and `runai anyworkload-controller` entry points. The latter also
accepts `RUNAI_EMBED_KARTA=true`. Supply the Agent's control-plane URL via its
original `ENDPOINT` setting in this mode.

For an alternative scheduler, set `USE_NAMESPACE_PROJECT_LABELS=true` and
label each preprovisioned workload namespace with `runai/project-id` equal to
its Run:ai project ID. Keep the configured project namespace in the control
plane consistent with this label. This mode has the Agent use those namespaces
and skip KAI department, project, topology, and node-pool reconciliation.
Kueue queue admission and Volcano scheduling can be selected on a native Job
using the queue-name label on the Job and `spec.template.spec.schedulerName: volcano`.
If the Run:ai pod admission webhook enforces the default scheduler, add
`runai/alternate-scheduler-name: volcano` to the workload namespace.

Set `RUNAI_ENABLE_STATUS_SYNC=true` to start the original
`external-workload-integrator` and `cluster-sync` workers in the same process.
Apply the original `ExternalWorkload` CRD. With namespace-based projects, also
set `runai/queue`, `runai/department-id`, and `runai/department-name` on the
namespace for the workload's project and department. In this mode Cluster Sync
reports native workloads through ExternalWorkload and watches the related
Pods and WorkloadRunners. The workers serve metrics on ports 9403 and 9402.

## Workload recovery with Heimdall

Set `RUNAI_ADVICE_MODE=action` to run the original
`advice-restart-controller` in the same Kubernetes manager as
`anyworkload-controller`. Set it to `log` to observe recommendations before
allowing the controller to create restart requests. In the combined process
also set `RUNAI_DROMOS_CERT_DIR`. The same setting works with the
`runai anyworkload-controller` subcommand for a separately managed worker
cluster. Leave `RESTART_ENABLED` at its default of `true`.

Deploy [Mission Control autonomous job recovery in Run:ai mode](https://docs.nvidia.com/mission-control/docs/nmc-software-installation-guide/latest/are-install/are-install.html#run-ai-mode-deployment)
to collect training signals and write `Advice` objects in the workload
cluster. Label the jobs it should track with `heimdall.nvidia.com/workflow-id`.
For the embedded controller, install the `Advice` and
`RestartRequest` CRDs and use a Kubernetes identity with the permissions
granted by the original advice-restart-controller and anyworkload-controller
roles. Run only one advice-restart-controller for the same workloads.

When the detector recommends a restart, the embedded controller resolves
the child job to its owning `WorkloadRunner`, creates a `RestartRequest`,
and forwards any node exclusions in the advice. The restart reconcilers
remove the old child and the workload controller creates its replacement.
`RESTART_LIMIT` controls successful advice-driven restarts per workload.
`MAX_RETRIES_PER_ADVICE` bounds failed requests per recommendation. Both
default to three. Jobs managed only by Kubernetes continue to use their
native Job retry policy.

## Node health checks

`runai node-health run` uses the original NVIDIA Health Validation toolkit
to collect data on the Linux node where the command runs and evaluate it
with NVIDIA's catalog. The `node-health` subcommand is available in Linux
builds with `CGO_ENABLED=1`. GPU measurements require access to the node's
NVIDIA driver and hardware.

The evaluator accepts the original Health Validation `ObservationBatch`
JSON. It can run without a GPU, for example to replay observations from
an earlier check. The architecture selects the catalog's applicable
checks and thresholds. The command emits the upstream JSON verdict.

```sh
runai node-health collect > observations.json
runai node-health evaluate --architecture GB200 --file observations.json
```
