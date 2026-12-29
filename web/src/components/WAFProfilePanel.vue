<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { NAlert,NButton,NCheckbox,NIcon,NInput,NInputNumber,NSelect,NSwitch,NSpin,NTag,useDialog,useMessage } from 'naive-ui'
import FonuCard from './FonuCard.vue'
import FieldHelp from './FieldHelp.vue'
import ProxyEditorFrame from './proxy/ProxyEditorFrame.vue'
import {ArrowDownOutline,ShieldOutline,CheckmarkCircleOutline,RemoveCircleOutline,AlertCircleOutline,ChevronForwardOutline,DocumentTextOutline,CloudUploadOutline,ScanOutline,ShieldCheckmarkOutline} from '@vicons/ionicons5'
import type {ProxyRule} from '../api/types'
import {api} from '../api/client'
import type { WAFProfile,WAFProfiles,WAFProfileState,WAFHTTPPolicy,WAFEvent } from '../api/types'
const emit=defineEmits<{dirty:[value:boolean];busy:[value:boolean]}>()
const state=ref<WAFProfileState|null>(null),draft=ref<WAFProfiles|null>(null),activeId=ref(''),loading=ref(false),saving=ref(false),error=ref('')
const dialog=useDialog(),message=useMessage()
const showEditor=ref(false),serviceRows=ref<ProxyRule[]|null>(null)
type Scene='web'|'nas'|'api'|'upload'|'webdav'|'custom'
type Strength='balanced'|'strict'|'compatible'
const editorTab=ref('overview'),showCreate=ref(false),expandedFile=ref('')
const editBaseline=ref<WAFProfile|null>(null)
const sceneIcons=[ShieldOutline,DocumentTextOutline,ScanOutline,CloudUploadOutline,DocumentTextOutline,ShieldCheckmarkOutline]
const tabs=[{id:'overview',name:'防护概览'},{id:'http',name:'协议与上传'},{id:'rules',name:'攻击防护'},{id:'response',name:'响应与封禁'},{id:'custom',name:'自定义规则'}]
const scenes:{id:Scene;name:string;group:string;desc:string;budget:number;focus:number[]}[]=[
 {id:'web',name:'通用网站',group:'通用网站',desc:'博客、门户及普通 Web 应用',budget:128,focus:[]},
 {id:'nas',name:'NAS / 影音',group:'NAS / 影音防护',desc:'飞牛、Emby、Jellyfin；关注文件路径和媒体接口',budget:1024,focus:[911,922,930,931,932]},
 {id:'api',name:'API 服务',group:'API 防护',desc:'REST API、统计、评论及 JSON 接口',budget:256,focus:[911,931,932]},
 {id:'upload',name:'图床与文件上传',group:'图床防护',desc:'图片、附件和文件管理',budget:11264,focus:[911,922,930,931]},
 {id:'webdav',name:'大文件与 WebDAV',group:'大文件传输',desc:'文件同步、Nextcloud、网盘；部分检测需确认',budget:1024,focus:[911,922,930]},
 {id:'custom',name:'自定义',group:'自定义防护',desc:'从完整基础规则开始，自行调整',budget:128,focus:[]}
]
const explanations:Record<number,string>={911:'限制异常请求方法，避免非预期接口操作。',920:'检查请求格式、请求头及协议异常。',921:'防止利用 HTTP 协议缺陷攻击服务。',913:'识别常见漏洞扫描工具。',922:'检查异常表单及文件上传请求。',930:'防止非法读取系统文件；文件路径可能误触发。',931:'防止恶意引用远程文件；合法 URL 参数可能误触发。',932:'防止请求注入系统命令；复杂文本可能误触发。',933:'检测 PHP 专项攻击特征；未知技术栈时保留。',934:'检测常见 Web 应用攻击。',944:'检测 Java 专项攻击特征；未知技术栈时保留。',941:'防止恶意网页脚本注入。',942:'防止恶意查询或修改数据库。',943:'防止利用固定会话标识劫持登录。'}
const sceneInfo=(id?:string)=>scenes.find(s=>s.id===id)||scenes[5]!
const sceneOptions=scenes.map(s=>({label:s.name,value:s.id}))
const createScene=ref<Scene>('web'),createStrength=ref<Strength>('balanced'),createName=ref('通用网站'),createDisabled=ref<string[]>([])
const tuningScene=ref<Scene>('custom'),tuningPreset=ref<Strength>('balanced')
const strengthOptions=(scene:Scene)=>[{label:'均衡防护（推荐）',value:'balanced'},...(scene==='nas'?[{label:'兼容防护（930130 仅检测）',value:'compatible'}]:[]),{label:'严格防护',value:'strict'}]
const sceneLabel=(p:WAFProfile)=>p.scene?sceneInfo(p.scene).name:'未指定场景'
function recommended(scene:Scene,strength:Strength,id:string,name:string):WAFProfile{
 const s=sceneInfo(scene)
 return {id,name,scene,disabled_files:[],detect_only_rules:scene==='nas'&&strength==='compatible'?[930130]:[],paranoia:strength==='strict'?2:1,detection_paranoia:strength==='strict'?3:1,inbound_threshold:5,body_limit_kib:s.budget,overflow:scene==='webdav'?'partial':'reject',http_policy:scene==='webdav'?clone(webdavPolicy):{methods:[...restMethods]},ban_hits:0,ban_window_seconds:120,ban_duration_seconds:3600}
}
function policySignature(p:WAFProfile){
 const sorted=(v:(string|number)[]|undefined)=>[...(v||[])].sort()
 return JSON.stringify([sorted(p.disabled_files),sorted(p.detect_only_rules),p.paranoia,p.detection_paranoia||p.paranoia,p.inbound_threshold,p.body_limit_kib,p.overflow,sorted(p.http_policy?.methods),sorted(p.http_policy?.content_types),sorted(p.http_policy?.headers),!!p.response_inspection,p.ban_hits,p.ban_window_seconds,p.ban_duration_seconds,p.custom_rules||[]])
}
function actualStrength(p:WAFProfile):Strength|'custom'{
 if(!p.scene||p.scene==='custom')return 'custom'
 for(const v of strengthOptions(p.scene)){const strength=v.value as Strength;if(policySignature(p)===policySignature(recommended(p.scene,strength,p.id,p.name)))return strength}
 return 'custom'
}
function ruleStatus(p:WAFProfile,file:{name:string},rule:{id:number;paranoia?:number;control?:boolean}){if(p.disabled_files.includes(file.name))return '已停用';if(rule.control)return '流程控制';if((rule.paranoia||1)>(p.detection_paranoia||p.paranoia))return '当前等级不执行';if(p.detect_only_rules?.includes(rule.id)||(rule.paranoia||1)>p.paranoia)return '仅检测';return '参与评分'}
function strengthLabel(p:WAFProfile){return ({balanced:'均衡防护',strict:'严格防护',compatible:'兼容防护',custom:'自定义策略'})[actualStrength(p)]}
function fileState(p:WAFProfile,file:{name:string;group:number}){return p.disabled_files?.includes(file.name)?'已停用':p.detect_only_rules?.some(id=>Math.floor(id/1000)===file.group)?'部分仅检测':'已启用'}
function chooseCreateScene(id:Scene){createScene.value=id;createName.value=sceneInfo(id).group;createStrength.value='balanced';createDisabled.value=[]}
function openCreate(){chooseCreateScene('web');showCreate.value=true}
function toggleCreate(name:string,enabled:boolean){if(!enabled&&createDisabled.value.length>=optionalFiles.value.length-1)return;createDisabled.value=enabled?createDisabled.value.filter(n=>n!==name):[...createDisabled.value,name]}
function jumpToRule(name:string){editorTab.value='rules';ruleFilter.value='all';ruleQuery.value=name;expandedFile.value=name}
function selectEditorTab(id:string){editorTab.value=id}
function statusIcon(p:WAFProfile,file:{name:string;group:number}){const status=fileState(p,file);return status==='已停用'?RemoveCircleOutline:status==='部分仅检测'?AlertCircleOutline:CheckmarkCircleOutline}
function createPolicy(){const p=recommended(createScene.value,createStrength.value,'',createName.value.trim());p.disabled_files=[...createDisabled.value].sort();p.detect_only_rules=p.detect_only_rules?.filter(id=>!optionalFiles.value.some(f=>Math.floor(id/1000)===f.group&&p.disabled_files.includes(f.name)));return p}
const createPreview=computed(createPolicy)
function riskSummary(p:WAFProfile){return [p.disabled_files.length?'停用 '+p.disabled_files.length+' 类防护':'',p.detect_only_rules?.length?'仅检测 '+p.detect_only_rules.length+' 条规则（可能放过单独命中的攻击）':'',p.overflow==='partial'?'超限部分检测，后续内容不检测':''].filter(Boolean).join('；')}
function createGroup(){
 if(!draft.value||draft.value.profiles.length>=8||!createName.value.trim())return
 const p=createPolicy(),risk=riskSummary(p)
 const finish=()=>{if(!draft.value||draft.value.profiles.length>=8)return;p.id='group-'+Date.now().toString(36);draft.value.profiles.push(p);showCreate.value=false;editGroup(p.id)}
 if(risk)dialog.warning({title:'确认业务兼容与防护调整？',content:risk+'。建议仅用于已验证的独立服务。',positiveText:'确认创建',negativeText:'取消',onPositiveClick:finish});else finish()
}

const observedRuleIDs=[930130,931100,932235,932260]
const restMethods=['DELETE','PATCH','PUT']
const httpPolicyOpen=ref(false),customHTTPMethod=ref('')
function profileLabel(p:{id:string;name:string}){
 const match=/^service-([0-9]+)-mcp$/.exec(p.id)
 if(!match || p.name!=='服务 #'+match[1]+' · 独立防护') return p.name
 const service=serviceRows.value?.find(r=>r.id===Number(match[1]))
 return (service?.name?.trim() || service?.domain || '服务 #'+match[1])+' · MCP 防护'
}
function linked(id:string){return serviceRows.value?.filter(r=>(r.security?.waf_profile_id||draft.value?.default_id)===id).length}
function editGroup(id:string){editorTab.value='overview';expandedFile.value='';customHTTPMethod.value='';activeId.value=id;editBaseline.value=active.value?clone(active.value):null;tuningScene.value=active.value?.scene||'custom';const strength=active.value?actualStrength(active.value):'custom';tuningPreset.value=strength==='custom'?'balanced':strength;httpPolicyOpen.value=httpPolicyTotal.value>0;showEditor.value=true;ruleQuery.value='';ruleFilter.value='all';bodyUnit.value=(active.value?.body_limit_kib||0)%1024===0?'MiB':'KiB'}
function closeEditor(){if(saving.value||importing.value)return;showEditor.value=false}
const groupDirty=computed(()=>!!active.value&&(!state.value?.config.profiles.some(p=>p.id===active.value?.id&&JSON.stringify(p)===JSON.stringify(active.value))))
function requestCloseEditor(){
 if(saving.value||importing.value)return
 if(!groupDirty.value){closeEditor();return}
 const id=activeId.value
 dialog.warning({title:'当前规则组有未保存修改',content:'保留草稿可稍后继续编辑；放弃修改仅恢复当前规则组进入编辑时的内容，其他规则组草稿不受影响。新建规则组仍可在列表中删除。',positiveText:'保留草稿',negativeText:'放弃本次编辑',onPositiveClick:closeEditor,onNegativeClick:()=>{if(!draft.value||activeId.value!==id||!editBaseline.value)return;const index=draft.value.profiles.findIndex(p=>p.id===id);if(index>=0)draft.value.profiles[index]=clone(editBaseline.value);closeEditor()}})
}
const deleteReason=computed(()=>!draft.value||draft.value.profiles.length<=1?'至少保留一个规则组':activeId.value===draft.value.default_id?'请先切换全局默认规则组':serviceRows.value===null?'关联服务尚未确认，请刷新后重试':linked(activeId.value)?'仍有关联服务，请先解除绑定':'')
function deleteGroup(){if(deleteReason.value||!active.value)return;remove();closeEditor()}
const clone=<T,>(value:T):T=>JSON.parse(JSON.stringify(value)) as T
const active=computed(()=>draft.value?.profiles.find(p=>p.id===activeId.value))
const options=computed(()=>draft.value?.profiles.map(p=>({label:profileLabel(p)||p.id,value:p.id}))||[])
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
const filterOptions=[{label:'全部防护',value:'all'},{label:'已启用',value:'enabled'},{label:'已关闭',value:'disabled'},{label:'部分仅检测',value:'observed'}]
const categories:Record<number,string>={911:'协议与请求',920:'协议与请求',921:'协议与请求',913:'扫描与探测',922:'上传安全',930:'文件包含与路径',931:'文件包含与路径',932:'命令执行',933:'应用攻击',934:'应用攻击',944:'应用攻击',941:'跨站脚本',942:'SQL 注入',943:'会话安全'}
const visibleGroups=computed(()=>{const q=ruleQuery.value.trim().toLowerCase();const groups:Record<string,typeof optionalFiles.value>={};for(const f of optionalFiles.value){const category=categories[f.group]||'其他防护';if(ruleFilter.value==='disabled'&&!active.value?.disabled_files?.includes(f.name))continue;if(ruleFilter.value==='enabled'&&active.value?.disabled_files?.includes(f.name))continue;if(ruleFilter.value==='observed'&&(!active.value||fileState(active.value,f)!=='部分仅检测'))continue;if(q&&!(category+' '+f.name+' '+(names[f.group]||'')+' '+(f.rule_ids||[]).join(' ')+' '+(f.rules||[]).map(r=>r.message||'').join(' ')).toLowerCase().includes(q))continue;(groups[category]??=[]).push(f)}return Object.entries(groups)})
const baseHTTPMethods=['GET','HEAD','POST','OPTIONS'] // CRS 4.31 default method policy; extras only extend it.
const httpMethods=['PUT','PATCH','DELETE','PROPFIND','PROPPATCH','MKCOL','MOVE','COPY','LOCK','UNLOCK','REPORT','SEARCH']
const selectedHTTPMethods=computed(()=>new Set(active.value?.http_policy?.methods||[]))
const httpMethodChoices=computed(()=>[...new Set([...httpMethods,...selectedHTTPMethods.value])])
const baseMethodPolicyEnabled=computed(()=>optionalFiles.value.some(f=>f.group===911&&!active.value?.disabled_files?.includes(f.name)))
function toggleHTTPMethod(method:string){
 if(saving.value)return
 const next=new Set(selectedHTTPMethods.value)
 if(next.has(method))next.delete(method);else{if(next.size>=44){message.warning('最多添加 44 种请求方法');return}next.add(method)}
 updateHTTPPolicy('methods',[...next])
}
function addHTTPMethod(){
 if(saving.value)return
 const method=customHTTPMethod.value.trim().toUpperCase()
 if(baseHTTPMethods.includes(method)){message.info('该方法已包含在 CRS 基础策略中，无需追加');customHTTPMethod.value='';return}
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
const restOnly=computed(()=>httpPolicyCounts.value.methods===3&&restMethods.every(m=>selectedHTTPMethods.value.has(m))&&!httpPolicyCounts.value.content_types&&!httpPolicyCounts.value.headers)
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
const names:Record<number,string>={901:'初始化',905:'通用例外',911:'请求方法',913:'扫描器',920:'协议检查',921:'协议攻击',922:'文件上传安全（Multipart）',930:'本地文件包含',931:'远程文件包含',932:'命令执行',933:'PHP 攻击',934:'通用应用攻击',941:'XSS',942:'SQL 注入',943:'会话固定',944:'Java 攻击',949:'入站阻断评估',999:'后置例外',950:'通用信息泄露',951:'SQL 错误信息泄露',952:'Java 信息泄露',953:'PHP 信息泄露',954:'IIS 信息泄露',955:'WebShell 响应检测',956:'Ruby 信息泄露',959:'出站阻断评估',980:'事件关联'}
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
function remove(){
 if(!draft.value||deleteReason.value)return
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
 const next=recommended(tuningScene.value,tuningPreset.value,p.id,p.name)
 next.custom_rules=p.custom_rules
 const risk=riskSummary(next)
 dialog.warning({title:'恢复所选场景推荐配置？',content:'当前：'+sceneLabel(p)+' · '+strengthLabel(p)+' · '+formatSize(p.body_limit_kib)+'；新配置：'+sceneLabel(next)+' · '+strengthLabel({...next,custom_rules:undefined})+' · '+formatSize(next.body_limit_kib)+'。将重置规则勾选、等级、协议、响应检测与自动封禁，保留自定义文件。'+(risk?' 风险：'+risk:''),positiveText:'应用到草稿',negativeText:'取消',onPositiveClick:()=>{Object.assign(p,next,{response_inspection:false,webdav:false});bodyUnit.value=p.body_limit_kib%1024===0?'MiB':'KiB';httpPolicyOpen.value=!!httpPolicyTotal.value}})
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
async function loadRecentRuleCounts(){try{const result=await api.getWAFReviewTotals();reviewCounts.value=result.rule_counts||{}}catch{reviewCounts.value={}}}
function changeSummary(before:WAFProfiles,after:WAFProfiles){
 const lines:string[]=[]
 if(before.default_id!==after.default_id)lines.push('全局默认组变更')
 for(const p of after.profiles){
  const old=before.profiles.find(x=>x.id===p.id)
  if(!old){lines.push('新增 '+p.name+'（'+sceneLabel(p)+' · '+strengthLabel(p)+'）'+(riskSummary(p)?'：'+riskSummary(p):''));continue}
  if(JSON.stringify(old)===JSON.stringify(p))continue
  const namesOf=(list:string[])=>list.map(n=>{const f=optionalFiles.value.find(x=>x.name===n);return f?names[f.group]||n:n}).join('、')
  const disabled=p.disabled_files.filter(n=>!old.disabled_files.includes(n))
  const enabled=old.disabled_files.filter(n=>!p.disabled_files.includes(n))
  const observed=(p.detect_only_rules||[]).filter(id=>!(old.detect_only_rules||[]).includes(id))
  const rescored=(old.detect_only_rules||[]).filter(id=>!(p.detect_only_rules||[]).includes(id))
  const details=[old.name!==p.name?'更名为 '+p.name:'',disabled.length?'停用 '+namesOf(disabled):'',enabled.length?'启用 '+namesOf(enabled):'',observed.length?'仅检测 '+observed.join('、'):'',rescored.length?'恢复评分 '+rescored.join('、'):'',old.body_limit_kib!==p.body_limit_kib?'检测预算 '+formatSize(old.body_limit_kib)+' → '+formatSize(p.body_limit_kib):'',old.overflow!==p.overflow?'超限处理改变':'',old.paranoia!==p.paranoia||old.detection_paranoia!==p.detection_paranoia||old.inbound_threshold!==p.inbound_threshold?'等级或评分改变':'',JSON.stringify(old.http_policy)!==JSON.stringify(p.http_policy)?'HTTP 兼容改变':'',old.ban_hits!==p.ban_hits||old.ban_window_seconds!==p.ban_window_seconds||old.ban_duration_seconds!==p.ban_duration_seconds?'封禁策略改变':'',!!old.response_inspection!==!!p.response_inspection?'响应检测改变':'',JSON.stringify(old.custom_rules||[])!==JSON.stringify(p.custom_rules||[])?'自定义规则改变':''].filter(Boolean)
  lines.push(p.name+'（关联 '+(linked(p.id)??'未知')+' 个服务）：'+(details.join('；')||'配置更新'))
 }
 for(const p of before.profiles)if(!after.profiles.some(x=>x.id===p.id))lines.push('删除 '+p.name)
 return lines.join('\n')
}
function confirmSave(rollback=false){
 if(!state.value||!draft.value||saving.value||importing.value)return
 const payload=clone(draft.value),revision=state.value.revision
 dialog.warning({title:rollback?'恢复上一个规则组版本？':'应用规则组配置？',content:rollback?'如果旧版本缺少当前服务正在使用的组，恢复会被拒绝。':'会影响继承或绑定这些组的服务；关闭规则、单规则仅检测、提高阈值或部分检测可能降低防护。编译失败会保留原配置。\n\n'+changeSummary(state.value.config,payload),positiveText:rollback?'确认恢复':'确认应用',negativeText:'取消',onPositiveClick:async()=>{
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
    <div class="profile-toolbar"><div class="profile-default"><span>全局默认规则组</span><n-select v-model:value="draft.default_id" :options="options" class="profile-select"/></div><div class="profile-toolbar-actions"><small>规则组 {{draft.profiles.length}} / 8</small><n-button type="primary" size="small" :disabled="draft.profiles.length>=8" @click="openCreate">新建规则组</n-button></div></div>
    <p class="profile-hint">系统自动提供默认防护规则组；未单独指定规则组的服务继承当前全局默认组。新建默认组兼容常见 REST 方法；已有规则组保留原配置。建议针对 NAS、统计或评论应用建立独立组并验证误报后再调整。规则组生效还取决于服务的 WAF 防护模式。</p><div class="group-list"><div v-for="p in draft.profiles" :key="p.id" class="group-card"><div class="group-title"><strong>{{profileLabel(p)}}</strong><n-tag v-if="p.id===draft.default_id" size="small" type="success">默认</n-tag></div><small>{{sceneLabel(p)}} · {{strengthLabel(p)}} · {{formatSize(p.body_limit_kib)}}</small><small>{{optionalFiles.filter(f=>!p.disabled_files?.includes(f.name)).length}} / {{optionalFiles.length}} 类启用 · {{p.detect_only_rules?.length||0}} 条仅检测</small><small>{{p.http_policy?'HTTP 策略兼容 · ':''}}{{p.response_inspection?'响应检测 · ':''}}{{linked(p.id)??'—'}} 条关联规则（含停用）</small><div class="group-actions"><router-link v-if="!dirty" :to="{name:'security',query:{tab:'services',profile:p.id}}">关联服务</router-link><small v-else>保存后查看关联服务</small><n-button size="small" @click="editGroup(p.id)">编辑规则组</n-button></div></div></div><ProxyEditorFrame :show="showCreate" title="新建规则组" :icon="ShieldOutline" workspace @close="showCreate=false">
 <div class="profile-fields"><h3 class="section-title">选择应用场景</h3><div class="scene-grid"><button v-for="(s,i) in scenes" :key="s.id" type="button" class="scene-option" :aria-pressed="createScene===s.id" @click="chooseCreateScene(s.id)"><n-icon :component="sceneIcons[i]" size="19" class="scene-icon"/><strong>{{s.name}}</strong><small>{{s.desc}}</small></button></div>
 <div class="create-form-grid"><div><label>规则组名称</label><n-input v-model:value="createName" :maxlength="60" aria-label="新建规则组名称"/></div><div><label>防护强度</label><n-select v-model:value="createStrength" :options="strengthOptions(createScene)" aria-label="新建防护强度"/></div></div>
 <p class="profile-hint">均衡推荐日常使用；严格提高检测等级。NAS 兼容需确认文件访问规则误报风险。默认保留所有攻击分类。可按业务需要取消勾选，关闭前请确认风险。</p>
 <div class="profile-row"><strong>推荐防护项目（{{optionalFiles.length-createDisabled.length}} / {{optionalFiles.length}}）</strong><n-button size="small" @click="createDisabled=[]">恢复推荐</n-button></div>
 <div class="protection-grid"><div v-for="file in optionalFiles" :key="file.name" class="protection-item"><n-checkbox :checked="!createDisabled.includes(file.name)" :disabled="!createDisabled.includes(file.name)&&createDisabled.length>=optionalFiles.length-1" @update:checked="toggleCreate(file.name,$event)">{{names[file.group]||file.name}}</n-checkbox><small>{{explanations[file.group]||'检测对应攻击特征。'}}</small><small v-if="fileState(createPreview,file)!=='已启用'||sceneInfo(createScene).focus.includes(file.group)" :class="{'policy-warning':fileState(createPreview,file)!=='已启用'}">{{fileState(createPreview,file)!=='已启用'?fileState(createPreview,file):'关注业务兼容'}}</small></div></div>
 <h3 class="section-title">策略摘要</h3><div class="summary-line">请求体检测 {{formatSize(createPreview.body_limit_kib)}} · {{createPreview.overflow==='partial'?'超限部分检测':'超限拒绝'}} · {{createScene==='webdav'?'REST + WebDAV':'REST API'}} · {{createPreview.detect_only_rules?.length||0}} 条仅检测</div><p v-if="createPreview.body_limit_kib>128" class="profile-hint">更高的请求体检测预算可能增加内存消耗；不等于提高上传大小限制。</p><p v-if="riskSummary(createPreview)" class="policy-warning">{{riskSummary(createPreview)}}</p></div>
 <template #footer><n-button @click="showCreate=false">取消</n-button><n-button type="primary" :disabled="!createName.trim()||!optionalFiles.length" @click="createGroup">创建规则组</n-button></template></ProxyEditorFrame>
 <ProxyEditorFrame :show="showEditor" :title="'编辑规则组 · '+profileLabel(active)" :icon="ShieldOutline" :busy="saving" workspace :scroll-key="editorTab" @close="requestCloseEditor"><template #navigation><div class="editor-tabs" role="tablist" aria-label="规则组编辑标签"><button v-for="t in tabs" :key="t.id" type="button" role="tab" :aria-selected="editorTab===t.id" @click="selectEditorTab(t.id)">{{t.name}}</button></div></template><div class="profile-fields profile-editor"><div v-show="editorTab==='overview'" class="profile-sections"><section class="profile-section"><div class="overview-heading"><h4>当前策略</h4><span>{{sceneLabel(active)}} · {{strengthLabel(active)}}</span></div><div class="overview-stats"><div><small>防护分类</small><strong>{{enabledCount}} / {{optionalFiles.length}}</strong></div><div><small>仅检测规则</small><strong>{{active.detect_only_rules?.length||0}}</strong></div><div><small>检测预算</small><strong>{{formatSize(active.body_limit_kib)}}</strong></div><div><small>拦截阈值</small><strong>{{active.inbound_threshold}}</strong></div></div><div class="overview-basic" data-testid="waf-basic-settings"><h4>基础防护配置</h4><div class="overview-basic-grid"><div class="overview-field"><span>组名称</span><n-input v-model:value="active.name" aria-label="组名称" :maxlength="60" class="profile-select"/></div>
    <div class="overview-field"><span>拦截防护等级 <FieldHelp title="拦截防护等级（Blocking Paranoia Level）" description="OWASP CRS 只有 PL1–PL4。等级越高规则越严格，误报风险也越高；建议先仅检测，再逐步启用拦截。"><div v-for="level in levels" :key="level.value" class="level-help"><strong>{{level.label}}</strong><p>{{level.desc}}</p></div><a href="https://coreruleset.org/docs/2-how-crs-works/2-2-paranoia_levels/" target="_blank" rel="noopener noreferrer">CRS 官方说明</a></FieldHelp></span><n-select :value="active.paranoia" @update:value="changeBlockingLevel" :options="levelOptions" class="profile-select"/></div>
    <div class="overview-field"><span>检测防护等级 <FieldHelp title="检测防护等级（Detection Paranoia Level）" description="检测等级可高于拦截等级；超出拦截等级的规则仅增加检测异常评分，不参与 CRS 拦截阈值判断。网关及自定义直接拒绝规则仍独立生效。"/></span><n-select :value="active.detection_paranoia||active.paranoia" @update:value="active.detection_paranoia=$event" :options="levelOptions.filter(l=>l.value>=(active?.paranoia||1))" aria-label="检测防护等级" class="profile-select"/></div>
    <div class="overview-field"><span>入站异常评分阈值 <FieldHelp title="入站异常评分阈值" description="参与拦截的 CRS 规则累计异常分达到阈值时，拦截模式拒绝请求。较高检测等级的额外评分不计入拦截分。默认 5；提高阈值会降低防护，不建议用它长期绕过误报。"/></span><n-input-number :value="active.inbound_threshold" @update:value="numberField('inbound_threshold',$event)" :min="1" :max="20" class="profile-select"/></div></div><p class="profile-hint">等级与评分阈值影响整个规则组；建议保留 PL1 和默认阈值 5，先验证正常业务再调整。</p></div>
    <div class="overview-utilities"><details class="overview-fold"><summary>恢复场景推荐配置</summary><div class="overview-fold-body"><div class="profile-row"><n-select v-model:value="tuningScene" :options="sceneOptions" aria-label="推荐场景" class="profile-select" @update:value="tuningPreset='balanced'"/><n-select v-model:value="tuningPreset" :options="strengthOptions(tuningScene)" aria-label="推荐强度" class="profile-select"/><n-button size="small" @click="applyTuningPreset">恢复推荐</n-button></div></div></details>
    <details class="overview-fold"><summary>历史评分影响预览</summary><div class="overview-fold-body"><p class="profile-hint">仅比较最近 100 条 WAF 日志中当前组已达到入站评分阈值的完整记录。沿用历史分数，不模拟规则、等级、例外、请求体或 HTTP 政策变化；不等于安全评估或误报率。</p><n-button size="small" :loading="previewLoading" @click="loadScorePreview">读取历史样本</n-button><p v-if="previewError" class="profile-hint" role="alert">{{previewError}}</p><p v-if="previewLoaded" class="profile-hint">符合条件 {{scorePreview.sample}} 条 · 原阈值达到 {{scorePreview.before}} 条 · 草稿阈值达到 {{scorePreview.after}} 条</p></div></details></div>
    <div class="overview-categories"><div class="overview-heading"><h4>防护分类</h4><span>{{enabledCount}} / {{optionalFiles.length}} 类启用</span></div><div class="protection-grid overview-grid"><button v-for="file in optionalFiles" :key="file.name" type="button" class="protection-item protection-link" :aria-label="(names[file.group]||file.name)+' · '+fileState(active,file)" @click="jumpToRule(file.name)"><n-icon :component="statusIcon(active,file)" size="18" :class="'status-'+(fileState(active,file)==='已启用'?'on':fileState(active,file)==='已停用'?'off':'observe')"/><span class="protection-copy"><strong>{{names[file.group]||file.name}}</strong><small>{{explanations[file.group]||'检测对应攻击特征。'}}</small></span><small v-if="fileState(active,file)!=='已启用'" class="policy-warning">{{fileState(active,file)}}</small><n-icon :component="ChevronForwardOutline" class="detail-chevron" size="14"/></button></div><p class="profile-hint">点击分类查看规则及调整启用状态。实际是否拦截取决于服务的 WAF 模式。</p></div></section></div><div v-show="editorTab==='http'" class="profile-sections"><section class="profile-section"><h4>请求体与上传</h4><div class="profile-row"><span>WAF 请求体检测上限 <FieldHelp title="WAF 请求体检测上限" description="最多检测 16 MiB，默认 128 KiB。提高上限会增加内存消耗。这不是上传大小限制；网关请求体大小上限在反代服务的请求防护中设置。10 MiB 单文件可使用 11 MiB 检测上限以容纳表单附加数据。"/></span><div class="body-size-control"><n-input-number :value="bodyValue" @update:value="updateBody" :min="bodyUnit==='MiB'?16/1024:16" :max="bodyUnit==='MiB'?16:bodyMax" :step="bodyUnit==='MiB'?1/1024:1"/><n-select v-model:value="bodyUnit" :options="[{label:'KiB',value:'KiB'},{label:'MiB',value:'MiB'}]" aria-label="检测上限单位"/></div></div>
    <p class="profile-hint">网关上传限制独立配置；提高检测上限会增加内存消耗。</p>
    <div class="profile-row"><span>超出上限时 <FieldHelp title="超出上限时" description="拒绝请求：拦截模式下拒绝超限请求。仅检测前面部分：允许后续内容通过，未检测部分可能存在攻击。仅检测模式不会因 WAF 超限直接拦截，独立网关限制仍生效。"/></span><n-select v-model:value="active.overflow" :options="overflowOptions" class="profile-select"/></div>
    
    <div class="http-policy-toolbar">
      <div class="http-policy-status">
        <span>HTTP 策略兼容 <FieldHelp title="HTTP 策略兼容（HTTP Policy）" description="按需追加 CRS 允许的方法、内容类型及请求头。仅放宽对应协议检查，不关闭其他攻击检测。"/></span>
        <small data-testid="http-policy-status" :class="{'policy-complete':webdavComplete}">{{restOnly?'已兼容常用 REST 方法':webdavStatus+' · '+webdavMatched+' / '+webdavTotal}}</small>
      </div>
      <div class="http-policy-actions"><n-button size="small" :disabled="saving" @click="applyWebDAV" data-testid="webdav-preset">{{webdavComplete?'查看 WebDAV 配置':webdavMatched>0&&!restOnly?'补齐 WebDAV 预设':'追加 WebDAV 预设'}}</n-button><n-button size="small" type="error" secondary :disabled="saving||!httpPolicyTotal" @click="clearHTTPPolicy" data-testid="clear-http-policy">清空配置</n-button></div>
    </div>
    <details class="core-details http-policy-details" :open="httpPolicyOpen">
      <summary @click.prevent="httpPolicyOpen=!httpPolicyOpen"><span>HTTP 策略高级配置</span><small data-testid="http-policy-count">{{httpPolicyTotal?'已选 '+httpPolicyCounts.methods+' 种方法 · '+httpPolicyCounts.content_types+' 种内容类型 · '+httpPolicyCounts.headers+' 个请求头':'未添加额外允许项'}}</small></summary>
      <div class="http-policy-fields">
        <p class="profile-hint">仅追加允许列表，不替换 CRS 默认值。预设和手动选择共用同一份列表；删除或添加任意条目会实时更新预设匹配状态。</p>
        <div v-if="active.id===draft.default_id" class="profile-hint">当前为全局默认组，放宽协议限制会影响继承此组的服务。</div>
        <div class="base-method-panel"><div class="http-method-label">CRS 基础允许方法 <small>不计入额外追加项</small></div><div role="group" aria-label="CRS 基础允许方法" class="base-method-list"><span v-for="method in baseHTTPMethods" :key="method" class="base-method">{{method}}</span></div><p class="profile-hint">{{baseMethodPolicyEnabled?'由 CRS 默认方法规则管理，无需重复添加；不代表网关或应用必然允许。':'请求方法防护分类未启用，此处仅展示 CRS 默认列表，不代表当前实际限制。'}}</p></div><div class="http-policy-field"><div class="http-method-label">额外请求方法 <small>{{httpPolicyCounts.methods}} 项</small></div><div class="http-policy-select http-method-options" role="group" aria-label="额外请求方法"><button v-for="method in httpMethodChoices" :key="method" type="button" class="http-method-option" :aria-pressed="selectedHTTPMethods.has(method)" :disabled="saving||(!selectedHTTPMethods.has(method)&&httpPolicyCounts.methods>=44)" @click="toggleHTTPMethod(method)">{{method}}{{baseHTTPMethods.includes(method)?'（重复追加，可移除）':''}}</button></div><div class="http-method-custom"><n-input v-model:value="customHTTPMethod" :disabled="saving" size="small" placeholder="其他方法，如 PURGE" :maxlength="32" :input-props="{'aria-label':'自定义 HTTP 方法'}" @keydown.enter.prevent="addHTTPMethod"/><n-button size="small" :disabled="saving||!customHTTPMethod.trim()||httpPolicyCounts.methods>=44" @click="addHTTPMethod">添加方法</n-button></div></div>
        <div class="http-policy-field"><label>额外内容类型 <small>{{httpPolicyCounts.content_types}} 项</small></label><n-select multiple filterable tag size="small" placeholder="追加内容类型" aria-label="额外内容类型" :value="active.http_policy?.content_types||[]" :options="httpMediaOptions" class="http-policy-select" @update:value="updateHTTPPolicy('content_types',$event)"/></div>
        <div class="http-policy-field"><label>额外兼容请求头 <small>{{httpPolicyCounts.headers}} 项</small></label><n-select multiple size="small" placeholder="选择兼容请求头" aria-label="额外兼容请求头" :value="active.http_policy?.headers||[]" :options="httpHeaderOptions" class="http-policy-select" @update:value="updateHTTPPolicy('headers',$event)"/></div>
        <p class="profile-hint">额外放宽会降低部分协议防护。保存规则组后生效。</p>
      </div>
    </details>
    
    </section></div><div v-show="editorTab==='response'" class="profile-sections response-sections"><section class="profile-section"><h4 class="feature-heading"><n-icon :component="ScanOutline" size="20"/>响应检测（实验性）</h4><div class="profile-row"><span>启用响应检测 <FieldHelp title="CRS 出站检测" description="默认关闭。检测响应头；仅缓冲已知长度不超过 256 KiB 的未压缩 HTML、纯文本与 XML。下载、SSE、WebSocket、分块及其他响应不检测响应体。拦截模式可能拒绝上游泄露响应；建议先仅检测。"/></span><n-switch :value="!!active.response_inspection" @update:value="active.response_inspection=$event"/></div><p class="profile-hint">仅适合小型页面；不代表全部响应体均经过 WAF。出站默认阈值 4，响应拒绝不计入客户端自动封禁。</p></section><section class="profile-section"><h4 class="feature-heading"><n-icon :component="ShieldCheckmarkOutline" size="20"/>自动封禁</h4><p class="profile-hint">建议确认业务误报得到控制后再启用。</p><div class="profile-row"><span>违规自动封禁 <FieldHelp title="违规自动封禁" description="仅统计真实 WAF 403 拒绝且命中 CRS 攻击特征的入站请求；协议限制、解析异常、自定义直接拒绝及响应泄露不计入。按服务和客户端 IP 临时封禁，自动到期，重启清除。默认关闭。"/></span><n-switch :value="active.ban_hits>0" @update:value="numberField('ban_hits',$event?5:0)"/></div>
    <div v-if="active.ban_hits>0" class="ban-grid"><div class="profile-row"><span>拦截次数</span><n-input-number :value="active.ban_hits" @update:value="numberField('ban_hits',$event)" :min="2" :max="100" class="profile-select"/></div><div class="profile-row"><span>统计窗口（秒）</span><n-input-number :value="active.ban_window_seconds" @update:value="numberField('ban_window_seconds',$event)" :min="10" :max="3600" class="profile-select"/></div><div class="profile-row"><span>封禁时长（秒）</span><n-input-number :value="active.ban_duration_seconds" @update:value="numberField('ban_duration_seconds',$event)" :min="60" :max="86400" class="profile-select"/></div></div>
    </section></div><div v-show="editorTab==='rules'" class="profile-advanced-rules"><div class="profile-row rule-list-head"><strong>请求防护规则 <FieldHelp title="系统防护规则" description="核心规则由系统管理。可选攻击检测至少保留一项；关闭规则会降低防护。"/></strong><n-button size="small" @click="active.disabled_files=[]">全部启用</n-button></div><p class="profile-hint">{{enabledCount}} / {{optionalFiles.length}} 项可选防护已启用 · {{active.detect_only_rules?.length||0}} 条规则仅检测。近期命中来自最近 24 小时前 30 个分组，非完整排行。</p><div v-if="staleDisabled.length" class="profile-hint" role="alert">当前 CRS 不再提供以下旧规则文件。确认后逐项移除旧停用记录才能保存。<div v-for="name in staleDisabled" :key="name" class="profile-row"><span>{{name}}</span><n-button size="tiny" @click="removeStale(name)">移除旧记录</n-button></div></div><div class="profile-filters"><n-input v-model:value="ruleQuery" placeholder="搜索防护名称、编号" clearable/><n-select v-model:value="ruleFilter" :options="filterOptions"/></div>
    <div class="profile-rule-list">
      <p v-if="!visibleGroups.length" class="profile-hint profile-empty">没有匹配的防护规则</p>
      <div v-if="visibleGroups.length" class="compact-rule-header compact-rule-columns"><span>防护分类 / 用途</span><span>规则数</span><span>状态</span><span>下载</span><span>启用</span></div>
      <section v-for="[category,files] in visibleGroups" :key="category" class="rule-category compact-category" :aria-label="category">
       <div v-for="file in files" :key="file.name" class="compact-rule">
        <div class="compact-rule-columns">
         <button class="compact-rule-title" type="button" :aria-expanded="expandedFile===file.name" :aria-label="'查看 '+(names[file.group]||file.name)+' 详情'" @click="expandedFile=expandedFile===file.name?'':file.name"><n-icon :component="ChevronForwardOutline" :class="{'rule-expanded':expandedFile===file.name}"/><span><strong>{{names[file.group]||'其他规则 '+file.group}}</strong><small>{{explanations[file.group]||'检测对应攻击特征。'}}</small><small class="rule-filename">{{file.name}} · {{fileSize(file.size)}}</small></span></button>
         <span class="rule-count">{{file.rules?.length??file.rule_ids?.length??0}}</span><span class="compact-status" :class="'status-'+(fileState(active,file)==='已启用'?'on':fileState(active,file)==='已停用'?'off':'observe')">{{fileState(active,file)}}</span>
         <div class="rule-file-meta"><n-button size="small" quaternary :loading="downloading.includes(file.name)" class="rule-download" :title="'下载 '+file.name" :aria-label="'下载 '+file.name" @click="downloadRule(file.name)"><template #icon><n-icon :component="ArrowDownOutline" :size="17"/></template></n-button></div>
         <n-switch size="small" :value="!active.disabled_files?.includes(file.name)" :disabled="enabledCount<=1&&!active.disabled_files?.includes(file.name)" :aria-label="file.name" @update:value="toggle(file.name,$event)"/>
        </div>
        <div v-if="expandedFile===file.name" class="compact-rule-detail"><p v-if="!file.rules?.length" class="profile-hint">暂无单条规则详情，可下载原始规则文件。</p><template v-else><div class="rule-detail-table"><div class="rule-detail-heading"><span>规则 ID</span><span>官方说明</span><span>等级 / 阶段</span></div><div v-for="rule in file.rules" :key="rule.id" class="rule-detail-item"><strong>{{rule.id}}</strong><span>{{rule.message||(rule.control?'流程控制（非独立攻击规则）':'官方未提供静态说明')}}</span><div class="rule-detail-tags"><n-tag size="small" :bordered="false">{{ruleStatus(active,file,rule)}}</n-tag><small v-if="reviewCounts[rule.id]">全站 24 小时命中 {{reviewCounts[rule.id]}} 次</small><n-switch v-if="observedRuleIDs.includes(rule.id)&&rule.score_only_compatible&&!active.disabled_files?.includes(file.name)" size="small" :value="active.detect_only_rules?.includes(rule.id)||false" :aria-label="'规则 '+rule.id+' 仅检测'" @update:value="toggleDetectOnly(rule.id,$event)"><template #checked>仅检测</template><template #unchecked>评分</template></n-switch><n-tag v-if="rule.control" size="small" :bordered="false">控制</n-tag><n-tag v-if="rule.paranoia" size="small" :bordered="false">PL{{rule.paranoia}}</n-tag><small v-if="rule.phase">阶段 {{rule.phase}}</small><small v-if="rule.severity" :class="{'rule-critical':rule.severity.toUpperCase()==='CRITICAL'}">{{rule.severity}}</small></div></div></div></template></div>
       </div>
      </section>
    </div>
    <details class="core-details"><summary>核心与响应规则（系统管理）</summary><div v-for="file in coreFiles" :key="file.name" class="profile-rule"><div><strong>{{names[file.group]||'系统规则 '+file.group}}</strong><div class="rule-file-meta"><small>{{file.name}} · {{fileSize(file.size)}}</small><n-button size="small" quaternary :loading="downloading.includes(file.name)" class="rule-download" :title="'下载 '+file.name" :aria-label="'下载 '+file.name" @click="downloadRule(file.name)"><template #icon><n-icon :component="ArrowDownOutline" :size="17"/></template></n-button></div><details v-if="file.rules?.length" class="rule-detail"><summary><span>{{file.rules.length}} 条规则</span><span class="rule-detail-link">查看详情</span></summary><div class="rule-detail-table"><div class="rule-detail-heading"><span>规则 ID</span><span>官方说明</span><span>等级 / 阶段</span></div><div v-for="rule in file.rules" :key="rule.id" class="rule-detail-item"><strong>{{rule.id}}</strong><span>{{rule.message||(rule.control?'流程控制（非独立攻击规则）':'官方未提供静态说明')}}</span><div class="rule-detail-tags"><n-tag v-if="rule.control" size="small" :bordered="false">控制</n-tag><n-tag v-if="rule.paranoia" size="small" :bordered="false">PL{{rule.paranoia}}</n-tag><small v-if="rule.phase">阶段 {{rule.phase}}</small><small v-if="rule.severity" :class="{'rule-critical':rule.severity.toUpperCase()==='CRITICAL'}">{{rule.severity}}</small></div></div></div></details></div><div class="rule-actions"><n-tag size="small">{{file.active?'系统管理':active.response_inspection?'按响应范围执行':'未启用'}}</n-tag></div></div><p class="profile-hint">响应检测默认关闭；启用后只检测符合限制的响应体，流式业务不缓冲。</p></details>
    </div><section v-show="editorTab==='custom'" class="custom-rules"><div class="profile-row custom-rule-head"><strong>自定义规则 <FieldHelp title="自定义规则" description="仅支持 UTF-8 .conf 文件中的单行请求 SecRule。ID 100000–199999，phase 1/2，deny/pass、msg 及有限检测动作。禁止 Include、外部文件和修改引擎的指令。保存时编译，失败保留旧配置；仅对绑定本规则组的服务生效。"/></strong><small>{{customFiles.length}} / 8</small><input ref="customInput" type="file" accept=".conf" aria-label="自定义规则文件" class="custom-file-input" @change="importCustom"/><n-button size="small" :loading="importing" :disabled="saving||customFiles.length>=8" @click="customInput?.click()">导入规则</n-button></div>
    <p class="profile-hint">仅支持 .conf 文件，单文件最大 16 KiB；导入后保存规则组才生效。仅支持受限的请求检测语法。</p>
    <div v-if="!customFiles.length" class="custom-empty"><n-icon :component="DocumentTextOutline" size="38"/><strong>暂无自定义规则</strong><p class="profile-hint">大多数用户无需额外导入规则。</p><n-button secondary size="small" :disabled="saving||importing" @click="customInput?.click()">选择 .conf 文件</n-button></div>
    <div v-for="file in customFiles" :key="file.name" class="profile-rule"><div><strong>{{file.name}}</strong><div class="rule-file-meta"><small>{{fileSize(customBytes(file.content))}}</small><n-button size="small" quaternary class="rule-download" :title="'下载 '+file.name" :aria-label="'下载 '+file.name" @click="downloadCustom(file)"><template #icon><n-icon :component="ArrowDownOutline" :size="17"/></template></n-button></div></div><div class="rule-actions"><n-switch v-model:value="file.enabled" size="small" :aria-label="'启用 '+file.name"/><n-button size="tiny" quaternary type="error" :aria-label="'移除 '+file.name" @click="removeCustom(file.name)">移除</n-button></div></div></section>
    </div><template #footer><div class="editor-draft-status" aria-live="polite">{{dirty?'有未保存草稿':'配置已保存'}}<small v-if="deleteReason">{{deleteReason}}</small></div><n-button :disabled="!!deleteReason||importing" :title="deleteReason||'删除当前规则组'" @click="deleteGroup">删除组</n-button><n-button :disabled="importing" @click="closeEditor">返回列表</n-button><n-button type="primary" :disabled="!dirty||importing" :loading="saving" @click="confirmSave()">保存规则组</n-button></template></ProxyEditorFrame><div class="profile-row profile-actions"><span>{{dirty?'有未保存修改':'配置已保存'}}</span><n-button :disabled="!dirty" @click="state&&apply(state);closeEditor()">取消修改</n-button><n-button :disabled="!state?.can_rollback||dirty" @click="confirmSave(true)">恢复上一版本</n-button><n-button type="primary" :disabled="!dirty" :loading="saving" @click="confirmSave()">保存规则组</n-button></div>
   </fieldset>
  </n-spin>
 </FonuCard>
</template>
<style scoped>
.section-title{font-size:14px;margin:2px 0}.scene-grid,.protection-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,210px),1fr));gap:8px}.scene-option,.protection-item{display:grid;gap:5px;text-align:left;padding:12px;border:1px solid var(--fonu-border);background:var(--fonu-surface);color:var(--fonu-text);border-radius:8px;min-width:0;font:inherit}.scene-option,.protection-link{cursor:pointer}.scene-option[aria-pressed=true]{border-color:var(--fonu-brand);background:var(--fonu-brand-soft)}.scene-option small,.protection-item small{font-size:12px;line-height:1.5;color:var(--fonu-text-secondary)}.protection-item .policy-warning,.policy-warning{color:var(--fonu-warning);font-size:12px;line-height:1.6}.summary-line{font-size:13px;line-height:1.6;padding:10px;background:var(--fonu-bg-muted);border-radius:8px}.editor-tabs{display:flex;gap:8px;overflow-x:auto;white-space:nowrap;border-bottom:1px solid var(--fonu-border)}.editor-tabs button{font:inherit;font-size:13px;padding:12px 10px;border:0;border-bottom:2px solid transparent;background:none;color:var(--fonu-text-secondary);cursor:pointer}.editor-tabs button[aria-selected=true]{color:var(--fonu-brand-text);border-bottom-color:var(--fonu-brand);font-weight:600}.protection-link:hover{border-color:var(--fonu-brand)}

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

/* Workspace-only density and hierarchy; no policy changes. */
.scene-grid{grid-template-columns:repeat(3,minmax(0,1fr))}.scene-option{grid-template-columns:24px minmax(0,1fr);align-items:center;gap:5px 8px;padding:10px 12px}.scene-option small{grid-column:2}.scene-icon{color:var(--fonu-brand-text)}.scene-option:focus-visible,.protection-link:focus-visible,.compact-rule-title:focus-visible,.overview-fold summary:focus-visible{outline:2px solid var(--fonu-brand);outline-offset:2px}
.create-form-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px;max-width:700px}.create-form-grid>div{display:grid;gap:5px}.create-form-grid label{font-size:13px;color:var(--fonu-text-secondary)}.protection-grid{grid-template-columns:repeat(3,minmax(0,1fr))}.protection-item{padding:9px 11px;gap:4px;align-content:start}.overview-grid{grid-template-columns:repeat(2,minmax(0,1fr))}.protection-link{display:grid;grid-template-columns:18px minmax(0,1fr) auto 14px;align-items:center;gap:8px}.protection-link .detail-chevron{grid-column:4;color:var(--fonu-text-secondary)}.protection-copy{display:grid;gap:2px;min-width:0}.protection-copy strong{font-size:13px}.status-on{color:var(--fonu-brand-text)}.status-off{color:var(--fonu-text-secondary)}.status-observe,.policy-warning{color:var(--fonu-error)}.overview-heading{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap}.overview-heading span{font-size:12px;color:var(--fonu-text-secondary)}.overview-stats{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:8px}.overview-stats>div{display:grid;gap:3px;padding:9px 12px;border:1px solid var(--fonu-border);border-radius:8px}.overview-stats small{font-size:12px;color:var(--fonu-text-secondary)}.overview-stats strong{font-size:18px;font-variant-numeric:tabular-nums}.profile-editor .compact-field{justify-content:flex-start}.profile-editor .compact-field>span{flex:0 0 auto}
.base-method-panel{display:grid;gap:6px;border-bottom:1px solid var(--fonu-border);padding-bottom:10px}.base-method-list{display:flex;gap:6px;flex-wrap:wrap}.base-method{font-size:12px;padding:5px 9px;border:1px solid var(--fonu-border);border-radius:6px;color:var(--fonu-text-secondary);background:var(--fonu-surface)}
.compact-rule-columns{display:grid;grid-template-columns:minmax(0,1fr) 68px 100px 48px 48px;gap:10px;align-items:center;padding:7px 10px}.compact-rule-header{background:var(--fonu-bg-muted);font-size:12px;color:var(--fonu-text-secondary);border-radius:6px}.compact-rule-header>span:not(:first-child){text-align:center}.compact-category{padding:0;border:0}.compact-rule{border-bottom:1px solid var(--fonu-border)}.compact-rule-title{display:flex;align-items:center;gap:6px;background:none;border:0;padding:0;text-align:left;color:var(--fonu-text);font:inherit;cursor:pointer;min-width:0}.compact-rule-title>span{display:grid;gap:1px;min-width:0}.compact-rule-title strong{font-size:13px}.compact-rule-title small{font-size:11px;color:var(--fonu-text-secondary);overflow-wrap:anywhere;line-height:1.4}.compact-rule-title .rule-filename{font-size:10px}.compact-rule-title>.n-icon{flex-shrink:0;color:var(--fonu-text-secondary)}.rule-expanded{transform:rotate(90deg)}.rule-count,.compact-status{font-size:12px;text-align:center}.compact-rule-columns .rule-file-meta{justify-content:center}.compact-rule-columns>.n-switch{justify-self:center}.compact-rule-detail{margin:0 10px 8px;padding:4px 8px;background:var(--fonu-bg-muted);border-radius:6px}.compact-rule-detail .rule-detail-table{background:var(--fonu-surface)}.feature-heading{display:flex;align-items:center;gap:8px}.feature-heading .n-icon{color:var(--fonu-brand-text)}.profile-editor .response-sections{gap:10px}.profile-editor .response-sections .profile-section{padding:12px;border:1px solid var(--fonu-border);border-radius:8px}.ban-grid{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px}.ban-grid .profile-row{display:grid;gap:5px}.profile-editor .ban-grid .profile-select{width:100%}.custom-empty{display:grid;justify-items:center;gap:10px;padding:42px 12px;color:var(--fonu-text-secondary);text-align:center}.custom-empty strong{color:var(--fonu-text)}.editor-draft-status{margin-right:auto;display:grid;gap:3px;font-size:12px;color:var(--fonu-text-secondary);min-width:0;overflow-wrap:anywhere}.editor-draft-status small{font-size:11px}
@container(max-width:760px){.protection-grid{grid-template-columns:repeat(2,minmax(0,1fr))}.compact-rule-columns{grid-template-columns:minmax(0,1fr) 52px 82px 34px 38px;gap:5px;padding:7px 4px}.compact-rule-title .rule-filename{font-size:10px}.ban-grid{grid-template-columns:1fr}}
@container(max-width:520px){.scene-grid{grid-template-columns:repeat(2,minmax(0,1fr))}.scene-option{grid-template-columns:1fr}.scene-option small{grid-column:auto}.create-form-grid,.overview-grid{grid-template-columns:1fr}.overview-stats{grid-template-columns:repeat(2,minmax(0,1fr))}.compact-rule-header{display:none}.compact-rule-columns{grid-template-columns:minmax(0,1fr) auto auto;gap:5px}.compact-rule-title{grid-column:1/-1}.rule-count{text-align:left}.rule-count::after{content:' 条'}.compact-status{text-align:left}.compact-rule-columns .rule-file-meta{grid-column:3;grid-row:2}.compact-rule-columns>.n-switch{grid-column:3;grid-row:1;align-self:start;justify-self:end}.compact-rule-title{padding-right:44px}.compact-rule-detail{margin:0 0 8px;padding:4px}.editor-draft-status{flex:1 1 100%}}
@container(max-width:330px){.scene-grid,.protection-grid{grid-template-columns:1fr}}

/* Put common settings first and keep optional tools consistently spaced. */
.overview-basic,.overview-categories{display:grid;gap:12px;min-width:0;padding-top:14px;border-top:1px solid var(--fonu-border)}
.overview-basic-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px 16px}
.overview-field{display:grid;align-content:start;gap:7px;min-width:0}.overview-field>span{font-size:13px;color:var(--fonu-text);line-height:1.5;min-width:0}.profile-editor .profile-section .overview-field .profile-select{width:100%;min-width:0}
.overview-utilities{display:grid;gap:8px;min-width:0}.overview-fold{border:1px solid var(--fonu-border);border-radius:8px;min-width:0}.overview-fold summary{cursor:pointer;padding:11px 12px;color:var(--fonu-text);font-size:13px;font-weight:500;line-height:1.6;border-radius:8px}.overview-fold summary::marker{color:var(--fonu-text-secondary)}.overview-fold[open] summary{border-bottom:1px solid var(--fonu-border);border-radius:8px 8px 0 0}.overview-fold-body{display:grid;justify-items:start;gap:10px;padding:12px;min-width:0}.overview-fold-body .profile-row{width:100%;gap:10px}.overview-fold-body .profile-hint{line-height:1.7}.overview-fold-body .profile-select{max-width:100%}
.overview-categories .overview-grid{gap:10px}.overview-categories .protection-link{padding:10px 12px}
@container(max-width:820px){.overview-basic-grid{grid-template-columns:repeat(2,minmax(0,1fr))}}
@container(max-width:420px){.overview-basic-grid{grid-template-columns:1fr}.overview-fold-body .profile-row{display:grid;grid-template-columns:1fr}.overview-fold-body .profile-row .profile-select{width:100%}}
</style>
