<script setup lang="ts">
import {NPopover,NIcon} from 'naive-ui'
import {HelpCircleOutline} from '@vicons/ionicons5'
defineProps<{title:string;description?:string}>()
</script>
<template>
 <n-popover trigger="click" placement="bottom" :width="300" :show-arrow="true">
  <template #trigger><button type="button" class="field-help" :aria-label="title+'说明'"><n-icon :component="HelpCircleOutline" :size="16"/></button></template>
  <div class="field-help-content"><strong>{{title}}</strong><p v-if="description">{{description}}</p><slot/></div>
 </n-popover>
</template>
<style scoped>
.field-help{display:inline-flex;align-items:center;justify-content:center;vertical-align:middle;padding:2px;border:0;background:transparent;color:var(--fonu-text-secondary);cursor:pointer;border-radius:4px}.field-help:hover,.field-help:focus-visible{color:var(--fonu-brand-text);background:var(--fonu-brand-soft)}.field-help-content{font-size:13px;line-height:1.7;max-width:100%;overflow-wrap:anywhere}.field-help-content p{margin:6px 0 0}.field-help-content strong{font-weight:600}
</style>
