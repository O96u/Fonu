<script setup lang="ts">
import {ref,onMounted,computed} from 'vue'
import WAFCharts from './WAFCharts.vue'
import {NButton,NAlert,NSpin} from 'naive-ui'
import {api,asList,type WAFSummary} from '../api/client'
const summary=ref<WAFSummary|null>(null),loading=ref(false),error=ref(''),coverage=ref<string>('—'),banCount=ref<number|null>(null)
const names:Record<string,string>={sql_injection:'SQL 注入',xss:'XSS',path_traversal:'路径穿越',rce:'命令注入',protocol:'协议异常',scanner:'扫描',other:'其他'}
const categories=computed(()=> (summary.value?.categories||[]).map(c=>({label:names[c.category]||c.category,count:c.count})))
async function refresh(){
 if(loading.value)return
 loading.value=true;error.value=''
 try{summary.value=await api.getWAFSummary();const [rules,settings,bans]=await Promise.allSettled([api.listProxies(),api.getSettings(),api.getWAFBans()]);if(rules.status==='fulfilled'&&settings.status==='fulfilled'){const enabled=asList(rules.value).filter(r=>r.enabled);coverage.value=enabled.filter(r=>{const mode=r.security?.waf_mode;const resolved=!mode||mode==='inherit'?settings.value.waf_default_mode||'off':mode;return resolved==='detect'||resolved==='block'}).length+' / '+enabled.length}else coverage.value='—';banCount.value=bans.status==='fulfilled'&&Array.isArray(bans.value)?bans.value.length:null}catch(e){error.value=e instanceof Error?e.message:'读取 WAF 统计失败'}finally{loading.value=false}
}
onMounted(()=>void refresh())
</script>
<template>
 <div class="waf-summary">
  <div class="waf-summary-head"><span>最近 24 小时 · 按请求去重计数</span><div><n-button text size="small" :loading="loading" @click="refresh">刷新</n-button><router-link :to="{name:'security',query:{tab:'events'}}">查看安全事件 →</router-link></div></div>
  <n-alert v-if="error" type="error" :bordered="false">{{error}}</n-alert>
  <n-spin :show="loading">
   <div v-if="summary" class="waf-metrics">
    <div><small>规则命中</small><strong>{{summary.detect+summary.block}}</strong></div>
    <div><small>仅检测</small><strong>{{summary.detect}}</strong></div>
    <div><small>已拦截</small><strong>{{summary.block}}</strong></div>
    <div><small>配置防护的启用规则</small><strong>{{coverage}}</strong></div><div><small>有效临时封禁</small><strong>{{banCount??'—'}}</strong></div>
   </div>
   <WAFCharts v-if="summary" :trend="summary.trend||[]" :categories="categories"/>
   <p v-if="summary && !summary.categories.length" class="waf-note">暂无实际服务 WAF 事件。仅原生网关执行 WAF；独立测试监听事件不计入服务统计。</p>
   <p v-if="summary?.preview" class="waf-note">独立自检监听事件：{{summary.preview}} 条，不计入生产统计。</p><p v-if="summary?.dropped" class="waf-note">本进程累计丢弃事件 {{summary.dropped}} 条（包含测试），统计可能不完整。</p>
  </n-spin>
 </div>
</template>
<style scoped>
.waf-summary{container-type:inline-size}

.waf-summary{display:grid;gap:12px;min-width:0}.waf-summary-head,.waf-summary-head>div{display:flex;align-items:center;gap:12px;justify-content:space-between;flex-wrap:wrap;font-size:12px;color:var(--fonu-text-secondary)}.waf-summary-head a{color:var(--fonu-primary);text-decoration:none}.waf-metrics{display:grid;grid-template-columns:repeat(auto-fit,minmax(108px,1fr));gap:8px}.waf-metrics>div{padding:10px;background:var(--fonu-bg-muted);border-radius:8px;display:grid;gap:5px}.waf-metrics small,.waf-note{font-size:12px;color:var(--fonu-text-secondary)}.waf-metrics strong{font-size:24px;font-variant-numeric:tabular-nums}.waf-metrics>div:nth-child(3) strong{color:var(--fonu-error)}.waf-note{margin:10px 0 0}

</style>
