<template>
  <div class="provider-form">
    <p class="provider-form__label" v-if="form.provider === 'edgeone'">填写已有加速域名。每个域名仅同步一个直接配置的 IP 源站，请选择与源站一致的地址类型。</p>
    <p class="provider-form__label" v-if="form.provider === 'esa'">仅同步已开启代理的 A/AAAA 记录。每种地址类型更新第一个 IP，保留其余源站。</p>
    <div class="provider-form__head">
      <span class="provider-form__title">{{ editing ? '编辑配置' : '添加服务商' }}</span>
    </div>

    <div class="provider-form__field">
      <label class="provider-form__label">名称（选填）</label>
      <n-input
        v-model:value="form.remark"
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
          :options="providerOptions"
          :disabled="!!editing"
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
        type="password"
        show-password-on="click"
        :placeholder="editing?.has_token ? CONFIGURED_SECRET_PLACEHOLDER : secretPlaceholder"
        size="small"
      />
    </div>

    <div v-if="form.provider === 'dnshe'" class="provider-form__switches">
      <div class="settings-switch">
        <span>账户自动续期</span>
        <n-switch v-model:value="form.auto_renew" size="small" />
      </div>
    </div>
    <div v-else-if="!editing?.acme_only" class="provider-form__switches">
      <div class="settings-switch">
        <span>IPv4</span>
        <n-switch v-model:value="form.ipv4_enabled" size="small" />
      </div>
      <div class="settings-switch">
        <span>IPv6</span>
        <n-switch v-model:value="form.ipv6_enabled" size="small" />
      </div>
      <div class="settings-switch">
        <span>启用</span>
        <n-switch v-model:value="form.enabled" size="small" />
      </div>
    </div>

    <div v-if="edge" class="provider-form__field">
      <label class="provider-form__label">{{ editing ? '追加加速域名' : '加速域名' }}</label>
      <n-select v-if="origins?.length" v-model:value="selected" multiple filterable clearable
        size="small" :options="origins" placeholder="搜索并选择域名（可多选）" />
      <span v-else class="provider-form__label" role="status">
        {{ testing ? '正在读取云端源站…' : origins ? '没有可添加的 IP 源站。' : '测试连接后可从云端选择域名。' }}
        保存后也可手动添加。
      </span>
    </div>
    <div class="provider-form__actions">
      <n-button size="small" quaternary @click="emit('cancel')">取消</n-button>
      <n-button v-if="form.provider !== 'dnshe'" size="small" :loading="testing" @click="emit('test')">测试连接</n-button>
      <n-button size="small" type="primary" :loading="saving" :disabled="testing" @click="emit('save')">{{ edge && selected.length ? '保存 (' + selected.length + ')' : '保存' }}</n-button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NButton, NInput, NSelect, NSwitch, NTag } from 'naive-ui'
import { CONFIGURED_SECRET_PLACEHOLDER, CONFIGURED_SECRET_TAG } from '../constants/secretField'
import aliyunIcon from '../assets/brand/dns/aliyun.png'
import cloudflareIcon from '../assets/brand/dns/cloudflare.png'
import dnspodIcon from '../assets/brand/dns/dnspod.png'
import tencentcloudIcon from '../assets/brand/dns/tencentcloud.png'
import volcengineIcon from '../assets/brand/dns/volcengine.png'
import huaweicloudIcon from '../assets/brand/dns/huaweicloud.png'
import baiducloudIcon from '../assets/brand/dns/baiducloud.svg'
import dnsheIcon from '../assets/brand/dns/dnshe.png'
import type { DDNSConfig } from '../api/types'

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
  origins?: { label: string; value: string }[] | null
}>()

const selected = defineModel<string[]>('selected', { default: () => [] })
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
