<template>
  <n-button @click="open">网络设置</n-button>
  <n-modal v-model:show="visible" preset="card" title="动态域名网络设置" :style="{ width: 'min(680px, calc(100vw - 24px))' }" :mask-closable="!busy" :close-on-esc="!busy" :closable="!busy">
    <n-spin :show="loading">
      <div v-if="draft" class="network-body">
        <p class="hint">配置公网 IP 检测来源。检测始终直连，独立探测 IPv4 与 IPv6，不影响 DNS 服务商 API 请求。</p>
        <div>
          <strong>请求实现</strong>
          <p class="hint">内置 HTTP（Go）</p>
        </div>
        <div>
          <strong>借助公共 DNS</strong>
          <n-select v-model:value="draft.public_dns" :options="dnsOptions" :disabled="busy" />
          <p class="hint">仅用于解析公网 IP 探测地址，默认使用系统 DNS；指定公共 DNS 时需确保网络允许 DNS 查询。</p>
        </div>
        <section v-for="field in fields" :key="field.key" class="source-section">
          <div class="source-head">
            <strong>{{ field.label }}</strong>
            <n-button size="small" :disabled="busy || draft[field.key].length >= 12" @click="addSource(field.key)">＋ 新增地址</n-button>
          </div>
          <div v-for="(_, i) in draft[field.key]" :key="i" class="source-row">
            <n-input v-model:value="draft[field.key][i]" :disabled="busy" placeholder="https://..." />
            <n-button quaternary :disabled="busy || draft[field.key].length <= 1" @click="removeSource(field.key, i)">删除</n-button>
          </div>
        </section>
        <p class="hint">按顺序尝试地址，仅接受对应 IP 类型的公网 IP 响应。</p>
        <n-alert v-if="result" :type="result.public_ipv4 || result.public_ipv6 ? 'info' : 'warning'" :bordered="false" title="直连检测结果">
          <div>IPv4：{{ result.public_ipv4 || '未检测到' }}</div>
          <div>IPv6：{{ result.public_ipv6 || '未检测到' }}</div>
          <div>本次测试未保存设置，也未更新 DNS 记录。</div>
        </n-alert>
      </div>
      <n-alert v-else-if="!loading" type="error" :bordered="false">读取网络设置失败，请重新打开。</n-alert>
    </n-spin>
    <template #footer>
      <div class="network-footer">
        <n-button quaternary :disabled="busy || !defaults" @click="restore">恢复出厂地址</n-button>
        <div class="network-actions">
          <n-button :disabled="busy" @click="visible = false">取消</n-button>
          <n-button :loading="testing" :disabled="busy || !draft" @click="test">测试检测源（直连）</n-button>
          <n-button type="primary" :loading="saving" :disabled="busy || !draft" @click="save">保存</n-button>
        </div>
      </div>
    </template>
  </n-modal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NAlert, NButton, NInput, NModal, NSelect, NSpin, useMessage } from 'naive-ui'
import { api, type DDNSNetworkConfig } from '../api/client'

const emit = defineEmits<{ saved: [] }>()
const message = useMessage()
const visible = ref(false)
const loading = ref(false)
const saving = ref(false)
const testing = ref(false)
const busy = computed(() => loading.value || saving.value || testing.value)
const draft = ref<DDNSNetworkConfig | null>(null)
const defaults = ref<DDNSNetworkConfig | null>(null)
const result = ref<{ public_ipv4: string; public_ipv6: string } | null>(null)
const fields = [
  { key: 'ipv4_sources', label: 'IPv4 探测地址' },
  { key: 'ipv6_sources', label: 'IPv6 探测地址' },
] as const
const dnsOptions = [
  { label: '系统 DNS（默认）', value: 'system' },
  { label: '阿里 DNS', value: 'aliyun' },
  { label: 'Cloudflare DNS', value: 'cloudflare' },
  { label: 'Google DNS', value: 'google' },
]
function clone(cfg: DDNSNetworkConfig): DDNSNetworkConfig {
  return { ...cfg, ipv4_sources: [...cfg.ipv4_sources], ipv6_sources: [...cfg.ipv6_sources] }
}
watch(draft, () => { result.value = null }, { deep: true })
async function open() {
  if (busy.value) return
  visible.value = true
  draft.value = null
  defaults.value = null
  result.value = null
  loading.value = true
  try {
    const data = await api.getDDNSNetwork()
    draft.value = clone(data.config)
    defaults.value = clone(data.defaults)
  } catch (error) {
    message.error(error instanceof Error ? error.message : '读取网络设置失败')
  } finally { loading.value = false }
}
function addSource(key: 'ipv4_sources' | 'ipv6_sources') {
  if (draft.value && draft.value[key].length < 12) draft.value[key].push('')
}
function removeSource(key: 'ipv4_sources' | 'ipv6_sources', index: number) {
  if (draft.value && draft.value[key].length > 1) draft.value[key].splice(index, 1)
}
function restore() {
  if (defaults.value) draft.value = clone(defaults.value)
}
function payload(): DDNSNetworkConfig | null {
  if (!draft.value) return null
  const cfg = clone(draft.value)
  cfg.ipv4_sources = cfg.ipv4_sources.map(s => s.trim())
  cfg.ipv6_sources = cfg.ipv6_sources.map(s => s.trim())
  if ([...cfg.ipv4_sources, ...cfg.ipv6_sources].some(s => !s)) {
    message.warning('请填写完整探测地址或删除空白地址')
    return null
  }
  return cfg
}
async function test() {
  const cfg = payload()
  if (!cfg || busy.value) return
  testing.value = true
  result.value = null
  try { result.value = await api.testDDNSNetwork(cfg) }
  catch (error) { message.error(error instanceof Error ? error.message : '测试失败') }
  finally { testing.value = false }
}
async function save() {
  const cfg = payload()
  if (!cfg || busy.value) return
  saving.value = true
  try {
    await api.saveDDNSNetwork(cfg)
    visible.value = false
    message.success('网络设置已保存')
    emit('saved')
  } catch (error) { message.error(error instanceof Error ? error.message : '保存失败') }
  finally { saving.value = false }
}
</script>

<style scoped>
.network-body { display:grid; gap:16px; max-height:calc(100vh - 180px); overflow-y:auto; padding:2px 4px; }
.hint { margin:4px 0; color:var(--fonu-text-secondary); font-size:13px; line-height:1.5; }
.source-section { display:grid; gap:8px; }
.source-head, .source-row, .network-footer, .network-actions { display:flex; gap:8px; align-items:center; }
.source-head, .network-footer { justify-content:space-between; }
.source-row :deep(.n-input) { flex:1; min-width:0; }
.network-actions, .network-footer { flex-wrap:wrap; }
.network-body :deep(.n-select) { margin-top:6px; }
</style>
