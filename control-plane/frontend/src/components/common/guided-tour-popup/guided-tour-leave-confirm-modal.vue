<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-base-dialog
    :model-value="modelValue"
    @close="handleGoBack"
    size="width-sm"
    :hide-x="true"
    class="guided-tour-modal"
    aid="guided-tour-leave-confirm-modal"
  >
    <template #header>{{ uiText("Leave the guide?") }}</template>

    <template #body>{{ uiText("You can always come back later via Help → Guided steps") }}</template>

    <template #footer>
      <q-btn
        :label="uiText('Go back')"
        color="primary"
        flat
        @click="handleGoBack"
        aid="guided-tour-leave-cancel-btn"
        class="q-mr-sm"
      />
      <q-btn
        :label="uiText('Leave')"
        color="primary"
        @click="handleLeave"
        aid="guided-tour-leave-confirm-btn"
        class="q-px-lg"
      />
    </template>
  </runai-base-dialog>
</template>

<script setup lang="ts">
import { uiText } from "@/i18n/locale";
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog";

defineProps<{
  modelValue: boolean;
}>();

const emit = defineEmits<{
  (e: "update:model-value", value: boolean): void;
  (e: "go-back"): void;
  (e: "leave"): void;
}>();

const handleGoBack = (): void => {
  emit("update:model-value", false);
  emit("go-back");
};

const handleLeave = (): void => {
  emit("update:model-value", false);
  emit("leave");
};
</script>
