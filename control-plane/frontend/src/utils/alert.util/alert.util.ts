/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { QNotifyCreateOptions } from "quasar";
import { uiText } from "@/i18n/locale";

export const alertUtil = {
  getSuccess,
  getError,
  getWarning,
  getInfo,
  getOngoing,
  getLoading,
};

function getSuccess(message: string, options = {}): QNotifyCreateOptions {
  return {
    position: "bottom",
    type: "positive",
    iconSize: "18px",
    icon: "",
    message: uiText(message),
    ...options,
  };
}

function getError(message: string, options = {}): QNotifyCreateOptions {
  return {
    position: "bottom",
    type: "negative",
    icon: "",
    actions: [{ icon: "ph-bold ph-x", color: "white", flat: true, round: true, size: "sm" }],
    message: uiText(message),
    ...options,
  };
}

function getWarning(message: string, options = {}): QNotifyCreateOptions {
  return {
    position: "bottom",
    type: "warning",
    textColor: "white",
    iconSize: "18px",
    message: uiText(message),
    ...options,
  };
}

function getInfo(message: string, options = {}): QNotifyCreateOptions {
  return {
    position: "bottom",
    type: "info",
    iconSize: "18px",
    message: uiText(message),
    ...options,
  };
}

function getOngoing(message: string, options = {}): QNotifyCreateOptions {
  return {
    icon: "ph-bold ph-warning-circle",
    position: "bottom",
    type: "ongoing",
    iconSize: "18px",
    message: uiText(message),
    ...options,
  };
}

function getLoading(message: string, options = {}): QNotifyCreateOptions {
  return {
    spinner: true,
    type: "positive",
    message: uiText(message),
    ...options,
  };
}
