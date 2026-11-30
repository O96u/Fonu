<script setup lang="ts">
import {ref,onMounted} from 'vue'
import {NButton,NAlert,NSpin} from 'naive-ui'
import {api,type WAFSummary} from '../api/client'
const summary=ref<WAFSummary|null>(null),loading=ref(false),error=ref('')
const names:Record<string,string>={sql_injection:'SQL 注入',xss:'XSS',path_traversal:'路径穿越',rce:'命令注入',protocol:'协议异常',scanner:'扫描',other:'其他'}
async function refresh(){
 if(loading.value)return
 loading.value=true;error.value=''
 try{summary.value=await api.getWAFSummary()}catch(e){error.value=e instanceof Error?e.message:'读取 WAF 统计失败'}finally{loading.value=false}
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
    <div><small>独立自检监听事件</small><strong>{{summary.preview}}</strong></div>
   </div>
   <div v-if="summary?.categories.length" class="waf-categories">
    <div v-for="item in summary.categories" :key="item.category"><span>{{names[item.category]||item.category}}</span><div class="waf-track"><div :style="{width:(item.count/Math.max(1,summary.detect+summary.block)*100)+'%'}"/></div><strong>{{item.count}}</strong></div>
   </div>
   <p v-if="summary && !summary.categories.length" class="waf-note">暂无实际服务 WAF 事件。仅原生网关执行 WAF；独立测试监听事件不计入服务统计。</p>
   <p v-if="summary?.dropped" class="waf-note">本进程累计丢弃事件 {{summary.dropped}} 条（包含测试），统计可能不完整。</p>
  </n-spin>
 </div>
</template>
<style scoped>
.waf-summary{display:grid;gap:12px;min-width:0}.waf-summary-head,.waf-summary-head>div{display:flex;align-items:center;gap:12px;justify-content:space-between;flex-wrap:wrap;font-size:12px;color:var(--fonu-text-secondary)}.waf-summary-head a{color:var(--fonu-primary);text-decoration:none}.waf-metrics{display:grid;grid-template-columns:repeat(auto-fit,minmax(100px,1fr));gap:8px}.waf-metrics>div{padding:10px;border:1px solid var(--fonu-border);border-radius:8px;display:grid;gap:6px}.waf-metrics small,.waf-note{font-size:12px;color:var(--fonu-text-secondary)}.waf-metrics strong{font-size:24px;font-variant-numeric:tabular-nums}.waf-metrics>div:nth-child(3) strong{color:var(--fonu-error)}.waf-categories{display:grid;gap:8px;margin-top:12px}.waf-categories>div{display:grid;grid-template-columns:90px minmax(0,1fr) 48px;gap:8px;align-items:center;font-size:12px}.waf-categories strong{text-align:right}.waf-track{height:6px;border-radius:4px;background:var(--fonu-bg);overflow:hidden}.waf-track>div{height:100%;background:var(--fonu-brand)}.waf-note{margin:10px 0 0}
</style>
