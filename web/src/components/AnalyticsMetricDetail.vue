<script setup lang="ts">
import { onMounted,onUnmounted,ref } from 'vue'
import { NModal,NButton,NSpin } from 'naive-ui'
import { api } from '../api/client'
import type { AnalyticsMetric,AnalyticsMetricDetail,AwarenessRange } from '../api/types'
import { formatLogTime } from '../utils/format'
import HttpStatusBadge from './HttpStatusBadge.vue'
const props=defineProps<{range:AwarenessRange;metric:AnalyticsMetric;at:string;timezone:string}>()
const emit=defineEmits<{close:[]}>()
const labels={requests:'请求',ips:'独立 IP',blocked:'拦截',scan:'疑似扫描'}
const ranges:Partial<Record<AwarenessRange,string>>={'1h':'最近 1 小时','24h':'最近 24 小时','7d':'最近 7 天'}
const data=ref<AnalyticsMetricDetail|null>(null),loading=ref(false),error=ref(''),offset=ref(0)
let controller:AbortController|undefined
async function load(next=offset.value){
 controller?.abort();const c=new AbortController();controller=c;loading.value=true;error.value=''
 try{const result=await api.getAnalyticsDetail(props.range,props.metric,props.at,next,c.signal);if(!c.signal.aborted){data.value=result;offset.value=next}}
 catch(e){if(!c.signal.aborted)error.value=e instanceof Error?e.message:'读取失败'}
 finally{if(controller===c)loading.value=false}
}
onMounted(()=>void load())
onUnmounted(()=>controller?.abort())
const fmt=(at:string)=>formatLogTime(at,{timeZone:props.timezone})
</script>
<template>
 <n-modal :show="true" preset="card" :title="labels[metric]+'明细'" style="width:min(920px, calc(100vw - 32px));max-height:calc(100dvh - 32px)" :mask-closable="true" @update:show="v=>{if(!v)emit('close')}">
  <div class="detail-heading"><strong>{{ranges[range]}}</strong><span v-if="data">共 {{data.total.toLocaleString()}} {{metric==='ips'?'个 IP':'条记录'}}</span></div>
  <p v-if="data" class="detail-time">{{fmt(data.from)}} — {{fmt(data.to)}}</p>
  <div v-if="error" role="alert" class="detail-error">{{error}} <n-button size="small" @click="load()">重试</n-button></div>
  <n-spin :show="loading">
   <div class="detail-scroll">
    <table v-if="data?.rows.length">
     <thead><tr><th>{{metric==='ips'?'最近访问':'时间'}}</th><th>客户端 IP / 归属地</th><template v-if="metric==='ips'"><th>请求数</th></template><template v-else><th>服务</th><th>路径</th><th>状态</th></template></tr></thead>
     <tbody><tr v-for="(row,i) in data.rows" :key="offset+i"><td>{{fmt(row.at)}}</td><td>{{row.client_ip}}<small>{{row.geo||'—'}}</small></td><td v-if="metric==='ips'">{{row.requests.toLocaleString()}}</td><template v-else><td>{{row.service||'—'}}</td><td class="detail-path" :title="row.path">{{row.path||'/'}}</td><td><HttpStatusBadge :code="row.status"/></td></template></tr></tbody>
    </table>
    <p v-else-if="!loading&&!error" class="detail-time">当前范围暂无记录。</p>
   </div>
  </n-spin>
  <div class="detail-footer"><span>第 {{Math.floor(offset/50)+1}} 页</span><n-button size="small" :disabled="loading||offset===0" @click="load(Math.max(0,offset-50))">上一页</n-button><n-button size="small" :disabled="loading||!data||offset+50>=data.total||offset>=1000000" @click="load(offset+50)">下一页</n-button></div>
 </n-modal>
</template>
<style scoped>
.detail-heading,.detail-footer{display:flex;align-items:center;gap:12px;justify-content:space-between;flex-wrap:wrap}.detail-heading span,.detail-time{font-size:12px;color:var(--fonu-text-secondary)}.detail-time{margin:8px 0 14px}.detail-error{color:var(--fonu-error);margin:8px 0}.detail-scroll{overflow:auto;max-height:min(55dvh,520px);min-height:80px}.detail-scroll table{border-collapse:collapse;width:100%;font-size:12px;text-align:left}.detail-scroll th,.detail-scroll td{padding:10px;border-bottom:1px solid var(--fonu-border);vertical-align:top;white-space:nowrap}.detail-scroll th{position:sticky;top:0;background:var(--fonu-surface);z-index:1;color:var(--fonu-text-secondary)}.detail-scroll small{display:block;color:var(--fonu-text-secondary);margin-top:3px}.detail-path{max-width:240px;overflow:hidden;text-overflow:ellipsis}.detail-footer{justify-content:flex-end;margin-top:12px}.detail-footer span{margin-right:auto;font-size:12px;color:var(--fonu-text-secondary)}
</style>
