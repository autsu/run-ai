<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-base-dialog
    :model-value="open"
    @close="$emit('close')"
    size="width-sm"
    :hide-x="true"
    class="guided-tour-modal"
  >
    <template #header>{{ uiText("Guide completed!") }}</template>

    <template #body>
      {{ uiText("You're ready to go!") }}
      <br />
      {{ uiText("To revisit the guide later on, go to Help - > Guided steps") }}
    </template>

    <template #footer>
      <q-btn
        :label="uiText('Got it')"
        color="primary"
        @click="$emit('close')"
        aid="guided-tour-completion-leave-btn"
        class="q-px-lg"
      />
    </template>
  </runai-base-dialog>
</template>

<script lang="ts">
import { defineComponent, type PropType } from "vue";
import { uiText } from "@/i18n/locale";
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog";

export default defineComponent({
  name: "GuidedTourCompletionModal",
  components: {
    RunaiBaseDialog,
  },
  emits: ["close"],
  props: {
    open: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
  },
  methods: { uiText },
});
</script>
