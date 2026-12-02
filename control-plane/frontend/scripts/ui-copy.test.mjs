/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import assert from "node:assert/strict";
import { test } from "vitest";
import { compileTemplate, MagicString, parse } from "vue/compiler-sfc";
import { collectTemplateCopy, templateCopyEdits } from "./ui-copy.mjs";

test("localizes display strings at render time while preserving identifiers, commands and user data", () => {
  const source = `<template>
    <q-btn aid="Cancel" label="Cancel" aria-label="Cancel &amp; close" :disable="deleting" />
    <div>Can't stop now.</div>
    <pre>Run the command</pre>
    <div v-pre>Leave code untouched</div>
    <runai-select label="Project" :options="projects" />
    <span> by {{ workload.name }} </span>
    <q-banner :title="'Status changed'" />
    <q-tooltip>{{ option.disabledTooltip }}</q-tooltip>
    <q-tooltip>{{ workload.name }}</q-tooltip>
    <runai-tooltip-wrapper>
      <template #tooltip-content><span>{{ tooltipMessage.text }}</span></template>
    </runai-tooltip-wrapper>
    <span>{{ option.disabledTooltip }}</span>
  </template>`;
  const messages = collectTemplateCopy(source, "Probe.vue");
  assert.deepEqual(
    messages.map(({ key }) => key),
    ["Cancel", "Cancel & close", "Can't stop now.", "Project", "by", "Status changed"],
  );

  const output = new MagicString(source);
  for (const { start, end, replacement } of templateCopyEdits(source, "Probe.vue", () => true)) {
    output.overwrite(start, end, replacement);
  }

  const result = output.toString();
  assert.match(result, /aid="Cancel"/);
  assert.match(result, /<pre>Run the command<\/pre>/);
  assert.match(result, /<runai-select label="Project" :options="projects"/);
  assert.match(result, /\{\{ workload.name \}\}/);
  assert.match(result, /<q-tooltip>\{\{ workload.name \}\}<\/q-tooltip>/);
  assert.match(result, /<span>\{\{ option.disabledTooltip \}\}<\/span>/);

  const { descriptor } = parse(result, { filename: "Probe.vue" });
  const compiled = compileTemplate({ source: descriptor.template.content, filename: "Probe.vue", id: "probe" });
  assert.deepEqual(compiled.errors, []);
  assert.ok(compiled.code.includes('_ctx.$uiText("Cancel & close")'));
  assert.ok(compiled.code.includes('_ctx.$uiText("Can\'t stop now.")'));
  assert.ok(compiled.code.includes('_ctx.$uiText("Status changed")'));
  assert.ok(compiled.code.includes('" " + _ctx.$uiText("by") + " "'));
  assert.ok(compiled.code.includes("_ctx.$uiText(_ctx.option.disabledTooltip)"));
  assert.ok(compiled.code.includes("_ctx.$uiText(_ctx.tooltipMessage.text)"));
});
