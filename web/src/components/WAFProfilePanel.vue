<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { NAlert,NButton,NInput,NInputNumber,NSelect,NSwitch,NSpin,NTag,useDialog,useMessage } from 'naive-ui'
import FonuCard from './FonuCard.vue'
import FieldHelp from './FieldHelp.vue'
import ProxyEditorFrame from './proxy/ProxyEditorFrame.vue'
import {ShieldOutline} from '@vicons/ionicons5'
import type {ProxyRule} from '../api/types'
import {api} from '../api/client'
import type { WAFProfile,WAFProfiles,WAFProfileState } from '../api/types'
const emit=defineEmits<{dirty:[value:boolean];busy:[value:boolean]}>()
const state=ref<WAFProfileState|null>(null),draft=ref<WAFProfiles|null>(null),activeId=ref(''),loading=ref(false),saving=ref(false),error=ref('')
const dialog=useDialog(),message=useMessage()
const showEditor=ref(false),serviceRows=ref<ProxyRule[]|null>(null)
function linked(id:string){return serviceRows.value?.filter(r=>(r.security?.waf_profile_id||draft.value?.default_id)===id).length}
function editGroup(id:string){activeId.value=id;showEditor.value=true;ruleQuery.value='';ruleFilter.value='all';closeRulePreview()}
function closeEditor(){if(saving.value)return;showEditor.value=false;closeRulePreview()}
const clone=<T,>(value:T):T=>JSON.parse(JSON.stringify(value)) as T
const active=computed(()=>draft.value?.profiles.find(p=>p.id===activeId.value))
const options=computed(()=>draft.value?.profiles.map(p=>({label:p.name||p.id,value:p.id}))||[])
const dirty=computed(()=>!!state.value&&!!draft.value&&JSON.stringify(state.value.config)!==JSON.stringify(draft.value))
watch(dirty,value=>emit('dirty',value),{flush:'sync'})
watch(saving,value=>emit('busy',value),{flush:'sync'})
onBeforeUnmount(()=>{emit('dirty',false);emit('busy',false)})
const ruleQuery=ref(''),ruleFilter=ref('all')
const previewName=ref(''),previewContent=ref(''),previewError=ref(''),previewLoading=ref(false)
let previewGeneration=0
function closeRulePreview(){previewGeneration++;previewName.value='';previewContent.value='';previewError.value='';previewLoading.value=false}
async function viewRule(name:string){
 const generation=++previewGeneration
 previewName.value=name;previewContent.value='';previewError.value='';previewLoading.value=true
 try{const result=await api.getWAFRuleContent(name);if(generation===previewGeneration)previewContent.value=result.content}
 catch(e){if(generation===previewGeneration)previewError.value=e instanceof Error?e.message:'读取规则失败'}
 finally{if(generation===previewGeneration)previewLoading.value=false}
}
async function downloadRule(name:string){
 try{const result=await api.getWAFRuleContent(name);const url=URL.createObjectURL(new Blob([result.content],{type:'text/plain;charset=utf-8'}));const a=document.createElement('a');a.href=url;a.download=name;document.body.appendChild(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)}
 catch(e){message.error(e instanceof Error?e.message:'下载规则失败')}
}
const totalFiles=computed(()=>state.value?.files.length||0)
const requiredCount=computed(()=>state.value?.files.filter(f=>f.active&&f.locked).length||0)
const inactiveCount=computed(()=>state.value?.files.filter(f=>!f.active).length||0)
function fileSize(size:number){return size>=1024?(size/1024).toFixed(1)+' KiB':size+' B'}
const filterOptions=[{label:'请求检测',value:'request'},{label:'已关闭',value:'disabled'},{label:'必需规则',value:'locked'},{label:'出站规则',value:'response'},{label:'全部文件',value:'all'}]
const optionalFiles=computed(()=>state.value?.files.filter(f=>!f.locked)||[])
const enabledCount=computed(()=>optionalFiles.value.filter(f=>!active.value?.disabled_files?.includes(f.name)).length)
const visibleFiles=computed(()=>{const q=ruleQuery.value.trim().toLowerCase();return (state.value?.files||[]).filter(f=>{const disabled=active.value?.disabled_files?.includes(f.name);const match=ruleFilter.value==='all'||(ruleFilter.value==='request'&&f.active&&!f.locked)||(ruleFilter.value==='disabled'&&disabled)||(ruleFilter.value==='locked'&&f.active&&f.locked)||(ruleFilter.value==='response'&&!f.active);return match&&(!q||(f.name+' '+(names[f.group]||'')).toLowerCase().includes(q))})})
const levels=[{value:1,label:'PL1 · 基础（推荐）',desc:'通用 NAS、影视、网盘及普通 Web 服务的起点，误报相对较少。'},{value:2,label:'PL2 · 增强',desc:'增加检测规则，适合可观察误报并调整例外的公网应用。'},{value:3,label:'PL3 · 严格',desc:'进一步检测特定攻击，误报风险更高，需专门调优。'},{value:4,label:'PL4 · 极严格',desc:'最严格规则集，适合特殊高安全需求，不建议直接用于普通服务。'}]
const levelOptions=levels.map(({value,label})=>({value,label}))
const overflowOptions=[{label:'拒绝请求',value:'reject'},{label:'仅检测前面部分',value:'partial'}]
const names:Record<number,string>={901:'初始化',905:'通用例外',911:'请求方法',913:'扫描器',920:'协议检查',921:'协议攻击',922:'Multipart 攻击',930:'本地文件包含',931:'远程文件包含',932:'命令执行',933:'PHP 攻击',934:'通用应用攻击',941:'XSS',942:'SQL 注入',943:'会话固定',944:'Java 攻击',949:'入站阻断评估',999:'后置例外',950:'信息泄漏',959:'出站阻断评估',980:'事件关联'}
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
 const p:WAFProfile={id,name:'新规则组',disabled_files:[],paranoia:1,inbound_threshold:5,body_limit_kib:128,overflow:'reject',webdav:false,ban_hits:0,ban_window_seconds:120,ban_duration_seconds:3600}
 draft.value.profiles.push(p);editGroup(id)
}
function remove(){
 if(!draft.value||draft.value.profiles.length<=1||activeId.value===draft.value.default_id)return
 draft.value.profiles=draft.value.profiles.filter(p=>p.id!==activeId.value);activeId.value=draft.value.default_id
}
function toggle(name:string,enabled:boolean){
 if(!active.value)return
 const list=new Set(active.value.disabled_files||[])
 if(enabled)list.delete(name);else list.add(name)
 active.value.disabled_files=[...list].sort()
}
function numberField(key:'inbound_threshold'|'body_limit_kib'|'ban_hits'|'ban_window_seconds'|'ban_duration_seconds',value:number|null){if(active.value&&value!==null)active.value[key]=value}
function confirmSave(rollback=false){
 if(!state.value||!draft.value||saving.value)return
 const payload=clone(draft.value),revision=state.value.revision
 dialog.warning({title:rollback?'恢复上一个规则组版本？':'应用规则组配置？',content:rollback?'如果旧版本缺少当前服务正在使用的组，恢复会被拒绝。':'会影响继承或绑定这些组的服务；关闭规则、提高阈值或部分检测可能降低防护。编译失败会保留原配置。',positiveText:rollback?'确认恢复':'确认应用',negativeText:'取消',onPositiveClick:async()=>{
  if(saving.value)return false
  saving.value=true
  try{apply(await api.saveWAFProfiles(payload,revision,rollback));message.success('规则组已发布');showEditor.value=false;return true}
  catch(e){message.error(e instanceof Error?e.message:'发布失败');return false}
  finally{saving.value=false}
 }})
}
onMounted(()=>void load())
</script>
<template>
 <FonuCard title="规则组管理" :subtitle="'OWASP CRS '+(state?.crs_version||'')+' · 内置规则包'">
  <n-alert v-if="error" type="error">{{error}} <n-button text @click="load">重试</n-button></n-alert>
  <n-spin :show="loading||saving">
   <fieldset v-if="draft&&active" :disabled="saving" class="profile-fields">
    <div class="profile-toolbar"><div class="profile-default"><span>全局默认规则组</span><n-select v-model:value="draft.default_id" :options="options" class="profile-select"/></div><div class="profile-toolbar-actions"><small>规则组 {{draft.profiles.length}} / 8</small><n-button type="primary" size="small" :disabled="draft.profiles.length>=8" @click="add">添加规则组</n-button></div></div>
    <div class="group-list"><div v-for="p in draft.profiles" :key="p.id" class="group-card"><div class="group-title"><strong>{{p.name}}</strong><n-tag v-if="p.id===draft.default_id" size="small" type="success">默认</n-tag></div><small>PL{{p.paranoia}} · 阈值 {{p.inbound_threshold}} · {{p.body_limit_kib}} KiB</small><small>{{p.webdav?'WebDAV 兼容 · ':''}}{{linked(p.id)??'—'}} 条关联规则（含停用）</small><div class="group-actions"><router-link v-if="!dirty" :to="{name:'security',query:{tab:'services',profile:p.id}}">关联服务</router-link><small v-else>保存后查看关联服务</small><n-button size="small" @click="editGroup(p.id)">编辑规则组</n-button></div></div></div><ProxyEditorFrame :show="showEditor" :title="'编辑规则组 · '+active.name" :icon="ShieldOutline" :busy="saving" wide @close="closeEditor"><div class="profile-fields profile-editor"><div class="profile-sections"><section class="profile-section"><h4>基本策略</h4><div class="profile-row"><span>组名称</span><n-input v-model:value="active.name" :maxlength="60" class="profile-select"/></div>
    <div class="profile-row"><span>防护等级 <FieldHelp title="防护等级" description="OWASP CRS 只有 PL1–PL4。等级越高规则越严格，误报风险也越高；建议先仅检测，再逐步启用拦截。"><div v-for="level in levels" :key="level.value" class="level-help"><strong>{{level.label}}</strong><p>{{level.desc}}</p></div><a href="https://coreruleset.github.io/documentation/2-how-crs-works/2-2-paranoia_levels/" target="_blank" rel="noopener noreferrer">CRS 官方说明</a></FieldHelp></span><n-select v-model:value="active.paranoia" :options="levelOptions" class="profile-select"/></div>
    <div class="profile-row"><span>入站异常评分阈值 <FieldHelp title="入站异常评分阈值" description="请求命中规则的异常分累计达到阈值时，拦截模式拒绝请求。默认 5；提高阈值会降低防护，不建议用它长期绕过误报。"/></span><n-input-number :value="active.inbound_threshold" @update:value="numberField('inbound_threshold',$event)" :min="1" :max="20" class="profile-select"/></div>
    </section><section class="profile-section"><h4>请求体与上传</h4><div class="profile-row"><span>请求体检测上限（KiB） <FieldHelp title="请求体检测上限（KiB）" description="WAF 最多检测的请求体字节数，不是服务允许上传的最大文件大小。默认 128 KiB；提高上限增加内存和检测成本。"/></span><n-input-number :value="active.body_limit_kib" @update:value="numberField('body_limit_kib',$event)" :min="16" :max="4096" class="profile-select"/></div>
    <div class="profile-row"><span>超出上限时 <FieldHelp title="超出上限时" description="拒绝请求：拦截模式下拒绝超限请求。仅检测前面部分：允许后续内容通过，未检测部分可能存在攻击。仅检测模式不会因 WAF 超限直接拦截，独立网关限制仍生效。"/></span><n-select v-model:value="active.overflow" :options="overflowOptions" class="profile-select"/></div>
    
    <div class="profile-row"><span>WebDAV 与上传兼容 <FieldHelp title="WebDAV 与上传兼容" description="放宽特定 HTTP 方法、内容类型和 WebDAV 请求头约束，并非关闭攻击检测。需要 WebDAV 的服务可单独绑定兼容规则组。"/></span><n-switch v-model:value="active.webdav"/></div>
    
    </section><section class="profile-section"><h4>自动封禁</h4><div class="profile-row"><span>违规自动封禁 <FieldHelp title="违规自动封禁" description="仅统计拦截模式中真实 WAF 403 拒绝。按服务和客户端 IP 临时封禁，自动到期，重启清除。默认关闭。"/></span><n-switch :value="active.ban_hits>0" @update:value="numberField('ban_hits',$event?5:0)"/></div>
    <template v-if="active.ban_hits>0"><div class="profile-row"><span>拦截次数</span><n-input-number :value="active.ban_hits" @update:value="numberField('ban_hits',$event)" :min="2" :max="100" class="profile-select"/></div><div class="profile-row"><span>统计窗口（秒）</span><n-input-number :value="active.ban_window_seconds" @update:value="numberField('ban_window_seconds',$event)" :min="10" :max="3600" class="profile-select"/></div><div class="profile-row"><span>封禁时长（秒）</span><n-input-number :value="active.ban_duration_seconds" @update:value="numberField('ban_duration_seconds',$event)" :min="60" :max="86400" class="profile-select"/></div></template>
    </section></div><div class="profile-row"><strong>系统规则 · {{totalFiles}} 个文件 <FieldHelp title="系统规则" description="按文件启停检测规则；关闭整组规则会降低防护。初始化和阻断评估不可关闭，出站检测当前未启用。"/></strong><n-button size="small" @click="active.disabled_files=[]">启用全部可选规则</n-button></div><p class="profile-hint">可选请求规则 {{enabledCount}} / {{optionalFiles.length}} 已启用 · 必需 {{requiredCount}} · 未启用出站 {{inactiveCount}}</p><div class="profile-filters"><n-input v-model:value="ruleQuery" placeholder="搜索规则名称、编号" clearable/><n-select v-model:value="ruleFilter" :options="filterOptions"/></div>
    <div class="profile-rule-list">
     <p v-if="!visibleFiles.length" class="profile-hint profile-empty">没有匹配的规则文件</p>
     <div v-for="file in visibleFiles" :key="file.name" class="profile-rule"><div><strong>{{names[file.group]||'CRS 规则'}}</strong><small>{{file.name}} · {{fileSize(file.size)}}</small><div class="rule-file-actions"><n-button text size="small" :aria-label="'查看 '+file.name" @click="viewRule(file.name)">查看</n-button><n-button text size="small" :aria-label="'下载 '+file.name" @click="downloadRule(file.name)">下载</n-button></div><section v-if="previewName===file.name" class="rule-preview" data-testid="rule-preview"><div class="rule-preview-head"><strong>{{file.name}}</strong><n-button text size="small" @click="closeRulePreview">收起</n-button></div><n-alert v-if="previewError" type="error">{{previewError}}</n-alert><n-spin :show="previewLoading"><pre>{{previewContent}}</pre></n-spin></section></div><n-tag v-if="!file.active" size="small">出站未启用</n-tag><n-tag v-else-if="file.locked" size="small">必需</n-tag><n-switch v-else size="small" :value="!active.disabled_files?.includes(file.name)" :aria-label="file.name" @update:value="toggle(file.name,$event)"><template #checked>启用</template><template #unchecked>停用</template></n-switch></div>
    </div>
    <p class="profile-hint">系统规则随应用版本升级，暂不接受远程动态规则包。初始化及阻断评估文件不可关闭；响应体检测未启用。</p>
    </div><template #footer><n-button :disabled="draft.profiles.length<=1||activeId===draft.default_id||!!linked(activeId)" @click="remove();closeEditor()">删除组</n-button><n-button @click="closeEditor">返回列表（保留草稿）</n-button><n-button type="primary" :disabled="!dirty" :loading="saving" @click="confirmSave()">保存规则组</n-button></template></ProxyEditorFrame><div class="profile-row profile-actions"><span>{{dirty?'有未保存修改':'配置已保存'}}</span><n-button :disabled="!dirty" @click="state&&apply(state);closeEditor()">取消修改</n-button><n-button :disabled="!state?.can_rollback||dirty" @click="confirmSave(true)">恢复上一版本</n-button><n-button type="primary" :disabled="!dirty" :loading="saving" @click="confirmSave()">保存规则组</n-button></div>
   </fieldset>
  </n-spin>
 </FonuCard>
</template>
<style scoped>
.profile-fields{display:grid;gap:12px;min-width:0;border:0;margin:0;padding:0}.profile-row{display:flex;align-items:center;gap:10px;flex-wrap:wrap}.profile-row>span,.profile-row>strong{min-width:150px}.profile-select{width:190px;max-width:100%}.profile-hint,.profile-row small,.profile-rule small{font-size:12px;color:var(--fonu-text-secondary);margin:0;line-height:1.6}.profile-rule-list{border:1px solid var(--fonu-border);border-radius:8px;padding:0 12px}.profile-rule{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;padding:10px 0;border-bottom:1px solid var(--fonu-border)}.profile-rule:last-child{border-bottom:0}.profile-rule>div{display:grid;gap:4px;min-width:0;overflow-wrap:anywhere}.profile-actions{justify-content:flex-end}.profile-actions>span{margin-right:auto}
.profile-sections{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}.profile-section{display:grid;align-content:start;gap:10px;padding:12px;border:1px solid var(--fonu-border);border-radius:var(--fonu-radius);min-width:0}.profile-section h4{margin:0;font-size:13px;color:var(--fonu-text)}.profile-section .profile-row>span{flex:1;min-width:100px;font-size:13px}.profile-section .profile-select{width:145px;max-width:100%}.profile-filters{display:grid;grid-template-columns:minmax(0,1fr) minmax(110px,160px);gap:8px}.profile-rule-list{max-height:390px;overflow:auto;scrollbar-width:thin}.profile-rule{padding:8px 0}.profile-rule strong{font-size:13px}.profile-rule small{font-size:11px}.profile-empty{padding:16px 0;text-align:center}.profile-actions{position:sticky;bottom:0;background:var(--fonu-surface);border-top:1px solid var(--fonu-border);padding:10px 0;z-index:1}.profile-fields{container-type:inline-size}@container(max-width:700px){.profile-sections{grid-template-columns:1fr}}@container(max-width:360px){.profile-filters{grid-template-columns:1fr}}
.group-list{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(100%,260px),1fr));gap:10px}.group-card{display:grid;gap:9px;border:1px solid var(--fonu-border);border-radius:var(--fonu-radius);padding:12px;min-width:0}.group-title,.group-actions{display:flex;align-items:center;gap:8px;flex-wrap:wrap;justify-content:space-between}.group-card small{font-size:12px;color:var(--fonu-text-secondary)}.group-actions a{font-size:12px;color:var(--fonu-brand-text)}
.profile-toolbar,.profile-default,.profile-toolbar-actions{display:flex;align-items:center;gap:10px;flex-wrap:wrap}.profile-toolbar{justify-content:space-between}.profile-toolbar-actions small{font-size:12px;color:var(--fonu-text-secondary)}.profile-default>span{font-size:13px}.group-card{max-width:480px}.profile-rule{display:grid;grid-template-columns:minmax(0,1fr) auto}.profile-rule :deep(.n-switch){justify-self:end;flex-shrink:0}.profile-actions{box-shadow:none}
.profile-editor .profile-sections{display:grid;grid-template-columns:minmax(0,1fr);gap:0}.profile-editor .profile-section{border:0;border-radius:0;border-bottom:1px solid var(--fonu-border);padding:14px 0;gap:12px}.profile-editor .profile-section:first-child{padding-top:0}.profile-editor .profile-section .profile-row>span{flex:1;min-width:0}.profile-editor .profile-section .profile-select{width:230px;max-width:100%}.profile-editor .profile-section h4{font-size:14px}.profile-editor .profile-rule-list{border:0;border-radius:0;padding:0;max-height:390px}.level-help{margin:9px 0}.level-help p{margin:2px 0;color:var(--fonu-text-secondary)}@container(max-width:420px){.profile-editor .profile-section .profile-row{flex-wrap:wrap}.profile-editor .profile-section .profile-row>span{min-width:120px}.profile-editor .profile-section .profile-select{width:100%}}
.rule-file-actions{display:flex;gap:12px;align-items:center}.rule-file-actions :deep(.n-button){color:var(--fonu-brand-text)}.rule-preview{min-width:0;border:1px solid var(--fonu-border);border-radius:8px;padding:10px;background:var(--fonu-bg-muted)}.rule-preview-head{display:flex;justify-content:space-between;align-items:center;gap:8px}.rule-preview-head strong{overflow-wrap:anywhere}.rule-preview pre{margin:8px 0 0;max-height:240px;overflow:auto;white-space:pre;font-size:12px;line-height:1.6;tab-size:2}.profile-rule:has(.rule-preview){align-items:start}
</style>
