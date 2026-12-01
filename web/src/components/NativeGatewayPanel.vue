<script setup lang="ts">
import {ref,onMounted} from 'vue'
import {NAlert,NButton,NTag,NSpin} from 'naive-ui'
import {api,type NativeGatewayStatus,type NativeGatewayTest,type NativeCompatibility} from '../api/client'
const props=defineProps<{securityOnly?:boolean}>()
const status=ref<NativeGatewayStatus|null>(null)
const result=ref<NativeGatewayTest|null>(null)
const compatibility=ref<NativeCompatibility|null>(null)
const scanning=ref(false)
async function scan(){if(scanning.value)return;scanning.value=true;error.value='';try{compatibility.value=await api.nativeGatewayCompatibility()}catch(e){compatibility.value=null;error.value=e instanceof Error?e.message:'迁移检查失败'}finally{scanning.value=false}}
const busy=ref(false),loading=ref(false),error=ref('')
async function refresh(){
 if(loading.value)return
 loading.value=true;error.value=''
 try{status.value=await api.nativeGatewayStatus()}catch(e){error.value=e instanceof Error?e.message:'读取网关状态失败'}finally{loading.value=false}
}
async function selfTest(){
 if(busy.value)return
 busy.value=true;result.value=null;error.value=''
 try{result.value=await api.nativeGatewaySelfTest()}catch(e){error.value=e instanceof Error?e.message:'引擎自检失败'}finally{busy.value=false}
}
onMounted(()=>void refresh())
</script>
<template>
 <div class="native-panel">
  <n-alert v-if="!loading&&status?.live?.state!=='running'&&!error" :type="status?.live?.state==='stopped'?'warning':'info'" :bordered="false">{{status?.live?.state==='stopped'?'Go 原生网关未运行，请检查反代配置与监听状态。':'当前状态尚未确认，请刷新并检查服务。'}}</n-alert>
  <div class="native-head"><n-tag size="small" :type="status?.live?.state==='running'?'success':status?.live?.state==='stopped'?'warning':'default'">{{status?.live?.state==='running'?'网关运行中':status?.live?.state==='stopped'?'网关未运行':'状态未确认'}}</n-tag><n-button size="small" :loading="loading" @click="refresh">刷新状态</n-button></div>
  <n-spin :show="loading">
   <div v-if="status" class="native-grid" :class="{'native-grid--compact':props.securityOnly}">
    <div v-if="!props.securityOnly"><small>生产反代</small><strong>Go Native</strong></div>
    <template v-if="!props.securityOnly && status.production_engine==='go'"><div><small>原生监听</small><strong>{{status.live?.listeners??0}} 个</strong></div><div><small>TCP 连接数</small><strong>{{status.live?.connections??0}}</strong></div><div><small>部分检测 / 拒绝</small><strong>{{status.live_partial??0}} / {{status.live_partial_blocked??0}}</strong></div><div><small>配置版本</small><strong>{{status.live?.revision??0}}</strong></div><div><small>访问日志写入 / 失败</small><strong>{{status.access_completed??0}} / {{status.access_failed??0}}</strong></div></template>
    <template v-if="!props.securityOnly && status.live?.metrics">
     <div><small>请求 / 进行中</small><strong>{{status.live.metrics.requests}} / {{status.live.metrics.active}}</strong></div>
     <div><small>网关拒绝 / 限流</small><strong>{{status.live.metrics.forbidden}} / {{status.live.metrics.rate_limited}}</strong></div>
     <div><small>502 / 503 / 504</small><strong>{{status.live.metrics.bad_gateway}} / {{status.live.metrics.unavailable}} / {{status.live.metrics.gateway_timeout}}</strong></div>
     <div><small>上游返回 5xx</small><strong>{{status.live.metrics.upstream_5xx}}</strong></div>
     <div><small>IP 白名单命中（本进程）</small><strong>{{status.live.metrics.whitelist_requests??'—'}}</strong></div><div><small>WAF 白名单检测 / 跳过</small><strong>{{status.live.metrics.waf_whitelist_detect??'—'}} / {{status.live.metrics.waf_whitelist_skip??'—'}}</strong></div>
     <div><small>WAF 检查 / 容量拒绝</small><strong>{{status.live.metrics.waf_requests}} / {{status.live.metrics.waf_overload}}</strong></div>
     <div><small>WAF 平均检测耗时</small><strong>{{status.live.metrics.waf_requests?(status.live.metrics.waf_micros/status.live.metrics.waf_requests/1000).toFixed(2):'0'}} ms</strong></div>
     <div><small>WAF 引擎组 / 退役连接</small><strong>{{status.live.waf_engines??0}} / {{status.live.retired_connections??0}}</strong></div>
    </template>
    <div v-if="!props.securityOnly"><small>测试监听</small><n-tag size="small" :type="status.state==='running'?'success':status.state==='error'?'error':'default'">{{status.state==='running'?'运行中':status.state==='error'?'启动失败':'未启用'}}</n-tag></div>
    <div><small>Coraza</small><strong>{{status.coraza_version}}</strong></div>
    <div><small>OWASP CRS</small><strong>{{status.crs_version}}</strong></div>
    <div v-if="!props.securityOnly&&status.state==='running'"><small>测试防护模式</small><strong>{{status.mode==='block'?'检测并拦截':status.mode==='detect'?'仅检测':'关闭'}}</strong></div>
    <div v-if="!props.securityOnly&&status.state==='running'"><small>内置自检请求体上限</small><strong>{{status.body_limit/1024}} KiB</strong></div><div v-if="props.securityOnly"><small>运行中的引擎配置</small><strong>{{status.live?.waf_engines??'—'}} 组</strong></div><template v-if="props.securityOnly&&status.live?.metrics"><div><small>WAF 平均检测耗时</small><strong>{{status.live.metrics.waf_requests?(status.live.metrics.waf_micros/status.live.metrics.waf_requests/1000).toFixed(2)+' ms':'—'}}</strong></div><div><small>IP 白名单命中（本进程）</small><strong>{{status.live.metrics.whitelist_requests??'—'}}</strong></div><div><small>WAF 白名单检测 / 跳过</small><strong>{{status.live.metrics.waf_whitelist_detect??'—'}} / {{status.live.metrics.waf_whitelist_skip??'—'}}</strong></div><div><small>检测容量拒绝（本进程）</small><strong>{{status.live.metrics.waf_overload}}</strong></div></template>
    <template v-if="!props.securityOnly && status.state==='running'">
     <div><small>规则命中</small><strong>{{status.matches}}</strong></div>
     <div><small>拦截 / 超限</small><strong>{{status.blocks}} / {{status.partial}}</strong></div>
    </template>
   </div>
  </n-spin>
  <p v-if="!props.securityOnly && status?.address" class="native-hint">测试地址：{{status.address}}（仅回环地址）</p>
  <p v-if="status?.error" class="native-hint">{{status.error}}</p>
  <template v-if="!props.securityOnly">
  <div class="native-head"><div><strong>反代配置兼容性检查</strong><p class="native-hint">只读取已保存的规则、证书及 IP 策略，不切换监听或修改配置。</p></div><n-button size="small" :loading="scanning" @click="scan">检查兼容性</n-button></div>
  <template v-if="compatibility">
   <n-alert :type="compatibility.ready?'success':'warning'" :bordered="false">{{compatibility.compatible}} / {{compatibility.rules}} 个服务通过当前阶段检查 · {{compatibility.listeners}} 个监听 · {{compatibility.routes}} 个路由。检查不绑定监听，也不修改生产配置。</n-alert>
   <p class="native-hint">候选 WAF：关闭 {{compatibility.waf_off??0}} · 仅检测 {{compatibility.waf_detect??0}} · 拦截 {{compatibility.waf_block??0}}（已保存配置的候选检查）</p>
   <p v-if="compatibility.low_ports.length" class="native-hint">配置涉及低端口：{{compatibility.low_ports.join(', ')}}。实际监听需系统授权且端口空闲；普通 FPK 建议使用高位端口。</p>
   <div v-for="(issue,i) in compatibility.issues" :key="i" class="native-issue"><strong>{{issue.service|| (issue.rule_id?'规则 #'+issue.rule_id:'全局配置')}}</strong><span>{{issue.message}}</span></div>
  </template>
  <div class="native-head"><div><strong>引擎自检</strong><p class="native-hint">使用内置测试请求，不访问真实服务、不写入攻击日志。</p></div><n-button type="primary" secondary :loading="busy" @click="selfTest">运行自检</n-button></div>
  <n-alert v-if="result" :type="result.passed?'success':'error'" :bordered="false" :title="result.passed?'自检通过':'自检未通过'">
   正常请求 {{result.normal_status}} · 仅检测 {{result.detect_status}} · 拦截 {{result.block_status}}
   <p>仅检测命中：{{result.detect_rule_ids?.join(', ')||'—'}}</p><p>拦截命中：{{result.rule_ids?.join(', ')||'—'}}</p>
  </n-alert>
  </template>
  <n-alert v-if="error" type="error" :bordered="false">{{error}}</n-alert>
 </div>
</template>
<style scoped>
.native-issue{display:flex;gap:8px;justify-content:space-between;flex-wrap:wrap;font-size:12px;padding:8px;border:1px solid var(--fonu-border);border-radius:6px}.native-panel{display:grid;gap:12px;min-width:0}.native-head{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap}.native-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,210px),1fr));gap:0 16px}.native-grid>div{display:flex;align-items:center;justify-content:space-between;gap:10px;padding:10px 0;border-bottom:1px solid var(--fonu-border);min-width:0}.native-grid>div strong{white-space:nowrap;font-variant-numeric:tabular-nums}.native-grid small,.native-hint{color:var(--fonu-text-secondary);font-size:12px;line-height:1.6;margin:0}
.native-grid--compact{grid-template-columns:1fr;gap:0}.native-grid--compact>div{display:flex;align-items:center;justify-content:space-between;padding:10px 0;border:0;border-bottom:1px solid var(--fonu-border);border-radius:0}.native-grid--compact>div:last-child{border-bottom:0}
</style>
