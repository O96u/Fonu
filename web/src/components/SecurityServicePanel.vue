<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NAlert, NButton, NCheckbox, NInput, NSelect, NSpin, NTag, useDialog, useMessage } from 'naive-ui'
import { api, asList } from '../api/client'
import type { ProxyRule, WAFMode, WAFProfileState } from '../api/types'
const props=defineProps<{globalMode:string;rulesOnly?:boolean}>()
const rows=ref<ProxyRule[]>([]),loading=ref(false),error=ref('')
const profiles=ref<WAFProfileState|null>(null),query=ref(''),filter=ref('all')
const selected=ref<number[]>([]),batchMode=ref<WAFMode>('inherit'),saving=ref(false)
const dialog=useDialog(),message=useMessage()
const modeOptions=[{label:'继承全局',value:'inherit'},{label:'关闭',value:'off'},{label:'仅检测',value:'detect'},{label:'检测并拦截',value:'block'}]
const modes:Record<string,string>={off:'关闭',detect:'仅检测',block:'检测并拦截'}
const inherited=(rule:ProxyRule)=>!rule.security?.waf_mode||rule.security.waf_mode==='inherit'
const effective=(rule:ProxyRule)=>inherited(rule)?props.globalMode:(rule.security.waf_mode||'off')
const protectedCount=computed(()=>rows.value.filter(r=>r.enabled&&effective(r)!=='off').length)
const visibleRows=computed(()=>{const q=query.value.trim().toLowerCase();return rows.value.filter(r=>(filter.value==='all'||(filter.value==='region'&&r.security?.china_only)||(filter.value==='disabled'&&!r.enabled)||(r.enabled&&effective(r)===filter.value))&&(!q||((r.name||'')+' '+r.domain+' '+r.listen_port).toLowerCase().includes(q)))})
const filterOptions=[{label:'全部服务',value:'all'},{label:'仅检测',value:'detect'},{label:'检测并拦截',value:'block'},{label:'WAF 关闭',value:'off'},{label:'地域受限',value:'region'},{label:'服务停用',value:'disabled'}]
const counts=computed(()=>({detect:rows.value.filter(r=>r.enabled&&effective(r)==='detect').length,block:rows.value.filter(r=>r.enabled&&effective(r)==='block').length,region:rows.value.filter(r=>r.enabled&&r.security?.china_only).length}))
const profileName=(r:ProxyRule)=>{const id=r.security?.waf_profile_id||profiles.value?.config.default_id;return (profiles.value?.config.profiles.find(p=>p.id===id)?.name||id||'默认防护')+(!r.security?.waf_profile_id?' · 继承':'')}
const allVisible=computed(()=>visibleRows.value.length>0&&visibleRows.value.every(r=>selected.value.includes(r.id)))
const someVisible=computed(()=>visibleRows.value.some(r=>selected.value.includes(r.id))&&!allVisible.value)
function toggleVisible(checked:boolean){const ids=new Set(visibleRows.value.map(r=>r.id));selected.value=checked?[...new Set([...selected.value,...ids])]:selected.value.filter(id=>!ids.has(id))}
async function load(){
 if(loading.value||saving.value)return
 loading.value=true;error.value=''
 try{rows.value=asList(await api.listProxies());selected.value=selected.value.filter(id=>rows.value.some(rule=>rule.id===id));try{profiles.value=await api.getWAFProfiles()}catch{profiles.value=null}}catch(e){error.value=e instanceof Error?e.message:'读取服务策略失败'}finally{loading.value=false}
}
function toggle(id:number,checked:boolean){
 if(checked){if(!selected.value.includes(id))selected.value=[...selected.value,id]}
 else selected.value=selected.value.filter(value=>value!==id)
}
function applyBatch(){
 if(saving.value||loading.value||!selected.value.length)return
 const ids=[...selected.value],mode=batchMode.value
 dialog.warning({title:'确认批量更新防护模式',content:'将同时更新 '+ids.length+' 个服务的 WAF 模式为「'+(modeOptions.find(item=>item.value===mode)?.label||mode)+'」。其他安全策略不变。',positiveText:'确认更新',negativeText:'取消',onPositiveClick:async()=>{
  if(saving.value)return false
  saving.value=true
  try{
   const changed=await api.updateWAFModes(ids,mode)
   const byId=new Map(changed.map(rule=>[rule.id,rule]))
   rows.value=rows.value.map(rule=>byId.get(rule.id)||rule)
   selected.value=[];message.success('防护策略已更新');return true
  }catch(e){message.error(e instanceof Error?e.message:'批量更新失败');return false}
  finally{saving.value=false}
 }})
}
onMounted(()=>void load())
</script>
<template>
 <div class="security-services">
  <div class="service-head"><span v-if="!rulesOnly">已启用且配置 WAF 的服务：{{protectedCount}} / {{rows.length}}（不代表运行健康）</span><span v-else>服务级规则例外与上传路径</span><n-button size="small" :loading="loading" @click="load">刷新</n-button></div>
  <div v-if="!rulesOnly" class="service-stats"><div><small>仅检测</small><strong>{{counts.detect}}</strong></div><div><small>检测并拦截</small><strong>{{counts.block}}</strong></div><div><small>地域受限</small><strong>{{counts.region}}</strong></div></div>
  <div class="service-filters"><n-input v-model:value="query" placeholder="搜索服务、域名、端口" clearable/><n-select v-if="!rulesOnly" v-model:value="filter" :options="filterOptions"/></div>
  <div v-if="!rulesOnly" class="service-head batch-actions"><n-checkbox :checked="allVisible" :indeterminate="someVisible" :disabled="loading||saving||!visibleRows.length" @update:checked="toggleVisible">全选当前结果（{{selected.length}} 已选）</n-checkbox><n-select v-model:value="batchMode" :options="modeOptions" :disabled="saving" style="width:160px"/><n-button type="primary" :loading="saving" :disabled="loading||!selected.length||selected.length>100" @click="applyBatch">批量应用</n-button></div>
  <n-alert v-if="error" type="error">{{error}}</n-alert>
  <n-spin :show="loading">
   <p v-if="!visibleRows.length&&!loading&&!error">{{rows.length?'没有匹配的服务':'暂无反向代理服务。'}}</p>
   <div v-for="rule in visibleRows" :key="rule.id" class="service-row">
    <n-checkbox v-if="!rulesOnly" :checked="selected.includes(rule.id)" :disabled="saving" :aria-label="'选择 '+(rule.name||rule.domain)" @update:checked="checked=>toggle(rule.id,checked)"/>
    <div class="service-name"><strong>{{rule.name||rule.domain}}</strong><small>{{rule.domain}}:{{rule.listen_port}} · {{rule.enabled?'已启用':'已停用'}}</small></div>
    <div v-if="!rulesOnly" class="service-info"><n-tag size="small" :type="effective(rule)==='block'?'success':effective(rule)==='detect'?'warning':'default'">{{modes[effective(rule)]||'未知'}} · {{inherited(rule)?'继承全局':'独立配置'}}</n-tag><small>规则组：{{profileName(rule)}}</small><div class="service-tags"><n-tag v-if="rule.security?.china_only" size="small" type="warning" :bordered="false">仅大陆 · 独立拦截</n-tag><n-tag v-if="rule.security?.rate_limit?.enabled" size="small" :bordered="false">限流</n-tag><n-tag v-if="rule.security?.conn_limit?.enabled" size="small" :bordered="false">并发限制</n-tag></div></div>
    <div v-else class="service-info"><small>规则例外 {{rule.security?.waf_exceptions?.length||0}} 条 · 上传路径 {{rule.security?.waf_large_body_paths?.length||0}} 条</small><small v-for="e in rule.security?.waf_exceptions||[]" :key="e.path+' '+e.rule_id">{{e.path}} · {{e.rule_id}}</small><small v-for="path in rule.security?.waf_large_body_paths||[]" :key="path">上传：{{path}}</small></div>
    <router-link :to="{name:'proxies',query:{edit:String(rule.id),section:'waf'}}">编辑 WAF</router-link><router-link v-if="!rulesOnly" :to="{name:'proxies',query:{edit:String(rule.id),section:'ip'}}">访问控制</router-link>
   </div>
  </n-spin>
 </div>
</template>
<style scoped>
.security-services{display:grid;gap:12px;min-width:0}.service-head,.service-row{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}.service-row{padding:12px 0;border-bottom:1px solid var(--fonu-border)}.service-name,.service-info{display:grid;gap:5px;min-width:0;overflow-wrap:anywhere}.service-info{flex:1;min-width:180px}.service-name small,.service-info small,.service-head{font-size:12px;color:var(--fonu-text-secondary)}.service-row a{color:var(--fonu-primary);text-decoration:none;white-space:nowrap}
.service-stats{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px}.service-stats>div{display:grid;gap:5px;padding:10px 12px;border:1px solid var(--fonu-border);border-radius:var(--fonu-radius)}.service-stats small{color:var(--fonu-text-secondary);font-size:12px}.service-stats strong{font-size:21px}.service-filters{display:grid;grid-template-columns:minmax(0,1fr) minmax(115px,155px);gap:8px}.service-tags{display:flex;gap:4px;flex-wrap:wrap}.service-info{min-width:140px}.batch-actions{padding:8px;border-radius:var(--fonu-radius);background:var(--fonu-bg-muted)}.service-name{flex:1;min-width:120px}
</style>
