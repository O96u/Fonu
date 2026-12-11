<template>
  <PageHeader :title="'WAF 防护'" :description="'统一管理网关防护策略与安全事件'">
    <template #actions>
      <n-alert type="warning" :bordered="false" class="waf-beta-notice" data-testid="waf-beta-notice" role="note">
        <strong>WAF 测试阶段</strong><span> · 建议暂时使用「仅检测」，暂不启用拦截，以免影响正常业务。遇到误报或其他问题，欢迎通过 <a href="https://github.com/O96u/Fonu/issues" target="_blank" rel="noopener noreferrer">GitHub Issues</a> 或 <a href="https://muxui.com/projects/fonu" target="_blank" rel="noopener noreferrer">项目官网</a> 反馈。</span>
      </n-alert>
    </template>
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
              <template #header><router-link class="waf-text-link" :to="{name:'proxies',query:{diagnostics:'1'}}">网关诊断 →</router-link></template>
              <WAFEnginePanel/>
            </FonuCard></template>
          </WAFSummaryPanel>
        </div>
        <div v-else-if="settingsTab==='services'" class="settings-grid settings-grid--single">
          <FonuCard title="全局默认策略">
            <div class="waf-default-row">
              <div class="waf-default-label"><strong>防护模式 <FieldHelp title="全局防护模式" description="仅影响继承全局的服务；关闭停止 CRS 检测，仅检测记录命中，检测并拦截拒绝满足阻断条件的请求。访问控制独立生效。"/></strong><p class="field-hint">仅影响继承全局的服务；访问控制独立生效。</p></div>
              <n-select v-model:value="wafDefaultMode" :options="wafModeOptions" class="waf-mode-select" aria-label="全局默认防护模式" data-testid="waf-default-mode"/>
            </div>
            <p class="field-hint waf-mode-hint">{{wafDefaultMode==='off'?'不执行 CRS 检测。':wafDefaultMode==='detect'?'记录规则命中，不因 WAF 拦截请求。':'检测并拒绝命中阻断条件的请求。'}} </p>
          </FonuCard>
          <FonuCard title="服务防护策略"><SecurityServicePanel :global-region="savedGlobalRegion" :global-mode="savedSettings.waf_default_mode || 'off'" :draft-mode="wafDefaultMode" :parent-busy="saving" @busy="servicePolicyBusy=$event"/></FonuCard>
        </div>
        <div v-else-if="settingsTab==='access'" class="waf-access-grid"><FonuCard title="可信代理" data-testid="trusted-proxy-card">
        <div class="security-form proxy-security-form">
          <div class="waf-access-row">
            <div><strong>启用可信代理 <FieldHelp title="可信代理" description="仅在 Fonu 前方有可信 CDN 或 HTTP 代理时开启。Cloudflare 灰云、DDNS 或直接公网访问保持关闭；橙云选择 Cloudflare，自建代理只填写实际连接 Fonu 的代理 IP，不信任整个公网或不受控制的内网段。"/></strong><p class="field-hint">直连、DDNS 和 Cloudflare 灰云无需开启。</p></div>
            <n-switch v-model:value="trustedProxyEnabled" aria-label="启用可信代理"/>
          </div>
          <div v-if="trustedProxyEnabled" class="settings-fields settings-fields--compact">
            <div class="settings-field">
              <div class="settings-field__label">预设</div>
              <n-select v-model:value="trustedProxyPreset" :options="trustedProxyPresets" />
            </div>
            <p v-if="trustedProxyPreset==='cloudflare'" class="field-hint">仅信任 Cloudflare IP 段及其真实 IP 请求头。</p>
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
<FonuCard title="地域访问控制" class="waf-region-card" data-testid="global-region-card" subtitle="适用于继承全局的服务"><RegionPolicyEditor v-model:value="globalRegionPolicy"/></FonuCard>
      <FonuCard title="全局 IP 名单" class="waf-ip-card"><div class="ip-policy-grid">
            <div class="settings-field ip-policy-field">
              <div class="settings-field__label">全局 IP 黑名单 <FieldHelp title="全局 IP 黑名单" description="每行一个 IP 或 CIDR，命中直接拒绝，优先于白名单及其他策略。"/></div>
              <div class="ip-policy-field__input">
                <n-input
                  v-model:value="globalIPBlacklistText"
                  type="textarea"
                  :rows="6"
                  placeholder="1.2.3.4&#10;5.6.7.0/24"
                />
              </div>
              <p class="field-hint">每行一个 IP / CIDR · 优先拦截</p>
            </div>
            <div class="settings-field ip-policy-field">
              <div class="settings-field__label">全局 IP 白名单 <FieldHelp title="全局 IP 白名单" description="每行一个 IP 或 CIDR，主动配置的名单豁免地域限制、WAF 拦截及自动封禁；黑名单、认证、限流仍生效。请勿添加共享 NAT 网关或不可信的 CDN 出口。"/></div>
              <div class="ip-policy-field__input">
                <n-input
                  v-model:value="globalIPWhitelistText"
                  :input-props="{'aria-label':'全局 IP 白名单'}"
                  type="textarea"
                  :rows="6"
                  placeholder="203.0.113.10&#10;203.0.113.0/24"
                />
              </div>
              <p class="field-hint">每行一个 IP / CIDR · 豁免地域与 WAF 拦截</p>
            </div>
            <div class="ip-policy-footer">
              <div class="ip-policy-mode"><span class="settings-field__label">白名单 WAF 处理 <FieldHelp title="白名单处理方式" :description="'仅检测保留规则命中，CRS 内部仍可能评分，不执行阻断或自动封禁；完全跳过不执行检测和评分。系统内置私网仅豁免地域（不自动豁免 WAF）：'+DEFAULT_PRIVATE_CIDRS.join('、')+'。NAT 回流可能让多个客户端共享源 IP，请勿信任共享网关或整个公网。'"/></span><n-select v-model:value="globalWhitelistWAF" aria-label="全局白名单 WAF 处理方式" :options="[{label:'仅检测，不拦截（默认）',value:'detect'},{label:'完全跳过检测',value:'off'}]"/></div>
              <p class="field-hint">系统内置私网仅豁免地域限制。黑名单、认证及限流仍生效；请勿信任共享 NAT 网关。</p>
              <p v-if="broadWhitelist" class="field-hint ip-policy-warning" role="alert">当前名单包含较大网段（IPv4 /8 或更宽、IPv6 /32 或更宽），请确认豁免范围。</p>
            </div>
          </div>
      </FonuCard></div>
        <div v-else-if="settingsTab==='rules'" class="settings-grid settings-grid--single"><WAFProfilePanel @dirty="ruleGroupDirty=$event" @busy="ruleGroupBusy=$event"/></div>
        <div v-else-if="settingsTab==='events'" class="settings-grid settings-grid--single"><WAFRecentEvents/><WAFBanPanel/><FonuCard title="安全事件保留" subtitle="独立于系统和访问日志"><div class="settings-fields"><div class="settings-field"><div class="settings-field__row"><span class="settings-field__label">WAF 日志保留天数 <FieldHelp title="WAF 日志保留天数" description="默认 30 天，最多保留最近 20 万条；与系统及访问日志独立。仅记录规则命中，不存储请求体或凭据。"/></span><n-input-number v-model:value="wafRetention" :min="1" :max="365" class="settings-field__input"/></div><p class="field-hint">超过保留期的 WAF 事件自动清理。</p></div></div></FonuCard></div>
      </fieldset>
      <div v-if="currentCanSave&&currentDirty" class="save-bar" data-testid="settings-save-bar">
        <div><strong>{{ currentDirty?'当前分类有未保存修改':'当前配置已保存' }}</strong><small>仅保存当前分类，其他分类草稿保持不变。</small></div>
        <div class="save-bar-actions"><n-button :disabled="!currentDirty || saving" @click="discardCurrent">取消修改</n-button><n-button type="primary" :loading="saving" :disabled="!currentDirty || saving || loading || servicePolicyBusy" @click="save">保存设置</n-button></div>
      </div>
    </div>
  </n-spin>
</template>
<script setup lang="ts">
import {computed,onMounted,ref,watch} from 'vue'
import {onBeforeRouteLeave,onBeforeRouteUpdate,useRoute,useRouter} from 'vue-router'
import {NAlert,NButton,NIcon,NInput,NInputNumber,NSelect,NSpin,NSwitch,useDialog,useMessage} from 'naive-ui'
import {ShieldOutline,ShieldCheckmarkOutline,LockClosedOutline,CodeSlashOutline,StatsChartOutline} from '@vicons/ionicons5'
import {api} from '../api/client'
import type {RegionPolicy} from '../api/types'
import {DEFAULT_PRIVATE_CIDRS} from '../constants/ipPolicy'
import FonuCard from '../components/FonuCard.vue'
import WAFEnginePanel from '../components/WAFEnginePanel.vue'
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
 {key:'access',label:'访问控制',icon:LockClosedOutline,description:'可信代理、IP 黑白名单与地域访问控制'},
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
const trustedProxyEnabled = ref(false)
const trustedProxyPreset = ref('cloudflare')
const trustedProxyCIDRs = ref('')
const trustedProxyHeader = ref('X-Forwarded-For')
const globalIPBlacklistText = ref('')
const globalIPWhitelistText = ref('')
const globalWhitelistWAF=ref<'detect'|'off'>('detect')
const broadWhitelist=computed(()=>globalIPWhitelistText.value.split('\n').some(line=>{const [ip,bits]=line.trim().split('/');return bits!==undefined&&/^\d+$/.test(bits)&&Number(bits)<=(ip.includes(':')?32:8)}))
const globalRegionPolicy=ref<RegionPolicy>({mode:'off',regions:[]})
const savedGlobalRegion=computed<RegionPolicy>(()=>{try{return JSON.parse(savedSettings.value.global_region_policy_json||'{"mode":"off"}')}catch{return {mode:'off'}}})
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
  try{globalRegionPolicy.value=JSON.parse(settings.global_region_policy_json||'{"mode":"off","regions":[]}')}catch{globalRegionPolicy.value={mode:'off',regions:[]}}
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
  globalWhitelistWAF.value=settings.global_ip_whitelist_waf==='off'?'off':'detect'
  try {
    const wl = JSON.parse(settings.global_ip_whitelist || '[]') as string[]
    globalIPWhitelistText.value = wl.join('\n')
  } catch {
    globalIPWhitelistText.value = ''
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
  return JSON.stringify(list)
}

function groupPayload(group:SettingsGroup):Record<string,string>{
 if(group==='services')return {waf_default_mode:wafDefaultMode.value}
 if(group==='events')return {waf_retention_days:String(wafRetention.value)}
 return {global_region_policy_json:JSON.stringify(globalRegionPolicy.value),trusted_proxy_json:buildTrustedProxyJSON(),global_ip_blacklist:buildGlobalIPListJSON(globalIPBlacklistText.value),global_ip_whitelist:buildGlobalWhitelistJSON(),global_ip_whitelist_waf:globalWhitelistWAF.value}
}
function captureBaseline(group:SettingsGroup){baseline.value={...baseline.value,[group]:groupPayload(group)}}
function discardCurrent(){if(!currentCanSave.value||saving.value)return;const group=settingsTab.value as SettingsGroup;applySettingsToForm(savedSettings.value,group);captureBaseline(group)}
async function load(){
 loading.value=true;pageError.value=''
 try{savedSettings.value=await api.getSettings();applySettingsToForm(savedSettings.value);for(const g of saveGroups)captureBaseline(g);initialized.value=true}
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
onMounted(()=>{applyTab(route.query.tab);void load()})
</script>
<style scoped src="./settingsWorkspace.css"/>
<style scoped src="./securityWorkspace.css"/>
