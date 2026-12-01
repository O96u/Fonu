<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter,useRoute } from 'vue-router'
import ServiceSecurityDialog from './ServiceSecurityDialog.vue'
import {resolveWAFMode} from '../composables/proxy/securityDraft'
import { NAlert, NButton, NCheckbox, NInput, NSelect, NSpin, NTag, useDialog, useMessage } from 'naive-ui'
import { api, asList } from '../api/client'
import type { ProxyRule, WAFMode, WhitelistWAFMode, WAFProfileState, RegionPolicy } from '../api/types'
const props=defineProps<{globalMode:string;draftMode?:string;rulesOnly?:boolean;parentBusy?:boolean;globalRegion?:RegionPolicy}>()
const emit=defineEmits<{busy:[value:boolean]}>()
const router=useRouter(),route=useRoute()
const editing=ref<ProxyRule|null>(null),editSection=ref<'waf'|'access'>('waf')
function edit(rule:ProxyRule,section:'waf'|'access'){editing.value=rule;editSection.value=section}
function updated(rule:ProxyRule){rows.value=rows.value.map(r=>r.id===rule.id?rule:r);editing.value=null}
const rows=ref<ProxyRule[]>([]),loading=ref(false),error=ref('')
const profiles=ref<WAFProfileState|null>(null),query=ref(''),filter=ref('all')
const selected=ref<number[]>([]),batchMode=ref<WAFMode|'unchanged'>('unchanged'),batchProfile=ref<string>('__unchanged'),saving=ref(false)
const showBatchWhitelist=ref(false)
const batchWhitelist=ref<'unchanged'|'replace'|'clear'>('unchanged'),batchWhitelistText=ref(''),batchWhitelistWAF=ref<WhitelistWAFMode|'unchanged'>('unchanged')
const batchWhitelistRows=computed(()=>batchWhitelistText.value.split('\n').map(s=>s.trim()).filter(s=>s&&!s.startsWith('#')))
const batchChanged=computed(()=>batchMode.value!=='unchanged'||batchProfile.value!=='__unchanged'||batchWhitelist.value!=='unchanged'||batchWhitelistWAF.value!=='unchanged')
const batchValid=computed(()=>batchChanged.value&&(batchWhitelist.value!=='replace'||batchWhitelistRows.value.length>0))
const batchProfiles=computed(()=>[{label:'规则组不变',value:'__unchanged'},{label:'继承默认规则组',value:''},...(profiles.value?.config?.profiles||[]).map(p=>({label:p.name,value:p.id}))])
const dialog=useDialog(),message=useMessage()
const modeOptions=[{label:'模式不变',value:'unchanged'},{label:'继承全局',value:'inherit'},{label:'关闭',value:'off'},{label:'仅检测',value:'detect'},{label:'检测并拦截',value:'block'}]
const modes:Record<string,string>={off:'关闭',detect:'仅检测',block:'检测并拦截',unknown:'未确认'}
const inherited=(rule:ProxyRule)=>!rule.security?.waf_mode||rule.security.waf_mode==='inherit'
const effective=(rule:ProxyRule)=>resolveWAFMode(rule.security?.waf_mode,props.globalMode)
const affectedCount=computed(()=>rows.value.filter(r=>r.enabled&&inherited(r)).length)
const protectedCount=computed(()=>rows.value.filter(r=>r.enabled&&['detect','block'].includes(effective(r))).length)
function regionMode(r:ProxyRule){const mode=r.security?.region_policy?.mode;return !mode||mode==='inherit'?props.globalRegion?.mode||'off':mode}
function hasRegion(r:ProxyRule){return !!r.security?.china_only||['china','allow','deny'].includes(regionMode(r))}
function regionLabel(r:ProxyRule){const mode=regionMode(r);return mode==='allow'||mode==='deny'?'省市限制':'仅大陆'}
const visibleRows=computed(()=>{const q=query.value.trim().toLowerCase();return rows.value.filter(r=>(filter.value==='all'||(filter.value.startsWith('profile:')&&(r.security?.waf_profile_id||profiles.value?.config?.default_id)===filter.value.slice(8))||(filter.value==='region'&&hasRegion(r))||(filter.value==='disabled'&&!r.enabled)||(r.enabled&&effective(r)===filter.value))&&(!q||((r.name||'')+' '+r.domain+' '+r.listen_port).toLowerCase().includes(q)))})
const baseFilterOptions=[{label:'全部服务',value:'all'},{label:'仅检测',value:'detect'},{label:'检测并拦截',value:'block'},{label:'WAF 关闭',value:'off'},{label:'地域受限',value:'region'},{label:'服务停用',value:'disabled'}]
const filterOptions=computed(()=>[...baseFilterOptions,...(profiles.value?.config?.profiles||[]).map(p=>({label:'规则组 · '+p.name,value:'profile:'+p.id}))])
const counts=computed(()=>({detect:rows.value.filter(r=>r.enabled&&effective(r)==='detect').length,block:rows.value.filter(r=>r.enabled&&effective(r)==='block').length,region:rows.value.filter(r=>r.enabled&&hasRegion(r)).length}))
const profileName=(r:ProxyRule)=>{const id=r.security?.waf_profile_id||profiles.value?.config?.default_id;return (profiles.value?.config?.profiles?.find(p=>p.id===id)?.name||id||'规则组未确认')+(!r.security?.waf_profile_id?' · 继承':'')}
const allVisible=computed(()=>visibleRows.value.length>0&&visibleRows.value.every(r=>selected.value.includes(r.id)))
const someVisible=computed(()=>visibleRows.value.some(r=>selected.value.includes(r.id))&&!allVisible.value)
function toggleVisible(checked:boolean){const ids=new Set(visibleRows.value.map(r=>r.id));selected.value=checked?[...new Set([...selected.value,...ids])]:selected.value.filter(id=>!ids.has(id))}
async function load(){
 if(loading.value||saving.value||editing.value)return
 loading.value=true;error.value=''
 try{rows.value=asList(await api.listProxies());selected.value=selected.value.filter(id=>rows.value.some(rule=>rule.id===id));try{profiles.value=await api.getWAFProfiles()}catch{profiles.value=null}
 const group=route.query.profile;if(typeof group==='string')filter.value='profile:'+group}catch(e){error.value=e instanceof Error?e.message:'读取服务策略失败'}finally{loading.value=false}
}
function toggle(id:number,checked:boolean){
 if(checked){if(!selected.value.includes(id))selected.value=[...selected.value,id]}
 else selected.value=selected.value.filter(value=>value!==id)
}
function applyBatch(){
 if(saving.value||loading.value||props.parentBusy||editing.value||!selected.value.length||!batchValid.value||selected.value.length>100)return
 const ids=[...selected.value],mode=batchMode.value,profile=batchProfile.value
 const changes:{mode?:WAFMode;profile_id?:string;ip_whitelist?:string[];ip_whitelist_waf?:WhitelistWAFMode}={}
 if(mode!=='unchanged')changes.mode=mode
 if(profile!=='__unchanged')changes.profile_id=profile
 if(batchWhitelist.value!=='unchanged')changes.ip_whitelist=batchWhitelist.value==='clear'?[]:[...batchWhitelistRows.value]
 if(batchWhitelistWAF.value!=='unchanged')changes.ip_whitelist_waf=batchWhitelistWAF.value
 dialog.warning({title:'确认批量更新防护策略',content:'将同时更新 '+ids.length+' 条独立规则。模式：'+(modeOptions.find(item=>item.value===mode)?.label||mode)+'；规则组：'+(batchProfiles.value.find(item=>item.value===profile)?.label||profile)+'；白名单：'+(changes.ip_whitelist?(changes.ip_whitelist.length?'替换为 '+changes.ip_whitelist.length+' 条（覆盖原名单）':'清空原名单'):'不变')+'；名单 WAF：'+(changes.ip_whitelist_waf||'不变')+'。仅允许白名单访问等其他策略不变。若名单包含共享 NAT 网关或大范围网段，可能豁免来自其他客户端的 WAF 拦截，请确认来源。',positiveText:'确认更新',negativeText:'取消',onPositiveClick:async()=>{
  if(saving.value||props.parentBusy||editing.value)return false
  saving.value=true;emit('busy',true)
  try{
   const changed=await api.updateWAFPolicies(ids,changes)
   const byId=new Map(changed.map(rule=>[rule.id,rule]))
   rows.value=rows.value.map(rule=>byId.get(rule.id)||rule)
   selected.value=[];batchMode.value='unchanged';batchProfile.value='__unchanged';batchWhitelist.value='unchanged';batchWhitelistText.value='';batchWhitelistWAF.value='unchanged';showBatchWhitelist.value=false;message.success('防护策略已更新');return true
  }catch(e){message.error(e instanceof Error?e.message:'批量更新失败');return false}
  finally{saving.value=false;emit('busy',false)}
 }})
}
onMounted(()=>void load())
function events(rule:ProxyRule){void router.push({name:'logs',query:{tab:'waf',service_id:String(rule.id)}})}
</script>
<template>
 <div class="security-services">
  <div class="service-head"><div class="service-summary"><span>防护覆盖 <strong>{{protectedCount}} / {{rows.filter(r=>r.enabled).length}}</strong></span><span>仅检测 <strong>{{counts.detect}}</strong></span><span>拦截 <strong>{{counts.block}}</strong></span><span>仅大陆 <strong>{{counts.region}}</strong></span></div><n-button size="small" :loading="loading" @click="load">刷新</n-button></div>
  <n-alert v-if="!rulesOnly&&draftMode&&draftMode!==globalMode" type="warning">全局模式尚未保存，将影响 {{affectedCount}} 条已启用的继承规则。列表仍显示已保存配置。</n-alert>
  <div class="service-filters"><n-input v-model:value="query" placeholder="搜索服务、域名、端口" clearable/><n-select v-if="!rulesOnly" v-model:value="filter" :options="filterOptions"/></div>
  <div v-if="!rulesOnly" class="batch-actions"><n-checkbox :checked="allVisible" :indeterminate="someVisible" :disabled="loading||saving||!visibleRows.length" @update:checked="toggleVisible">全选当前结果（{{selected.length}} 已选）</n-checkbox><n-select v-model:value="batchMode" aria-label="批量防护模式" :options="modeOptions" :disabled="saving" class="batch-select"/><n-select v-model:value="batchProfile" aria-label="批量规则组" :options="batchProfiles" :disabled="saving||!profiles" class="batch-select"/><n-button size="small" :type="showBatchWhitelist?'primary':'default'" :secondary="showBatchWhitelist" :aria-expanded="showBatchWhitelist" :disabled="saving" @click="showBatchWhitelist=!showBatchWhitelist">批量 IP 白名单</n-button><n-button type="primary" :loading="saving" :disabled="loading||parentBusy||!selected.length||selected.length>100||!batchValid" @click="applyBatch">批量应用</n-button><div v-if="showBatchWhitelist" class="batch-whitelist"><div class="batch-whitelist-fields"><n-select v-model:value="batchWhitelist" aria-label="批量白名单操作" :disabled="saving" :options="[{label:'名单不变',value:'unchanged'},{label:'替换服务白名单',value:'replace'},{label:'清空服务白名单',value:'clear'}]"/><n-select v-model:value="batchWhitelistWAF" aria-label="批量白名单 WAF 方式" :disabled="saving" :options="[{label:'处理方式不变',value:'unchanged'},{label:'继承全局',value:'inherit'},{label:'仅检测，不拦截',value:'detect'},{label:'完全跳过检测',value:'off'}]"/><n-input v-if="batchWhitelist==='replace'" v-model:value="batchWhitelistText" type="textarea" :rows="3" placeholder="每行一个 IP 或 CIDR" :disabled="saving"/><small>仅修改选中规则，替换会覆盖原名单；不会修改仅允许白名单访问开关。若清空仍启用仅允许模式的名单，整批校验失败。</small></div></div></div>
  <n-alert v-if="error" type="error">{{error}}</n-alert>
  <n-spin :show="loading">
   <p v-if="!visibleRows.length&&!loading&&!error">{{rows.length?'没有匹配的服务':'暂无反向代理服务。'}}</p>
   <div v-if="visibleRows.length&&!rulesOnly" class="service-table-head service-grid"><span/><span>服务 / 端口</span><span>WAF 模式</span><span>规则组</span><span>访问控制</span><span>操作</span></div>
   <div v-for="rule in visibleRows" :key="rule.id" class="service-row service-grid">
    <n-checkbox v-if="!rulesOnly" :checked="selected.includes(rule.id)" :disabled="saving" :aria-label="'选择 '+(rule.name||rule.domain)" @update:checked="checked=>toggle(rule.id,checked)"/>
    <div class="service-name"><strong>{{rule.name||rule.domain}}</strong><small>{{rule.domain}}:{{rule.listen_port}} · {{rule.enabled?'已启用':'已停用'}}</small></div>
    <template v-if="!rulesOnly">
      <div class="service-mode"><n-tag size="small" :type="!rule.enabled?'default':effective(rule)==='block'?'success':effective(rule)==='detect'?'warning':'default'">{{rule.enabled?(modes[effective(rule)]||'未知'):'服务停用'}}</n-tag><small>{{inherited(rule)?'继承全局':'独立配置'}}</small></div>
      <div class="service-profile"><strong>{{profileName(rule)}}</strong><small>例外 {{rule.security?.waf_exceptions?.length||0}} · 上传 {{rule.security?.waf_large_body_paths?.length||0}}</small></div>
      <div class="service-tags"><n-tag v-if="hasRegion(rule)" size="small" type="warning" :bordered="false">{{regionLabel(rule)}}</n-tag><n-tag v-if="rule.security?.ip_blacklist?.length||rule.security?.ip_whitelist?.length||rule.security?.ip_whitelist_mode" size="small" :bordered="false">IP 控制</n-tag><n-tag v-if="rule.security?.basic_auth?.enabled" size="small" :bordered="false">认证</n-tag><n-tag v-if="rule.security?.rate_limit?.enabled" size="small" :bordered="false">限流</n-tag><n-tag v-if="rule.security?.conn_limit?.enabled" size="small" :bordered="false">并发</n-tag><small v-if="!hasRegion(rule)&&!rule.security?.ip_blacklist?.length&&!rule.security?.ip_whitelist?.length&&!rule.security?.ip_whitelist_mode&&!rule.security?.basic_auth?.enabled&&!rule.security?.rate_limit?.enabled&&!rule.security?.conn_limit?.enabled">—</small></div>
    </template>
    <div v-else class="service-info"><small>规则例外 {{rule.security?.waf_exceptions?.length||0}} 条 · 上传路径 {{rule.security?.waf_large_body_paths?.length||0}} 条</small><small v-for="e in rule.security?.waf_exceptions||[]" :key="e.path+' '+e.rule_id">{{e.path}} · {{e.rule_id}}</small><small v-for="path in rule.security?.waf_large_body_paths||[]" :key="path">上传：{{path}}</small></div>
    <div class="service-links"><n-button size="small" text type="primary" :disabled="saving||parentBusy" @click="edit(rule,'waf')">编辑 WAF</n-button><n-button v-if="!rulesOnly" size="small" text :disabled="saving||parentBusy" @click="edit(rule,'access')">访问控制</n-button><n-button v-if="!rulesOnly" size="small" text @click="events(rule)">安全事件</n-button></div>
   </div>
  </n-spin>
  <ServiceSecurityDialog v-if="editing" :rule="editing" :section="editSection" :global-mode="globalMode" @close="editing=null" @saved="updated" @busy="emit('busy',$event)"/>
 </div>
</template>
<style scoped>
.security-services{display:grid;gap:10px;min-width:0;container-type:inline-size}
.service-head{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap}
.service-summary{display:flex;align-items:center;gap:10px 18px;flex-wrap:wrap;font-size:12px;color:var(--fonu-text-secondary)}
.service-summary strong{font-size:15px;color:var(--fonu-text);margin-left:4px;font-variant-numeric:tabular-nums}
.service-filters{display:grid;grid-template-columns:minmax(0,1fr) minmax(140px,210px);gap:8px}
.batch-actions{display:flex;align-items:center;justify-content:flex-end;gap:8px;flex-wrap:wrap;padding:8px;background:var(--fonu-bg-muted);border-radius:8px}
.batch-actions>.n-checkbox{margin-right:auto}.batch-select{width:160px;max-width:100%}
.service-grid{display:grid;grid-template-columns:22px minmax(130px,1.35fr) minmax(110px,.85fr) minmax(125px,1fr) minmax(95px,.75fr) minmax(155px,auto);align-items:center;gap:12px}
.service-table-head{padding:8px 4px;background:var(--fonu-bg-muted);color:var(--fonu-text-secondary);font-size:12px;border-radius:6px}
.service-row{padding:9px 4px;border-bottom:1px solid var(--fonu-border);min-height:56px}
.service-row:last-child{border-bottom:0}
.service-name,.service-mode,.service-profile,.service-info{display:grid;gap:4px;min-width:0;overflow-wrap:anywhere;justify-items:start}
.service-name strong,.service-profile strong{font-size:13px;font-weight:600}
.service-row small{font-size:12px;color:var(--fonu-text-secondary);line-height:1.4}
.service-mode :deep(.n-tag){width:max-content;max-width:100%;justify-self:start}
.service-tags,.service-links{display:flex;align-items:center;flex-wrap:wrap;gap:5px 8px;min-width:0}
.service-links{justify-content:flex-end;white-space:nowrap}
@container(max-width:940px){.service-grid{grid-template-columns:22px minmax(120px,1fr) minmax(105px,.8fr) minmax(110px,1fr) minmax(85px,.7fr) minmax(110px,auto);gap:8px}.service-links{gap:4px 8px}}
@container(max-width:760px){.service-table-head{display:none}.service-row{grid-template-columns:22px minmax(0,1fr) minmax(0,1fr);gap:6px 10px;padding:10px 2px}.service-name{grid-column:2}.service-mode{grid-column:3;justify-items:end;text-align:right}.service-mode :deep(.n-tag){justify-self:end}.service-profile{grid-column:2}.service-tags{grid-column:3;justify-content:flex-end}.service-links{grid-column:2/-1;justify-content:flex-end}.service-info{grid-column:2/-1}}
@container(max-width:450px){.service-filters{grid-template-columns:1fr}.batch-actions>.n-checkbox{flex-basis:100%;margin:0}.batch-select{flex:1;min-width:100px;width:auto}.service-links{justify-content:flex-start}.service-summary{gap:6px 12px}}
.batch-whitelist{flex-basis:100%;min-width:0;border-top:1px solid var(--fonu-border);padding-top:4px}.batch-whitelist-fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,180px),1fr));gap:8px;padding-top:8px}.batch-whitelist-fields :deep(.n-input),.batch-whitelist-fields small{grid-column:1/-1}.batch-whitelist-fields small{color:var(--fonu-text-secondary);font-size:12px}
</style>
