# Combined control-plane binary

The experimental binary runs the original `workloads`, `workloads-manager`,
`workloads-helper`, `temp-backend-settings`, `org-unit-service`, `cluster-service`,
`authorization`, `policy-service`, `tenants-manager` and their helper jobs on one HTTP listener.
It applies the embedded PostgreSQL
migrations to the `workloads`, `workloads_manager`, `backend`,
`org_unit_service`, `cluster_service`, `authorization`, `policies` and
`tenants_manager` schemas.
Use a disposable database when testing the binary.

Build from this directory with Go 1.27.4.

```sh
go build -o /tmp/runai .
python3 smoke_test.py /tmp/runai
```

The smoke test uses `initdb`, `pg_ctl` and `psql` in the directory reported
by `pg_config --bindir`. Pass `--pg-bin` to select another PostgreSQL
installation. The test submits a Kubernetes Job manifest through the original
HTTP API, exercises the Agent polling and receipt API, and checks the task in
all three PostgreSQL workload tables. The original project and cluster APIs
read the project, department, cluster, node pool and tenant seeded in PostgreSQL.
The test checks a denied request, an administrator submission, a policy lookup
and an Agent receipt through the original services.

To run against an existing PostgreSQL instance, set `DB_HOST`, `DB_USER` and
the usual connection options `DB_NAME`, `DB_PORT`, `DB_PASSWORD` and
`DB_SSL_MODE`. The default database name is `backend`. Provide the original
service URLs for the remaining dependencies and configure the event bus with
`PUBSUB_TYPE` and `PUBSUB_URL`.

The listener defaults to `127.0.0.1:8080`. Set `RUNAI_LISTEN_ADDRESS` to
change the loopback address or port. The APIs still expect the identity
headers provided by the original trusted gateway.
