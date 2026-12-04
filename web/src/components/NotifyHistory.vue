<script setup lang="ts">
import {computed,onMounted,onUnmounted,ref,watch} from 'vue'
import {NButton,NTag,NPagination} from 'naive-ui'
import FonuCard from './FonuCard.vue'
import NotifyChannelIcon from './NotifyChannelIcon.vue'
import {getNotifyChannel} from '../constants/notifyChannels'
import {api} from '../api/client'
const rows=ref<Awaited<ReturnType<typeof api.getNotifyHistory>>>([])
const busy=ref(false),error=ref('')
const filter=ref('all'),page=ref(1),pageSize=ref(10)
const filterOptions=[{label:'全部状态',value:'all'},{label:'通道已接收',value:'sent'},{label:'发送失败',value:'failed'},{label:'未发送',value:'skipped'}]
const filtered=computed(()=>rows.value.filter(r=>filter.value==='all'||r.state===filter.value))
const pageCount=computed(()=>Math.max(1,Math.ceil(filtered.value.length/pageSize.value)))
const visible=computed(()=>filtered.value.slice((page.value-1)*pageSize.value,page.value*pageSize.value))
watch(filter,()=>{page.value=1})
watch(pageSize,()=>{page.value=1})
watch(pageCount,n=>{page.value=Math.min(page.value,n)})
let controller:AbortController|undefined
let timer:ReturnType<typeof setTimeout>|undefined
let active=true
const labels:Record<string,string>={public_ip_change:'网络 · 公网 IP 变化',waf_block:'WAF · 请求拒绝',waf_ban:'WAF · 自动封禁',ddns_ip_change:'DDNS · DNS 记录同步',ddns_failure:'DDNS · 更新失败',cert_expiry:'证书 · 到期提醒',cert_renew_success:'证书 · 续签成功',cert_renew_failure:'证书 · 续签失败',ip_frequent_access:'访问 · 单 IP 高频访问',suspected_scan:'访问 · 日志扫描特征',suspected_cc:'安全 · 疑似 CC / 高频访问',login_failure:'安全 · 登录异常',maintenance_failure:'系统 · 自动维护失败',gateway_publication_failure:'系统 · 原生网关发布失败',test:'系统 · 测试通知'}

async function refresh(){
 if(!active||busy.value)return
 clearTimeout(timer);busy.value=true
 const ctl=new AbortController();controller=ctl
 try{const next=await api.getNotifyHistory(ctl.signal);if(active&&!ctl.signal.aborted){rows.value=Array.isArray(next)?next:[];error.value=''}}
 catch{if(active&&!ctl.signal.aborted)error.value='无法读取最新通知历史，请稍后刷新。'}
 finally{busy.value=false;if(active)timer=setTimeout(refresh,15000)}
}
onMounted(refresh)
onUnmounted(()=>{active=false;controller?.abort();clearTimeout(timer)})
</script>
<template>
  <FonuCard title="推送记录" subtitle="第三方通道发送结果与手动测试记录，不代表站内消息已读">
    <template #header><n-button size="small" :loading="busy" @click="refresh">刷新</n-button></template>
    <div class="history-tools"><small>已保留 {{rows.length}} 条记录</small><div class="history-filters" role="group" aria-label="筛选通知状态"><n-button v-for="option in filterOptions" :key="option.value" size="tiny" :type="filter===option.value?'primary':'default'" :secondary="filter===option.value" :aria-pressed="filter===option.value" @click="filter=option.value">{{option.label}}</n-button></div></div>
    <p v-if="error" class="history-muted">{{error}}</p>
    <p v-else-if="!rows.length && !busy" class="history-muted">暂无发送记录。启用并保存通知事件后，或手动发送测试通知后，记录将在此显示。升级前仅存在内存中的记录不会自动恢复，可尝试在系统日志中查找。</p>
    <p v-else-if="!filtered.length && !busy" class="history-muted">没有符合当前状态的记录。</p>
    <div v-if="visible.length" class="history-table-wrap"><table class="history-table"><thead><tr><th>通知事件</th><th>推送渠道</th><th>结果</th><th>时间</th></tr></thead><tbody>
    <tr v-for="(row,i) in visible" :key="row.at+'-'+i" class="history-row">
      <td><strong>{{labels[row.event]||row.event}}</strong><small>{{row.detail}}</small></td>
      <td><span class="history-channel"><NotifyChannelIcon :channel="row.channel" :size="18"/>{{getNotifyChannel(row.channel).label}}</span></td>
      <td><n-tag size="small" :type="row.state==='sent'?'success':row.state==='failed'?'error':'default'">{{row.state==='sent'?'通道已接收':row.state==='failed'?'发送失败':'未发送'}}</n-tag></td>
      <td class="history-time">{{new Date(row.at).toLocaleString()}}</td>
    </tr></tbody></table></div>
    <div v-if="filtered.length" class="history-pagination">
      <small>显示 {{(page-1)*pageSize+1}}–{{Math.min(page*pageSize,filtered.length)}} 条，共 {{filtered.length}} 条</small>
      <n-pagination v-if="filtered.length>10" v-model:page="page" v-model:page-size="pageSize" :item-count="filtered.length" :page-sizes="[10,20,50]" :page-slot="5" :show-size-picker="true" size="small" data-testid="notify-history-pagination"/>
    </div>
    <p class="history-muted">数据库保留最近 1,000 条发送结果，不保存消息正文或通道密钥。通道确认接收不代表终端用户已读。</p>
  </FonuCard>
</template>
<style scoped>
.history-tools,.history-pagination{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap}.history-tools small{font-size:12px;color:var(--fonu-text-secondary)}.history-filters{display:flex;gap:4px;flex-wrap:wrap}.history-pagination{justify-content:space-between;padding:12px 0 4px;gap:10px}.history-pagination small{font-size:12px;color:var(--fonu-text-secondary)}.history-pagination :deep(.n-pagination){flex-wrap:wrap;max-width:100%}.history-table-wrap{overflow-x:auto;max-width:100%}.history-table{border-collapse:collapse;width:100%;min-width:560px;text-align:left;font-size:12px}.history-table th,.history-table td{padding:10px 8px;border-bottom:1px solid var(--fonu-border);vertical-align:middle}.history-table th{color:var(--fonu-text-secondary);font-weight:500;background:var(--fonu-bg-muted)}.history-table td:first-child{width:45%;overflow-wrap:anywhere}.history-table td small{display:block;color:var(--fonu-text-secondary);margin-top:4px}.history-time{white-space:nowrap;color:var(--fonu-text-secondary)}.history-muted{font-size:12px;color:var(--fonu-text-secondary);line-height:1.6}
.history-channel{display:inline-flex;align-items:center;gap:6px;white-space:nowrap}
</style>
