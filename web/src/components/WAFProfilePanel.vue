<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { NAlert,NButton,NIcon,NInput,NInputNumber,NSelect,NSwitch,NSpin,NTag,useDialog,useMessage } from 'naive-ui'
import FonuCard from './FonuCard.vue'
import FieldHelp from './FieldHelp.vue'
import ProxyEditorFrame from './proxy/ProxyEditorFrame.vue'
import {ArrowDownOutline,ShieldOutline} from '@vicons/ionicons5'
import type {ProxyRule} from '../api/types'
import {api} from '../api/client'
import type { WAFProfile,WAFProfiles,WAFProfileState,WAFHTTPPolicy,WAFEvent } from '../api/types'
const emit=defineEmits<{dirty:[value:boolean];busy:[value:boolean]}>()
const state=ref<WAFProfileState|null>(null),draft=ref<WAFProfiles|null>(null),activeId=ref(''),loading=ref(false),saving=ref(false),error=ref('')
const dialog=useDialog(),message=useMessage()
const showEditor=ref(false),serviceRows=ref<ProxyRule[]|null>(null)
const advancedOpen=ref(false)
const tuningPreset=ref('balanced')
const observedRuleIDs=[930130,931100,932235,932260]
const tuningOptions=[{label:'兼容防护（独立业务组）',value:'compatible'},{label:'均衡防护（推荐）',value:'balanced'},{label:'严格防护',value:'strict'}]
const restMethods=['DELETE','PATCH','PUT']
const httpPolicyOpen=ref(false),customHTTPMethod=ref('')
function linked(id:string){return serviceRows.value?.filter(r=>(r.security?.waf_profile_id||draft.value?.default_id)===id).length}
function editGroup(id:string){advancedOpen.value=false;tuningPreset.value='balanced';customHTTPMethod.value='';activeId.value=id;httpPolicyOpen.value=httpPolicyTotal.value>0;showEditor.value=true;ruleQuery.value='';ruleFilter.value='all';bodyUnit.value=(active.value?.body_limit_kib||0)%1024===0?'MiB':'KiB'}
function closeEditor(){if(saving.value)return;showEditor.value=false}
const clone=<T,>(value:T):T=>JSON.parse(JSON.stringify(value)) as T
const active=computed(()=>draft.value?.profiles.find(p=>p.id===activeId.value))
const options=computed(()=>draft.value?.profiles.map(p=>({label:p.name||p.id,value:p.id}))||[])
const dirty=computed(()=>!!state.value&&!!draft.value&&JSON.stringify(state.value.config)!==JSON.stringify(draft.value))
watch(dirty,value=>emit('dirty',value),{flush:'sync'})
watch(saving,value=>emit('busy',value),{flush:'sync'})
onBeforeUnmount(()=>{emit('dirty',false);emit('busy',false)})
const ruleQuery=ref(''),ruleFilter=ref('all')
const bodyUnit=ref<'KiB'|'MiB'>('KiB')
const bodyMax=16*1024
const bodyValue=computed(()=> (active.value?.body_limit_kib||16)/(bodyUnit.value==='MiB'?1024:1))
function updateBody(v:number|null){if(v!==null&&active.value){const k=Math.round(v*(bodyUnit.value==='MiB'?1024:1));if(k>=16&&k<=bodyMax)active.value.body_limit_kib=k}}
const downloading=ref<string[]>([])
const customInput=ref<HTMLInputElement|null>(null)
const importing=ref(false)
const customBytes=(value:string)=>new TextEncoder().encode(value).byteLength
const customFiles=computed(()=>active.value?.custom_rules||[])
async function importCustom(event:Event){
 const input=event.target as HTMLInputElement,file=input.files?.[0],group=active.value
 input.value=''
 if(!file||!group||saving.value||importing.value)return
 if(!/^[A-Za-z0-9][A-Za-z0-9_.-]{0,94}\.conf$/i.test(file.name)||file.size<1||file.size>16*1024){message.error('请选择有效的 .conf 文件（英文文件名，最大 16 KiB）');return}
 if((group.custom_rules?.length||0)>=8){message.error('每个规则组最多导入 8 个文件');return}
 if([...state.value?.files||[],...group.custom_rules||[]].some(f=>f.name.toLowerCase()===file.name.toLowerCase())){message.error('规则文件名已存在');return}
 importing.value=true
 try{
  const content=new TextDecoder('utf-8',{fatal:true}).decode(await file.arrayBuffer())
  if(active.value!==group)return
  const total=draft.value?.profiles.reduce((sum,p)=>sum+(p.custom_rules||[]).reduce((n,f)=>n+customBytes(f.content),0),0)||0
  if(total+customBytes(content)>64*1024)throw Error('全部规则组自定义文件合计不得超过 64 KiB')
  group.custom_rules=[...(group.custom_rules||[]),{name:file.name,content,enabled:true}]
  message.success('已导入草稿，保存时校验并编译')
 }catch(e){message.error(e instanceof Error?e.message:'文件读取失败')}finally{importing.value=false}
}
function removeCustom(name:string){if(!active.value)return;active.value.custom_rules=(active.value.custom_rules||[]).filter(f=>f.name!==name);if(!active.value.custom_rules.length)delete active.value.custom_rules}
function downloadCustom(file:{name:string;content:string}){const url=URL.createObjectURL(new Blob([file.content],{type:'text/plain;charset=utf-8'}));const a=document.createElement('a');a.href=url;a.download=file.name;document.body.appendChild(a);a.click();a.remove();window.setTimeout(()=>URL.revokeObjectURL(url),1000)}
function fileSize(bytes:number){return (bytes/1024).toFixed(1)+' KiB'}
async function downloadRule(name:string){if(downloading.value.includes(name))return;downloading.value=[...downloading.value,name];try{await api.downloadWAFRule(name)}catch(e){message.error(e instanceof Error?e.message:'下载规则失败')}finally{downloading.value=downloading.value.filter(n=>n!==name)}}
function formatSize(k:number){return k>=1024?Number((k/1024).toFixed(3))+' MiB':k+' KiB'}
const coreFiles=computed(()=>state.value?.files.filter(f=>f.locked)||[])
const optionalFiles=computed(()=>state.value?.files.filter(f=>f.active&&!f.locked)||[])
const staleDisabled=computed(()=>active.value?.disabled_files?.filter(n=>!optionalFiles.value.some(f=>f.name===n))||[])
function removeStale(name:string){if(active.value)active.value.disabled_files=active.value.disabled_files.filter(n=>n!==name)}
const enabledCount=computed(()=>optionalFiles.value.filter(f=>!active.value?.disabled_files?.includes(f.name)).length)
const filterOptions=[{label:'全部防护',value:'all'},{label:'已关闭',value:'disabled'}]
const categories:Record<number,string>={911:'协议与请求',920:'协议与请求',921:'协议与请求',913:'扫描与探测',922:'上传安全',930:'文件包含与路径',931:'文件包含与路径',932:'命令执行',933:'应用攻击',934:'应用攻击',944:'应用攻击',941:'跨站脚本',942:'SQL 注入',943:'会话安全'}
const visibleGroups=computed(()=>{const q=ruleQuery.value.trim().toLowerCase();const groups:Record<string,typeof optionalFiles.value>={};for(const f of optionalFiles.value){const category=categories[f.group]||'其他防护';if(ruleFilter.value==='disabled'&&!active.value?.disabled_files?.includes(f.name))continue;if(q&&!(category+' '+f.name+' '+(names[f.group]||'')+' '+(f.rule_ids||[]).join(' ')+' '+(f.rules||[]).map(r=>r.message||'').join(' ')).toLowerCase().includes(q))continue;(groups[category]??=[]).push(f)}return Object.entries(groups)})
const presets=[{label:'通用网站 / REST API',value:'web'},{label:'图床与文件上传',value:'upload'},{label:'大文件与 WebDAV',value:'webdav'},{label:'NAS / 影音兼容（需验证）',value:'nas'}]
const preset=ref('web')
const httpMethods=['GET','HEAD','POST','OPTIONS','PUT','PATCH','DELETE','PROPFIND','PROPPATCH','MKCOL','MOVE','COPY','LOCK','UNLOCK','REPORT','SEARCH']
const selectedHTTPMethods=computed(()=>new Set(active.value?.http_policy?.methods||[]))
const httpMethodChoices=computed(()=>[...new Set([...httpMethods,...selectedHTTPMethods.value])])
function toggleHTTPMethod(method:string){
 if(saving.value)return
 const next=new Set(selectedHTTPMethods.value)
 if(next.has(method))next.delete(method);else{if(next.size>=44){message.warning('最多添加 44 种请求方法');return}next.add(method)}
 updateHTTPPolicy('methods',[...next])
}
function addHTTPMethod(){
 if(saving.value)return
 const method=customHTTPMethod.value.trim().toUpperCase()
 if(!/^[A-Z][A-Z0-9-]{0,31}$/.test(method)){message.warning('请输入有效的 HTTP 方法（最多 32 个字符）');return}
 if(!selectedHTTPMethods.value.has(method)){if(selectedHTTPMethods.value.size>=44){message.warning('最多添加 44 种请求方法');return}updateHTTPPolicy('methods',[...selectedHTTPMethods.value,method])}
 customHTTPMethod.value=''
}
const httpMediaOptions=['application/json','application/octet-stream','text/plain','application/xml','text/xml','application/x-www-form-urlencoded','multipart/form-data'].map(value=>({label:value,value}))
const httpHeaderOptions=['lock-token','content-range','if'].map(value=>({label:value,value}))
const webdavPolicy:WAFHTTPPolicy={methods:['PUT','DELETE','PATCH','PROPFIND','PROPPATCH','MKCOL','MOVE','COPY','LOCK','UNLOCK','REPORT','SEARCH'],content_types:['application/octet-stream','text/plain'],headers:['lock-token','content-range','if']}
const policyKeys=['methods','content_types','headers'] as const
const httpPolicyLimits={methods:44,content_types:34,headers:3} as const
const httpPolicyCounts=computed(()=>Object.fromEntries(policyKeys.map(key=>[key,new Set(active.value?.http_policy?.[key]||[]).size])) as Record<typeof policyKeys[number],number>)
const httpPolicyTotal=computed(()=>policyKeys.reduce((n,key)=>n+httpPolicyCounts.value[key],0))
const webdavTotal=policyKeys.reduce((n,key)=>n+(webdavPolicy[key]?.length||0),0)
const webdavMatched=computed(()=>policyKeys.reduce((n,key)=>{const values=new Set(active.value?.http_policy?.[key]||[]);return n+(webdavPolicy[key]||[]).filter(value=>values.has(value)).length},0))
const webdavComplete=computed(()=>webdavMatched.value===webdavTotal)
const webdavStatus=computed(()=>webdavComplete.value?'已包含 WebDAV 预设':webdavMatched.value>0?'部分匹配 WebDAV 预设':'未包含 WebDAV 预设')
function clearHTTPPolicy(){
 if(!active.value||saving.value||!httpPolicyTotal.value)return
 const id=active.value.id
 dialog.warning({title:'清空 HTTP 策略配置？',content:'将移除当前规则组额外允许的请求方法、内容类型和请求头，恢复 CRS 默认协议策略。不会删除规则组或修改其他防护配置，保存后生效。',positiveText:'确认清空',negativeText:'取消',onPositiveClick:()=>{if(saving.value||active.value?.id!==id)return false;delete active.value.http_policy;customHTTPMethod.value='';return true}})
}
function applyWebDAV(){
 if(!active.value)return
 httpPolicyOpen.value=true
 if(webdavComplete.value)return
 const next:WAFHTTPPolicy={}
 for(const key of policyKeys)next[key]=[...new Set([...(active.value.http_policy?.[key]||[]),...(webdavPolicy[key]||[])])]
 if(policyKeys.some(key=>(next[key]?.length||0)>httpPolicyLimits[key])){message.warning('补齐预设会超出 HTTP 策略条目上限，请先移除不需要的条目');return}
 active.value.http_policy=next
}
function updateHTTPPolicy(key:keyof WAFHTTPPolicy,values:string[]){if(!active.value||saving.value)return;const unique=[...new Set(values)];if(unique.length>httpPolicyLimits[key]){message.warning('HTTP 策略条目数量超限');return}const next={...active.value.http_policy,[key]:unique};if(!next.methods?.length&&!next.content_types?.length&&!next.headers?.length)delete active.value.http_policy;else active.value.http_policy=next}
const levels=[{value:1,label:'PL1 · 基础（推荐）',desc:'通用 NAS、影视、网盘及普通 Web 服务的起点，误报相对较少。'},{value:2,label:'PL2 · 增强',desc:'增加检测规则，适合可观察误报并调整例外的公网应用。'},{value:3,label:'PL3 · 严格',desc:'进一步检测特定攻击，误报风险更高，需专门调优。'},{value:4,label:'PL4 · 极严格',desc:'最严格规则集，适合特殊高安全需求，不建议直接用于普通服务。'}]
const levelOptions=levels.map(({value,label})=>({value,label}))
function changeBlockingLevel(value:number){
 if(!active.value)return
 const old=active.value.detection_paranoia||active.value.paranoia
 active.value.paranoia=value
 active.value.detection_paranoia=Math.max(old,value)
}
const overflowOptions=[{label:'拒绝请求',value:'reject'},{label:'仅检测前面部分',value:'partial'}]
const names:Record<number,string>={901:'初始化',905:'通用例外',911:'请求方法',913:'扫描器',920:'协议检查',921:'协议攻击',922:'Multipart 攻击',930:'本地文件包含',931:'远程文件包含',932:'命令执行',933:'PHP 攻击',934:'通用应用攻击',941:'XSS',942:'SQL 注入',943:'会话固定',944:'Java 攻击',949:'入站阻断评估',999:'后置例外',950:'通用信息泄露',951:'SQL 错误信息泄露',952:'Java 信息泄露',953:'PHP 信息泄露',954:'IIS 信息泄露',955:'WebShell 响应检测',956:'Ruby 信息泄露',959:'出站阻断评估',980:'事件关联'}
function apply(value:WAFProfileState){
 if(!value?.config?.profiles||!Array.isArray(value.files))throw Error('规则组接口返回无效')
 state.value=value;draft.value=clone(value.config)
 if(!draft.value.profiles.some(p=>p.id===activeId.value))activeId.value=draft.value.default_id
}
async function load(){
 if(loading.value||saving.value)return
 loading.value=true;error.value=''
 try{apply(await api.getWAFProfiles());try{serviceRows.value=await api.listProxies()}catch{serviceRows.value=null}}catch(e){error.value=e instanceof Error?e.message:'读取规则组失败'}finally{loading.value=false}
}
function add(){
 if(!draft.value||draft.value.profiles.length>=8)return
 const id='group-'+Date.now().toString(36)
 const p:WAFProfile={id,name:preset.value==='upload'?'图床防护':preset.value==='webdav'?'大文件传输':preset.value==='nas'?'NAS / 影音兼容':'通用网站',disabled_files:[],detect_only_rules:[],paranoia:1,inbound_threshold:5,body_limit_kib:preset.value==='upload'?11264:preset.value==='webdav'?1024:128,overflow:preset.value==='webdav'?'partial':'reject',http_policy:preset.value==='webdav'?clone(webdavPolicy):{methods:[...restMethods]},ban_hits:0,ban_window_seconds:120,ban_duration_seconds:3600}
 draft.value.profiles.push(p);editGroup(id)
}
function remove(){
 if(!draft.value||draft.value.profiles.length<=1||activeId.value===draft.value.default_id)return
 draft.value.profiles=draft.value.profiles.filter(p=>p.id!==activeId.value);activeId.value=draft.value.default_id
}
function toggle(name:string,enabled:boolean){
 if(!active.value)return
 const list=new Set(active.value.disabled_files||[])
 if(enabled)list.delete(name);else {if(enabledCount.value<=1)return;list.add(name);const group=optionalFiles.value.find(f=>f.name===name)?.group;active.value.detect_only_rules=(active.value.detect_only_rules||[]).filter(id=>Math.floor(id/1000)!==group)}
 active.value.disabled_files=[...list].sort()
}
function numberField(key:'inbound_threshold'|'body_limit_kib'|'ban_hits'|'ban_window_seconds'|'ban_duration_seconds',value:number|null){if(active.value&&value!==null)active.value[key]=value}
function applyTuningPreset(){
 const p=active.value;if(!p||saving.value)return
 const choice=tuningPreset.value
 dialog.warning({title:'应用推荐策略？',content:choice==='compatible'?'兼容预设将 930130 改为仅检测，适合独立的已核实误报业务组，可能降低敏感文件访问防护。不要直接用于全部服务。其他攻击规则仍参与评分。':'恢复全部请求规则、PL 与评分策略，并调整 REST 方法兼容。保留请求体、响应检测、自定义规则及其他 HTTP 兼容设置；自动封禁关闭。',positiveText:'应用到草稿',negativeText:'取消',onPositiveClick:()=>{
  p.paranoia=choice==='strict'?2:1;p.detection_paranoia=choice==='strict'?3:1;p.inbound_threshold=5;p.disabled_files=[];p.detect_only_rules=choice==='compatible'?[930130]:[];p.ban_hits=0
  const methods=new Set(p.http_policy?.methods||[])
  for(const m of restMethods){if(choice==='strict')methods.delete(m);else methods.add(m)}
  const next={...p.http_policy,methods:[...methods].sort()};p.http_policy=next
  httpPolicyOpen.value=!!httpPolicyTotal.value
 }})
}
function toggleDetectOnly(id:number,on:boolean){
 const p=active.value;if(!p)return
 const next=new Set(p.detect_only_rules||[])
 if(!on){next.delete(id);p.detect_only_rules=[...next].sort((a,b)=>a-b);return}
 dialog.warning({title:'将规则改为仅检测？',content:'该规则仍记录命中，但不再贡献拦截评分。可能放过只命中此规则的攻击；建议仅用于已经验证的独立业务规则组。其他规则继续拦截。',positiveText:'确认',negativeText:'取消',onPositiveClick:()=>{next.add(id);p.detect_only_rules=[...next].sort((a,b)=>a-b)}})
}
const previewRows=ref<WAFEvent[]>([]),previewLoading=ref(false),previewError=ref(''),previewLoaded=ref(false)
async function loadScorePreview(){
 if(previewLoading.value)return
 previewLoading.value=true;previewError.value='';previewLoaded.value=false
 try{const result=await api.getLogHistory({source:'waf',limit:100});previewRows.value=result.rows as WAFEvent[];previewLoaded.value=true}catch(error){previewError.value=error instanceof Error?error.message:'读取历史评分失败'}finally{previewLoading.value=false}
}
const scorePreview=computed(()=>{
 const p=active.value;if(!p)return {sample:0,before:0,after:0}
 const rows=previewRows.value.filter(r=>r.profile_id===p.id&&!r.partial&&r.reason==='inbound_threshold'&&Number.isFinite(r.score)&&r.score>=0&&typeof r.inbound_threshold==='number'&&r.inbound_threshold>0)
 return {sample:rows.length,before:rows.filter(r=>r.score>=(r.inbound_threshold||5)).length,after:rows.filter(r=>r.score>=p.inbound_threshold).length}
})
const reviewCounts=ref<Record<number,number>>({})
async function loadRecentRuleCounts(){try{const result=await api.getWAFReviewGroups();const counts:Record<number,number>={};for(const g of result.groups){for(const id of new Set(g.rule_ids)){if(id!==949110&&id!==949111)counts[id]=(counts[id]||0)+g.count}}reviewCounts.value=counts}catch{reviewCounts.value={}}}
function confirmSave(rollback=false){
 if(!state.value||!draft.value||saving.value||importing.value)return
 const payload=clone(draft.value),revision=state.value.revision
 dialog.warning({title:rollback?'恢复上一个规则组版本？':'应用规则组配置？',content:rollback?'如果旧版本缺少当前服务正在使用的组，恢复会被拒绝。':'会影响继承或绑定这些组的服务；关闭规则、单规则仅检测、提高阈值或部分检测可能降低防护。编译失败会保留原配置。',positiveText:rollback?'确认恢复':'确认应用',negativeText:'取消',onPositiveClick:async()=>{
  if(saving.value)return false
  saving.value=true
  try{apply(await api.saveWAFProfiles(payload,revision,rollback));message.success('规则组已发布');showEditor.value=false;return true}
  catch(e){message.error(e instanceof Error?e.message:'发布失败');return false}
  finally{saving.value=false}
 }})
}
onMounted(()=>{void load();void loadRecentRuleCounts()})
</script>
<template>
 <FonuCard title="规则组管理" :subtitle="'OWASP CRS '+(state?.crs_version||'')+' · 内置规则包'">
  <p v-if="state?.compatibility_issues?.length" role="alert" class="profile-hint">旧配置与当前 CRS 不兼容，请修复后保存：{{state.compatibility_issues.join('；')}}</p>
  <n-alert v-if="error" type="error">{{error}} <n-button text @click="load">重试</n-button></n-alert>
  <n-spin :show="loading||saving">
   <fieldset v-if="draft&&active" :disabled="saving" class="profile-fields">
    <div class="profile-toolbar"><div class="profile-default"><span>全局默认规则组</span><n-select v-model:value="draft.default_id" :options="options" class="profile-select"/></div><div class="profile-toolbar-actions"><small>规则组 {{draft.profiles.length}} / 8</small><n-select v-model:value="preset" :options="presets" size="small" class="profile-select" aria-label="规则组预设"/><n-button type="primary" size="small" :disabled="draft.profiles.length>=8" @click="add">添加规则组</n-button></div></div>
    <p class="profile-hint">系统自动提供默认防护规则组；未单独指定规则组的服务继承当前全局默认组。新建默认组兼容常见 REST 方法；已有规则组保留原配置。建议针对 NAS、统计或评论应用建立独立组并验证误报后再调整。规则组生效还取决于服务的 WAF 防护模式。</p><div class="group-list"><div v-for="p in draft.profiles" :key="p.id" class="group-card"><div class="group-title"><strong>{{p.name}}</strong><n-tag v-if="p.id===draft.default_id" size="small" type="success">默认</n-tag></div><small>拦截 PL{{p.paranoia}} · 检测 PL{{p.detection_paranoia||p.paranoia}} · 阈值 {{p.inbound_threshold}} · {{formatSize(p.body_limit_kib)}}</small><small>{{p.http_policy?'HTTP 策略兼容 · ':''}}{{p.response_inspection?'响应检测 · ':''}}{{linked(p.id)??'—'}} 条关联规则（含停用）</small><div class="group-actions"><router-link v-if="!dirty" :to="{name:'security',query:{tab:'services',profile:p.id}}">关联服务</router-link><small v-else>保存后查看关联服务</small><n-button size="small" @click="editGroup(p.id)">编辑规则组</n-button></div></div></div><ProxyEditorFrame :show="showEditor" :title="'编辑规则组 · '+active.name" :icon="ShieldOutline" :busy="saving" wide @close="closeEditor"><div class="profile-fields profile-editor"><div class="profile-sections"><section class="profile-section"><h4>防护预设</h4><div class="profile-row"><n-select v-model:value="tuningPreset" :options="tuningOptions" class="profile-select"/><n-button size="small" @click="applyTuningPreset">应用 / 恢复推荐配置</n-button></div><p class="profile-hint">选择预设后应用到草稿，保存才生效。兼容预设降低单条文件访问规则的拦截力度，建议仅用于已核实的独立服务。</p><h4>基本策略</h4><div class="profile-row"><span>组名称</span><n-input v-model:value="active.name" :maxlength="60" class="profile-select"/></div>
    <div class="profile-row"><span>拦截防护等级 <FieldHelp title="拦截防护等级（Blocking Paranoia Level）" description="OWASP CRS 只有 PL1–PL4。等级越高规则越严格，误报风险也越高；建议先仅检测，再逐步启用拦截。"><div v-for="level in levels" :key="level.value" class="level-help"><strong>{{level.label}}</strong><p>{{level.desc}}</p></div><a href="https://coreruleset.org/docs/2-how-crs-works/2-2-paranoia_levels/" target="_blank" rel="noopener noreferrer">CRS 官方说明</a></FieldHelp></span><n-select :value="active.paranoia" @update:value="changeBlockingLevel" :options="levelOptions" class="profile-select"/></div>
    <div class="profile-row"><span>检测防护等级 <FieldHelp title="检测防护等级（Detection Paranoia Level）" description="检测等级可高于拦截等级；超出拦截等级的规则仅增加检测异常评分，不参与 CRS 拦截阈值判断。网关及自定义直接拒绝规则仍独立生效。"/></span><n-select :value="active.detection_paranoia||active.paranoia" @update:value="active.detection_paranoia=$event" :options="levelOptions.filter(l=>l.value>=(active?.paranoia||1))" aria-label="检测防护等级" class="profile-select"/></div>
    <div class="profile-row"><span>入站异常评分阈值 <FieldHelp title="入站异常评分阈值" description="参与拦截的 CRS 规则累计异常分达到阈值时，拦截模式拒绝请求。较高检测等级的额外评分不计入拦截分。默认 5；提高阈值会降低防护，不建议用它长期绕过误报。"/></span><n-input-number :value="active.inbound_threshold" @update:value="numberField('inbound_threshold',$event)" :min="1" :max="20" class="profile-select"/></div>
    </section></div><details class="core-details"><summary>历史评分影响预览</summary><p class="profile-hint">仅比较最近 100 条 WAF 日志中当前组已达到入站评分阈值的完整记录。沿用历史分数，不模拟规则、等级、例外、请求体或 HTTP 政策变化；不等于安全评估或误报率。</p><n-button size="small" :loading="previewLoading" @click="loadScorePreview">读取历史样本</n-button><p v-if="previewError" class="profile-hint" role="alert">{{previewError}}</p><p v-if="previewLoaded" class="profile-hint">符合条件 {{scorePreview.sample}} 条 · 原阈值达到 {{scorePreview.before}} 条 · 草稿阈值达到 {{scorePreview.after}} 条</p></details><n-button size="small" secondary @click="advancedOpen=!advancedOpen">{{advancedOpen?'收起高级防护设置':'展开高级防护设置'}}</n-button><div v-show="advancedOpen" class="profile-sections"><section class="profile-section"><h4>请求体与上传</h4><div class="profile-row"><span>WAF 请求体检测上限 <FieldHelp title="WAF 请求体检测上限" description="最多检测 16 MiB，默认 128 KiB。提高上限会增加内存消耗。这不是上传大小限制；网关请求体大小上限在反代服务的请求防护中设置。10 MiB 单文件可使用 11 MiB 检测上限以容纳表单附加数据。"/></span><div class="body-size-control"><n-input-number :value="bodyValue" @update:value="updateBody" :min="bodyUnit==='MiB'?16/1024:16" :max="bodyUnit==='MiB'?16:bodyMax" :step="bodyUnit==='MiB'?1/1024:1"/><n-select v-model:value="bodyUnit" :options="[{label:'KiB',value:'KiB'},{label:'MiB',value:'MiB'}]" aria-label="检测上限单位"/></div></div>
    <p class="profile-hint">网关上传限制独立配置；提高检测上限会增加内存消耗。</p>
    <div class="profile-row"><span>超出上限时 <FieldHelp title="超出上限时" description="拒绝请求：拦截模式下拒绝超限请求。仅检测前面部分：允许后续内容通过，未检测部分可能存在攻击。仅检测模式不会因 WAF 超限直接拦截，独立网关限制仍生效。"/></span><n-select v-model:value="active.overflow" :options="overflowOptions" class="profile-select"/></div>
    
    <div class="http-policy-toolbar">
      <div class="http-policy-status">
        <span>HTTP 策略兼容 <FieldHelp title="HTTP 策略兼容（HTTP Policy）" description="按需追加 CRS 允许的方法、内容类型及请求头。仅放宽对应协议检查，不关闭其他攻击检测。"/></span>
        <small data-testid="http-policy-status" :class="{'policy-complete':webdavComplete}">{{webdavStatus}} · {{webdavMatched}} / {{webdavTotal}}</small>
      </div>
      <div class="http-policy-actions"><n-button size="small" :disabled="saving" @click="applyWebDAV" data-testid="webdav-preset">{{webdavComplete?'查看 WebDAV 配置':webdavMatched>0?'补齐 WebDAV 预设':'追加 WebDAV 预设'}}</n-button><n-button size="small" type="error" secondary :disabled="saving||!httpPolicyTotal" @click="clearHTTPPolicy" data-testid="clear-http-policy">清空配置</n-button></div>
    </div>
    <details class="core-details http-policy-details" :open="httpPolicyOpen">
      <summary @click.prevent="httpPolicyOpen=!httpPolicyOpen"><span>HTTP 策略高级配置</span><small data-testid="http-policy-count">{{httpPolicyTotal?'已选 '+httpPolicyCounts.methods+' 种方法 · '+httpPolicyCounts.content_types+' 种内容类型 · '+httpPolicyCounts.headers+' 个请求头':'未添加额外允许项'}}</small></summary>
      <div class="http-policy-fields">
        <p class="profile-hint">仅追加允许列表，不替换 CRS 默认值。预设和手动选择共用同一份列表；删除或添加任意条目会实时更新预设匹配状态。</p>
        <div v-if="active.id===draft.default_id" class="profile-hint">当前为全局默认组，放宽协议限制会影响继承此组的服务。</div>
        <div class="http-policy-field"><div class="http-method-label">额外请求方法 <small>{{httpPolicyCounts.methods}} 项</small></div><div class="http-policy-select http-method-options" role="group" aria-label="额外请求方法"><button v-for="method in httpMethodChoices" :key="method" type="button" class="http-method-option" :aria-pressed="selectedHTTPMethods.has(method)" :disabled="saving||(!selectedHTTPMethods.has(method)&&httpPolicyCounts.methods>=44)" @click="toggleHTTPMethod(method)">{{method}}</button></div><div class="http-method-custom"><n-input v-model:value="customHTTPMethod" :disabled="saving" size="small" placeholder="其他方法，如 PURGE" :maxlength="32" :input-props="{'aria-label':'自定义 HTTP 方法'}" @keydown.enter.prevent="addHTTPMethod"/><n-button size="small" :disabled="saving||!customHTTPMethod.trim()||httpPolicyCounts.methods>=44" @click="addHTTPMethod">添加方法</n-button></div></div>
        <div class="http-policy-field"><label>额外内容类型 <small>{{httpPolicyCounts.content_types}} 项</small></label><n-select multiple filterable tag size="small" placeholder="追加内容类型" aria-label="额外内容类型" :value="active.http_policy?.content_types||[]" :options="httpMediaOptions" class="http-policy-select" @update:value="updateHTTPPolicy('content_types',$event)"/></div>
        <div class="http-policy-field"><label>额外兼容请求头 <small>{{httpPolicyCounts.headers}} 项</small></label><n-select multiple size="small" placeholder="选择兼容请求头" aria-label="额外兼容请求头" :value="active.http_policy?.headers||[]" :options="httpHeaderOptions" class="http-policy-select" @update:value="updateHTTPPolicy('headers',$event)"/></div>
        <p class="profile-hint">额外放宽会降低部分协议防护。保存规则组后生效。</p>
      </div>
    </details>
    
    </section><section class="profile-section"><h4>响应检测（实验性）</h4><div class="profile-row"><span>启用响应检测 <FieldHelp title="CRS 出站检测" description="默认关闭。检测响应头；仅缓冲已知长度不超过 256 KiB 的未压缩 HTML、纯文本与 XML。下载、SSE、WebSocket、分块及其他响应不检测响应体。拦截模式可能拒绝上游泄露响应；建议先仅检测。"/></span><n-switch :value="!!active.response_inspection" @update:value="active.response_inspection=$event"/></div><p class="profile-hint">仅适合小型页面；不代表全部响应体均经过 WAF。出站默认阈值 4，响应拒绝不计入客户端自动封禁。</p></section><section class="profile-section"><h4>自动封禁</h4><div class="profile-row"><span>违规自动封禁 <FieldHelp title="违规自动封禁" description="仅统计真实 WAF 403 拒绝且命中 CRS 攻击特征的入站请求；协议限制、解析异常、自定义直接拒绝及响应泄露不计入。按服务和客户端 IP 临时封禁，自动到期，重启清除。默认关闭。"/></span><n-switch :value="active.ban_hits>0" @update:value="numberField('ban_hits',$event?5:0)"/></div>
    <template v-if="active.ban_hits>0"><div class="profile-row"><span>拦截次数</span><n-input-number :value="active.ban_hits" @update:value="numberField('ban_hits',$event)" :min="2" :max="100" class="profile-select"/></div><div class="profile-row"><span>统计窗口（秒）</span><n-input-number :value="active.ban_window_seconds" @update:value="numberField('ban_window_seconds',$event)" :min="10" :max="3600" class="profile-select"/></div><div class="profile-row"><span>封禁时长（秒）</span><n-input-number :value="active.ban_duration_seconds" @update:value="numberField('ban_duration_seconds',$event)" :min="60" :max="86400" class="profile-select"/></div></template>
    </section></div><div v-show="advancedOpen" class="profile-advanced-rules"><div class="profile-row rule-list-head"><strong>请求防护规则 <FieldHelp title="系统防护规则" description="核心规则由系统管理。可选攻击检测至少保留一项；关闭规则会降低防护。"/></strong><n-button size="small" @click="active.disabled_files=[]">全部启用</n-button></div><p class="profile-hint">{{enabledCount}} / {{optionalFiles.length}} 项可选防护已启用 · {{active.detect_only_rules?.length||0}} 条规则仅检测。近期命中来自最近 24 小时前 30 个分组，非完整排行。</p><div v-if="staleDisabled.length" class="profile-hint" role="alert">当前 CRS 不再提供以下旧规则文件。确认后逐项移除旧停用记录才能保存。<div v-for="name in staleDisabled" :key="name" class="profile-row"><span>{{name}}</span><n-button size="tiny" @click="removeStale(name)">移除旧记录</n-button></div></div><div class="profile-filters"><n-input v-model:value="ruleQuery" placeholder="搜索防护名称、编号" clearable/><n-select v-model:value="ruleFilter" :options="filterOptions"/></div>
    <div class="profile-rule-list">
      <p v-if="!visibleGroups.length" class="profile-hint profile-empty">没有匹配的防护规则</p>
      <section v-for="[category,files] in visibleGroups" :key="category" class="rule-category"><h4>{{category}}</h4><div v-for="file in files" :key="file.name" class="profile-rule"><div><strong>{{names[file.group]||'其他规则 '+file.group}}</strong><div class="rule-file-meta"><small>{{file.name}} · {{fileSize(file.size)}}</small><n-button size="small" quaternary :loading="downloading.includes(file.name)" class="rule-download" :title="'下载 '+file.name" :aria-label="'下载 '+file.name" @click="downloadRule(file.name)"><template #icon><n-icon :component="ArrowDownOutline" :size="17"/></template></n-button></div><details v-if="file.rules?.length" class="rule-detail"><summary><span>{{file.rules.length}} 条规则</span><span class="rule-detail-link">查看详情</span></summary><div class="rule-detail-table"><div class="rule-detail-heading"><span>规则 ID</span><span>官方说明</span><span>等级 / 阶段</span></div><div v-for="rule in file.rules" :key="rule.id" class="rule-detail-item"><strong>{{rule.id}}</strong><span>{{rule.message||(rule.control?'流程控制（非独立攻击规则）':'官方未提供静态说明')}}</span><div class="rule-detail-tags"><small v-if="reviewCounts[rule.id]">近期分组命中 {{reviewCounts[rule.id]}} 次</small><n-switch v-if="observedRuleIDs.includes(rule.id)&&!active.disabled_files?.includes(file.name)" size="small" :value="active.detect_only_rules?.includes(rule.id)||false" :aria-label="'规则 '+rule.id+' 仅检测'" @update:value="toggleDetectOnly(rule.id,$event)"><template #checked>仅检测</template><template #unchecked>评分</template></n-switch><n-tag v-if="rule.control" size="small" :bordered="false">控制</n-tag><n-tag v-if="rule.paranoia" size="small" :bordered="false">PL{{rule.paranoia}}</n-tag><small v-if="rule.phase">阶段 {{rule.phase}}</small><small v-if="rule.severity" :class="{'rule-critical':rule.severity.toUpperCase()==='CRITICAL'}">{{rule.severity}}</small></div></div></div></details></div><div class="rule-actions"><n-switch size="small" :value="!active.disabled_files?.includes(file.name)" :disabled="enabledCount<=1&&!active.disabled_files?.includes(file.name)" :aria-label="file.name" @update:value="toggle(file.name,$event)"/></div></div></section>
    </div>
    <details class="core-details"><summary>核心与响应规则（系统管理）</summary><div v-for="file in coreFiles" :key="file.name" class="profile-rule"><div><strong>{{names[file.group]||'系统规则 '+file.group}}</strong><div class="rule-file-meta"><small>{{file.name}} · {{fileSize(file.size)}}</small><n-button size="small" quaternary :loading="downloading.includes(file.name)" class="rule-download" :title="'下载 '+file.name" :aria-label="'下载 '+file.name" @click="downloadRule(file.name)"><template #icon><n-icon :component="ArrowDownOutline" :size="17"/></template></n-button></div><details v-if="file.rules?.length" class="rule-detail"><summary><span>{{file.rules.length}} 条规则</span><span class="rule-detail-link">查看详情</span></summary><div class="rule-detail-table"><div class="rule-detail-heading"><span>规则 ID</span><span>官方说明</span><span>等级 / 阶段</span></div><div v-for="rule in file.rules" :key="rule.id" class="rule-detail-item"><strong>{{rule.id}}</strong><span>{{rule.message||(rule.control?'流程控制（非独立攻击规则）':'官方未提供静态说明')}}</span><div class="rule-detail-tags"><n-tag v-if="rule.control" size="small" :bordered="false">控制</n-tag><n-tag v-if="rule.paranoia" size="small" :bordered="false">PL{{rule.paranoia}}</n-tag><small v-if="rule.phase">阶段 {{rule.phase}}</small><small v-if="rule.severity" :class="{'rule-critical':rule.severity.toUpperCase()==='CRITICAL'}">{{rule.severity}}</small></div></div></div></details></div><div class="rule-actions"><n-tag size="small">{{file.active?'系统管理':active.response_inspection?'按响应范围执行':'未启用'}}</n-tag></div></div><p class="profile-hint">响应检测默认关闭；启用后只检测符合限制的响应体，流式业务不缓冲。</p></details>
    <section class="custom-rules"><div class="profile-row custom-rule-head"><strong>自定义规则 <FieldHelp title="自定义规则" description="仅支持 UTF-8 .conf 文件中的单行请求 SecRule。ID 100000–199999，phase 1/2，deny/pass、msg 及有限检测动作。禁止 Include、外部文件和修改引擎的指令。保存时编译，失败保留旧配置；仅对绑定本规则组的服务生效。"/></strong><small>{{customFiles.length}} / 8</small><input ref="customInput" type="file" accept=".conf" aria-label="自定义规则文件" class="custom-file-input" @change="importCustom"/><n-button size="small" :loading="importing" :disabled="saving||customFiles.length>=8" @click="customInput?.click()">导入规则</n-button></div>
    <p class="profile-hint">仅支持 .conf 文件，单文件最大 16 KiB；导入后保存规则组才生效。仅支持受限的请求检测语法。</p>
    <p v-if="!customFiles.length" class="profile-hint profile-empty">暂无自定义规则</p>
    <div v-for="file in customFiles" :key="file.name" class="profile-rule"><div><strong>{{file.name}}</strong><div class="rule-file-meta"><small>{{fileSize(customBytes(file.content))}}</small><n-button size="small" quaternary class="rule-download" :title="'下载 '+file.name" :aria-label="'下载 '+file.name" @click="downloadCustom(file)"><template #icon><n-icon :component="ArrowDownOutline" :size="17"/></template></n-button></div></div><div class="rule-actions"><n-switch v-model:value="file.enabled" size="small" :aria-label="'启用 '+file.name"/><n-button size="tiny" quaternary type="error" :aria-label="'移除 '+file.name" @click="removeCustom(file.name)">移除</n-button></div></div></section>
    </div></div><template #footer><n-button :disabled="draft.profiles.length<=1||activeId===draft.default_id||!!linked(activeId)" @click="remove();closeEditor()">删除组</n-button><n-button @click="closeEditor">返回列表（保留草稿）</n-button><n-button type="primary" :disabled="!dirty" :loading="saving" @click="confirmSave()">保存规则组</n-button></template></ProxyEditorFrame><div class="profile-row profile-actions"><span>{{dirty?'有未保存修改':'配置已保存'}}</span><n-button :disabled="!dirty" @click="state&&apply(state);closeEditor()">取消修改</n-button><n-button :disabled="!state?.can_rollback||dirty" @click="confirmSave(true)">恢复上一版本</n-button><n-button type="primary" :disabled="!dirty" :loading="saving" @click="confirmSave()">保存规则组</n-button></div>
   </fieldset>
  </n-spin>
 </FonuCard>
</template>
<style scoped>
.profile-advanced-rules{display:grid;gap:12px;min-width:0}.profile-fields{display:grid;gap:12px;min-width:0;border:0;margin:0;padding:0}.profile-row{display:flex;align-items:center;gap:10px;flex-wrap:wrap}.profile-row>span,.profile-row>strong{min-width:150px}.profile-select{width:190px;max-width:100%}.profile-hint,.profile-row small,.profile-rule small{font-size:12px;color:var(--fonu-text-secondary);margin:0;line-height:1.6}.profile-rule-list{border:1px solid var(--fonu-border);border-radius:8px;padding:0 12px}.profile-rule{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;padding:10px 0;border-bottom:1px solid var(--fonu-border)}.profile-rule:last-child{border-bottom:0}.profile-rule>div{display:grid;gap:4px;min-width:0;overflow-wrap:anywhere}.profile-actions{justify-content:flex-end}.profile-actions>span{margin-right:auto}
.profile-sections{display:grid;grid-template-columns:minmax(0,1fr);gap:0}.profile-section{display:grid;align-content:start;gap:12px;min-width:0}.profile-section h4{margin:0;font-size:13px;color:var(--fonu-text)}.profile-section .profile-row>span{flex:1;min-width:100px;font-size:13px}.profile-section .profile-select{width:145px;max-width:100%}.profile-filters{display:grid;grid-template-columns:minmax(0,1fr) minmax(110px,160px);gap:8px}.profile-rule{padding:8px 0}.profile-rule strong{font-size:13px}.profile-rule small{font-size:11px}.profile-empty{padding:16px 0;text-align:center}.profile-actions{position:sticky;bottom:0;background:var(--fonu-surface);border-top:1px solid var(--fonu-border);padding:10px 0;z-index:1}.profile-fields{container-type:inline-size}@container(max-width:360px){.profile-filters{grid-template-columns:1fr}}
.group-list{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(100%,260px),1fr));gap:10px}.group-card{display:grid;gap:9px;border:1px solid var(--fonu-border);border-radius:var(--fonu-radius);padding:12px;min-width:0}.group-title,.group-actions{display:flex;align-items:center;gap:8px;flex-wrap:wrap;justify-content:space-between}.group-card small{font-size:12px;color:var(--fonu-text-secondary)}.group-actions a{font-size:12px;color:var(--fonu-brand-text)}
.profile-toolbar,.profile-default,.profile-toolbar-actions{display:flex;align-items:center;gap:10px;flex-wrap:wrap}.profile-toolbar{justify-content:space-between}.profile-toolbar-actions small{font-size:12px;color:var(--fonu-text-secondary)}.profile-default>span{font-size:13px}.group-card{max-width:480px}.profile-rule{display:grid;grid-template-columns:minmax(0,1fr) auto}.profile-rule :deep(.n-switch){justify-self:end;flex-shrink:0}.profile-actions{box-shadow:none}
.profile-editor .profile-sections{display:grid;grid-template-columns:minmax(0,1fr);gap:0}.profile-editor .profile-section{border:0;border-radius:0;border-bottom:1px solid var(--fonu-border);padding:14px 0;gap:12px}.profile-editor .profile-section:first-child{padding-top:0}.profile-editor .profile-section .profile-row>span{flex:1;min-width:0}.profile-editor .profile-section .profile-select{width:230px;max-width:100%}.profile-editor .profile-section h4{font-size:14px}.profile-editor .profile-rule-list{border:0;border-radius:0;padding:0}.level-help{margin:9px 0}.level-help p{margin:2px 0;color:var(--fonu-text-secondary)}@container(max-width:420px){.profile-editor .profile-section .profile-row{flex-wrap:wrap}.profile-editor .profile-section .profile-row>span{min-width:120px}.profile-editor .profile-section .profile-select{width:100%}}
.body-size-control{display:grid;grid-template-columns:minmax(0,1fr) 76px;gap:8px;width:230px;max-width:100%}.rule-category{padding:8px 0;border-bottom:1px solid var(--fonu-border)}.rule-category h4{margin:4px 0;font-size:12px;color:var(--fonu-text-secondary)}.rule-category:last-child{border-bottom:0}.core-details{border-top:1px solid var(--fonu-border);padding-top:12px}.core-details summary{cursor:pointer;font-size:13px;color:var(--fonu-text-secondary)}@container(max-width:420px){.body-size-control{width:100%}}
.profile-rule>div.rule-actions{display:flex;align-items:center;justify-content:flex-end;gap:12px;flex-shrink:0}.profile-rule small{overflow-wrap:anywhere}@container(max-width:420px){.profile-rule>div.rule-actions{gap:5px}}
.rule-file-meta{display:flex;align-items:center;gap:8px;flex-wrap:wrap;min-width:0}.rule-file-meta small{overflow-wrap:anywhere}.custom-rules{border-top:1px solid var(--fonu-border);padding-top:12px}.custom-rule-head{justify-content:space-between}.custom-rule-head>strong{flex:1;min-width:0}.custom-file-input{position:absolute;width:1px;height:1px;opacity:0;pointer-events:none}.custom-rule-head small{margin-left:auto}
.rule-file-meta :deep(.rule-download){width:28px;height:28px;padding:0;flex-shrink:0;border-radius:6px;color:var(--fonu-text-secondary)}.rule-file-meta :deep(.rule-download:hover){color:var(--fonu-brand-text);background:var(--fonu-brand-soft)}.rule-file-meta :deep(.rule-download:focus-visible){outline:2px solid var(--fonu-brand);outline-offset:2px}
.http-policy-toolbar{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap}.http-policy-actions{display:flex;align-items:center;gap:6px;flex-wrap:wrap}.http-policy-status{display:flex;align-items:center;gap:8px;flex-wrap:wrap;font-size:13px}.http-policy-status small,.http-policy-details summary small,.http-policy-field small{font-size:12px;color:var(--fonu-text-secondary);font-weight:400}.http-policy-status .policy-complete{color:var(--fonu-brand-text)}.http-policy-details summary{line-height:1.7}.http-policy-details summary small{margin-left:10px;display:inline-block}.http-policy-details .http-policy-fields{display:grid;gap:10px;padding:10px 12px;background:var(--fonu-bg-muted);border-radius:8px;margin-top:8px;min-width:0}.http-policy-field{display:grid;grid-template-columns:minmax(0,1fr);gap:5px;min-width:0}.http-policy-field label{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:13px}.http-policy-select{width:100%;min-width:0;max-width:100%}.http-method-label{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:13px}.http-method-options{display:flex;flex-wrap:wrap;gap:6px;align-items:center}.http-method-option{border:1px solid var(--fonu-border);background:var(--fonu-surface);color:var(--fonu-text-secondary);font:inherit;font-size:12px;line-height:1.4;border-radius:6px;padding:5px 9px;cursor:pointer;max-width:100%;overflow-wrap:anywhere}.http-method-option[aria-pressed=true]{background:var(--fonu-brand-soft);border-color:var(--fonu-brand);color:var(--fonu-brand-text);font-weight:600}.http-method-option:focus-visible{outline:2px solid var(--fonu-brand);outline-offset:2px}.http-method-option:disabled{opacity:.5;cursor:not-allowed}.http-method-custom{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:6px}.rule-list-head{justify-content:space-between}.profile-rule{align-items:start;gap:12px;padding:10px 0}.profile-rule>div.rule-actions{align-self:start;padding-top:3px}.rule-detail{font-size:12px;min-width:0}.rule-detail summary{cursor:pointer;color:var(--fonu-text-secondary);padding:3px 0}.rule-detail-link{color:var(--fonu-brand-text);margin-left:8px}.rule-detail-table{margin:6px 0 2px;border:1px solid var(--fonu-border);border-radius:6px;overflow:hidden}.rule-detail-heading,.rule-detail-item{display:grid;grid-template-columns:76px minmax(0,1fr) minmax(86px,auto);align-items:start;gap:8px;padding:6px 8px;line-height:1.5;font-size:12px}.rule-detail-heading{background:var(--fonu-bg-muted);color:var(--fonu-text-secondary)}.rule-detail-item+.rule-detail-item{border-top:1px solid var(--fonu-border)}.rule-detail-item strong{font-size:12px;font-variant-numeric:tabular-nums}.rule-detail-tags{display:flex;flex-wrap:wrap;align-items:center;gap:4px}.rule-detail-tags .rule-critical{color:var(--fonu-error)}.rule-detail-item>span{overflow-wrap:anywhere}
@container(max-width:420px){.profile-editor .profile-section .profile-select,.http-policy-details .profile-select{width:100%!important}.rule-detail-heading{display:none}.rule-detail-item{grid-template-columns:70px minmax(0,1fr)}.rule-detail-tags{grid-column:2}}
</style>
