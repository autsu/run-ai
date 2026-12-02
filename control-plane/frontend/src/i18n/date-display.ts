/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { format } from "date-fns";
import type { DateTimeFormatOptions } from "@/models/date.model";
import { dateUtil } from "@/utils/date.util";
import { uiLanguage } from "./locale";

const calendarDate = new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "long", day: "numeric" });
const numericDate = new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit" });
const clock = new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });

export function chineseDateRange(start: Date, end: Date): string | undefined {
  if (uiLanguage.value !== "zh-CN") return undefined;
  const startLabel = calendarDate.format(start);
  const endLabel = calendarDate.format(end);
  return startLabel === endLabel ? startLabel : startLabel + " 至 " + endLabel;
}

export function chineseChartTimestamp(date: Date, separator = " "): string | undefined {
  if (uiLanguage.value !== "zh-CN") return undefined;
  return numericDate.format(date) + separator + clock.format(date);
}

export function workloadDateTime(date: Date, options: DateTimeFormatOptions = {}): string {
  if (uiLanguage.value !== "zh-CN") return dateUtil.dateAndTimeFormat(date, options);
  const time = options.includeMilliseconds ? "HH:mm:ss.SSS" : options.includeSeconds ? "HH:mm:ss" : "HH:mm";
  return format(date, "yyyy/MM/dd " + time);
}
