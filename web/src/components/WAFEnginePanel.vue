<script setup lang="ts">
import {computed,ref,onMounted,onUnmounted} from 'vue'
import {NAlert,NButton,NTag,NSpin} from 'naive-ui'
import {api,type NativeGatewayStatus,type NativeGatewayTest} from '../api/client'
const status=ref<NativeGatewayStatus|null>(null),result=ref<NativeGatewayTest|null>(null)
const loading=ref(false),testing=ref(false),error=ref(''),testError=ref('')
let disposed=false
const metrics=computed(()=>status.value?.live?.metrics)
const rows=computed(()=>[
 {label:'Coraza',value:status.value?.coraza_version||'—'},
 {label:'OWASP CRS',value:status.value?.crs_version||'—'},
 {label:'运行中的引擎配置',value:status.value?.live?.waf_engines??'—'},
 {label:'WAF 检测请求（本进程）',value:metrics.value?.waf_requests??'—'},
 {label:'WAF 平均检测耗时',value:metrics.value?.waf_requests? (metrics.value.waf_micros/metrics.value.waf_requests/1000).toFixed(2)+' ms':'—'},
 {label:'部分检测 / 拒绝',value:(status.value?.live_partial??'—')+' / '+(status.value?.live_partial_blocked??'—')},
 {label:'检测容量拒绝',value:metrics.value?.waf_overload??'—'},
 {label:'当前 WAF / 响应事务',value:(metrics.value?.waf_transactions_active??'—')+' / '+(metrics.value?.waf_response_active??'—')},
 {label:'当前等待请求',value:metrics.value?.waf_waiting??'—'},
 {label:'累计排队 / 排队成功',value:(metrics.value?.waf_queued??'—')+' / '+(metrics.value?.waf_queue_admitted??'—')},
 {label:'队列已满 / 等待超时',value:(metrics.value?.waf_queue_full??'—')+' / '+(metrics.value?.waf_queue_timeout??'—')},
 {label:'排队取消',value:metrics.value?.waf_queue_canceled??'—'},
 {label:'平均排队时间（含未准入）',value:metrics.value?.waf_queued&&metrics.value?.waf_queue_micros!==undefined?(metrics.value.waf_queue_micros/metrics.value.waf_queued/1000).toFixed(2)+' ms':'—'},
 {label:'容量拒绝：服务 / 引擎 / 全局',value:(metrics.value?.waf_capacity_service??'—')+' / '+(metrics.value?.waf_capacity_engine??'—')+' / '+(metrics.value?.waf_capacity_global??'—')},
 {label:'容量拒绝：响应 / 内存',value:(metrics.value?.waf_capacity_response??'—')+' / '+(metrics.value?.waf_capacity_memory??'—')},
 {label:'检测执行异常',value:metrics.value?.waf_inspection_errors??'—'},
 {label:'上游 5xx 响应',value:metrics.value?.upstream_5xx??'—'},
 {label:'IP 白名单命中',value:metrics.value?.whitelist_requests??'—'},
 {label:'白名单检测 / 跳过',value:(metrics.value?.waf_whitelist_detect??'—')+' / '+(metrics.value?.waf_whitelist_skip??'—')},
])
// Keep the essential health indicators visible; retain every diagnostic
// metric in the default-collapsed section, rather than stretching the overview.
const primaryIndices=[3,4,6,9]
const primaryRows=computed(()=>primaryIndices.map(i=>rows.value[i]))
const detailRows=computed(()=>rows.value.filter((_,i)=>!primaryIndices.includes(i)&&i!==0&&i!==1))
async function refresh(){if(loading.value)return;loading.value=true;error.value='';try{const data=await api.nativeGatewayStatus();if(!disposed)status.value=data}catch(e){if(!disposed){status.value=null;error.value=e instanceof Error?e.message:'读取防护引擎状态失败'}}finally{if(!disposed)loading.value=false}}
async function selfTest(){if(testing.value)return;testing.value=true;result.value=null;testError.value='';try{const data=await api.nativeGatewaySelfTest();if(!disposed)result.value=data}catch(e){if(!disposed)testError.value=e instanceof Error?e.message:'引擎自检失败'}finally{if(!disposed)testing.value=false}}
onMounted(()=>void refresh())
onUnmounted(()=>{disposed=true})
</script>
<template>
 <div class="waf-engine-panel" data-testid="waf-engine-panel">
  <div class="engine-head"><n-tag size="small" :type="status?.live?.state==='running'?'success':status?.live?.state==='error'?'error':'default'">{{status?.live?.state==='running'?'网关运行中':status?.live?.state==='error'?'监听异常':status?.live?.state==='stopped'?'网关未运行':'状态未确认'}}</n-tag><n-button size="small" :loading="loading" @click="refresh">刷新状态</n-button></div>
  <n-alert v-if="error" type="error" :bordered="false">{{error}}</n-alert>
  <n-spin :show="loading">
   <div class="engine-versions"><span>Coraza <strong>{{status?.coraza_version||'—'}}</strong></span><span>CRS <strong>{{status?.crs_version||'—'}}</strong></span></div>
   <div class="engine-primary" data-testid="waf-engine-primary"><div v-for="row in primaryRows" :key="row.label"><span>{{row.label}}</span><strong>{{row.value}}</strong></div></div>
   <details class="engine-self-test" data-testid="waf-engine-details">
    <summary>详细运行指标</summary>
    <div class="engine-metrics"><div v-for="row in detailRows" :key="row.label"><span>{{row.label}}</span><strong>{{row.value}}</strong></div></div>
    <p class="engine-hint">运行指标为本进程累计值（当前事务及等待请求为瞬时值）；容量拒绝不等于攻击命中。引擎配置数不代表防护服务数。</p>
   </details>
  </n-spin>
  <p class="engine-hint">本进程累计统计 · 排队成功不等于攻击拦截。</p>
  <details class="engine-self-test"><summary>引擎自检</summary><p class="engine-hint">在内存中验证正常请求、仅检测及拦截，不访问实际服务、不打开监听、不写入攻击日志；不代表生产规则或上游可用。</p><n-button size="small" type="primary" secondary :loading="testing" @click="selfTest">运行自检</n-button>
   <n-alert v-if="testError" type="error" :bordered="false">{{testError}}</n-alert>
   <n-alert v-if="result" :type="result.passed?'success':'error'" :bordered="false" :title="result.passed?'自检通过':'自检未通过'"><div>正常请求 {{result.normal_status}} · 仅检测 {{result.detect_status}} · 拦截 {{result.block_status}}</div><div>检测命中：{{result.detect_rule_ids?.join('、')||'—'}}</div><div>拦截命中：{{result.rule_ids?.join('、')||'—'}}</div></n-alert>
  </details>
 </div>
</template>
<style scoped>
.waf-engine-panel{display:grid;gap:10px;min-width:0}.engine-head,.engine-metrics>div{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap}.engine-metrics>div{padding:9px 0;border-bottom:1px solid var(--fonu-border);font-size:12px}.engine-metrics span,.engine-hint{color:var(--fonu-text-secondary);font-size:12px;line-height:1.6}.engine-metrics strong{font-variant-numeric:tabular-nums;overflow-wrap:anywhere}.engine-hint{margin:0}.engine-versions{display:flex;flex-wrap:wrap;gap:6px 14px;font-size:12px;color:var(--fonu-text-secondary);margin-bottom:10px}.engine-versions strong{color:var(--fonu-text);font-variant-numeric:tabular-nums}.engine-primary{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;margin-bottom:10px}.engine-primary>div{display:grid;gap:3px;padding:9px 10px;border-radius:6px;background:var(--fonu-bg-muted);min-width:0}.engine-primary span{font-size:12px;line-height:1.4;color:var(--fonu-text-secondary);overflow-wrap:anywhere}.engine-primary strong{font-size:18px;line-height:1.3;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}.engine-self-test{border-top:1px solid var(--fonu-border);padding-top:10px}.engine-self-test summary{cursor:pointer;font-weight:600}.engine-self-test>*:not(summary){margin-top:10px}
</style>
