/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, expect, it, vi } from "vitest";
import { credentialService } from "@/services/control-plane/credential.service/credential.service";
import { dataSourceService } from "@/services/control-plane/data-source.service/data-source.service";
import { AssetKind, type EnvironmentVariable } from "@/swagger-models/assets-service-client";
import { useEnvironmentVariablesSection } from "./use-environment-variables-section.composable";

afterEach(() => vi.restoreAllMocks());

it("keeps configuring the workload when a metadata API fails and preserves existing references", async () => {
  const failure = new Error("Secret API unavailable");
  const secrets = vi
    .spyOn(credentialService, "listExistingSecrets")
    .mockRejectedValueOnce(failure)
    .mockResolvedValue([]);
  vi.spyOn(credentialService, "listCredentials").mockResolvedValue([]);
  vi.spyOn(dataSourceService, "listExistingConfigMaps").mockResolvedValue([
    { name: "training-options", clusterId: "test-cluster", scopeType: "project", scopeId: "12" },
  ]);
  const log = vi.spyOn(console, "warn").mockImplementation(() => {});
  const form = useEnvironmentVariablesSection();
  const variables: EnvironmentVariable[] = [{ secret: { name: "registry-token", key: "token" } }];

  await form.loadSourceValueOptions(true, "12");
  expect(form.environmentVariableSourcesUnavailable.value).toBe(true);
  expect(form.environmentVariablesSourceValueOptions.value).toEqual([
    { label: "training-options", value: "training-options", type: AssetKind.ConfigMap },
  ]);
  form.validateEnvironmentVariables(variables);
  expect(variables[0].secret?.name).toBe("registry-token");
  expect(log).toHaveBeenCalledWith("Failed to load environment variable options", failure);

  await form.loadSourceValueOptions(true, "12");
  expect(secrets).toHaveBeenCalledTimes(2);
  expect(form.environmentVariableSourcesUnavailable.value).toBe(false);
  form.validateEnvironmentVariables(variables);
  expect(variables[0].secret?.name).toBeNull();
});
