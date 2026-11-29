# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

import argparse
import base64
import datetime
import contextlib
import json
import os
import pathlib
import re
import shutil
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

CLUSTER = "00000000-0000-4000-8000-000000000010"
PROJECT = "7"
headers = {
    "Content-Type": "application/json",
    "X-Runai-Tenant-Id": "1",
    "X-Runai-Subject-Id": "runai-smoke-user",
    "X-Runai-Subject-Type": "user",
    "Authorization": "Bearer <test-only-token>",
}


def port():
    with socket.socket() as conn:
        conn.bind(("127.0.0.1", 0))
        return conn.getsockname()[1]


def call(base, method, path, data=None, request_headers=headers):
    body = (
        data
        if isinstance(data, bytes)
        else json.dumps(data).encode()
        if data is not None
        else None
    )
    req = urllib.request.Request(
        base + path, method=method, data=body, headers=request_headers
    )
    try:
        with urllib.request.urlopen(req, timeout=5) as resp:
            return resp.status, resp.read().decode()
    except urllib.error.HTTPError as err:
        return err.code, err.read().decode()


def ensure(status, result):
    assert result[0] == status, result
    return json.loads(result[1]) if result[1] else None


def smoke(binary, pg, with_frontend, with_identity, gateway_credentials):
    with contextlib.ExitStack() as stack:
        data = pathlib.Path(
            stack.enter_context(
                tempfile.TemporaryDirectory(prefix="runai-combined-db-")
            )
        )
        pgport = port()
        subprocess.run(
            [
                pg / "initdb",
                "-D",
                data / "db",
                "-U",
                "postgres",
                "-A",
                "trust",
                "--locale=C",
            ],
            stdout=subprocess.DEVNULL,
            check=True,
        )
        subprocess.run(
            [
                pg / "pg_ctl",
                "-D",
                data / "db",
                "-l",
                data / "postgres.log",
                "-o",
                f"-h 127.0.0.1 -p {pgport} -k {data}",
                "-w",
                "start",
            ],
            check=True,
        )
        stack.callback(
            subprocess.run,
            [pg / "pg_ctl", "-D", data / "db", "-m", "fast", "-w", "stop"],
        )
        httpport = port()
        base = f"http://127.0.0.1:{httpport}"
        env = os.environ | {
            "DB_HOST": "127.0.0.1",
            "DB_PORT": str(pgport),
            "DB_NAME": "postgres",
            "DB_USER": "postgres",
            "DB_PASSWORD": "",
            "RUNAI_LISTEN_ADDRESS": f"127.0.0.1:{httpport}",
            "PUBSUB_ENABLED": "false",
            "PUBSUB_TYPE": "nats",
            "PUBSUB_URL": "nats://127.0.0.1:4222",
        }
        if with_identity:
            env |= {
                "RUNAI_IDENTITY_REALM": "smoke",
                "APP_URL": base,
                "NOTIFY_ENABLED": "false",
            }
        else:
            env.pop("SECRETS_MOUNT_PATH", None)
            env.pop("KEYCLOAK_HOST", None)
        if gateway_credentials:
            entry = f"127.0.0.1:{port()}"
            public = f"http://{entry}"
            env |= {"RUNAI_PUBLIC_LISTEN_ADDRESS": entry, "APP_URL": public}
        with (data / "runtime.log").open("w") as log:
            app = subprocess.Popen(
                [binary], env=env, stdout=log, stderr=subprocess.STDOUT
            )

            def stop():
                if app.poll() is None:
                    app.terminate()
                    app.wait(18)

            stack.callback(stop)
            startup_deadline = time.monotonic() + 60
            while True:
                if app.poll() is not None or time.monotonic() > startup_deadline:
                    print((data / "runtime.log").read_text()[-5500:])
                    raise SystemExit("runai process exited while starting")
                try:
                    if call(base, "GET", "/")[0] == 200:
                        break
                except OSError:
                    time.sleep(0.2)
            sql = [
                pg / "psql",
                "-h",
                "127.0.0.1",
                "-p",
                str(pgport),
                "-U",
                "postgres",
                "-v",
                "ON_ERROR_STOP=1",
                "-At",
            ]

            def query(statement):
                return subprocess.check_output(
                    [*sql, "-c", statement], text=True
                ).strip()

            query(f"""
                SET search_path TO tenants_manager, public;
                INSERT INTO tenants_manager.tenants (id, created_at, updated_at, uuid, mimir_id,
                    name, display_name, status, contract_type)
                VALUES (1, now(), now(), '00000000-0000-4000-8000-000000000001', 'smoke',
                    'smoke', 'Smoke', 'Ready', 'normal');
                INSERT INTO "authorization".access_rules
                    (subject_id, subject_type, role_id, scope_id, scope_type, scope_name, tenant_id, cluster_uuid)
                SELECT 'runai-smoke-user', 'user', id, '1', 'tenant', 'local', 1, ''
                FROM "authorization".roles WHERE name = 'System administrator';
                INSERT INTO "authorization".access_rules
                    (subject_id, subject_type, role_id, scope_id, scope_type, scope_name, tenant_id, cluster_uuid)
                SELECT 'runai-smoke-agent', 'service-account', id, '{CLUSTER}', 'cluster', 'local', 1, '{CLUSTER}'
                FROM "authorization".roles WHERE name = 'Cluster service account';
                INSERT INTO cluster_service.clusters (id, name, tenant_id, version, last_liveness)
                VALUES ('{CLUSTER}', 'local', 1, '3.0.0', now());
                INSERT INTO cluster_service.nodepools (name, tenant_id, label_key, label_value, phase,
                    cluster_id, cluster_name, created_at, updated_at, created_by, updated_by, is_default)
                VALUES ('default', 1, 'runai/node-pool', 'default', 'Ready', '{CLUSTER}', 'local',
                    now(), now(), 'test', 'test', true);
                INSERT INTO org_unit_service.org_unit_data (id)
                VALUES ('00000000-0000-4000-8000-000000000003'), ('00000000-0000-4000-8000-000000000007');
                INSERT INTO org_unit_service.department (id, tenant_id, cluster_id, name, org_unit_data_id)
                VALUES (3, '1', '{CLUSTER}', 'research', '00000000-0000-4000-8000-000000000003');
                INSERT INTO org_unit_service.project (id, tenant_id, cluster_id, name, requested_namespace,
                    status_namespace, parent_id, org_unit_data_id)
                VALUES ({PROJECT}, '1', '{CLUSTER}', 'training', 'runai-training', 'runai-training', 3,
                    '00000000-0000-4000-8000-000000000007');
            """)
            tenants = ensure(
                200, call(base, "GET", "/internal/management/api/v1/tenants")
            )
            assert [tenant["name"] for tenant in tenants] == ["smoke"], tenants
            app_base = public if gateway_credentials else base
            boot = ensure(
                200, call(app_base, "GET", "/api/v1/boot-config", request_headers={})
            )
            assert boot["distributionAssets"]["profile"] in {"cc", "ce"}, boot
            submit_headers = headers
            if with_identity:
                query("""
                    INSERT INTO identity_manager.realms (id, realm, tenant_id)
                    VALUES ('00000000-0000-4000-8000-000000000001', 'smoke', '1');
                """)
                auth_config = ensure(
                    200, call(base, "GET", "/api/v1/config", request_headers={})
                )
                assert auth_config["tenantName"] == "smoke", auth_config
                discovery = ensure(
                    200,
                    call(
                        base,
                        "GET",
                        "/.well-known/openid-configuration",
                        request_headers={},
                    ),
                )
                assert discovery["issuer"].endswith("/realms/smoke"), discovery
                expected_app = public if gateway_credentials else base
                assert discovery["token_endpoint"] == f"{expected_app}/api/v2/token", (
                    discovery
                )
                print(
                    "Original identity API reads real Keycloak OIDC discovery",
                    flush=True,
                )
            if gateway_credentials:
                assert call(public, "GET", "/api/v1/workloads")[0] == 401
                no_token = {
                    name: value
                    for name, value in headers.items()
                    if name != "Authorization"
                }
                assert (
                    call(public, "GET", "/api/v1/workloads", request_headers=no_token)[
                        0
                    ]
                    == 401
                )
                assert (
                    call(public, "GET", "/internal/management/api/v1/tenants")[0] == 404
                )
                assert call(public, "GET", "/auth/admin/realms")[0] == 404
                assert (
                    call(
                        public,
                        "GET",
                        "/auth/realms/smoke/.well-known/openid-configuration",
                        request_headers={},
                    )[0]
                    == 200
                )
                form = urllib.parse.urlencode(
                    {"grant_type": "password", **gateway_credentials}
                )
                token = ensure(
                    200,
                    call(
                        public,
                        "POST",
                        "/api/v2/token",
                        form.encode(),
                        request_headers={
                            "Content-Type": "application/x-www-form-urlencoded"
                        },
                    ),
                )["access_token"]
                claims = token.split(".")[1]
                principal = uuid.UUID(
                    json.loads(base64.urlsafe_b64decode(claims + "==="))["sub"]
                )
                bearer = {"Authorization": f"Bearer {token}"}
                submit_headers = bearer | {"Content-Type": "application/json"}
                assert (
                    call(public, "GET", "/api/v1/workloads", request_headers=bearer)[0]
                    == 403
                )
                query(f"""
                    INSERT INTO "authorization".access_rules
                        (subject_id, subject_type, role_id, scope_id, scope_type, scope_name, tenant_id, cluster_uuid)
                    SELECT '{principal}', 'user', id, '1', 'tenant', 'local', 1, ''
                    FROM "authorization".roles WHERE name = 'System administrator';
                """)
                spoofed = headers | bearer | {"X-Runai-Tenant-Id": "2"}
                listing = ensure(
                    200,
                    call(public, "GET", "/api/v1/workloads", request_headers=spoofed),
                )
                assert listing["workloads"] == [], listing
                print(
                    "Real Keycloak token authorizes the API and replaces caller-supplied identity",
                    flush=True,
                )
            bff_setting_path = "/api/v1/ui-workloads/settings/enableNIM"
            bff_setting = ensure(
                200,
                call(app_base, "GET", bff_setting_path, request_headers=submit_headers),
            )
            assert bff_setting["value"]["enabled"] is True, bff_setting
            ensure(
                200,
                call(
                    app_base,
                    "PUT",
                    bff_setting_path,
                    {"enabled": False},
                    request_headers=submit_headers,
                ),
            )
            bff_setting = ensure(
                200,
                call(app_base, "GET", bff_setting_path, request_headers=submit_headers),
            )
            assert bff_setting["value"]["enabled"] is False, bff_setting
            assert (
                query(
                    "SELECT value->>'enabled' FROM bff_service.settings WHERE tenant_id = '1' AND key = 'enableNIM'"
                )
                == "false"
            )
            print(
                "Original browser API resolves boot config and persists UI settings",
                flush=True,
            )
            unprivileged_headers = headers | {
                "X-Runai-Subject-Id": "runai-smoke-no-access"
            }
            assert (
                call(
                    base,
                    "GET",
                    "/api/v1/workloads",
                    request_headers=unprivileged_headers,
                )[0]
                == 403
            )
            agent_headers = headers | {
                "X-Runai-Subject-Id": "runai-smoke-agent",
                "X-Runai-Subject-Type": "service-account",
            }
            cluster = ensure(200, call(base, "GET", f"/internal/clusters/{CLUSTER}"))
            assert cluster["version"] == "3.0.0", cluster
            nodepools = ensure(
                200, call(base, "GET", f"/internal/node-pools?clusterId={CLUSTER}")
            )
            assert [pool["name"] for pool in nodepools["nodepools"]] == ["default"], (
                nodepools
            )
            project = ensure(
                200, call(base, "GET", f"/api/v1/org-unit/projects/{PROJECT}")
            )
            assert project["name"] == "training", project
            org_settings = ensure(200, call(base, "GET", "/api/v1/org-unit/settings"))
            assert "limitQuotaOverSubscription" in org_settings, org_settings
            print("Original app serving on one listener", flush=True)
            if with_frontend:
                browser = {"Accept": "text/html"}
                status, index = call(base, "GET", "/", request_headers=browser)
                assert status == 200, status
                js = re.search(r'<script[^>]+src="(/assets/[^"]+)"', index)
                assert js, "Original frontend entrypoint has no JavaScript asset"
                asset_status, asset = call(base, "GET", js[1], request_headers=browser)
                assert asset_status == 200 and asset, asset_status
                assert call(base, "GET", "/workloads", request_headers=browser) == (
                    200,
                    index,
                )
                assert (
                    call(
                        base, "GET", "/api/v1/does-not-exist", request_headers=browser
                    )[0]
                    == 404
                )
                print(
                    "Original frontend HTML, JavaScript and browser route served by the same binary",
                    flush=True,
                )
            workloads_settings = ensure(
                200, call(base, "GET", "/api/v1/workloads/settings")
            )
            manager_settings = ensure(
                200, call(base, "GET", "/api/v2/workloads/settings")
            )
            assert (
                "enablePolicies" in workloads_settings
                and "yamlSubmission" not in workloads_settings
            )
            assert (
                "yamlSubmission" in manager_settings
                and "enablePolicies" not in manager_settings
            )
            legacy = ensure(
                200,
                call(
                    base, "GET", "/internal/tenants/all-tenants/setting/EnablePolicies"
                ),
            )
            assert legacy["values"] == [], legacy
            listing = ensure(200, call(base, "GET", "/api/v1/workloads"))
            print("Original workload list:", listing, flush=True)
            ensure(
                200,
                call(
                    base,
                    "PUT",
                    "/api/v2/workloads/settings/yamlSubmission",
                    {"enabled": True},
                ),
            )
            matching = ensure(
                200,
                call(
                    base,
                    "GET",
                    "/api/v1/workload-types?externalTypesOnly=true&filterBy=name%3D%3DJob&filterBy=group%3D%3Dbatch",
                ),
            )
            print(
                "Matching Job type:",
                [(kind["id"], kind["name"]) for kind in matching["types"]],
                flush=True,
            )
            job = next(kind for kind in matching["types"] if kind["name"] == "Job")
            ensure(
                204,
                call(
                    base,
                    "POST",
                    f"/api/v1/workload-types/sync?clusterId={CLUSTER}",
                    {
                        "workloadTypes": [
                            {
                                "id": job["id"],
                                "version": "v1",
                                "phase": "Ready",
                                "conditions": [],
                            }
                        ],
                    },
                    request_headers=agent_headers,
                ),
            )
            payload = {
                "metadata": {"projectId": PROJECT, "name": "runai-smoke"},
                "manifest": {
                    "apiVersion": "batch/v1",
                    "kind": "Job",
                    "metadata": {"name": "runai-smoke"},
                    "spec": {
                        "template": {
                            "spec": {
                                "restartPolicy": "Never",
                                "containers": [
                                    {"name": "smoke", "image": "busybox:1.37"}
                                ],
                            }
                        }
                    },
                },
            }
            created = ensure(
                202,
                call(
                    app_base,
                    "POST",
                    "/api/v2/workloads",
                    payload,
                    request_headers=submit_headers,
                ),
            )
            workload_id = str(uuid.UUID(created["metadata"]["id"]))
            print("Original submit API accepted", workload_id, flush=True)
            deadline = time.monotonic() + 12
            while time.monotonic() < deadline:
                listing = ensure(200, call(base, "GET", "/api/v1/workloads"))
                found = next(
                    (
                        item
                        for item in listing.get("workloads", [])
                        if item.get("id") == workload_id
                    ),
                    None,
                )
                if found:
                    assert found["phase"] == "Creating", found
                    print(
                        "Status API observes same workload:", found["phase"], flush=True
                    )
                    break
                time.sleep(0.3)
            else:
                raise AssertionError(
                    "expected manager to notify the status service using the same listener"
                )
            updates = f"/api/v2/workloads/updates?clusterId={CLUSTER}&updatesAfter="
            response = ensure(
                200,
                call(
                    base,
                    "POST",
                    updates + "0",
                    {"updates": []},
                    request_headers=agent_headers,
                ),
            )
            update = next(
                item for item in response["workloads"] if item["id"] == workload_id
            )
            assert update["desiredPhase"] == "Running", update
            assert update["workloadManifest"]["kind"] == "Job", update
            sent = update["updateCount"]
            ensure(
                200,
                call(
                    base,
                    "POST",
                    updates + str(sent),
                    {
                        "updates": [
                            {
                                "id": workload_id,
                                "updateCount": sent,
                                "updateAttemptTime": datetime.datetime.now(
                                    datetime.timezone.utc
                                ).isoformat(),
                            }
                        ]
                    },
                    request_headers=agent_headers,
                ),
            )
            print("Original Agent polling and receipt API:", sent, flush=True)
            ensure(
                204,
                call(
                    base,
                    "PATCH",
                    f"/internal/workloads/{workload_id}",
                    {"phase": "Running"},
                ),
            )
            listing = ensure(200, call(base, "GET", "/api/v1/workloads"))
            running = next(
                item for item in listing["workloads"] if item["id"] == workload_id
            )
            assert running["phase"] == "Running", running
            print("Original status update and query:", running["phase"], flush=True)
            assert (
                query(
                    f"select desired_phase from workloads_manager.workloads_queue where id = '{workload_id}'"
                )
                == "Running"
            )
            assert (
                query(
                    f"select phase from workloads.workloads where id = '{workload_id}'"
                )
                == "Running"
            )
            assert (
                query(
                    f"select sent_to_agent, processed_by_agent from workloads_manager.sync_status where workload_id = '{workload_id}'"
                )
                == f"{sent}|{sent}"
            )
            print(
                "Verified workloads_queue, sync_status and workloads rows for the same ID",
                flush=True,
            )


def main():
    parser = argparse.ArgumentParser(
        description="Exercise the original Run:ai workload APIs on disposable PostgreSQL"
    )
    parser.add_argument("binary", type=pathlib.Path)
    parser.add_argument("--pg-bin", type=pathlib.Path)
    parser.add_argument("--with-frontend", action="store_true")
    parser.add_argument("--with-identity", action="store_true")
    parser.add_argument("--gateway-credentials", type=pathlib.Path)
    args = parser.parse_args()
    if args.with_identity and not all(
        os.getenv(key) for key in ("KEYCLOAK_HOST", "SECRETS_MOUNT_PATH")
    ):
        parser.error("--with-identity requires KEYCLOAK_HOST and SECRETS_MOUNT_PATH")
    if args.gateway_credentials and not args.with_identity:
        parser.error("--gateway-credentials requires --with-identity")
    pg_config = shutil.which("pg_config")
    if args.pg_bin is None and pg_config is None:
        parser.error("add pg_config to PATH or supply --pg-bin")
    pg = args.pg_bin or pathlib.Path(
        subprocess.check_output([pg_config, "--bindir"], text=True).strip()
    )
    credentials = (
        json.loads(args.gateway_credentials.read_text())
        if args.gateway_credentials
        else None
    )
    smoke(
        args.binary.resolve(), pg, args.with_frontend, args.with_identity, credentials
    )


if __name__ == "__main__":
    main()
