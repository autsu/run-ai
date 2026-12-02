<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-base-dialog model-value class="workload-stop-modal" size="width-sm" @close="$emit('close')">
    <template #header>Stop</template>

    <template #body>
      <div class="modal-info row items-center q-gutter-sm q-mb-md">
        <span>
          {{
            uiMessage("{blocked} out of {total} workloads can't be stopped", {
              blocked: selectedWorkloadsAmount - stoppableWorkloadsAmount,
              total: selectedWorkloadsAmount,
            })
          }}
        </span>
        <runai-tooltip
          tooltip-text="At least one selected workload can't be stopped. You're either not authorized to perform this action or need to go to the application from which they were created to perform the action."
        />
      </div>

      <div class="q-mt-lg modal-msg">
        <span class="text-weight-medium">
          {{
            uiMessage(stoppableWorkloadsAmount === 1 ? "Stop {count} workload?" : "Stop {count} workloads?", {
              count: stoppableWorkloadsAmount,
            })
          }}
        </span>
      </div>
    </template>

    <template #footer>
      <q-btn color="primary" flat @click="$emit('close')">cancel</q-btn>
      <q-btn color="primary" @click="$emit('stop-workloads')">
        {{
          selectedWorkloadsAmount === 1
            ? uiText("Stop")
            : uiMessage(stoppableWorkloadsAmount === 1 ? "Stop {count} workload" : "Stop {count} workloads", {
                count: stoppableWorkloadsAmount,
              })
        }}
      </q-btn>
    </template>
  </runai-base-dialog>
</template>

<script lang="ts">
import { uiMessage, uiText } from "@/i18n/locale";
import { defineComponent } from "vue";
import type { PropType } from "vue";
// Components
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog";
import { RunaiTooltip } from "@/components/common/runai-tooltip";

export default defineComponent({
  name: "workload-stop-modal",
  components: {
    RunaiBaseDialog,
    RunaiTooltip,
  },
  emits: {
    close: () => true,
    "stop-workloads": () => true,
  },
  props: {
    selectedWorkloadsAmount: {
      type: Number as PropType<number>,
      required: true,
    },
    stoppableWorkloadsAmount: {
      type: Number as PropType<number>,
      required: true,
    },
  },
  data() {
    return {};
  },
  methods: { uiMessage, uiText },
});
</script>

<style lang="scss" scoped>
.workload-stop-modal {
  .modal-info {
    font-size: 14px;
  }
  .modal-msg {
    font-size: 16px;
  }
}
</style>
