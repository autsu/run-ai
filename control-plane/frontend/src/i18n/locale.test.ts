/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, describe, expect, it } from "vitest";
import { setUiLanguage, uiMessage, uiText } from "./locale";

describe("interface language", () => {
  afterEach(() => setUiLanguage("en-US"));

  it("localizes permanent deletion copy and preserves the workload name", () => {
    const message = "Permanently delete workload {name} and its logs?";
    const name = "cpu-test-{count}";
    setUiLanguage("zh-CN");
    expect(uiMessage(message, { name })).toBe("确定要永久删除任务「cpu-test-{count}」及其日志吗？");
    expect(uiMessage("Delete {count} workloads", { count: 2 })).toBe("删除 2 个任务");
    expect(uiText("Cancel")).toBe("取消");
    setUiLanguage("en-US");
    expect(uiMessage(message, { name })).toBe("Permanently delete workload cpu-test-{count} and its logs?");
  });
});
