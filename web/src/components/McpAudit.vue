<template>
  <section class="audit">
    <div class="filters">
      <n-select v-model:value="client" :options="clients" clearable filterable placeholder="全部客户端" aria-label="客户端"/>
      <n-select v-model:value="tool" :options="tools" :render-label="renderOption" :render-tag="renderSelected" :filter="matches" :virtual-scroll="false" clearable filterable placeholder="全部工具" aria-label="工具"/>
      <n-select v-model:value="service" :options="serviceOptions" :render-label="renderOption" :render-tag="renderSelected" :filter="matches" :virtual-scroll="false" clearable filterable placeholder="全部服务" aria-label="服务"/>
      <n-select v-model:value="kind" :options="options(kinds)" clearable placeholder="操作类型" aria-label="操作类型"/>
      <n-select v-model:value="outcome" :options="options(results)" clearable placeholder="调用结果" aria-label="调用结果"/>
      <n-select v-model:value="hours" :options="periods" aria-label="时间范围"/>
    </div>
    <div class="line">
      <small>保留最近 50,000 次工具调用，时间按本机显示。待审批表示提交时的状态。</small>
      <n-button @click="reset">重置</n-button>
      <n-button type="primary" :loading="busy" @click="load()">查询</n-button>
    </div>
    <p v-if="error" role="alert">{{error}}</p>
    <p v-else-if="!busy&&!rows.length">没有符合条件的调用记录</p>
    <article v-for="c in rows" :key="c.ID">
      <div>{{c.Name}}<small>{{c.IP||'来源未知'}}</small></div>
      <div><span :title="c.Tool">{{toolNames[c.Tool] || c.Tool}}</span><small>{{kinds[c.Kind]}} · {{c.Service ? serviceNames.get(c.Service) || '服务 #'+c.Service : '未指定服务'}}</small></div>
      <div>{{new Date(c.At*1000).toLocaleString()}}<small>{{c.Ms}} ms</small></div>
      <n-tag size="small" :type="c.Outcome==='success'?'success':c.Outcome==='pending'?'warning':'error'">{{results[c.Outcome]}}</n-tag>
    </article>
    <FonuPagination v-if="report?.Total" :page="page" :page-size="size" :total="report.Total" :disabled="busy"
      :page-sizes="[10,20,25,50,100]" @update:page="load($event)" @update:page-size="load(1,$event)" />
  </section>
</template>
<script setup lang="ts">
import {computed,h,onMounted,ref} from 'vue'
import {NButton,NSelect,NTag} from 'naive-ui'
import FonuPagination from './FonuPagination.vue'
import {api} from '../api/client'
type Report=Awaited<ReturnType<typeof api.mcpAudit>>
const props=defineProps<{services:{value:number;label:string;name:string;address:string}[]}>()
const emit=defineEmits<{report:[Report]}>()
const kinds:Record<string,string>={read:'只读',write:'写入申请或发布'}
const results:Record<string,string>={success:'成功',error:'失败或拒绝',pending:'待审批'}
const options=(r:Record<string,string>)=>Object.entries(r).map(([value,label])=>({value,label}))
const toolNames:Record<string,string>={
  get_system_status:'查看系统运行状态',
  list_services:'列出反向代理服务',
  list_certificates:'查看证书和到期时间',
  query_access_logs:'查询访问日志',
  query_waf_logs:'查询 WAF 防护日志',
  get_waf_summary:'查看近 24 小时防护统计',
  get_waf_event:'查看单条 WAF 事件',
  get_request_trace:'追踪单次请求',
  get_waf_review_groups:'按规则分组排查误拦截',
  simulate_waf_change:'用历史日志模拟规则影响',
  get_service_waf:'查看服务防护配置',
  preview_service_waf:'预览防护配置差异',
  apply_service_waf:'提交或发布防护变更',
  rollback_service_waf:'预览恢复旧配置',
  list_waf_changes:'查看防护变更历史',
  get_waf_change:'查看单次变更详情',
  unknown:'未知工具'
}
const tools=options(toolNames).map(item=>({...item,detail:item.value}))
const serviceOptions=computed(()=>props.services.map(s=>({
  value:s.value,label:s.name+' · #'+s.value,detail:s.address
})))
const serviceNames=computed(()=>new Map(serviceOptions.value.map(s=>[s.value,s.label])))
type Choice={label?:unknown;detail?:unknown}
function matches(pattern:string,option:Choice){
  return [option.label,option.detail].some(v=>String(v).toLowerCase().includes(pattern.trim().toLowerCase()))
}
function renderSelected({option}:{option:Choice}){
  return String(option.label)
}
function renderOption(option:Choice){
  return h('div',{style:{minWidth:0,whiteSpace:'normal',overflowWrap:'anywhere',padding:'6px 0',lineHeight:'1.5'}},[
    String(option.label),
    h('div',{style:{fontSize:'12px',opacity:0.75}},String(option.detail))
  ])
}
const periods=[{value:0,label:'全部留存时间'},...[1,24,168,720].map(value=>({value,label:'近 '+(value>24?value/24+' 天':value+' 小时')}))]
const report=ref<Report>()
const clients=computed(()=>Object.entries(report.value?.Clients||{}).map(([value,u])=>({value,label:u.Name+' · '+value.slice(-6)})))
const client=ref<string|null>(null),tool=ref<string|null>(null),kind=ref<string|null>(null),outcome=ref<string|null>(null)
const service=ref<number|null>(null),hours=ref(0)
const rows=computed(()=>report.value?.Calls||[])
const busy=ref(false),error=ref('')
const page=ref(1),size=ref(25)
let applied=''
function reset(){
 client.value=tool.value=kind.value=outcome.value=null
 service.value=null
 hours.value=0
 void load()
}
async function load(next=0,perPage=size.value){
 if(busy.value)return
 busy.value=true
 error.value=''
 try{
   const params=new URLSearchParams(next?applied:'')
   if(!next){
     for(const [key,v] of Object.entries({client,tool,kind,outcome,service}))if(v.value)params.set(key,String(v.value))
     if(hours.value)params.set('from',String(Math.floor(Date.now()/1000)-hours.value*3600))
   }
   const query=params.toString()
   params.set('offset',String(((next||1)-1)*perPage))
   params.set('limit',String(perPage))
   const data=await api.mcpAudit(params.toString())
   applied=query
   if(!next && data.Calls.length){params.delete('offset');params.delete('limit');params.set('before',String(data.Calls[0].ID+1));applied=params.toString()}
   page.value=next||1
   size.value=perPage
   report.value=data

   emit('report',data)
 }catch(e){error.value=e instanceof Error?e.message:'查询失败'}
 finally{busy.value=false}
}
onMounted(()=>load())
</script>
<style scoped>
.audit{display:grid;gap:12px;grid-template-columns:minmax(0,1fr);container-type:inline-size}
.filters{display:grid;gap:8px;grid-template-columns:repeat(auto-fit,minmax(min(100%,170px),1fr))}
.line{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
small,p{display:block;color:var(--fonu-text-secondary)}
.line small{margin-right:auto}
article{display:grid;grid-template-columns:1fr 1.4fr 1fr 90px;align-items:center;gap:10px;overflow-wrap:anywhere;padding:12px 0;border-top:1px solid var(--fonu-border)}
.n-tag{justify-self:end}
[role=alert]{color:var(--fonu-error)}
@container(max-width:720px){article{grid-template-columns:1fr auto}article div:nth-child(2),article div:nth-child(3){grid-column:1/-1}.n-tag{grid-row:1;grid-column:2}.filters{grid-template-columns:repeat(2,minmax(0,1fr))}}
</style>
