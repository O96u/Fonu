<template>
  <div class="provider-form">
    <div v-if="!editing" class="provider-form__field">
      <label class="provider-form__label">同步类型</label>
      <div class="mode-options">
        <button type="button" class="mode-option" :class="{ 'mode-option--active': !edge }" :aria-pressed="!edge" :disabled="saving || testing" @click="chooseMode(false)">
          <strong>DNS 动态解析</strong><small>更新 DNS 解析记录</small>
        </button>
        <button type="button" class="mode-option" :class="{ 'mode-option--active': edge }" :aria-pressed="edge" :disabled="saving || testing" @click="chooseMode(true)">
          <strong>边缘源站同步</strong><small>更新边缘平台已有源站 IP</small>
        </button>
      </div>
    </div>
    <div class="provider-form__field">
      <label class="provider-form__label">名称（选填）</label>
      <n-input
        v-model:value="form.remark"
        :disabled="saving"
        placeholder="选填，便于区分多个任务"
        size="small"
      />
    </div>

    <div class="provider-form__field">
      <label class="provider-form__label">服务商</label>
      <div class="provider-select">
        <span class="provider-logo provider-logo--md" :class="{ 'provider-logo--dnshe': form.provider === 'dnshe' }">
          <img :src="providerIcon(form.provider)" :alt="providerLabel(form.provider)" />
        </span>
        <n-select
          v-model:value="form.provider"
          :options="visibleProviderOptions"
          :disabled="!!editing || saving || testing"
          size="small"
          class="provider-select__input"
        />
      </div>
    </div>

    <div v-if="form.provider === 'dnspod'" class="provider-form__field">
      <label class="provider-form__label">Token ID</label>
      <n-input v-model:value="form.api_token_id" placeholder="DNSPod ID" size="small" />
    </div>

    <div class="provider-form__field">
      <label class="provider-form__label provider-secret-label">
        <span>{{ credentialLabel }}</span>
        <n-tag v-if="editing?.has_token" size="small" type="success" :bordered="false">
          {{ CONFIGURED_SECRET_TAG }}
        </n-tag>
      </label>
      <n-input
        v-model:value="form.api_token"
        :disabled="saving"
        type="password"
        show-password-on="click"
        :placeholder="credentialPlaceholder"
        size="small"
      />
    </div>

    <div
      v-if="form.provider === 'esa' || form.provider === 'edgeone' || form.provider === 'dnshe' || form.provider === 'alidns' || form.provider === 'tencentcloud' || form.provider === 'volcengine' || form.provider === 'huaweicloud' || form.provider === 'baiducloud'"
      class="provider-form__field"
    >
      <label class="provider-form__label provider-secret-label">
        <span>{{ secretLabel }}</span>
        <n-tag v-if="editing?.has_token" size="small" type="success" :bordered="false">
          {{ CONFIGURED_SECRET_TAG }}
        </n-tag>
      </label>
      <n-input
        v-model:value="form.api_secret"
        :disabled="saving"
        type="password"
        show-password-on="click"
        :placeholder="editing?.has_token ? CONFIGURED_SECRET_PLACEHOLDER : secretPlaceholder"
        size="small"
      />
    </div>

    <div v-if="form.provider !== 'dnshe'" class="provider-form__actions provider-form__actions--test">
      <n-button :loading="testing" :disabled="saving" @click="emit('test')">测试连接</n-button>
      <n-tag v-if="connected" type="success" :bordered="false">连接成功</n-tag>
    </div>
    <n-alert v-if="connectionError" type="error" :bordered="false">{{ connectionError }}</n-alert>
    <template v-if="!editing && edge">
      <n-divider />
      <DdnsOriginPicker :origins="origins ?? null" :loading="testing" :busy="saving || testing" v-model:selected="selected" v-model:manual="manual" />
    </template>
    <div v-else-if="!editing && form.provider !== 'dnshe'" class="provider-form__field">
      <label class="provider-form__label">域名</label>
      <n-input v-model:value="manual" type="textarea" :autosize="{ minRows: 2, maxRows: 6 }" placeholder="每行一个完整域名，例如 nas.example.com" />
    </div>
    <n-divider />
    <div class="provider-form__field"><strong>{{ form.provider === 'dnshe' ? '账户设置' : '同步设置' }}</strong></div>
    <p v-if="edge" class="provider-form__hint">仅更新已有 IP 源站；每种地址类型更新第一个 IP，保留其余地址，不自动新增地址类型。</p>
    <div v-if="form.provider === 'dnshe'" class="provider-form__switches">
      <div class="settings-switch"><span>账户自动续期</span><n-switch v-model:value="form.auto_renew" :disabled="saving" size="small" /></div>
    </div>
    <div v-else-if="!editing?.acme_only" class="provider-form__switches">
      <div class="settings-switch"><span>IPv4</span><n-switch v-model:value="form.ipv4_enabled" :disabled="saving || (unavailableV4 && !form.ipv4_enabled)" size="small" /></div>
      <div class="settings-switch"><span>IPv6</span><n-switch v-model:value="form.ipv6_enabled" :disabled="saving || (unavailableV6 && !form.ipv6_enabled)" size="small" /></div>
      <div class="settings-switch"><span>启用</span><n-switch v-model:value="form.enabled" :disabled="saving" size="small" /></div>
    </div>
    <div class="provider-form__actions">
      <n-button size="small" quaternary @click="emit('cancel')">取消</n-button>
      <n-button type="primary" :loading="saving" :disabled="testing" @click="emit('save')">{{ editing ? '保存配置' : form.provider === 'dnshe' ? '添加账户' : '创建任务' }}</n-button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, watch } from 'vue'
import { NAlert, NButton, NDivider, NInput, NSelect, NSwitch, NTag } from 'naive-ui'
import { CONFIGURED_SECRET_PLACEHOLDER, CONFIGURED_SECRET_TAG } from '../constants/secretField'
import aliyunIcon from '../assets/brand/dns/aliyun.png'
import cloudflareIcon from '../assets/brand/dns/cloudflare.png'
import dnspodIcon from '../assets/brand/dns/dnspod.png'
import tencentcloudIcon from '../assets/brand/dns/tencentcloud.png'
import volcengineIcon from '../assets/brand/dns/volcengine.png'
import huaweicloudIcon from '../assets/brand/dns/huaweicloud.png'
import baiducloudIcon from '../assets/brand/dns/baiducloud.svg'
import dnsheIcon from '../assets/brand/dns/dnshe.png'
import type { DDNSConfig, DDNSOriginChoice } from '../api/types'
import DdnsOriginPicker from './DdnsOriginPicker.vue'

export type ProviderForm = {
  provider: string
  api_token: string
  api_token_id: string
  api_secret: string
  ipv4_enabled: boolean
  ipv6_enabled: boolean
  enabled: boolean
  remark: string
  auto_renew: boolean
}

const props = defineProps<{
  form: ProviderForm
  editing?: DDNSConfig | null
  saving?: boolean
  testing?: boolean
  origins?: DDNSOriginChoice[] | null
  connected?: boolean
  connectionError?: string
}>()

const selected = defineModel<string[]>('selected', { default: () => [] })
const manual = defineModel<string>('manual', { default: '' })
const edge = computed(() => ['edgeone', 'esa'].includes(props.form.provider))
const emit = defineEmits<{
  save: []
  test: []
  cancel: []
}>()

const providerOptions = [
  { label: 'Cloudflare', value: 'cloudflare' },
  { label: 'DNSPod', value: 'dnspod' },
  { label: '腾讯云 EdgeOne 源站同步', value: 'edgeone' },
  { label: '阿里云 ESA 源站同步', value: 'esa' },
  { label: '阿里云 DNS', value: 'alidns' },
  { label: '腾讯云 DNS', value: 'tencentcloud' },
  { label: '火山引擎 DNS', value: 'volcengine' },
  { label: '华为云 DNS', value: 'huaweicloud' },
  { label: '百度云 DNS', value: 'baiducloud' },
  { label: 'DNSHE', value: 'dnshe' },
]

const visibleProviderOptions = computed(() => providerOptions.filter(item => ['edgeone', 'esa'].includes(item.value) === edge.value))
function chooseMode(value: boolean) {
  if (value !== edge.value) props.form.provider = value ? 'esa' : 'cloudflare'
}
const selectedChoices = computed(() => (props.origins ?? []).filter(item => selected.value.includes(item.domain) && !item.reason))
const allKnown = computed(() => edge.value && !manual.value.trim() && selected.value.length > 0 && selectedChoices.value.length === selected.value.length)
const existingOrigins = computed(() => props.editing?.domain_records ?? [])
const existingKnown = computed(() => edge.value && existingOrigins.value.length > 0 && existingOrigins.value.every(record => record.origin_known))
const unavailableV4 = computed(() => props.editing ? existingKnown.value && !existingOrigins.value.some(record => !!record.ipv4) : allKnown.value && !selectedChoices.value.some(item => item.ipv4))
const unavailableV6 = computed(() => props.editing ? existingKnown.value && !existingOrigins.value.some(record => !!record.ipv6) : allKnown.value && !selectedChoices.value.some(item => item.ipv6))
watch([unavailableV4, unavailableV6], ([noV4, noV6]) => {
  if (props.editing) return
  if (noV4) { props.form.ipv4_enabled = false; props.form.ipv6_enabled = true }
  if (noV6) { props.form.ipv6_enabled = false; props.form.ipv4_enabled = true }
})

const providerMap: Record<string, { label: string; icon: string }> = {
  cloudflare: { label: 'Cloudflare', icon: cloudflareIcon },
  dnspod: { label: 'DNSPod', icon: dnspodIcon },
  esa: { label: '阿里云 ESA 源站同步', icon: aliyunIcon },
  edgeone: { label: '腾讯云 EdgeOne 源站同步', icon: tencentcloudIcon },
  alidns: { label: '阿里云 DNS', icon: aliyunIcon },
  tencentcloud: { label: '腾讯云 DNS', icon: tencentcloudIcon },
  volcengine: { label: '火山引擎 DNS', icon: volcengineIcon },
  huaweicloud: { label: '华为云 DNS', icon: huaweicloudIcon },
  baiducloud: { label: '百度云 DNS', icon: baiducloudIcon },
  dnshe: { label: 'DNSHE', icon: dnsheIcon },
}

const credentialLabel = computed(() => {
  if (props.form.provider === 'esa' || props.form.provider === 'alidns' || props.form.provider === 'volcengine') return 'AccessKey ID'
  if (props.form.provider === 'huaweicloud' || props.form.provider === 'baiducloud') return 'Access Key ID'
  if (props.form.provider === 'edgeone' || props.form.provider === 'tencentcloud') return 'SecretId'
  if (props.form.provider === 'dnspod') return 'Token'
  if (props.form.provider === 'dnshe') return 'API Key'
  return 'API Token'
})

const secretLabel = computed(() => {
  if (props.form.provider === 'dnshe') return 'API Secret'
  if (props.form.provider === 'edgeone' || props.form.provider === 'tencentcloud') return 'SecretKey'
  if (props.form.provider === 'huaweicloud' || props.form.provider === 'baiducloud') return 'Secret Access Key'
  return 'AccessKey Secret'
})

const secretPlaceholder = computed(() => {
  if (props.form.provider === 'dnshe') return 'DNSHE API Secret'
  if (props.form.provider === 'edgeone' || props.form.provider === 'tencentcloud') return '腾讯云 SecretKey'
  if (props.form.provider === 'huaweicloud' || props.form.provider === 'baiducloud') return 'Secret Access Key'
  return 'AccessKey Secret'
})

const credentialPlaceholder = computed(() => {
  if (props.editing?.has_token) return CONFIGURED_SECRET_PLACEHOLDER
  if (props.form.provider === 'esa' || props.form.provider === 'alidns' || props.form.provider === 'volcengine') return 'AccessKey ID'
  if (props.form.provider === 'huaweicloud' || props.form.provider === 'baiducloud') return 'Access Key ID'
  if (props.form.provider === 'edgeone' || props.form.provider === 'tencentcloud') return '腾讯云 SecretId'
  if (props.form.provider === 'dnspod') return 'DNSPod Token'
  if (props.form.provider === 'dnshe') return '在 DNSHE 控制台 API 管理创建'
  return 'Cloudflare API Token'
})

function providerLabel(v: string) {
  return providerMap[v]?.label ?? v
}

function providerIcon(v: string) {
  return providerMap[v]?.icon ?? ''
}
</script>

<style scoped>
.provider-form { display: grid; gap: 4px; }
.mode-options { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.mode-option { display:grid; text-align:left; gap:6px; padding:14px; cursor:pointer; background:var(--fonu-surface); color:var(--fonu-text); border:1px solid var(--fonu-border); border-radius:var(--fonu-radius); }
.mode-option small { font-size:12px; color:var(--fonu-text-secondary); }
.mode-option--active { border-color:var(--fonu-primary, #10b981); box-shadow:inset 0 0 0 1px var(--fonu-primary, #10b981); }
.mode-option:disabled { cursor:default; opacity:.7; }
.provider-form__actions--test { justify-content:flex-start !important; align-items:center; }
@media(max-width:420px) { .mode-options { grid-template-columns:1fr; } }

.provider-form__head {
  margin-bottom: 10px;
}

.provider-form__title {
  font-size: 14px;
  font-weight: 600;
  color: var(--fonu-text);
}

.provider-form__field {
  margin-bottom: 10px;
}

.provider-form__label {
  display: block;
  margin-bottom: 6px;
  font-size: 12px;
  color: var(--fonu-text-secondary);
}

.provider-select {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
}

.provider-select__input {
  flex: 1;
  min-width: 0;
}

.provider-logo {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  overflow: hidden;
  flex-shrink: 0;
  background: #fff;
  border: 1px solid var(--fonu-border);
}

.provider-logo--md {
  width: 32px;
  height: 32px;
}

.provider-logo img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
}

.provider-logo--dnshe {
  background: #e0f2fe;
  border-color: #bae6fd;
  padding: 3px;
}

.provider-form__switches {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin: 8px 0 12px;
}

.settings-switch {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  color: var(--fonu-text);
}

.provider-form__actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
  flex-wrap: wrap;
}

.provider-secret-label {
  display: flex;
  align-items: center;
  gap: 8px;
}

.provider-form__hint {
  margin: 6px 0 0;
  font-size: 11px;
  line-height: 1.45;
  color: var(--fonu-text-secondary);
}
</style>
