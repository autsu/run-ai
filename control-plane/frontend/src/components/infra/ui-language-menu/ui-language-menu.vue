<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <q-btn-dropdown
    flat
    no-caps
    dense
    icon="ph-bold ph-globe"
    :label="uiLanguage === 'zh-CN' ? '简体中文' : 'English'"
    :aria-label="uiText('Display language')"
    aid="ui-language-menu"
  >
    <q-list>
      <q-item
        v-for="language in uiLanguages"
        :key="language.value"
        v-close-popup
        clickable
        :active="uiLanguage === language.value"
        :lang="language.value"
        :aid="'ui-language-' + language.value"
        @click="setUiLanguage(language.value)"
      >
        <q-item-section>{{ language.label }}</q-item-section>
      </q-item>
    </q-list>
  </q-btn-dropdown>
</template>

<script setup lang="ts">
import { setUiLanguage, uiLanguage, uiLanguages, uiText } from "@/i18n/locale";
</script>
