<template>
  <n-config-provider :theme="naiveTheme" :theme-overrides="themeOverrides" :locale="zhCN" :date-locale="dateZhCN">
    <n-message-provider>
      <n-dialog-provider>
        <router-view />
      </n-dialog-provider>
    </n-message-provider>
  </n-config-provider>
</template>

<script setup lang="ts">
import { NConfigProvider, NDialogProvider, NMessageProvider, zhCN, dateZhCN } from 'naive-ui'
import { useTheme } from './composables/useTheme'
import './styles/variables.css'

const { naiveTheme, themeOverrides } = useTheme()
</script>

<style>
* {
  box-sizing: border-box;
}

html,
body,
#app {
  height: 100%;
}

body {
  margin: 0;
  overflow: hidden;
  font-family: var(--fonu-font);
  background: var(--fonu-bg);
  color: var(--fonu-text);
}

#app > .n-config-provider {
  height: 100%;
}

.mono {
  font-family: var(--fonu-mono);
}

.text-secondary {
  color: var(--fonu-text-secondary);
}

.text-muted {
  color: var(--fonu-text-muted);
}

.page-shell,
.page-content {
  width: 100%;
}

.page-narrow {
  width: 100%;
  max-width: var(--fonu-form-max);
  margin-inline: auto;
}

.form-narrow {
  max-width: var(--fonu-form-max);
}

.toolbar {
  display: flex;
  align-items: center;
  gap: var(--fonu-space-3);
  flex-wrap: wrap;
  margin-bottom: var(--fonu-space-4);
  padding-top: var(--fonu-space-4);
}

.n-data-table .n-data-table-th {
  background: var(--fonu-bg-muted) !important;
  font-weight: 500;
  font-size: 13px;
  color: var(--fonu-text-secondary);
}
.page-body { min-width: 0; }
.page-body .n-data-table { font-variant-numeric: tabular-nums; }
.page-body .n-data-table-td { overflow-wrap: anywhere; }
.page-body .n-data-table-th { white-space: nowrap; }
.page-body .n-tabs-nav { min-width: 0; }
.page-body .n-button:focus-visible { outline: 2px solid var(--fonu-brand); outline-offset: 2px; }
@media (max-width: 760px) { .page-body .toolbar { gap: 8px; } }
.n-modal.n-card {
  --dialog-inset: 20px;
  --dialog-gap: 16px;
  --dialog-actions: 12px;
  max-width: calc(100vw - 24px);
  max-height: calc(100dvh - 32px);
  display: flex;
  flex-direction: column;
}
.n-dialog { max-width:calc(100vw - 24px); }
.n-modal.n-card > .n-card-header,
.n-modal.n-card > .n-card__footer {
  flex: none;
  margin: 0;
  padding: var(--dialog-gap) var(--dialog-inset);
}
.n-modal.n-card > .n-card-header { border-bottom: 1px solid var(--fonu-border); }
.n-modal.n-card > .n-card-header .n-card-header__main {
  min-width: 0;
  overflow-wrap: anywhere;
  font-size: 18px;
  font-weight: 600;
  line-height: 1.35;
}
.n-modal.n-card .modal-header__desc {
  margin-top: 4px;
  font-size: 13px;
  line-height: 1.5;
  font-weight: 400;
  color: var(--fonu-text-secondary);
}
.n-modal.n-card > .n-card-content {
  min-height: 0;
  min-width: 0;
  margin: 0;
  padding: var(--dialog-gap) var(--dialog-inset);
  overflow-y: auto;
  overscroll-behavior: contain;
}
.n-modal.n-card > .n-card__footer {
  border-top: 1px solid var(--fonu-border);
  padding-block: var(--dialog-actions);
}
.n-form-item-label { font-weight:500; }
@media(max-width:600px) {
  .n-modal.n-card { --dialog-inset: 14px; --dialog-gap: 14px; --dialog-actions: 10px; }
  .n-modal.n-card > .n-card-header .n-card-header__main { font-size: 16px; }
}
@media(prefers-reduced-motion:reduce) { *,*::before,*::after { scroll-behavior:auto!important; } }
</style>
