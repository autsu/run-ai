/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { EChartsOption } from "echarts";
import { uiLanguage, uiText } from "./locale";

type Legend = Exclude<NonNullable<EChartsOption["legend"]>, unknown[]>;
type XAxis = Exclude<NonNullable<EChartsOption["xAxis"]>, unknown[]>;

const englishTimeAxis = "{dd}/{MM}/{yyyy}\n{HH}:{mm}";
const chineseTimeAxis = "{yyyy}/{MM}/{dd}\n{HH}:{mm}";

export function localizedTimeSeriesOptions(options: EChartsOption | null): EChartsOption | null {
  if (!options) return null;
  const chinese = uiLanguage.value === "zh-CN";
  // ECharts uses the original series names to match legend selection, tooltips and hover events.
  const legend = (config: Legend): Legend => ({
    ...config,
    formatter: chinese ? uiText : config.formatter ?? ((name: string) => name),
  });
  const xAxis = (config: XAxis): XAxis => {
    if (config.type !== "time" || !config.axisLabel) return config;
    const { formatter } = config.axisLabel;
    if (typeof formatter === "function") {
      return {
        ...config,
        axisLabel: { ...config.axisLabel, formatter: (...args) => formatter(...args) },
      };
    }
    return formatter === englishTimeAxis
      ? { ...config, axisLabel: { ...config.axisLabel, formatter: chinese ? chineseTimeAxis : englishTimeAxis } }
      : config;
  };
  return {
    ...options,
    legend: Array.isArray(options.legend) ? options.legend.map(legend) : options.legend && legend(options.legend),
    xAxis: Array.isArray(options.xAxis) ? options.xAxis.map(xAxis) : options.xAxis && xAxis(options.xAxis),
  };
}
