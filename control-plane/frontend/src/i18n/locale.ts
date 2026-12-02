/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { readonly, ref } from "vue";
import { simplifiedChinese } from "./zh-CN";

export const uiLanguages = [
  { value: "en-US", label: "English" },
  { value: "zh-CN", label: "简体中文" },
] as const;

export type UiLanguage = (typeof uiLanguages)[number]["value"];

const storageKey = "runai.ui-language";

function loadLanguage(): UiLanguage {
  try {
    return window.localStorage.getItem(storageKey) === "zh-CN" ? "zh-CN" : "en-US";
  } catch {
    return "en-US";
  }
}

const currentLanguage = ref<UiLanguage>(loadLanguage());
export const uiLanguage = readonly(currentLanguage);

export function setUiLanguage(language: UiLanguage): void {
  currentLanguage.value = language;
  try {
    window.localStorage.setItem(storageKey, language);
  } catch {
    // The selected language remains active for this session if storage is unavailable.
  }
}

export function uiText(text: string): string;
export function uiText(text: string | undefined): string | undefined;
export function uiText(text: string | undefined): string | undefined {
  if (text === undefined || uiLanguage.value === "en-US") return text;
  return simplifiedChinese.get(text) ?? text;
}

export function uiMessage(message: string, values: Record<string, string | number>): string {
  return uiText(message).replace(/\{([a-zA-Z][a-zA-Z0-9]*)\}/g, (token, name: string) =>
    Object.hasOwn(values, name) ? String(values[name]) : token,
  );
}
