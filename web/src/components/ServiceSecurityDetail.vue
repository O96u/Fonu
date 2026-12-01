<script setup lang="ts">
import {computed,ref,onMounted} from 'vue'
import {NButton,NAlert,NSpin,NTag} from 'naive-ui'
import {api,type WAFSummary} from '../api/client'
import type {ProxyRule,WAFProfileState,WAFBan} from '../api/types'
import {resolveWAFMode,wafModeLabel} from '../composables/proxy/securityDraft'
import FonuCard from './FonuCard.vue'
const props=defineProps<{rule:ProxyRule;globalMode?:string}>()
const emit=defineEmits<{edit:[]}>()
type Event={id:number;time:string;service_id:number;client_ip:string;action:string;rule_ids:number[];category:string}
const summary=ref<WAFSummary|null>(null),profiles=ref<WAFProfileState|null>(null),bans=ref<WAFBan[]|null>(null),events=ref<Event[]|null>(null),loading=ref(false),error=ref('')
const profile=computed(()=>profiles.value?.config?.profiles?.find(p=>p.id===(props.rule.security?.waf_profile_id||profiles.value?.config?.default_id)))
const mode=computed(()=>props.rule.enabled?wafModeLabel(resolveWAFMode(props.rule.security?.waf_mode,props.globalMode)):'服务停用')
async function load(){
 if(loading.value)return
 loading.value=true;error.value=''
 const id=props.rule.id
 try{
  const results=await Promise.allSettled([api.getWAFSummary(id),api.getWAFProfiles(),api.getWAFBans(),api.getLogHistory({source:'waf',service_id:id,limit:8})])
  const [a,b,c,d]=results
  summary.value=a.status==='fulfilled'&&typeof a.value?.detect==='number'&&typeof a.value.block==='number'?a.value:null
  profiles.value=b.status==='fulfilled'?b.value:null
  bans.value=c.status==='fulfilled'&&Array.isArray(c.value)?c.value.filter(x=>x.service_id===id):null
  events.value=d.status==='fulfilled'&&Array.isArray(d.value.rows)?(d.value.rows as Event[]).filter(x=>x.service_id===id):null
  if(!summary.value||!profiles.value?.config||!bans.value||!events.value||results.some(x=>x.status==='rejected'))error.value='部分安全数据读取失败，请刷新重试；未读取的数据不显示为零。'
 }finally{loading.value=false}
}
onMounted(()=>void load())
</script>
<template>
 <FonuCard title="服务防护" subtitle="当前已保存策略 · 事件按独立规则 ID 查询">
  <template #header><n-button size="small" @click="emit('edit')">编辑 WAF</n-button><n-button size="small" :loading="loading" @click="load">刷新</n-button></template>
  <n-alert v-if="error" type="warning">{{error}}</n-alert>
  <n-spin :show="loading"><div class="service-security">
   <div class="security-metrics"><div><small>24 小时普通命中</small><strong>{{summary?summary.detect+summary.block:'—'}}</strong></div><div><small>24 小时已拦截</small><strong>{{summary?.block??'—'}}</strong></div><div><small>24 小时白名单命中</small><strong>{{summary?.whitelist??'—'}}</strong></div><div><small>有效临时封禁</small><strong>{{bans?.length??'—'}}</strong></div></div>
   <div class="policy-line"><span>防护模式</span><strong>{{mode}} · {{!rule.security?.waf_mode||rule.security.waf_mode==='inherit'?'继承全局':'独立配置'}}</strong></div>
   <div class="policy-line"><span>规则组</span><strong>{{profile?profile.name+' · PL'+profile.paranoia:'未确认'}} · {{rule.security?.waf_profile_id?'独立绑定':'继承默认'}}</strong></div>
   <div class="policy-line"><span>访问控制</span><strong>{{rule.security?.region_policy?.mode==='allow'||rule.security?.region_policy?.mode==='deny'?'独立地域限制':rule.security?.china_only||rule.security?.region_policy?.mode==='china'?'仅大陆访问':rule.security?.region_policy?.mode==='off'?'不继承全局地域':'继承全局地域策略'}}</strong></div>
   <div class="policy-line"><span>规则例外 / 上传路径</span><strong>{{rule.security?.waf_exceptions?.length||0}} / {{rule.security?.waf_large_body_paths?.length||0}}</strong></div>
   <div class="policy-line"><strong>最近 WAF 事件</strong><router-link :to="{name:'security',query:{tab:'events',service_id:String(rule.id)}}">查看全部</router-link></div>
   <p v-if="events&&!events.length">暂无此服务的 WAF 事件。</p>
   <div v-for="e in events||[]" :key="e.id" class="policy-line event-line"><div><strong>{{e.client_ip}}</strong><small>{{new Date(e.time).toLocaleString()}} · {{e.rule_ids.join(', ')}}</small></div><n-tag size="small" :type="e.action==='block'?'error':e.action==='whitelist'?'success':'warning'">{{e.action==='block'?'已拦截':e.action==='whitelist'?'白名单放行':'仅检测'}}</n-tag></div>
  </div></n-spin>
 </FonuCard>
</template>
<style scoped>
.service-security{display:grid;gap:12px;min-width:0}.security-metrics{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.security-metrics>div{border:1px solid var(--fonu-border);border-radius:var(--fonu-radius);padding:10px;display:grid;gap:6px}.security-metrics strong{font-size:22px}.security-metrics small,.event-line small,.policy-line span{font-size:12px;color:var(--fonu-text-secondary)}.policy-line{display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;padding:8px 0;border-bottom:1px solid var(--fonu-border);font-size:13px}.policy-line a{color:var(--fonu-brand-text)}.event-line>div{display:grid;gap:4px;min-width:0;overflow-wrap:anywhere}
</style>
