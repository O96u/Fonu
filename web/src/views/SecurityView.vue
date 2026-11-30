<template>
  <PageHeader :title="'WAF 防护'" :description="'统一管理网关防护策略与安全事件'">
  </PageHeader>
  <LoadError v-if="pageError" :message="pageError" @retry="load" />
  <n-spin v-else :show="loading">
    <div class="settings-workspace waf-workspace">
      <nav class="settings-navigation" :style="{ '--settings-columns': categories.length }" aria-label="防护分类">
        <button v-for="item in categories" :key="item.key" type="button" class="settings-nav-item" :class="{'is-active':settingsTab===item.key}" :aria-current="settingsTab===item.key?'page':undefined" :disabled="saving || ruleGroupBusy || servicePolicyBusy" :data-testid="'settings-tab-'+item.key" @click="switchTab(item.key)">
          <n-icon :component="item.icon" /><span class="settings-nav-label">{{ item.label }}</span><span v-if="dirtyGroups[item.key]||(item.key==='rules'&&ruleGroupDirty)" class="dirty-dot" title="未保存修改" />
        </button>
      </nav>
      <div class="settings-category-head waf-category-head"><p>{{ categoryDescription }}</p><StatusBadge v-if="currentCanSave" :kind="currentDirty?'warning':'success'" :text="currentDirty?'未保存修改':'配置已保存'"/></div>
      <fieldset class="settings-content" :disabled="saving">
        <div v-if="settingsTab==='overview'" class="waf-overview">
          <WAFSummaryPanel>
            <template #recent><WAFRecentEvents :limit="5" compact/></template>
            <template #engine><FonuCard title="防护引擎" subtitle="Coraza + OWASP CRS">
              <template #header><router-link class="waf-text-link" :to="{name:'proxies',query:{diagnostics:'1'}}">运行诊断 →</router-link></template>
              <NativeGatewayPanel security-only/>
            </FonuCard></template>
          </WAFSummaryPanel>
        </div>
        <div v-else-if="settingsTab==='services'" class="settings-grid settings-grid--single">
          <FonuCard title="全局默认策略">
            <div class="waf-default-row">
              <div class="waf-default-label"><strong>防护模式 <FieldHelp title="全局防护模式" description="仅影响继承全局的服务；关闭停止 CRS 检测，仅检测记录命中，检测并拦截拒绝满足阻断条件的请求。访问控制独立生效。"/></strong><p class="field-hint">仅影响继承全局的服务；访问控制独立生效。</p></div>
              <n-select v-model:value="wafDefaultMode" :options="wafModeOptions" class="waf-mode-select" aria-label="全局默认防护模式" data-testid="waf-default-mode"/>
            </div>
            <p class="field-hint waf-mode-hint">{{wafDefaultMode==='off'?'不执行 CRS 检测。':wafDefaultMode==='detect'?'记录规则命中，不因 WAF 拦截请求。':'检测并拒绝命中阻断条件的请求。'}} IP 黑白名单、地域限制、认证、限流及请求大小限制不受此模式影响。</p>
          </FonuCard>
          <FonuCard title="服务防护策略"><SecurityServicePanel :global-region="savedGlobalRegion" :global-mode="savedSettings.waf_default_mode || 'off'" :draft-mode="wafDefaultMode" :parent-busy="saving" @busy="servicePolicyBusy=$event"/></FonuCard>
        </div>
        <div v-else-if="settingsTab==='access'" class="waf-access-grid"><FonuCard title="可信代理" subtitle="真实客户端 IP">
        <div class="security-form proxy-security-form">
          <p class="field-hint proxy-security-form__intro">
            仅在 CDN 或多层 HTTP 代理场景配置，确保访问控制识别真实客户端 IP。
          </p>
          <div class="form-switch-row">
            <div class="form-switch-row__text">
              <div class="form-switch-row__label">启用信任代理</div>
              <div class="form-switch-row__hint">仅在 Fonu 前方存在可信 HTTP 代理时开启</div>
            </div>
            <n-switch v-model:value="trustedProxyEnabled" />
          </div>
          <n-alert type="info" :bordered="false">直接公网访问、DDNS 或 Cloudflare 灰云保持关闭。橙云选择 Cloudflare；自建代理仅填写实际连接 Fonu 的代理 IP。不要信任整个公网或不受控制的内网段。</n-alert>
          <div v-if="trustedProxyEnabled" class="settings-fields settings-fields--compact">
            <div class="settings-field">
              <div class="settings-field__label">预设</div>
              <n-select v-model:value="trustedProxyPreset" :options="trustedProxyPresets" />
            </div>
            <p v-if="trustedProxyPreset==='cloudflare'" class="field-hint">自动使用 Cloudflare 预置 IP 段及 CF-Connecting-IP 请求头。仅信任来自这些代理的请求头。</p>
            <template v-if="trustedProxyPreset === 'custom'">
              <div class="settings-field">
                <div class="settings-field__label">信任 CIDR（每行一个）</div>
                <n-input v-model:value="trustedProxyCIDRs" type="textarea" :rows="3" placeholder="203.0.113.0/24" />
              </div>
              <div class="settings-field">
                <div class="settings-field__label">IP 头字段</div>
                <n-select v-model:value="trustedProxyHeader" :options="trustedProxyHeaders" />
              </div>
            </template>
          </div>
        </div>
      </FonuCard>
<FonuCard title="地域访问控制" class="waf-region-card" subtitle="中国大陆 IP 段"><div class="settings-fields">          <p class="field-hint">服务开启仅大陆访问后，境外公网请求在 WAF 前返回 403；仅检测或关闭 WAF 不影响地域限制。内网及白名单例外维持原策略。</p>
          <div class="china-cidr-panel">
            <div class="settings-field__row china-cidr-panel__head">
              <span class="settings-field__label">中国 IP 段</span>
              <StatusBadge :kind="chinaCIDRBadgeKind" :text="chinaCIDRBadgeText" />
              <n-button
                size="small"
                :loading="refreshingCIDR || chinaCIDR.updating"
                :disabled="(chinaCIDR.updating && !refreshingCIDR)||cidrSourceDirty"
                @click="refreshChinaCIDR"
              >
                {{ refreshingCIDR || chinaCIDR.updating ? '更新中…' : '立即更新' }}
              </n-button>
            </div>
            <p class="field-hint">BGP 数据 · <a href="https://github.com/gaoyifan/china-operator-ip" target="_blank" rel="noopener noreferrer">china-operator-ip</a></p>
            <p class="field-hint">
              <template v-if="chinaCIDR.ready">
                上次更新：{{ formatDate(chinaCIDR.updated_at) }}（{{ formatRelativeTime(chinaCIDR.updated_at) }}） · IPv4
                {{ chinaCIDR.entry_count_v4 }} 条 · IPv6 {{ chinaCIDR.entry_count_v6 }} 条<span v-if="chinaCIDR.last_error"> · 最近更新失败，仍使用上次有效数据</span>
              </template>
              <template v-else-if="chinaCIDR.updated_at">
                上次更新：{{ formatDate(chinaCIDR.updated_at) }} · IPv4 {{ chinaCIDR.entry_count_v4 }} 条 · IPv6
                {{ chinaCIDR.entry_count_v6 }} 条（当前不可用，请重新更新）
              </template>
              <template v-else-if="refreshingCIDR || chinaCIDR.updating">
                正在下载 IPv4 / IPv6 段并校验反代配置，通常需要 10–60 秒…
              </template>
              <template v-else>尚未下载中国 IP 段，启用「仅中国大陆」前请先更新</template>
            </p>
            <p v-if="chinaCIDR.last_error && !refreshingCIDR && !chinaCIDR.updating" class="field-hint field-hint--error">
              {{ chinaCIDR.last_error }}
            </p>
          </div>
          <div class="settings-field">
            <div class="settings-field__row"><span class="settings-field__label">数据源 <FieldHelp title="中国 IP 数据源" description="预设为同一 BGP 数据集的三个镜像；自动模式按境内、Pages、Raw 顺序尝试。自定义源必须可信，IPv4/IPv6 分开提供纯文本 CIDR。首选源失败会回退到默认镜像；两类数据均通过校验后才发布。"/></span><n-select :value="cidrSourcePreset" :options="cidrSources" @update:value="chooseCIDRSource" class="settings-field__input cidr-source-select" data-testid="china-cidr-source"/></div>
            <template v-if="cidrSourcePreset==='custom'"><label>IPv4 下载地址</label><n-input v-model:value="cidrV4" placeholder="https://example.com/china.txt" data-testid="china-cidr-source-v4"/><label>IPv6 下载地址</label><n-input v-model:value="cidrV6" placeholder="https://example.com/china6.txt" data-testid="china-cidr-source-v6"/><p class="field-hint">留空的地址族使用自动源；下载失败回退官方镜像。</p></template>
            <p v-if="cidrSourceDirty" class="field-hint">请先保存数据源配置，再立即更新。</p>
          </div>
          <div class="settings-field">
            <div class="settings-field__row">
              <span class="settings-field__label">更新间隔（小时） <FieldHelp title="IP 库更新间隔" description="默认每 24 小时同步。失败时保留上次已发布的有效数据；新数据必须同时通过 IPv4 和 IPv6 校验。"/></span>
              <n-input-number v-model:value="chinaCIDRHours" :min="1" :max="168" class="settings-field__input" />
            </div>
            <p class="field-hint">默认 24 小时自动更新；下载、格式校验或网关发布失败时保留上次有效数据。</p>
          </div>
</div></FonuCard>
      <FonuCard title="全局地域策略" class="waf-ip-card" subtitle="默认关闭 · 启用后适用于继承全局的服务"><RegionPolicyEditor v-model:value="globalRegionPolicy"/><p class="field-hint">现有服务的仅中国大陆 IP 开关仍然独立生效。省市细分使用系统设置中的本地 IP 归属地数据库，不调用远程 API。</p></FonuCard>
      <FonuCard title="全局 IP 名单" class="waf-ip-card"><div class="ip-policy-grid">
            <div class="settings-field ip-policy-field">
              <div class="settings-field__label">全局 IP 黑名单</div>
              <div class="ip-policy-field__input">
                <n-input
                  v-model:value="globalIPBlacklistText"
                  type="textarea"
                  :rows="6"
                  placeholder="1.2.3.4&#10;5.6.7.0/24"
                />
              </div>
              <p class="field-hint">每行一个，优先于所有规则拦截</p>
            </div>
            <div class="settings-field ip-policy-field">
              <div class="settings-field__label">全局 IP 白名单</div>
              <div class="ip-policy-field__input">
                <n-input
                  v-model:value="globalIPWhitelistText"
                  type="textarea"
                  :rows="6"
                  placeholder="203.0.113.10&#10;203.0.113.0/24"
                />
              </div>
              <p class="field-hint">内网段已默认放行（已预填），可在下方追加额外 IP，每行一个</p>
            </div>
          </div>
      </FonuCard></div>
        <div v-else-if="settingsTab==='rules'" class="settings-grid settings-grid--single"><WAFProfilePanel @dirty="ruleGroupDirty=$event" @busy="ruleGroupBusy=$event"/></div>
        <div v-else-if="settingsTab==='events'" class="settings-grid settings-grid--single"><WAFRecentEvents/><FonuCard title="访问控制记录"><template #header><router-link class="waf-text-link" :to="{name:'logs',query:{tab:'access'}}">查看访问日志</router-link></template><p class="field-hint">IP、地域、认证及限流拒绝不计入 CRS 命中统计。</p></FonuCard><WAFBanPanel/><FonuCard title="安全事件保留" subtitle="独立于系统和访问日志"><div class="settings-fields"><div class="settings-field"><div class="settings-field__row"><span class="settings-field__label">WAF 日志保留天数 <FieldHelp title="WAF 日志保留天数" description="仅清理超过保留期的 WAF 事件；与系统及访问日志独立。最多保留最近 20 万条。"/></span><n-input-number v-model:value="wafRetention" :min="1" :max="365" class="settings-field__input"/></div><p class="field-hint">独立清理 WAF 事件；默认 30 天，最多保留最近 20 万条。仅记录规则命中，不存储请求体或凭据。</p></div></div></FonuCard></div>
      </fieldset>
      <div v-if="currentCanSave&&currentDirty" class="save-bar" data-testid="settings-save-bar">
        <div><strong>{{ currentDirty?'当前分类有未保存修改':'当前配置已保存' }}</strong><small>仅保存当前分类，其他分类草稿保持不变。</small></div>
        <div class="save-bar-actions"><n-button :disabled="!currentDirty || saving" @click="discardCurrent">取消修改</n-button><n-button type="primary" :loading="saving" :disabled="!currentDirty || saving || loading || servicePolicyBusy" @click="save">保存设置</n-button></div>
      </div>
    </div>
  </n-spin>
</template>
<script setup lang="ts">
import {computed,onMounted,onBeforeUnmount,ref,watch} from 'vue'
import {onBeforeRouteLeave,onBeforeRouteUpdate,useRoute,useRouter} from 'vue-router'
import {NAlert,NButton,NIcon,NInput,NInputNumber,NSelect,NSpin,NSwitch,useDialog,useMessage} from 'naive-ui'
import {ShieldOutline,ShieldCheckmarkOutline,LockClosedOutline,CodeSlashOutline,StatsChartOutline} from '@vicons/ionicons5'
import {api} from '../api/client'
import type {ChinaCIDRStatus,RegionPolicy} from '../api/types'
import {DEFAULT_PRIVATE_CIDRS,mergeIPList,stripDefaultIPList} from '../constants/ipPolicy'
import {formatDate,formatRelativeTime} from '../utils/format'
import type {StatusKind} from '../utils/status'
import FonuCard from '../components/FonuCard.vue'
import NativeGatewayPanel from '../components/NativeGatewayPanel.vue'
import WAFSummaryPanel from '../components/WAFSummaryPanel.vue'
import SecurityServicePanel from '../components/SecurityServicePanel.vue'
import WAFProfilePanel from '../components/WAFProfilePanel.vue'
import WAFBanPanel from '../components/WAFBanPanel.vue'
import WAFRecentEvents from '../components/WAFRecentEvents.vue'
import LoadError from '../components/LoadError.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import FieldHelp from '../components/FieldHelp.vue'
import RegionPolicyEditor from '../components/RegionPolicyEditor.vue'
const route=useRoute(),router=useRouter(),message=useMessage(),dialog=useDialog()
const categories = [
 {key:'overview',label:'防护概览',icon:ShieldOutline,description:'防护引擎状态与真实规则命中'},
 {key:'services',label:'服务策略',icon:ShieldCheckmarkOutline,description:'全局模式与服务级防护策略'},
 {key:'access',label:'访问控制',icon:LockClosedOutline,description:'独立于 WAF 的可信代理、IP 黑白名单与地域限制'},
 {key:'rules',label:'规则管理',icon:CodeSlashOutline,description:'规则组、检测等级、系统规则及请求体策略'},
 {key:'events',label:'安全事件',icon:StatsChartOutline,description:'最近规则命中、临时封禁及事件保留策略'},
] as const

type SettingsGroup='services'|'access'|'events'
const saveGroups:SettingsGroup[]=['services','access','events']
const settingsTab=ref('overview'),savedSettings=ref<Record<string,string>>({}),baseline=ref<Partial<Record<SettingsGroup,Record<string,string>>>>({})
const initialized=ref(false),saving=ref(false),loading=ref(false),pageError=ref('')
const ruleGroupDirty=ref(false),ruleGroupBusy=ref(false),servicePolicyBusy=ref(false)
const categoryDescription=computed(()=>categories.find(c=>c.key===settingsTab.value)?.description||'')
const currentCanSave=computed(()=>saveGroups.includes(settingsTab.value as SettingsGroup))
const dirtyGroups=computed<Record<string,boolean>>(()=>Object.fromEntries(saveGroups.map(g=>[g,initialized.value&&JSON.stringify(groupPayload(g))!==JSON.stringify(baseline.value[g])])))
const currentDirty=computed(()=>Boolean(dirtyGroups.value[settingsTab.value]))
const anyDirty=computed(()=>ruleGroupDirty.value||Object.values(dirtyGroups.value).some(Boolean))
const wafRetention=ref(30),wafDefaultMode=ref('off')
const wafModeOptions=[{label:'关闭',value:'off'},{label:'仅检测',value:'detect'},{label:'检测并拦截',value:'block'}]
let disposed=false
const trustedProxyEnabled = ref(false)
const trustedProxyPreset = ref('cloudflare')
const trustedProxyCIDRs = ref('')
const trustedProxyHeader = ref('X-Forwarded-For')
const globalIPBlacklistText = ref('')
const globalIPWhitelistText = ref('')
const chinaCIDRHours = ref(24)
const globalRegionPolicy=ref<RegionPolicy>({mode:'off',regions:[]})
const savedGlobalRegion=computed<RegionPolicy>(()=>{try{return JSON.parse(savedSettings.value.global_region_policy_json||'{"mode":"off"}')}catch{return {mode:'off'}}})
const cidrSources=[
 {label:'自动选择（推荐）',value:'auto',v4:'',v6:''},
 {label:'EdgeOne 境内镜像',value:'mainland',v4:'https://china-operator-ip.yfgao.com/china.txt',v6:'https://china-operator-ip.yfgao.com/china6.txt'},
 {label:'GitHub Pages 镜像',value:'pages',v4:'https://gaoyifan.github.io/china-operator-ip/china.txt',v6:'https://gaoyifan.github.io/china-operator-ip/china6.txt'},
 {label:'GitHub Raw',value:'raw',v4:'https://raw.githubusercontent.com/gaoyifan/china-operator-ip/ip-lists/china.txt',v6:'https://raw.githubusercontent.com/gaoyifan/china-operator-ip/ip-lists/china6.txt'},
 {label:'自定义',value:'custom',v4:'',v6:''},
]
const cidrSourcePreset=ref('auto'),cidrV4=ref(''),cidrV6=ref('')
function chooseCIDRSource(value:string){cidrSourcePreset.value=value;const source=cidrSources.find(s=>s.value===value);if(source&&value!=='custom'){cidrV4.value=source.v4;cidrV6.value=source.v6}}
const cidrSourceDirty=computed(()=>initialized.value&&(cidrV4.value.trim()!==(savedSettings.value.china_cidr_source_url_v4||'')||cidrV6.value.trim()!==(savedSettings.value.china_cidr_source_url_v6||'')))

const refreshingCIDR = ref(false)
const chinaCIDR = ref<ChinaCIDRStatus>({ entry_count_v4: 0, entry_count_v6: 0 })
let chinaCIDRPollTimer: ReturnType<typeof setInterval> | undefined
let chinaCIDRLoading=false

const chinaCIDRBadgeKind = computed((): StatusKind => {
  if (refreshingCIDR.value || chinaCIDR.value.updating) return 'warning'
  if (chinaCIDR.value.ready && chinaCIDR.value.last_error) return 'warning'
  if (chinaCIDR.value.ready) return 'success'
  if (chinaCIDR.value.last_error) return 'error'
  return 'disabled'
})

const chinaCIDRBadgeText = computed(() => {
  if (refreshingCIDR.value || chinaCIDR.value.updating) return '更新中'
  if (chinaCIDR.value.ready && chinaCIDR.value.last_error) return '使用旧库'
  if (chinaCIDR.value.ready) return '已就绪'
  if (chinaCIDR.value.last_error) return '更新失败'
  return '未下载'
})

const trustedProxyPresets = [
  { label: 'Cloudflare', value: 'cloudflare' },
  { label: '自定义', value: 'custom' },
]
const trustedProxyHeaders = [
  { label: 'X-Forwarded-For', value: 'X-Forwarded-For' },
  { label: 'X-Real-IP', value: 'X-Real-IP' },
  { label: 'CF-Connecting-IP', value: 'CF-Connecting-IP' },
]


function applySettingsToForm(settings:Record<string,string>,group?:SettingsGroup){
 if(!group||group==='services')wafDefaultMode.value=settings.waf_default_mode||'off'
 if(!group||group==='events')wafRetention.value=Number(settings.waf_retention_days??30)
 if(!group||group==='access'){
  chinaCIDRHours.value=Number(settings.china_cidr_update_interval_hours??24)
  try{globalRegionPolicy.value=JSON.parse(settings.global_region_policy_json||'{"mode":"off","regions":[]}')}catch{globalRegionPolicy.value={mode:'off',regions:[]}}
  cidrV4.value=settings.china_cidr_source_url_v4||'';cidrV6.value=settings.china_cidr_source_url_v6||''
  cidrSourcePreset.value=cidrSources.find(s=>s.value!=='custom'&&s.v4===cidrV4.value&&s.v6===cidrV6.value)?.value||'custom'
  try {
    const tp = JSON.parse(settings.trusted_proxy_json || '{}') as {
      enabled?: boolean
      preset?: string
      cidrs?: string[]
      header?: string
    }
    trustedProxyEnabled.value = tp.enabled ?? false
    trustedProxyPreset.value = tp.preset || 'cloudflare'
    trustedProxyCIDRs.value = (tp.cidrs ?? []).join('\n')
    trustedProxyHeader.value = tp.header || 'X-Forwarded-For'
  } catch {
    trustedProxyEnabled.value = false
  }
  try {
    const bl = JSON.parse(settings.global_ip_blacklist || '[]') as string[]
    globalIPBlacklistText.value = bl.join('\n')
  } catch {
    globalIPBlacklistText.value = ''
  }
  try {
    const wl = JSON.parse(settings.global_ip_whitelist || '[]') as string[]
    globalIPWhitelistText.value = mergeIPList(DEFAULT_PRIVATE_CIDRS, wl).join('\n')
  } catch {
    globalIPWhitelistText.value = DEFAULT_PRIVATE_CIDRS.join('\n')
  }

 }
}
function buildTrustedProxyJSON() {
  const cidrs = trustedProxyCIDRs.value
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
  return JSON.stringify({
    enabled: trustedProxyEnabled.value,
    preset: trustedProxyPreset.value,
    cidrs,
    header: trustedProxyPreset.value==='cloudflare'?'CF-Connecting-IP':trustedProxyHeader.value,
    recursive: trustedProxyPreset.value!=='cloudflare'&&trustedProxyHeader.value==='X-Forwarded-For',
  })
}

function buildGlobalIPListJSON(text: string) {
  const list = text
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
  return JSON.stringify(list)
}

function buildGlobalWhitelistJSON() {
  const list = globalIPWhitelistText.value
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
  return JSON.stringify(stripDefaultIPList(DEFAULT_PRIVATE_CIDRS, list))
}

async function loadChinaCIDRStatus() {
  if(disposed||chinaCIDRLoading||settingsTab.value!=='access')return
  chinaCIDRLoading=true
  try {
    const status=await api.getChinaCIDRStatus()
    if(disposed||settingsTab.value!=='access')return
    chinaCIDR.value = status
    if (chinaCIDR.value.updating) {
      startChinaCIDRPoll()
    } else {
      stopChinaCIDRPoll()
    }
  } catch {
    // Status remains available for a manual retry.
  } finally {chinaCIDRLoading=false}
}

function stopChinaCIDRPoll() {
  if (chinaCIDRPollTimer) {
    clearInterval(chinaCIDRPollTimer)
    chinaCIDRPollTimer = undefined
  }
}

function startChinaCIDRPoll() {
  if (chinaCIDRPollTimer||disposed||settingsTab.value!=='access') return
  chinaCIDRPollTimer = setInterval(() => {if(!document.hidden)void loadChinaCIDRStatus()}, 2000)
}

async function refreshChinaCIDR() {
  if(cidrSourceDirty.value)return
  refreshingCIDR.value = true
  stopChinaCIDRPoll()
  try {
    chinaCIDR.value = await api.refreshChinaCIDR()
    if (chinaCIDR.value.ready && !chinaCIDR.value.last_error) {
      message.success(
        `中国 IP 段已更新：IPv4 ${chinaCIDR.value.entry_count_v4} 条，IPv6 ${chinaCIDR.value.entry_count_v6} 条`,
      )
    } else {
      message.warning('更新完成，但数据尚未就绪，请查看下方错误信息')
    }
  } catch (error) {
    message.error(error instanceof Error ? error.message : '更新失败')
    await loadChinaCIDRStatus()
  } finally {
    refreshingCIDR.value = false
  }
}


function groupPayload(group:SettingsGroup):Record<string,string>{
 if(group==='services')return {waf_default_mode:wafDefaultMode.value}
 if(group==='events')return {waf_retention_days:String(wafRetention.value)}
 return {global_region_policy_json:JSON.stringify(globalRegionPolicy.value),trusted_proxy_json:buildTrustedProxyJSON(),global_ip_blacklist:buildGlobalIPListJSON(globalIPBlacklistText.value),global_ip_whitelist:buildGlobalWhitelistJSON(),china_cidr_update_interval_hours:String(chinaCIDRHours.value),china_cidr_source_url_v4:cidrV4.value.trim(),china_cidr_source_url_v6:cidrV6.value.trim()}
}
function captureBaseline(group:SettingsGroup){baseline.value={...baseline.value,[group]:groupPayload(group)}}
function discardCurrent(){if(!currentCanSave.value||saving.value)return;const group=settingsTab.value as SettingsGroup;applySettingsToForm(savedSettings.value,group);captureBaseline(group)}
async function load(){
 loading.value=true;pageError.value=''
 try{savedSettings.value=await api.getSettings();applySettingsToForm(savedSettings.value);for(const g of saveGroups)captureBaseline(g);initialized.value=true;if(settingsTab.value==='access')void loadChinaCIDRStatus()}
 catch(e){pageError.value=e instanceof Error?e.message:'读取防护设置失败'}
 finally{loading.value=false}
}
async function save(){
 if(saving.value||servicePolicyBusy.value||loading.value||!currentCanSave.value||!currentDirty.value)return
 const group=settingsTab.value as SettingsGroup,draft=groupPayload(group),original=baseline.value[group]||{}
 const changes=Object.fromEntries(Object.entries(draft).filter(([key,value])=>value!==original[key]))
 if(!Object.keys(changes).length)return
 saving.value=true
 try{const saved=await api.saveSettings(changes);savedSettings.value=saved;applySettingsToForm(saved,group);captureBaseline(group);message.success('当前分类已保存')}
 catch(e){message.error(e instanceof Error?e.message:'保存失败')}
 finally{saving.value=false}
}
function applyTab(value:unknown){settingsTab.value=typeof value==='string'&&categories.some(c=>c.key===value)?value:'overview'}
function switchTab(tab:string){if(saving.value||ruleGroupBusy.value||servicePolicyBusy.value)return;void router.replace({name:'security',query:{tab}})}
function confirmLeave(title:string,content:string){return new Promise<boolean>(resolve=>dialog.warning({title,content,positiveText:'离开',negativeText:'继续编辑',onPositiveClick:()=>resolve(true),onNegativeClick:()=>resolve(false),onClose:()=>resolve(false),onMaskClick:()=>resolve(false)}))}
onBeforeRouteUpdate(to=>{
 if(saving.value||ruleGroupBusy.value||servicePolicyBusy.value)return false
 if(settingsTab.value==='rules'&&to.query.tab!=='rules'&&ruleGroupDirty.value)return confirmLeave('离开规则组？','未保存的规则组修改将丢失。')
 return true
})
onBeforeRouteLeave(()=>{if(saving.value||ruleGroupBusy.value||servicePolicyBusy.value)return false;return !anyDirty.value||confirmLeave('离开 WAF 防护？','尚有未保存的设置，离开后将丢失草稿。')})
watch(()=>route.query.tab,applyTab)
watch(settingsTab,tab=>{if(tab==='access'&&initialized.value)void loadChinaCIDRStatus();else stopChinaCIDRPoll()})
onMounted(()=>{applyTab(route.query.tab);void load()})
onBeforeUnmount(()=>{disposed=true;stopChinaCIDRPoll()})
</script>
<style scoped src="./settingsWorkspace.css"/>
<style scoped src="./securityWorkspace.css"/>
