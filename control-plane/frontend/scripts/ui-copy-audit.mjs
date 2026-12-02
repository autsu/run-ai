/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import { collectTemplateCopy } from "./ui-copy.mjs";

const source = fileURLToPath(new URL("../src/", import.meta.url));
const messages = new Map();
for (const entry of readdirSync(source, { recursive: true })) {
  if (!entry.endsWith(".vue")) continue;
  const filename = join(source, entry);
  for (const { key, kind, loc } of collectTemplateCopy(readFileSync(filename, "utf8"), filename)) {
    const locations = messages.get(key) ?? [];
    locations.push({ file: entry, line: loc.start.line, kind });
    messages.set(key, locations);
  }
}
const result = Object.fromEntries([...messages.entries()].sort(([first], [second]) => first.localeCompare(second)));
if (process.argv.includes("--json")) {
  process.stdout.write(JSON.stringify(result, null, 2) + "\n");
} else {
  const catalog = JSON.parse(readFileSync(new URL("../src/i18n/template-copy.zh-CN.json", import.meta.url), "utf8"));
  const missing = Object.keys(result).filter((key) => !Object.hasOwn(catalog, key));
  for (const key of missing) {
    const [{ file, line }] = result[key];
    console.log(`${file}:${line}: ${JSON.stringify(key)}`);
  }
  console.error(
    `${Object.keys(result).length - missing.length}/${Object.keys(result).length} template messages have catalog entries`,
  );
  if (process.argv.includes("--check") && missing.length) process.exitCode = 1;
}
