<template>
  <template v-if="mobile">
    <span class="panel-trigger" @click="emit('update:show', true)"><slot name="trigger" /></span>
    <n-modal :show="show" :aria-label="label" @update:show="emit('update:show', $event)">
      <section class="phone-panel"><slot /></section>
    </n-modal>
  </template>
  <n-popover v-else trigger="click" placement="bottom-end" :show-arrow="false"
    :show="show" @update:show="emit('update:show', $event)">
    <template #trigger><slot name="trigger" /></template>
    <slot />
  </n-popover>
</template>
<script setup lang="ts">
import { NModal, NPopover } from 'naive-ui'
defineProps<{ mobile: boolean; show: boolean; label: string }>()
const emit = defineEmits<{ 'update:show': [value: boolean] }>()
</script>
<style scoped>
.panel-trigger { display:inline-flex; }
.phone-panel {
  box-sizing:border-box; width:min(400px,calc(100vw - 24px)); max-height:85dvh;
  overflow:auto; overscroll-behavior:contain; background:var(--fonu-surface);
  color:var(--fonu-text); padding:14px; border-radius:var(--fonu-radius);
}
</style>
