<script setup lang="ts">
import {computed,ref,onMounted,onUnmounted} from 'vue'
import {NAlert,NButton,NTag,NSpin} from 'naive-ui'
import {api,type NativeGatewayStatus,type NativeCompatibility} from '../api/client'
const props=defineProps<{enabledCount:number}>()
const status=ref<NativeGatewayStatus|null>(null),report=ref<NativeCompatibility|null>(null)
const loading=ref(false),checking=ref(false),statusError=ref(''),checkError=ref('')
const checkedAt=ref(''),sampledAt=ref('')
let disposed=false
const live=computed(()=>status.value?.live)
const metrics=computed(()=>live.value?.metrics)
const gatewayState=computed(()=>statusError.value?'状态读取失败':live.value?.state==='running'?'网关运行中':live.value?.state==='error'?'监听异常':live.value?.state==='stopped'?'网关未运行':'状态未确认')
const gatewayTone=computed(()=>statusError.value||live.value?.state==='error'?'error':live.value?.state==='running'?'success':live.value?.state==='stopped'?'warning':'default')
const number=(value?:number)=>value==null?'—':value.toLocaleString()
const summary=computed(()=>[
 {label:'已启用服务（配置）',value:number(props.enabledCount)},
 {label:'运行中监听',value:number(live.value?.listeners)},
 {label:'活跃请求',value:number(metrics.value?.active)},
 {label:'累计请求',value:number(metrics.value?.requests)},
 {label:'网关拒绝 / 限流',value:number(metrics.value?.forbidden)+' / '+number(metrics.value?.rate_limited)},
 {label:'上游返回 5xx',value:number(metrics.value?.upstream_5xx)},
])
async function refresh(){
 if(loading.value)return
 loading.value=true;statusError.value=''
 try{const data=await api.nativeGatewayStatus();if(!disposed){status.value=data;sampledAt.value=new Date().toLocaleTimeString()}}
 catch(e){if(!disposed){status.value=null;sampledAt.value='';statusError.value=e instanceof Error?e.message:'读取网关状态失败'}}
 finally{if(!disposed)loading.value=false}
}
async function scan(){
 if(checking.value)return
 checking.value=true;report.value=null;checkError.value='';checkedAt.value=''
 try{const data=await api.nativeGatewayCompatibility();if(!disposed){report.value=data;checkedAt.value=new Date().toLocaleTimeString()}}
 catch(e){if(!disposed)checkError.value=e instanceof Error?e.message:'读取代理配置失败'}
 finally{if(!disposed)checking.value=false}
}
onMounted(()=>void refresh())
onUnmounted(()=>{disposed=true})
</script>
<template>
 <div class="gateway-diagnostics" data-testid="gateway-diagnostics">
  <section class="gateway-section">
   <div class="gateway-head"><div class="gateway-head-main"><strong>运行状态</strong><n-tag size="small" :type="gatewayTone">{{gatewayState}}</n-tag></div><n-button size="small" :loading="loading" @click="refresh">刷新状态</n-button></div>
   <n-alert v-if="statusError" type="error" :bordered="false">{{statusError}}</n-alert>
   <n-alert v-else-if="live?.state==='error'" type="error" :bordered="false">部分监听异常，请检查端口占用、系统权限及系统日志。</n-alert>
   <n-alert v-else-if="live?.state==='stopped'" type="warning" :bordered="false">网关尚未运行，请检查代理配置与监听状态。</n-alert>
   <n-spin :show="loading"><div class="gateway-summary"><div v-for="item in summary" :key="item.label" class="gateway-stat"><small>{{item.label}}</small><strong>{{item.value}}</strong></div></div></n-spin>
   <p class="gateway-hint">监听数量按实际 IPv4 / IPv6 套接字统计；请求及错误指标为本进程累计值，重启后重新统计。<span v-if="sampledAt"> 更新于 {{sampledAt}}</span></p>
  </section>
  <section class="gateway-section">
   <div class="gateway-head"><div><strong>配置检查</strong><p class="gateway-hint">验证已保存且启用的代理规则、证书及访问策略，不修改配置、不绑定端口，也不访问上游服务。</p></div><n-button size="small" type="primary" secondary :loading="checking" @click="scan">{{report?'重新检查':'检查配置'}}</n-button></div>
   <n-alert v-if="checkError" type="error" :bordered="false">{{checkError}}</n-alert>
   <template v-if="report">
    <n-alert :type="report.ready?'success':'warning'" :bordered="false">{{report.compatible}} / {{report.rules}} 个代理服务配置检查{{report.ready?'通过':'未全部通过'}}{{report.ready?'':'，请修复下列问题。'}}</n-alert>
    <div class="gateway-detail-grid"><div><span>计划监听</span><strong>{{number(report.listeners)}}</strong></div><div><span>计划路由</span><strong>{{number(report.routes)}}</strong></div></div>
    <p v-if="report.low_ports?.length" class="gateway-hint">涉及低端口 {{report.low_ports.join('、')}}，实际监听仍需要系统授权且端口空闲。</p>
    <div v-for="(issue,i) in report.issues||[]" :key="i" class="gateway-issue"><strong>{{issue.service||(issue.rule_id?'规则 #'+issue.rule_id:'全局配置')}}</strong><span>{{issue.message}}</span></div>
    <p class="gateway-hint">检查于 {{checkedAt}} · 配置通过不代表公网可访问或上游在线。</p>
   </template>
   <p v-else-if="!checking&&!checkError" class="gateway-hint">尚未检查，点击「检查配置」查看结果。</p>
  </section>
  <details class="gateway-section gateway-advanced" data-testid="gateway-advanced"><summary>高级诊断 <small>连接、错误及内部运行指标</small></summary>
   <div class="gateway-detail-grid">
    <div><span>配置版本</span><strong>{{number(live?.revision)}}</strong></div>
    <div><span>TCP 连接数</span><strong>{{number(live?.connections)}}</strong></div>
    <div><span>待结束的旧连接</span><strong>{{number(live?.retired_connections)}}</strong></div>
    <div><span>已完成请求</span><strong>{{number(metrics?.completed)}}</strong></div>
    <div><span>访问日志写入 / 失败</span><strong>{{number(status?.access_completed)}} / {{number(status?.access_failed)}}</strong></div>
    <div><span>502 / 503 / 504</span><strong>{{number(metrics?.bad_gateway)}} / {{number(metrics?.unavailable)}} / {{number(metrics?.gateway_timeout)}}</strong></div>
   </div>
  </details>
 </div>
</template>
<style scoped>
.gateway-diagnostics{display:grid;gap:12px;min-width:0}.gateway-section{display:grid;gap:12px;border:1px solid var(--fonu-border);border-radius:10px;padding:14px;min-width:0}.gateway-head,.gateway-head-main{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap}.gateway-head-main{justify-content:flex-start}.gateway-summary{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px}.gateway-stat{border:1px solid var(--fonu-border);border-radius:8px;padding:12px;display:grid;gap:8px;min-width:0}.gateway-stat strong{font-size:21px;line-height:1.4;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}.gateway-stat small,.gateway-hint,.gateway-advanced small{font-size:12px;color:var(--fonu-text-secondary);line-height:1.6;margin:0}.gateway-detail-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:0 16px}.gateway-detail-grid>div{display:flex;align-items:center;justify-content:space-between;gap:10px;border-bottom:1px solid var(--fonu-border);padding:10px 0;min-width:0;font-size:13px}.gateway-detail-grid span{color:var(--fonu-text-secondary)}.gateway-detail-grid strong{overflow-wrap:anywhere;text-align:right;font-variant-numeric:tabular-nums}.gateway-issue{display:grid;gap:4px;border:1px solid var(--fonu-border);border-radius:6px;padding:10px;overflow-wrap:anywhere;font-size:13px}.gateway-advanced summary{cursor:pointer;font-weight:600}.gateway-advanced summary small{font-weight:400;margin-left:8px}@media(max-width:600px){.gateway-summary{grid-template-columns:repeat(2,minmax(0,1fr))}.gateway-detail-grid{grid-template-columns:1fr}.gateway-section{padding:10px}.gateway-stat{padding:9px}.gateway-stat strong{font-size:18px}}
</style>
