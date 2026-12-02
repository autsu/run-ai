/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { parse } from "vue/compiler-sfc";

const ELEMENT = 1;
const TEXT = 2;
const SIMPLE_EXPRESSION = 4;
const INTERPOLATION = 5;
const ATTRIBUTE = 6;
const DIRECTIVE = 7;

const literalTags = new Set([
  "code",
  "pre",
  "kbd",
  "samp",
  "textarea",
  "script",
  "style",
  "svg",
  "path",
  "i",
  "q-icon",
  "runai-svg-icon",
]);
const nativeDisplayAttributes = new Set(["alt", "aria-label", "aria-description", "placeholder", "title"]);
const controlDisplayAttributes = new Set([
  "label",
  "hint",
  "title",
  "message",
  "error-message",
  "placeholder",
  "counter-label",
  "no-results-label",
  "no-option-label",
  "no-data-label",
  "rows-per-page-label",
  "clear-label",
]);
const wrapperDisplayAttributes = new Set([
  "aria-label",
  "aria-description",
  "tooltip",
  "tooltip-text",
  "title-tooltip",
  "back-tooltip",
  "disabled-tooltip",
  "custom-title",
  "custom-description",
  "custom-message",
  "custom-no-filter-results-message",
  "header-title",
  "submit-btn-text",
  "cancel-btn-text",
  "delete-button-label",
  "info-bar-message",
  "empty-message",
  "no-option-text",
]);

const managedAttributes = new Map([
  ["runai-btn", new Set(["label"])],
  ["runai-page-actions", new Set(["primary-btn-label"])],
  ["runai-dropdown", new Set(["label"])],
  ["runai-select", new Set(["label", "hint", "placeholder"])],
  ["runai-section", new Set(["title"])],
  ["runai-section-title", new Set(["title"])],
]);

function isDisplayAttribute(tag, name) {
  if (name === "aria-label" || name === "aria-description") return true;
  if (tag.startsWith("q-")) return controlDisplayAttributes.has(name) || nativeDisplayAttributes.has(name);
  if (tag.startsWith("runai-")) return wrapperDisplayAttributes.has(name) || managedAttributes.get(tag)?.has(name);
  return nativeDisplayAttributes.has(name);
}

function hasEnglish(text) {
  return /[a-zA-Z]{2,}/.test(text) && !/[\u3400-\u9fff]/.test(text);
}

function scanTemplate(source, filename) {
  const { descriptor } = parse(source, { filename });
  const template = descriptor.template;
  const messages = [];
  const tooltipExpressions = [];
  if (!template?.ast || template.lang) return { messages, tooltipExpressions };

  function visit(node, inTooltip) {
    if (node.type === INTERPOLATION && inTooltip) {
      const expression = node.content.content.trim();
      if (/(?:^|\.)\w*tooltip\w*(?:\.text)?$/i.test(expression)) {
        tooltipExpressions.push({ expression, loc: node.content.loc });
      }
      return;
    }
    if (node.type === TEXT) {
      const key = node.content.trim();
      if (hasEnglish(key))
        messages.push({
          key,
          kind: "text",
          loc: node.loc,
          leading: node.content.match(/^\s*/u)[0],
          trailing: node.content.match(/\s*$/u)[0],
        });
      return;
    }
    if (node.type !== ELEMENT) return;
    const tag = node.tag.toLowerCase();
    const openingTag = /^<(?:[^>"']|"[^"]*"|'[^']*')*>/s.exec(node.loc.source)?.[0] ?? "";
    // Vue discards the v-pre attribute from its parsed node.
    if (literalTags.has(tag) || /\sv-pre(?=[\s=/>])/.test(openingTag)) return;

    for (const prop of node.props) {
      if (prop.type === ATTRIBUTE && prop.value && isDisplayAttribute(tag, prop.name)) {
        if (hasEnglish(prop.value.content)) {
          messages.push({
            key: prop.value.content,
            kind: managedAttributes.get(tag)?.has(prop.name) ? "managed" : "attribute",
            name: prop.name,
            loc: prop.loc,
          });
        }
      } else if (
        prop.type === DIRECTIVE &&
        prop.name === "bind" &&
        prop.arg?.type === SIMPLE_EXPRESSION &&
        prop.arg.isStatic &&
        prop.exp &&
        isDisplayAttribute(tag, prop.arg.content)
      ) {
        const literal = /^(['"])([^'"\\]*)\1$/.exec(prop.exp.content.trim());
        if (literal && hasEnglish(literal[2])) {
          messages.push({
            key: literal[2],
            kind: managedAttributes.get(tag)?.has(prop.arg.content) ? "managed" : "expression",
            loc: prop.exp.loc,
          });
        }
      }
    }
    const containsTooltip =
      inTooltip ||
      tag === "q-tooltip" ||
      tag === "runai-tooltip" ||
      (tag === "template" &&
        node.props.some(
          (prop) => prop.type === DIRECTIVE && prop.name === "slot" && prop.arg?.content === "tooltip-content",
        ));
    node.children.forEach((child) => visit(child, containsTooltip));
  }

  template.ast.children.forEach((child) => visit(child, false));
  return { messages, tooltipExpressions };
}

export function collectTemplateCopy(source, filename) {
  return scanTemplate(source, filename).messages;
}

function escapeExpression(expression) {
  return expression
    .replaceAll("&", "&amp;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
}

export function templateCopyEdits(source, filename, hasTranslation) {
  const { messages, tooltipExpressions } = scanTemplate(source, filename);
  const edits = messages
    .filter(({ key, kind }) => kind !== "managed" && hasTranslation(key))
    .map(({ key, kind, name, loc, leading, trailing }) => {
      const expression = escapeExpression(`$uiText(${JSON.stringify(key)})`);
      let replacement;
      if (kind === "attribute") {
        replacement = `:${name}="${expression}"`;
      } else if (kind === "expression") {
        replacement = expression;
      } else {
        // Keep text-node boundary spaces inside the interpolation so Vue doesn't discard them.
        const padding = [leading, trailing].map((space) => space && escapeExpression(JSON.stringify(space)));
        const padded = [padding[0], expression, padding[1]].filter(Boolean).join(" + ");
        replacement = `{{ ${padded} }}`;
      }
      return { start: loc.start.offset, end: loc.end.offset, replacement };
    });
  for (const { expression, loc } of tooltipExpressions) {
    edits.push({ start: loc.start.offset, end: loc.end.offset, replacement: `$uiText(${expression})` });
  }
  return edits;
}
