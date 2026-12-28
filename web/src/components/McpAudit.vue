<template>
  <section class="audit">
    <div class="filters">
      <n-select v-model:value="client" :options="clients" clearable filterable placeholder="全部客户端" aria-label="客户端"/>
      <n-select v-model:value="tool" :options="tools" clearable filterable placeholder="全部工具" aria-label="工具"/>
      <n-select v-model:value="service" :options="services" clearable filterable placeholder="全部服务" aria-label="服务"/>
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
      <div><code>{{c.Tool}}</code><small>{{kinds[c.Kind]}} · {{c.Service?'服务 #'+c.Service:'未指定服务'}}</small></div>
      <div>{{new Date(c.At*1000).toLocaleString()}}<small>{{c.Ms}} ms</small></div>
      <n-tag size="small" :type="c.Outcome==='success'?'success':c.Outcome==='pending'?'warning':'error'">{{results[c.Outcome]}}</n-tag>
    </article>
    <div v-if="more || cursors.length>1" class="line">
      <small>第 {{cursors.length}} 页</small>
      <n-button :disabled="busy||cursors.length===1" @click="load(-1)">上一页</n-button>
      <n-button :disabled="busy||!more" @click="load(1)">下一页</n-button>
    </div>
  </section>
</template>
<script setup lang="ts">
import {computed,onMounted,ref} from 'vue'
import {NButton,NSelect,NTag} from 'naive-ui'
import {api} from '../api/client'
type Report=Awaited<ReturnType<typeof api.mcpAudit>>
defineProps<{services:{value:number;label:string}[]}>()
const emit=defineEmits<{report:[Report]}>()
const kinds:Record<string,string>={read:'只读',write:'写入申请或发布'}
const results:Record<string,string>={success:'成功',error:'失败或拒绝',pending:'待审批'}
const options=(r:Record<string,string>)=>Object.entries(r).map(([value,label])=>({value,label}))
const tools='get_system_status list_services list_certificates query_access_logs query_waf_logs get_waf_summary get_waf_event get_request_trace get_waf_review_groups simulate_waf_change get_service_waf preview_service_waf apply_service_waf rollback_service_waf list_waf_changes get_waf_change unknown'.split(' ').map(value=>({value,label:value}))
const periods=[{value:0,label:'全部留存时间'},...[1,24,168,720].map(value=>({value,label:'近 '+(value>24?value/24+' 天':value+' 小时')}))]
const report=ref<Report>()
const clients=computed(()=>Object.entries(report.value?.Clients||{}).map(([value,u])=>({value,label:u.Name+' · '+value.slice(-6)})))
const client=ref<string|null>(null),tool=ref<string|null>(null),kind=ref<string|null>(null),outcome=ref<string|null>(null)
const service=ref<number|null>(null),hours=ref(0)
const rows=computed(()=>report.value?.Calls||[])
const busy=ref(false),more=ref(false),error=ref('')
const cursors=ref([0])
let applied=''
function reset(){
 client.value=tool.value=kind.value=outcome.value=null
 service.value=null
 hours.value=0
 void load()
}
async function load(direction=0){
 if(busy.value)return
 busy.value=true
 error.value=''
 try{
   const stack=direction===0?[0]:direction<0?cursors.value.slice(0,-1):[...cursors.value,rows.value[rows.value.length-1].ID]
   const params=new URLSearchParams(direction?applied:'')
   if(!direction){
     for(const [key,v] of Object.entries({client,tool,kind,outcome,service}))if(v.value)params.set(key,String(v.value))
     if(hours.value)params.set('from',String(Math.floor(Date.now()/1000)-hours.value*3600))
   }
   const query=params.toString()
   if(stack.length>1)params.set('before',String(stack[stack.length-1]))
   const data=await api.mcpAudit(params.toString())
   applied=query
   cursors.value=stack
   report.value=data
   more.value=data.More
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
