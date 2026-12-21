<template>
  <n-button @click="open">网络设置</n-button>
  <n-modal v-model:show="visible" preset="card" title="动态域名网络设置" :style="{ width: 'min(820px, calc(100vw - 24px))' }" :mask-closable="!busy" :close-on-esc="!busy" :closable="!busy">
    <n-spin :show="loading">
      <div v-if="draft" class="network-body">
        <section class="source-section">
          <strong>全局同步周期</strong>
          <div class="source-row">
            <n-input-number v-model:value="interval" :min="1" :max="1440" :precision="0" :disabled="busy || !intervalReady" aria-label="全局同步周期" />
            <span>分钟</span>
            <n-button :loading="savingInterval" :disabled="busy || !intervalReady || interval === null || interval === savedInterval" @click="saveInterval">保存周期</n-button>
          </div>
          <p class="hint">适用于所有 DNS 解析和边缘源站同步任务，不是单个任务的周期。</p>
        </section>
        <p class="hint">配置 IPv4 与 IPv6 的取址策略。HTTP 探测始终直连，不影响 DNS 服务商 API 请求。测试不会保存设置，请点击保存使定时任务生效。</p>
        <section v-for="family in families" :key="family.method" class="source-section">
          <strong>{{ family.label }} 获取方式</strong>
          <n-select v-model:value="draft[family.method]" :options="methodOptions" :disabled="busy" />
          <template v-if="draft[family.method] !== 'http'">
            <n-select v-model:value="draft[family.iface]" :options="interfaceOptions" :disabled="busy" />
            <p class="hint">自动选择使用系统路由的出口接口；指定网卡时只检查该接口，自动模式失败后仍会通过 HTTP 获取实际出口 IP。</p>
          </template>
        </section>
        <p class="hint">网卡只接受合格公网地址，不保证公网入站可达；IPv6 优先稳定地址。</p>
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
            <n-button quaternary type="error" :disabled="busy || draft[field.key].length <= 1" @click="removeSource(field.key, i)">删除</n-button>
          </div>
        </section>
        <p class="hint">优先尝试最近成功的地址，每个地址族最多 3 个并发请求，仅接受对应类型的有效公网 IP。</p>
      </div>
      <n-alert v-else-if="!loading" type="error" :bordered="false">读取网络设置失败，请重新打开。</n-alert>
    </n-spin>
    <template #footer>
      <div class="network-feedback" aria-live="polite" data-testid="ddns-probe-feedback">
        <n-alert v-if="testing" type="info" :bordered="false">正在分别检测 IPv4 / IPv6，最多约 10 秒…</n-alert>
        <n-alert v-else-if="testError" type="error" :bordered="false" title="检测失败">{{ testError }}</n-alert>
        <n-alert v-else-if="result" :type="result.public_ipv4 && result.public_ipv6 ? 'success' : result.public_ipv4 || result.public_ipv6 ? 'warning' : 'error'" :bordered="false" :title="result.public_ipv4 && result.public_ipv6 ? '检测成功' : result.public_ipv4 || result.public_ipv6 ? '部分检测成功' : '未检测到公网 IP'">
          <div class="probe-results">
            <div><strong>IPv4</strong><span>{{ result.public_ipv4 || result.ipv4_error || '未检测到' }}</span><small v-if="result.ipv4_source || result.ipv4_detail">{{ result.ipv4_source }} {{ result.ipv4_detail }}</small></div>
            <div><strong>IPv6</strong><span>{{ result.public_ipv6 || result.ipv6_error || '未检测到' }}</span><small v-if="result.ipv6_source || result.ipv6_detail">{{ result.ipv6_source }} {{ result.ipv6_detail }}</small></div>
          </div>
          <p class="hint">耗时 {{ ((result.elapsed_ms ?? 0) / 1000).toFixed(1) }} 秒 · 未保存配置，也未更新 DNS 记录</p>
        </n-alert>
      </div>
      <div class="network-footer">
        <n-button quaternary :disabled="busy || !defaults" @click="restore">恢复出厂地址</n-button>
        <div class="network-actions">
          <n-button :disabled="busy" @click="visible = false">取消</n-button>
          <n-button :loading="testing" :disabled="busy || !draft" @click="test">测试取址</n-button>
          <n-button type="primary" :loading="saving" :disabled="busy || !draft" @click="save">保存</n-button>
        </div>
      </div>
    </template>
  </n-modal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NAlert, NButton, NInput, NInputNumber, NModal, NSelect, NSpin, useMessage } from 'naive-ui'
import { api, type DDNSNetworkConfig } from '../api/client'

const emit = defineEmits<{ saved: [] }>()
const message = useMessage()
const visible = ref(false)
const loading = ref(false)
const saving = ref(false)
const testing = ref(false)
const savingInterval = ref(false)
const interval = ref<number | null>(5)
const savedInterval = ref(5)
const intervalReady = ref(false)
const busy = computed(() => loading.value || saving.value || testing.value || savingInterval.value)
const draft = ref<DDNSNetworkConfig | null>(null)
const defaults = ref<DDNSNetworkConfig | null>(null)
const result = ref<Awaited<ReturnType<typeof api.testDDNSNetwork>> | null>(null)
const testError = ref('')
const interfaceNames = ref<string[]>([])
const families = [
  { label: 'IPv4', method: 'ipv4_method', iface: 'ipv4_interface' },
  { label: 'IPv6', method: 'ipv6_method', iface: 'ipv6_interface' },
] as const
const methodOptions = [
  { label: '自动获取（网卡优先，HTTP 兜底）', value: 'auto' },
  { label: '仅网卡获取', value: 'nic' },
  { label: '仅 HTTP 探测', value: 'http' },
]
const interfaceOptions = computed(() => [
  { label: '自动选择出口网卡', value: '' },
  ...Array.from(new Set([...interfaceNames.value, draft.value?.ipv4_interface, draft.value?.ipv6_interface].filter((v): v is string => Boolean(v)))).map(name => ({ label: name, value: name })),
])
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
  return { ...cfg, ipv4_method: cfg.ipv4_method || 'http', ipv6_method: cfg.ipv6_method || 'http', ipv4_interface: cfg.ipv4_interface || '', ipv6_interface: cfg.ipv6_interface || '', ipv4_sources: [...cfg.ipv4_sources], ipv6_sources: [...cfg.ipv6_sources] }
}
watch(draft, () => { result.value = null; testError.value = '' }, { deep: true })
async function open() {
  if (busy.value) return
  visible.value = true
  draft.value = null
  defaults.value = null
  result.value = null
  testError.value = ''
  loading.value = true
  intervalReady.value = false
  try {
    const [data, settings] = await Promise.all([api.getDDNSNetwork(), api.getSettings().catch(() => null)])
    if (settings) {
      interval.value = savedInterval.value = Number(settings.ddns_check_interval_minutes ?? 5)
      intervalReady.value = true
    }
    interfaceNames.value = data.interfaces || []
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
  testError.value = ''
  try {
    result.value = await api.testDDNSNetwork(cfg)
    if (result.value.public_ipv4 && result.value.public_ipv6) message.success('IPv4 / IPv6 检测成功')
    else if (result.value.public_ipv4 || result.value.public_ipv6) message.warning('部分检测成功，请查看结果')
    else message.error('未检测到公网 IP，请查看结果')
  }
  catch (error) { testError.value = error instanceof Error ? error.message : '测试失败'; message.error(testError.value) }
  finally { testing.value = false }
}
async function saveInterval() {
  if (busy.value || interval.value === null || !intervalReady.value) return
  const value = interval.value
  if (!Number.isInteger(value) || value < 1 || value > 1440) {
    message.warning('同步周期须为 1–1440 分钟的整数')
    return
  }
  savingInterval.value = true
  try {
    await api.saveSettings({ ddns_check_interval_minutes: String(value) })
    savedInterval.value = value
    message.success('全局同步周期已保存')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '保存周期失败')
  } finally {
    savingInterval.value = false
  }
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
.network-body { display:grid; gap:16px; max-height:calc(100vh - 320px); overflow-y:auto; padding:2px 4px; }
.hint { margin:4px 0; color:var(--fonu-text-secondary); font-size:13px; line-height:1.5; }
.source-section { display:grid; gap:8px; }
.source-head, .source-row, .network-footer, .network-actions { display:flex; gap:8px; align-items:center; }
.source-head, .network-footer { justify-content:space-between; }
.source-row :deep(.n-input) { flex:1; min-width:0; }
.network-actions, .network-footer { flex-wrap:wrap; }
.network-footer { padding:12px 0; row-gap:10px; }
.network-actions { margin-left:auto; }
.network-body :deep(.n-select) { margin-top:6px; }
.network-feedback:not(:empty) { margin:8px 0 4px; }
.probe-results { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:8px; }
.probe-results > div { min-width:0; display:grid; gap:3px; overflow-wrap:anywhere; }
@media(max-width:540px) { .probe-results {grid-template-columns:1fr;} }
</style>
