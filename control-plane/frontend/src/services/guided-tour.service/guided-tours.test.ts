/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, describe, expect, it } from "vitest";
import { setUiLanguage, uiText } from "@/i18n/locale";
import {
  getDepartmentGuidedTourSteps,
  getProjectGuidedTourSteps,
  getWorkloadsGuidedTourSteps,
  OVERVIEW_GUIDED_TOUR_STEPS,
} from "./guided-tours";

describe("overview guided tour", () => {
  it("targets the workload drilldown labels in step 3", () => {
    const drilldownStep = OVERVIEW_GUIDED_TOUR_STEPS[2];

    expect(drilldownStep.element).toBe('[aid="workload-by-type-drilldown-label"]');
    expect(drilldownStep.beforeShowStep?.waitForElement).toBe('[aid="workload-by-type-drilldown-label"]');
  });
});

describe("guided tour translations", () => {
  afterEach(() => {
    setUiLanguage("en-US");
  });

  it("has Chinese copy for every step, including optional configuration branches", () => {
    setUiLanguage("zh-CN");
    const allOptions = {
      hasMultipleNodePools: true,
      isCPUResourcesQuotaEnabled: true,
      isOverQuotaPriorityEnabled: true,
    };
    const defaultOptions = {
      hasMultipleNodePools: false,
      isCPUResourcesQuotaEnabled: false,
      isOverQuotaPriorityEnabled: false,
    };
    const steps = [
      ...getWorkloadsGuidedTourSteps(["jupyter-lab-1-gpu"]),
      ...OVERVIEW_GUIDED_TOUR_STEPS,
      ...getProjectGuidedTourSteps(allOptions),
      ...getProjectGuidedTourSteps(defaultOptions),
      ...getDepartmentGuidedTourSteps(allOptions),
      ...getDepartmentGuidedTourSteps(defaultOptions),
    ];

    for (const { popover } of steps) {
      for (const text of [popover?.title, popover?.description, popover?.doneBtnText]) {
        if (typeof text === "function") {
          expect(text()).toMatch(/[\u4e00-\u9fff]/);
        } else if (text) {
          expect(uiText(text), text).not.toBe(text);
        }
      }
    }
  });

  it("updates a prepared template step when the language changes and preserves the template name as text", () => {
    const description = getWorkloadsGuidedTourSteps(["jupyter<&>"])[3].popover?.description;
    expect(typeof description).toBe("function");
    if (typeof description !== "function") throw new Error("Expected a dynamic template instruction");

    expect(description()).toContain("Select the");
    setUiLanguage("zh-CN");
    expect(description()).toContain('选择 <span class="text-bold">jupyter&lt;&amp;&gt;</span> 模板');
    setUiLanguage("en-US");
    expect(description()).toContain("Select the");
  });
});
