<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <section class="runai-delete-modal">
    <runai-base-dialog :model-value="true" @close="onCancel" size="width-sm" :no-padding="true" :loading="loading">
      <template #header>{{ uiText(headerTitle) }}</template>

      <template #body>
        <div class="delete-cluster-body q-px-lg q-py-md column">
          <slot name="subheader"></slot>
          <slot name="title">
            <div class="delete-modal-msg text-weight-medium">
              {{ title }}
            </div>
          </slot>
          <div class="delete-modal-info q-my-sm">
            <slot name="description"> {{ description }} </slot>
          </div>
        </div>
      </template>

      <template #footer-left></template>
      <template #footer>
        <q-btn :label="uiText('Cancel')" color="primary" flat @click="onCancel" aid="delete-modal-cancel-button" />
        <q-btn
          :label="uiText(deleteButtonLabel)"
          color="primary"
          :loading="deleting"
          @click="onDelete"
          aid="delete-modal-delete-button"
        />
      </template>
    </runai-base-dialog>
  </section>
</template>

<script lang="ts">
import { uiLanguage, uiMessage, uiText } from "@/i18n/locale";
import { defineComponent, type PropType } from "vue";
import { getEntityWithArticle } from "@/utils/string.util/string.util";
// Components
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog";

export default defineComponent({
  components: {
    RunaiBaseDialog,
  },
  emits: ["cancel", "delete"],
  props: {
    entityName: {
      type: String as PropType<string>,
      required: false,
    },
    entityType: {
      type: String as PropType<string>,
      default: "",
    },
    customDescription: {
      type: String as PropType<string>,
      default: null,
    },
    headerTitle: {
      type: String as PropType<string>,
      default: "Delete",
    },
    customTitle: {
      type: String as PropType<string>,
      default: null,
    },
    deleting: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
    deleteButtonLabel: {
      type: String as PropType<string>,
      default: "Delete",
    },
    loading: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
  },
  computed: {
    title(): string {
      return this.customTitle
        ? uiText(this.customTitle)
        : uiMessage("Permanently delete {type}: {name}?", {
            type: uiText(this.entityType),
            name: String(this.entityName),
          });
    },
    description(): string {
      if (this.customDescription) return uiText(this.customDescription);
      const entity = uiLanguage.value === "zh-CN" ? uiText(this.entityType) : getEntityWithArticle(this.entityType);
      return uiMessage("Once {entity} is deleted, it cannot be restored.", { entity });
    },
  },
  methods: {
    uiText,
    onDelete(): void {
      this.$emit("delete");
    },
    onCancel(): void {
      this.$emit("cancel");
    },
  },
});
</script>

<style lang="scss" scoped>
.runai-delete-modal {
  .delete-modal-msg {
    font-size: 16px;
  }
  .delete-modal-info {
    font-size: 14px;
  }
}
</style>
