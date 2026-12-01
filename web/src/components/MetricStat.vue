<script setup lang="ts">
import { computed } from 'vue'
import { NSpin } from 'naive-ui'

const props = withDefaults(
  defineProps<{
    label: string
    value?: string
    hint?: string
    /** 相对昨日的变化，单位是百分比。没有数据时显示 —。 */
    delta?: number | null
    previous?: string
    compare?: boolean
    loading?: boolean
    clickable?: boolean
  }>(),
  { compare: false, delta: null },
)

const emit=defineEmits<{select:[]}>()
const deltaText = computed(() => {
  const n = props.delta
  if (n == null || Number.isNaN(n)) return '—'
  const abs = Math.abs(n)
  const digits = abs >= 10 || Number.isInteger(n) ? 0 : 1
  const sign = n > 0 ? '+' : ''
  return `${sign}${n.toFixed(digits)}%`
})

const deltaClass = computed(() => {
  const n = props.delta
  if (n == null || Number.isNaN(n) || n === 0) return ''
  return n > 0 ? 'metric__delta--up' : 'metric__delta--down'
})
</script>

<template>
  <component :is="clickable ? 'button' : 'article'" class="metric" :class="{'metric--clickable':clickable}" :type="clickable?'button':undefined" :aria-label="clickable?label+'明细':undefined" :aria-busy="loading" @click="clickable&&emit('select')">
    <div class="metric__label">
      {{ label }}
      <span v-if="hint" class="metric__hint">{{ hint }}</span><span v-if="clickable" class="metric__arrow" aria-hidden="true">›</span>
    </div>
    <div class="metric__value">
      <span v-if="loading" class="metric__loading" role="status" :aria-label="label + '正在统计'"><n-spin :size="26" /></span>
      <slot v-else>{{ value }}</slot>
    </div>
    <div v-if="compare" class="metric__foot" :class="{ 'metric__foot--loading': loading }">
      <span>较昨日</span>
      <span class="metric__delta" :class="deltaClass">{{ deltaText }}</span>
      <span v-if="previous" class="metric__prev">昨日 {{ previous }}</span>
    </div>
  </component>
</template>

<style scoped>
.metric {
  min-width: 0;
  min-height: 108px;
  padding: 14px 16px;
  border-radius: var(--fonu-radius);
  background: var(--fonu-surface);
  border: 1px solid var(--fonu-border);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.metric__label {
  display: flex;
  align-items: baseline;
  gap: 6px;
  font-size: 13px;
  color: var(--fonu-text-muted);
}

.metric__hint {
  font-size: 12px;
  color: var(--fonu-text-muted);
}

.metric__value {
  font-size: 26px;
  font-weight: 700;
  line-height: 1.15;
  font-variant-numeric: tabular-nums;
  color: var(--fonu-text);
}

.metric__value :deep(a) {
  color: inherit;
  text-decoration: none;
}

.metric__value :deep(a:hover) {
  text-decoration: underline;
}

.metric__foot {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: auto;
  font-size: 12px;
  color: var(--fonu-text-muted);
}

.metric__delta--up {
  color: var(--fonu-error);
  font-weight: 600;
}

.metric__delta--down {
  color: var(--fonu-success);
  font-weight: 600;
}

.metric__prev {
  margin-left: auto;
}
.metric { box-shadow:var(--fonu-shadow); }
.metric__label::before { content:''; display:inline-block; width:7px; height:7px; border-radius:50%; background:var(--fonu-brand); flex-shrink:0; }
.metric__value { min-height:1.15em; }
.metric__loading { display:inline-flex; align-items:center; vertical-align:middle; }
.metric__foot--loading { visibility:hidden; }
.metric--clickable{font:inherit;text-align:left;cursor:pointer;width:100%;color:inherit}.metric--clickable:hover{background:var(--fonu-brand-soft)!important}.metric--clickable:focus-visible{outline:2px solid var(--fonu-brand);outline-offset:-2px}.metric__arrow{margin-left:auto;font-size:16px;line-height:1}
</style>
