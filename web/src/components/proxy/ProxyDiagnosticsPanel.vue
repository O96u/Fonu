<template>
  <section class="diagnostics-panel">
    <div class="diag-section">
      <div class="diag-heading"><div><h3>连接检测</h3><small>{{rule.upstream}}</small></div><n-button type="primary" size="small" :loading="running" :disabled="loading" @click="run">立即检测</n-button></div>
      <div class="diag-auto"><div><strong>自动检测</strong><small>每 60 秒一次，仅当前面板有效。</small></div><n-switch :value="auto" :disabled="loading" @update:value="setAuto"/></div>
      <n-alert v-if="error" type="error" :bordered="false">{{error}}</n-alert>
      <div v-if="running" role="status" class="diag-empty">正在并行检测上游和本机入口…</div>
      <div v-if="latest" class="diag-latest">
        <div class="diag-heading"><n-tag :type="kind(latest.state)" :bordered="false">{{label(latest.state)}}</n-tag><small>{{formatTime(latest.checked_at)}}</small></div>
        <strong>{{latest.http_status?'HTTP '+latest.http_status+' · ':''}}{{duration(latest)}}</strong>
        <p>{{latest.detail}}</p>
        <div v-if="latest.metrics?.failure_stage" class="diag-advice"><strong>失败阶段：</strong>{{stageLabel(latest.metrics.failure_stage)}}</div>
        <n-alert v-if="latest.metrics?.tls_verification==='skipped_by_rule'" type="warning" :bordered="false">此规则已配置跳过上游 TLS 证书验证。本次沿用该策略，HTTP 成功不代表证书可信。</n-alert>
        <div class="diag-summary">
          <div><small>上游连接</small><strong :class="kind(latest.state)==='error'?'diag-bad':kind(latest.state)==='warning'?'diag-warn':'diag-good'">{{label(latest.state)}}</strong></div>
          <div><small>本机入口</small><strong>{{frontSummary}}</strong></div>
          <div><small>公网访问</small><strong>未检测</strong></div>
        </div>
        <details class="diag-details"><summary>查看连接耗时与协议详情</summary><div class="diag-metrics"><div v-for="metric in metrics" :key="metric.label"><small>{{metric.label}}</small><strong>{{metric.value}}</strong></div></div><small>阶段耗时均来自同一次 HEAD 请求；未执行的阶段显示 —。</small></details>
      </div>
      <div v-else-if="!running" class="diag-empty">{{loading?'正在读取诊断记录…':'尚未检测当前目标地址'}}</div>
      <details class="diag-details"><summary>检测方式与范围</summary><p>仅向已保存上游发送 HEAD 请求，不携带认证信息、不跟随重定向；使用规则当前的 TLS 验证策略。上游和本机入口并行探测，各最多 5 秒。本机入口只检测 DNS、回环 TCP 与 HTTPS 信任链，不发送前端 HTTP 请求，也不代表公网可达。不会修改规则或影响启停。</p></details>
    </div>
    <div class="diag-section">
      <div class="diag-heading"><div><h3>前端入口诊断</h3><small>本机 DNS 与监听检查，不代表公网端口可达。</small></div><n-tag v-if="fronts.length" size="small" :bordered="false">{{fronts.length}} / {{latest?.metrics?.frontend_total ?? fronts.length}} 个绑定</n-tag></div>
      <template v-if="fronts.length">
        <div v-if="(latest?.metrics?.frontend_total ?? 0)>fronts.length" class="diag-advice">单次最多检测前 4 个绑定，其余未检测。</div>
        <div v-for="front in fronts" :key="front.host+':'+front.port" class="diag-binding">
          <div class="diag-heading"><strong>{{front.host}}:{{front.port}}</strong><n-tag size="small" :type="front.dns_error||front.warnings.length||front.listeners.some(x=>x.state!=='ok')?'warning':'success'" :bordered="false">{{front.dns_error||front.warnings.length||front.listeners.some(x=>x.state!=='ok')?'需要关注':'本机检查通过'}}</n-tag></div>
          <div class="diag-metrics"><div><small>DNS IPv4（A）</small><strong>{{front.ipv4.join('、')||'无'}}</strong></div><div><small>DNS IPv6（AAAA）</small><strong>{{front.ipv6.join('、')||'无'}}</strong></div></div>
          <n-alert v-if="front.dns_error" type="warning" :bordered="false">{{front.dns_error}}</n-alert>
          <n-alert v-for="warning in front.warnings" :key="warning" type="warning" :bordered="false">{{warning}}</n-alert>
          <div v-for="item in front.listeners" :key="item.family" class="diag-record"><div><strong>{{item.family}} 本机监听</strong><n-tag :type="item.state==='ok'?'success':'error'" :bordered="false">{{item.state==='ok'?'正常':item.state==='tls_error'?'TLS 异常':'连接失败'}}</n-tag><small v-if="item.tcp_us!==undefined">TCP {{ms(undefined,item.tcp_us)}}</small></div><p>{{item.detail}}</p><small v-if="item.tls_version">{{item.tls_version}} · TLS {{ms(undefined,item.tls_us)}}<template v-if="item.certificate_expires"> · 证书到期 {{formatTime(item.certificate_expires)}}</template></small></div>
        </div>
      </template>
      <div v-else class="diag-empty">{{latest?.metrics?.frontend_state==='disabled'?'规则已停用，仅检测上游。':latest?.metrics?.frontend_state==='unavailable'?'本次未能检查本机入口，请确认网关已启动。':'点击立即检测，已启用的规则将检查本机入口。'}}</div>
      <p>若本机检查通过但外网无法访问，请核对 DNS 指向、路由器端口映射、防火墙、运营商端口限制或 FRP 入口。使用外部网络访问实际域名才能确认公网连通性。</p>
    </div>
    <div class="diag-section"><div class="diag-heading"><h3>原生网关配置状态</h3><n-button size="small" quaternary :loading="publicationLoading" @click="loadPublication">刷新</n-button></div><n-alert v-if="publicationError" type="warning">{{publicationError}}</n-alert><template v-if="publication"><n-tag :type="publication.state==='running'?'success':publication.state==='error'?'error':'default'">{{publication.state==='running'?'运行中':publication.state==='error'?'异常':'未运行'}}</n-tag><small>配置版本 {{publication.revision}} · {{publication.listeners}} 个监听</small></template><small>全局发布状态不是单条规则的可用性证明。</small></div>
    <div class="diag-section"><details class="diag-details"><summary>最近检测记录（{{history.length}} / 5）</summary><div v-for="row in history" :key="row.id" class="diag-record"><div><n-tag size="small" :type="kind(row.state)" :bordered="false">{{label(row.state)}}</n-tag><strong>{{row.http_status?'HTTP '+row.http_status+' · ':''}}{{duration(row)}}</strong><small>{{formatTime(row.checked_at)}}</small></div><small>{{row.upstream}}{{row.upstream!==rule.upstream?'（旧目标）':''}}</small><p>{{row.detail}}</p></div><div v-if="!history.length&&!loading" class="diag-empty">暂无检测记录</div></details></div>
  </section>
</template>
<script setup lang="ts">
import {computed,onMounted,onUnmounted,ref,watch} from 'vue'
import {NAlert,NButton,NSwitch,NTag} from 'naive-ui'
import {api,type NativeLiveStatus} from '../../api/client'
import type {ProxyDiagnostic,ProxyRule} from '../../api/types'
const props=defineProps<{rule:ProxyRule}>()
const history=ref<ProxyDiagnostic[]>([]),loading=ref(false),running=ref(false),error=ref(''),auto=ref(false)
const latest=computed(()=>history.value.find(r=>r.upstream===props.rule.upstream&&(!r.metrics?.rule_updated_at||Date.parse(r.metrics.rule_updated_at)===Date.parse(props.rule.updated_at))))
const fronts=computed(()=>latest.value?.metrics?.frontend_bindings?.length?latest.value.metrics.frontend_bindings:latest.value?.metrics?.frontend?[latest.value.metrics.frontend]:[])
const frontSummary=computed(()=>fronts.value.length?(fronts.value.some(x=>x.dns_error||x.warnings.length||x.listeners.some(l=>l.state!=='ok'))?'需要关注':'本机检查通过'):latest.value?.metrics?.frontend_state==='disabled'?'规则停用':'未检测')
function ms(n?:number,us?:number){if(us!==undefined)return us<1000?(us<1?'< 0.001 ms':(us/1000).toFixed(3)+' ms'):(us/1000).toFixed(2)+' ms';return n===undefined?'—':n===0?'< 1 ms':n+' ms'}
function duration(row:ProxyDiagnostic){return ms(row.duration_ms,row.metrics?.duration_us)}
function stageLabel(s:string){return ({configuration:'上游配置',dns:'DNS 解析',tcp:'TCP 连接',tls:'TLS 握手',http:'HTTP 响应'} as Record<string,string>)[s]||s}
const metrics=computed(()=>{
 const m=latest.value?.metrics
 return [{label:'实际连接地址',value:m?.remote_address||'—'},{label:'HTTP 协议',value:m?.protocol||'—'},{label:'DNS 解析',value:ms(m?.dns_ms,m?.dns_us)},{label:'TCP 建连',value:ms(m?.tcp_ms,m?.tcp_us)},{label:'TLS 握手',value:ms(m?.tls_ms,m?.tls_us)},{label:'首字节 TTFB（总耗时）',value:ms(m?.ttfb_ms,m?.ttfb_us)},{label:'TLS 版本',value:m?.tls_version||'—'},{label:'上游证书到期',value:m?.certificate_expires?formatTime(m.certificate_expires):'—'}]
})
const publication=ref<NativeLiveStatus|null>(null),publicationLoading=ref(false),publicationError=ref('')
let controller:AbortController|undefined, generation=0, timer:ReturnType<typeof setTimeout>|undefined,alive=true
function label(s:string){return ({reachable:'HTTP 可达',http_error:'上游 5xx',http_restricted:'需要认证或拒绝访问',http_client_error:'上游 4xx',head_unsupported:'不支持 HEAD',tls_error:'证书校验失败',dns_error:'DNS 失败',timeout:'超时',invalid:'无效目标',failed:'连接失败'} as Record<string,string>)[s]||s}
function kind(s:string):'success'|'warning'|'error'{return s==='reachable'?'success':['http_error','tls_error','http_restricted','http_client_error','head_unsupported'].includes(s)?'warning':'error'}
function formatTime(s:string){const d=new Date(s);return Number.isNaN(d.getTime())?s:d.toLocaleString()}
function stopTimer(){if(timer!==undefined)clearTimeout(timer);timer=undefined}
function schedule(){stopTimer();if(auto.value&&alive&&!document.hidden)timer=setTimeout(()=>void run(),60000)}
async function load(){controller?.abort();const c=new AbortController();controller=c;const g=++generation;loading.value=true;error.value='';try{const rows=await api.getProxyDiagnostics(props.rule.id,c.signal);if(g===generation)history.value=Array.isArray(rows)?rows:[]}catch(e){if(g===generation&&!c.signal.aborted)error.value=e instanceof Error?e.message:'读取失败'}finally{if(g===generation)loading.value=false}}
async function run(){if(!alive||loading.value||running.value||document.hidden)return;stopTimer();const c=new AbortController();controller=c;const g=++generation;running.value=true;error.value='';try{const row=await api.runProxyDiagnostic(props.rule.id,c.signal);if(g===generation)history.value=[row,...history.value.filter(x=>x.id!==row.id)].slice(0,5)}catch(e){if(g===generation&&!c.signal.aborted)error.value=e instanceof Error?e.message:'诊断失败'}finally{if(g===generation){running.value=false;schedule()}}}
function setAuto(v:boolean){auto.value=v;if(v)schedule();else stopTimer()}
function visibility(){if(document.hidden)stopTimer();else schedule()}
async function loadPublication(){if(publicationLoading.value)return;publicationLoading.value=true;publicationError.value='';try{const row=(await api.nativeGatewayStatus()).live??null;if(alive)publication.value=row}catch(e){if(alive)publicationError.value=e instanceof Error?e.message:'读取发布状态失败'}finally{publicationLoading.value=false}}
watch(()=>[props.rule.id,props.rule.upstream,props.rule.updated_at],()=>{setAuto(false);running.value=false;void load()})
onMounted(()=>{void load();void loadPublication();document.addEventListener('visibilitychange',visibility)})
onUnmounted(()=>{alive=false;++generation;controller?.abort();stopTimer();document.removeEventListener('visibilitychange',visibility)})
</script>
<style scoped>
.diagnostics-panel{display:grid;gap:12px;padding:14px;min-width:0}.diag-section{display:grid;gap:12px;padding:14px;border:1px solid var(--fonu-border);border-radius:10px;background:var(--fonu-surface);min-width:0}.diag-heading,.diag-auto,.diag-record>div{display:flex;align-items:center;gap:8px;justify-content:space-between;flex-wrap:wrap}.diag-heading>div,.diag-auto>div{flex:1;min-width:0}.diag-heading h3{font-size:15px;margin:0}.diag-section small{display:block;font-size:12px;color:var(--fonu-text-secondary);overflow-wrap:anywhere}.diag-auto{background:var(--fonu-bg-muted);border-radius:8px;padding:10px}.diag-auto strong{font-size:13px}.diag-auto :deep(.n-switch){flex-shrink:0}.diag-latest,.diag-record{display:grid;gap:6px;min-width:0}.diag-latest{padding:12px;border:1px solid var(--fonu-border);border-radius:8px}.diag-latest>strong{font-size:22px;font-variant-numeric:tabular-nums}.diag-record{border-top:1px solid var(--fonu-border);padding-top:10px}.diag-record strong{font-size:12px}.diag-section p{margin:0;font-size:12px;color:var(--fonu-text-secondary);overflow-wrap:anywhere}.diag-empty{font-size:13px;color:var(--fonu-text-muted);padding:12px 0}
.diag-metrics{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.diag-metrics>div{padding:9px;border-radius:6px;background:var(--fonu-bg-muted);min-width:0}.diag-metrics strong{display:block;font-size:12px;overflow-wrap:anywhere;margin-top:3px;font-variant-numeric:tabular-nums}
.diag-summary{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:6px;margin:6px 0}.diag-summary>div{min-width:0;padding:10px;background:var(--fonu-bg-muted);border-radius:7px}.diag-summary strong{font-size:13px;display:block;margin-top:5px;overflow-wrap:anywhere}.diag-good{color:var(--fonu-success)}.diag-warn{color:var(--fonu-warning)}.diag-bad{color:var(--fonu-error)}.diag-details{min-width:0}.diag-details summary{font-size:13px;cursor:pointer;color:var(--fonu-text-secondary);font-weight:500}.diag-details[open] summary{margin-bottom:10px}.diag-details>small{margin-top:8px}.diag-binding{display:grid;gap:8px;min-width:0;padding:10px;border:1px solid var(--fonu-border);border-radius:8px}.diag-binding strong{overflow-wrap:anywhere}.diag-advice{font-size:12px;color:var(--fonu-text-secondary)}.diag-latest .diag-heading>small{margin-left:auto}.diag-latest .diag-heading :deep(.n-tag){flex:0 0 auto}
@media(max-width:480px){.diagnostics-panel{padding:8px}.diag-section{padding:10px}.diag-summary{grid-template-columns:1fr}.diag-summary>div{display:flex;justify-content:space-between;gap:6px;align-items:center}.diag-summary strong{margin:0}}
</style>