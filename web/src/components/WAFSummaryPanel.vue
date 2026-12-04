<script setup lang="ts">
import {computed,onMounted,onUnmounted,onActivated,onDeactivated,ref} from 'vue'
import {NAlert,NButton,NIcon,NSpin} from 'naive-ui'
import {ShieldCheckmarkOutline,EyeOutline,ShieldOutline,LockClosedOutline,GitNetworkOutline} from '@vicons/ionicons5'
import {api,asList,type WAFSummary} from '../api/client'
import FonuCard from './FonuCard.vue'
import FieldHelp from './FieldHelp.vue'
import WAFCharts from './WAFCharts.vue'
import {formatLogTime} from '../utils/format'

type Mode='off'|'detect'|'block'
type Coverage={off:number;detect:number;block:number;total:number;global:Mode}
const summary=ref<WAFSummary|null>(null),loading=ref(false)
const eventError=ref(''),coverageError=ref(''),banError=ref('')
const coverage=ref<Coverage|null>(null),banCount=ref<number|null>(null),timeZone=ref('Asia/Shanghai')
import {wafCategory} from '../utils/wafDisplay'
const categories=computed(()=>(summary.value?.categories||[]).filter(c=>c.count>0).map(c=>({label:wafCategory(c.category),count:c.count})).sort((a,b)=>b.count-a.count))
const covered=computed(()=>coverage.value?coverage.value.detect+coverage.value.block:0)
const coveragePercent=computed(()=>coverage.value?.total?Math.round(covered.value/coverage.value.total*100):0)
const modeNames:Record<Mode,string>={off:'关闭',detect:'仅检测',block:'检测并拦截'}
const modes:Mode[]=['block','detect','off']
const metrics=computed(()=>[
 {key:'matches',label:'WAF 事件命中',value:summary.value?summary.value.detect+summary.value.block:null,icon:ShieldOutline,tone:'neutral',hint:'最近 24 小时 · 事件日志，不含白名单'},
 {key:'detect',label:'仅检测',value:summary.value?.detect??null,icon:EyeOutline,tone:'warning',hint:'未因 WAF 拦截的命中请求'},
 {key:'block',label:'已拦截',value:summary.value?.block??null,icon:ShieldCheckmarkOutline,tone:'danger',hint:'WAF 实际拒绝的命中请求'},
 {key:'whitelist',label:'白名单放行',value:summary.value?.whitelist??null,icon:ShieldCheckmarkOutline,tone:'neutral',hint:'最近 24 小时 · WAF 命中后未拦截，不含完全跳过'},
 {key:'coverage',label:'配置防护的服务',value:coverage.value?covered.value+' / '+coverage.value.total:null,icon:GitNetworkOutline,tone:'brand',hint:'仅统计已启用的反代服务'},
 {key:'bans',label:'有效临时封禁',value:banCount.value,icon:LockClosedOutline,tone:'neutral',hint:'当前有效 · 非历史累计'}
])
function display(value:number|string|null){return typeof value==='number'?value.toLocaleString('zh-CN'):value??'—'}
function modeOf(value:unknown):Mode{return value==='block'||value==='detect'?value:'off'}
async function refresh(){
 if(loading.value)return
 loading.value=true;eventError.value='';coverageError.value='';banError.value=''
 try{
  const [events,rules,settings,bans]=await Promise.allSettled([api.getWAFSummary(),api.listProxies(),api.getSettings(),api.getWAFBans()])
  if(events.status==='fulfilled'){summary.value=events.value}else{summary.value=null;eventError.value=events.reason instanceof Error?events.reason.message:'读取 WAF 统计失败'}
  if(settings.status==='fulfilled')timeZone.value=settings.value.timezone||'Asia/Shanghai'
  if(rules.status==='fulfilled'&&settings.status==='fulfilled'){
   const global=modeOf(settings.value.waf_default_mode)
   const enabled=asList(rules.value).filter(r=>r.enabled)
   const next:Coverage={off:0,detect:0,block:0,total:enabled.length,global}
   for(const rule of enabled){const mode=rule.security?.waf_mode;next[!mode||mode==='inherit'?global:modeOf(mode)]++}
   coverage.value=next
  }else{coverage.value=null;coverageError.value='服务防护配置暂不可用'}
  if(bans.status==='fulfilled'&&Array.isArray(bans.value))banCount.value=bans.value.length
  else{banCount.value=null;banError.value='临时封禁状态暂不可用'}
 }finally{loading.value=false}
}
function periodTime(value?:string){try{return formatLogTime(value,{timeZone:timeZone.value})}catch{return formatLogTime(value,{timeZone:'UTC'})+' UTC'}}
let timer:ReturnType<typeof setInterval>|undefined
function refreshVisible(){if(!document.hidden)void refresh()}
function activate(){
 if(timer)return
 refreshVisible()
 timer=setInterval(refreshVisible,30000)
 document.addEventListener('visibilitychange',refreshVisible)
}
function deactivate(){
 if(timer)clearInterval(timer)
 timer=undefined
 document.removeEventListener('visibilitychange',refreshVisible)
}
onMounted(activate)
onActivated(activate)
onDeactivated(deactivate)
onUnmounted(deactivate)
</script>
<template>
 <div class="waf-summary" data-testid="waf-overview">
  <FonuCard title="防护总览" subtitle="安全事件与当前服务防护配置">
   <template #header><n-button size="small" :loading="loading" @click="refresh">刷新统计</n-button></template>
   <n-alert v-if="eventError" type="error" :bordered="false">{{eventError}}</n-alert>
   <div class="waf-metrics" data-testid="waf-overview-metrics" :aria-busy="loading">
    <div v-for="metric in metrics" :key="metric.key" class="waf-metric" :data-tone="metric.tone" :data-testid="'waf-metric-'+metric.key">
     <div class="metric-label"><n-icon :component="metric.icon"/><span>{{metric.label}}</span></div>
     <strong>{{display(metric.value)}}</strong>
     <small>{{metric.hint}}</small>
    </div>
   </div>
   <div v-if="summary" class="waf-observation" data-testid="waf-observation"><div class="observation-head"><strong>请求检测统计</strong><small>最近 24 小时 <FieldHelp title="统计口径" description="来自访问日志，命中率包含白名单检测；评分阈值为入站，预计拒绝包含已启用的响应检测。清空 WAF 事件不清空访问统计。"/></small></div>
    <div><small>已检测请求</small><strong>{{display(summary.inspected??null)}}</strong></div>
    <div><small>命中率</small><strong>{{summary.inspected?((summary.inspected_hits??0)/summary.inspected*100).toFixed(2)+'%':'—'}}</strong></div>
    <div><small>达到评分阈值</small><strong>{{display(summary.threshold_hits??null)}}</strong></div>
    <div><small>满足拒绝条件</small><strong>{{display(summary.would_block_hits??null)}}</strong></div>
    <div><small>已采集评分</small><strong>{{display(summary.score_known??null)}}</strong></div>
    <p>基于访问日志，与上方 WAF 事件日志独立统计；拒绝条件不含白名单。</p>
   </div>
   <div v-if="summary?.preview||summary?.dropped||banError" class="waf-summary-notes">
    <p v-if="summary?.preview">独立测试监听事件 {{summary.preview}} 条，不计入生产统计。</p>
    <p v-if="summary?.dropped" class="waf-warning">本进程累计丢弃事件 {{summary.dropped}} 条（含测试），统计可能不完整。</p>
    <p v-if="banError">{{banError}}</p>
   </div>
  </FonuCard>
  <FonuCard title="安全事件分析" subtitle="最近 24 小时 · 每 4 小时分段 · 按请求去重">
   <template #header><router-link class="waf-link" :to="{name:'logs',query:{tab:'waf'}}">查看 WAF 日志 →</router-link></template>
   <n-spin :show="loading">
    <div v-if="summary" class="analysis-content">
     <p class="period">{{periodTime(summary.from)}} — {{periodTime(summary.to)}}</p>
     <WAFCharts :trend="summary.trend||[]" :categories="categories" :time-zone="timeZone"/>
    </div>
    <p v-else class="empty-analysis">{{loading?'正在读取统计…':'暂无法读取事件统计'}}</p>
   </n-spin>
  </FonuCard>
  <div class="waf-bottom" :class="{'waf-bottom--with-engine':$slots.engine}">
   <FonuCard title="服务防护覆盖" subtitle="按实际生效模式统计 · 包含继承全局 · 不含停用服务">
     <template #header><router-link class="waf-link" :to="{name:'security',query:{tab:'services'}}">管理服务策略 →</router-link></template>
     <n-alert v-if="coverageError" type="warning" :bordered="false">{{coverageError}}</n-alert>
     <div v-if="coverage" class="coverage-panel" data-testid="waf-coverage">
      <div class="coverage-top"><div><strong>{{covered}} / {{coverage.total}}</strong><span> 个启用服务配置了 WAF</span></div><span>{{coverage.total?coveragePercent+'%':'—'}}</span></div>
      <div class="coverage-bar" role="img" :aria-label="'检测并拦截 '+coverage.block+'，仅检测 '+coverage.detect+'，关闭 '+coverage.off">
       <span v-for="mode in modes" :key="mode" :class="'mode-'+mode" :style="{width:(coverage.total?coverage[mode]/coverage.total*100:0)+'%'}"/>
      </div>
      <div class="coverage-modes"><div v-for="mode in modes" :key="mode"><span><i :class="'mode-'+mode"/>{{modeNames[mode]}}</span><strong>{{coverage[mode]}}</strong></div></div>
      <div class="coverage-footer"><span>全局默认：<strong>{{modeNames[coverage.global]}}</strong> <FieldHelp title="服务防护覆盖" description="按启用服务的已保存模式统计，继承全局的服务使用当前默认模式。配置防护不等同于运行健康或全部请求都被拦截；运行状态请查看防护引擎。"/></span><router-link class="waf-link" :to="{name:'security',query:{tab:'rules'}}">规则组管理 →</router-link></div>
      <p v-if="!coverage.total" class="coverage-hint">暂无启用的反向代理服务。</p>
     </div>
     <p v-else-if="!coverageError" class="coverage-hint">正在读取服务配置…</p>
   </FonuCard>
   <slot name="engine"/>
  </div>
  <slot name="recent"/>
 </div>
</template>
<style scoped>
.waf-summary{container-type:inline-size;display:grid;grid-template-columns:minmax(0,1fr);gap:12px;min-width:0}
.waf-metrics{display:grid;grid-template-columns:repeat(6,minmax(0,1fr));gap:0}
.waf-metric{display:grid;gap:8px;padding:4px 14px;min-width:0;border-right:1px solid var(--fonu-border)}
.waf-metric:first-child{padding-left:0}.waf-metric:last-child{border-right:0}
.metric-label{display:flex;align-items:center;gap:7px;color:var(--fonu-text-secondary);font-size:13px;min-width:0}
.metric-label .n-icon{display:grid;place-items:center;font-size:17px;flex-shrink:0;color:var(--fonu-brand-text)}
.waf-metric strong{font-size:28px;line-height:1.2;font-variant-numeric:tabular-nums;font-weight:650;overflow-wrap:anywhere}
.waf-metric small,.period,.coverage-hint,.waf-summary-notes{font-size:12px;line-height:1.6;color:var(--fonu-text-secondary)}
.waf-metric[data-tone=warning] .n-icon{color:var(--fonu-warning)}.waf-metric[data-tone=danger] .n-icon,.waf-metric[data-tone=danger] strong,.waf-warning{color:var(--fonu-error)}
.waf-metric[data-tone=brand] strong{color:var(--fonu-brand-text)}
.waf-observation{display:grid;grid-template-columns:repeat(auto-fit,minmax(125px,1fr));gap:10px 16px;border-top:1px solid var(--fonu-border);padding-top:12px;margin-top:12px}.waf-observation>div{display:grid;gap:5px}.waf-observation small,.waf-observation p{font-size:12px;color:var(--fonu-text-secondary)}.waf-observation strong{font-size:18px;font-variant-numeric:tabular-nums}.waf-observation p{grid-column:1/-1;margin:0}
.waf-summary-notes{border-top:1px solid var(--fonu-border);margin-top:12px;padding-top:8px}.waf-summary-notes p{margin:2px 0}
.waf-link{font-size:12px;color:var(--fonu-brand-text);text-decoration:none}
.period{margin:0 0 10px}.empty-analysis{min-height:200px;display:grid;place-items:center;color:var(--fonu-text-secondary);font-size:13px}
.waf-bottom{display:grid;grid-template-columns:minmax(0,1fr);gap:12px;align-items:start}.waf-bottom--with-engine{grid-template-columns:minmax(0,1.7fr) minmax(0,1fr)}
.coverage-panel{display:grid;gap:12px}.coverage-top,.coverage-footer{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;font-size:13px;color:var(--fonu-text-secondary)}
.coverage-top strong{font-size:24px;color:var(--fonu-text);font-variant-numeric:tabular-nums}.coverage-bar{display:flex;height:9px;border-radius:6px;overflow:hidden;background:var(--fonu-bg-muted)}.coverage-bar>span{height:100%;flex-shrink:0}
.mode-block{background:var(--fonu-brand)}.mode-detect{background:#d97706}.mode-off{background:#94a3b8}
.coverage-modes{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px}.coverage-modes>div{display:flex;align-items:center;justify-content:space-between;gap:6px;padding:8px 0;border-bottom:1px solid var(--fonu-border);font-size:12px}.coverage-modes span{display:flex;align-items:center;gap:6px}.coverage-modes i{width:8px;height:8px;border-radius:50%;flex-shrink:0}.coverage-modes strong{font-variant-numeric:tabular-nums}.coverage-hint{margin:0}
@container(max-width:900px){.waf-metrics{grid-template-columns:repeat(3,minmax(0,1fr));gap:12px 0}.waf-metric:nth-child(3){border:0}.waf-metric:nth-child(4){padding-left:0}.waf-bottom--with-engine{grid-template-columns:minmax(0,1fr)}}
@container(max-width:540px){.waf-metrics{grid-template-columns:repeat(2,minmax(0,1fr));gap:14px 0}.waf-metric{padding:4px 10px}.waf-metric:nth-child(odd){padding-left:0;border-right:1px solid var(--fonu-border)}.waf-metric:nth-child(even){padding-left:10px;border:0}.waf-metric:last-child{border:0}.waf-metric strong{font-size:23px}.coverage-modes{grid-template-columns:1fr;gap:0}}
.waf-observation{grid-template-columns:repeat(5,minmax(0,1fr));gap:12px 8px;background:var(--fonu-bg-muted);border:0;border-radius:8px;padding:12px;margin-top:16px}.waf-observation>.observation-head{grid-column:1/-1;display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap}.observation-head strong{font-size:13px}.waf-observation>div:not(.observation-head){grid-template-rows:minmax(30px,auto) auto;align-items:start;gap:3px;padding:0 8px;border-right:1px solid var(--fonu-border)}.waf-observation>div:nth-last-child(2){border:0}.waf-observation>div>strong{line-height:1.3}.waf-observation p{padding-top:4px;line-height:1.5}@container(max-width:600px){.waf-observation{grid-template-columns:repeat(2,minmax(0,1fr))}.waf-observation>div:not(.observation-head){border:0;padding:0 4px;grid-template-rows:auto auto}}
</style>
