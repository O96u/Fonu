<template>
  <div class="origin-picker">
    <div class="origin-tools">
      <strong>加速域名</strong>
      <span class="muted">已选择 {{ selected.length }} 个</span>
    </div>
    <n-alert v-if="error" type="error" :bordered="false">{{ error }}</n-alert>
    <n-spin :show="loading">
      <template v-if="origins !== null">
        <n-input v-model:value="search" clearable placeholder="搜索加速域名或源站 IP" aria-label="搜索加速域名" />
        <div class="origin-tools">
          <n-checkbox :checked="allSelected" :indeterminate="someSelected && !allSelected" :disabled="!available.length || busy" @update:checked="selectVisible">选择当前结果</n-checkbox>
          <span class="muted">{{ filtered.length }} 个域名</span>
        </div>
        <div class="origin-list">
          <div v-for="item in filtered" :key="item.domain" class="origin-row">
            <n-checkbox :checked="selected.includes(item.domain)" :disabled="busy || !!item.reason" @update:checked="v => toggle(item.domain, v)" :aria-label="item.domain" />
            <div class="origin-identity">
              <strong>{{ item.domain }}</strong>
              <small>{{ item.reason || item.ip || '未知源站' }}</small>
            </div>
            <div v-if="!item.reason" class="origin-tags">
              <n-tag v-if="item.ipv4" size="small" :bordered="false">IPv4</n-tag>
              <n-tag v-if="item.ipv6" size="small" :bordered="false" type="info">IPv6</n-tag>
            </div>
          </div>
          <p v-if="!filtered.length" class="empty">{{ search ? '未找到匹配域名' : '没有可添加的加速域名' }}</p>
        </div>
      </template>
      <p v-else class="muted">{{ loading ? '正在读取云端源站…' : '测试连接后，可从云端选择加速域名。' }}</p>
    </n-spin>
    <n-button quaternary size="small" :disabled="busy" @click="manualOpen = !manualOpen">{{ manualOpen ? '收起手动添加' : '+ 手动添加域名' }}</n-button>
    <n-input v-if="manualOpen" v-model:value="manual" type="textarea" :autosize="{ minRows: 2, maxRows: 5 }" :disabled="busy" placeholder="每行一个完整加速域名，例如 nas.example.com" aria-label="手动添加加速域名" />
    <p v-if="manualOpen" class="muted">仅填写云端已有的加速域名。同步时会检查实际源站类型，不创建新源站。</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NAlert, NButton, NCheckbox, NInput, NSpin, NTag } from 'naive-ui'
import type { DDNSOriginChoice } from '../api/types'
const props = defineProps<{ origins: DDNSOriginChoice[] | null; loading?: boolean; busy?: boolean; error?: string }>()
const selected = defineModel<string[]>('selected', { required: true })
const manual = defineModel<string>('manual', { required: true })
const search = ref('')
const manualOpen = ref(!!manual.value)
const filtered = computed(() => (props.origins ?? []).filter(item => (item.domain + ' ' + item.ip).toLowerCase().includes(search.value.trim().toLowerCase())))
const available = computed(() => filtered.value.filter(item => !item.reason).map(item => item.domain))
const allSelected = computed(() => available.value.length > 0 && available.value.every(domain => selected.value.includes(domain)))
const someSelected = computed(() => available.value.some(domain => selected.value.includes(domain)))
function toggle(domain: string, checked: boolean) {
  selected.value = checked ? [...new Set([...selected.value, domain])] : selected.value.filter(item => item !== domain)
}
function selectVisible(checked: boolean) {
  selected.value = checked ? [...new Set([...selected.value, ...available.value])] : selected.value.filter(item => !available.value.includes(item))
}
</script>

<style scoped>
.origin-picker { display: grid; gap: 10px; }
.origin-tools, .origin-row, .origin-tags { display: flex; align-items: center; gap: 8px; }
.origin-tools { justify-content: space-between; margin-bottom: 4px; }
.origin-list { max-height: 260px; overflow-y: auto; border: 1px solid var(--fonu-border); border-radius: var(--fonu-radius); }
.origin-row { padding: 12px; border-bottom: 1px solid var(--fonu-border); }
.origin-row:last-child { border-bottom: 0; }
.origin-identity { display: grid; min-width: 0; flex: 1; gap: 3px; overflow-wrap: anywhere; }
.origin-identity small, .muted { font-size: 12px; color: var(--fonu-text-secondary); }
.origin-tags { flex-wrap: wrap; justify-content: flex-end; }
.empty { text-align: center; padding: 12px; color: var(--fonu-text-secondary); }
@media(max-width: 480px) { .origin-row { flex-wrap: wrap; } .origin-tags { width: 100%; padding-left: 24px; justify-content: flex-start; } }
</style>
