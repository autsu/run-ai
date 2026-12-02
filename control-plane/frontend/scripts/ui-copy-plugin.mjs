/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { MagicString } from "vue/compiler-sfc";
import { templateCopyEdits } from "./ui-copy.mjs";

export default function uiCopyPlugin() {
  const catalogPath = fileURLToPath(new URL("../src/i18n/template-copy.zh-CN.json", import.meta.url));
  const loadCatalog = () => JSON.parse(readFileSync(catalogPath, "utf8"));
  let catalog;

  return {
    name: "runai-ui-copy",
    enforce: "pre",
    buildStart() {
      catalog = loadCatalog();
      this.addWatchFile(catalogPath);
    },
    watchChange(id) {
      if (id === catalogPath) catalog = loadCatalog();
    },
    transform(source, id) {
      if (!id.endsWith(".vue") || !id.includes("/src/")) return;
      const edits = templateCopyEdits(source, id, (key) => Object.hasOwn(catalog, key) && catalog[key] !== key);
      if (!edits.length) return;
      const output = new MagicString(source);
      for (const { start, end, replacement } of edits) output.overwrite(start, end, replacement);
      return { code: output.toString(), map: output.generateMap({ hires: true, source: id }) };
    },
  };
}
