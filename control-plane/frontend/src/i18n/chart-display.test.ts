/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { EChartsOption } from "echarts";
import { afterEach, describe, expect, it } from "vitest";
import { localizedTimeSeriesOptions } from "./chart-display";
import { chineseDateRange } from "./date-display";
import { setUiLanguage } from "./locale";

describe("localized metric charts", () => {
  afterEach(() => setUiLanguage("en-US"));

  it("translates each legend row without renaming series or changing legend selection", () => {
    const options = {
      legend: [
        { data: ["Total GPUs"], selected: { "Total GPUs": false } },
        { data: ["Unallocated GPUs"] },
      ],
      series: [{ type: "line", name: "Total GPUs", data: [4] }],
      xAxis: { type: "time", axisLabel: { formatter: "{dd}/{MM}/{yyyy}\n{HH}:{mm}" } },
    } satisfies EChartsOption;

    setUiLanguage("zh-CN");
    const display = localizedTimeSeriesOptions(options);
    if (!Array.isArray(display?.legend)) throw Error("Expected both legend rows");
    expect(display.series).toBe(options.series);
    expect(display.legend.map((row) => row.data)).toEqual(options.legend.map((row) => row.data));
    expect(display.legend[0].selected).toEqual({ "Total GPUs": false });
    const format = display.legend[0].formatter;
    if (typeof format !== "function") throw Error("Expected a legend formatter");
    expect(format("Total GPUs")).toBe("GPU 总数");
    expect(display.xAxis).toMatchObject({ axisLabel: { formatter: "{yyyy}/{MM}/{dd}\n{HH}:{mm}" } });
  });

  it("uses a Chinese calendar date for a range within one day", () => {
    setUiLanguage("zh-CN");
    expect(chineseDateRange(new Date(2026, 11, 1, 20), new Date(2026, 11, 1, 21))).toBe("2026年12月1日");
  });
});
