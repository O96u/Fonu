<script setup lang="ts">
import {onMounted,onBeforeUnmount,ref} from 'vue'
import {NButton,NAlert,NSpin,NTag} from 'naive-ui'
import {api} from '../api/client'
import FonuCard from './FonuCard.vue'
import {formatLogTime} from '../utils/format'
import {useAppTimezone} from '../composables/useAppTimezone'
type RecentEvent={id:number;time:string;service_id:number;service:string;domain:string;client_ip:string;rule_ids:number[];action:'detect'|'block'|'whitelist'}
const props=withDefaults(defineProps<{limit?:number;compact?:boolean}>(),{limit:10,compact:false})
const rows=ref<RecentEvent[]>([]),loading=ref(false),error=ref('')
const logTimeZone=useAppTimezone()
let controller:AbortController|undefined
async function refresh(){
 if(loading.value)return
 const ctl=new AbortController();controller=ctl;loading.value=true;error.value=''
 try{const result=await api.getLogHistory({source:'waf',offset:0,limit:props.limit},ctl.signal);if(!ctl.signal.aborted)rows.value=(result.rows||[]) as RecentEvent[]}
 catch(e){if(!ctl.signal.aborted)error.value=e instanceof Error?e.message:'读取安全事件失败'}
 finally{if(!ctl.signal.aborted)loading.value=false}
}
onMounted(()=>void refresh())
onBeforeUnmount(()=>controller?.abort())
</script>
<template>
 <FonuCard title="最近安全事件" :subtitle="'最近 '+props.limit+' 条 · 规则命中记录'" data-testid="waf-recent-events">
  <template #header><div class="recent-actions"><n-button text size="small" :loading="loading" @click="refresh">刷新</n-button><router-link :to="{name:'logs',query:{tab:'waf'}}">查看完整 WAF 日志 →</router-link></div></template>
  <n-alert v-if="error" type="error" :bordered="false">{{error}}</n-alert>
  <n-spin :show="loading">
   <div v-for="row in rows" :key="row.id" class="event-row"><div><router-link :to="{name:'logs',query:{tab:'waf',service_id:row.service_id>0?String(row.service_id):undefined,ip:row.client_ip||undefined}}">{{row.service||row.domain||'未识别服务'}}</router-link><small>{{row.client_ip||'—'}} · 规则 {{row.rule_ids?.join(', ')||'—'}}</small></div><small>{{formatLogTime(row.time,{timeZone:logTimeZone})}}</small><n-tag size="small" :type="row.action==='block'?'error':row.action==='whitelist'?'success':'warning'" :bordered="false">{{row.action==='block'?'已拦截':row.action==='whitelist'?'白名单放行':'仅检测'}}</n-tag></div>
   <p v-if="!loading&&!error&&!rows.length" class="empty-note">暂无安全事件。</p>
  </n-spin>
  <p v-if="!props.compact" class="empty-note">完整筛选、事件详情、导出及服务黑名单操作统一在日志中心处理。</p>
 </FonuCard>
</template>
<style scoped>
.recent-actions{display:flex;gap:12px;align-items:center;flex-wrap:wrap}.recent-actions a,.event-row a{color:var(--fonu-brand-text);text-decoration:none;font-size:12px}.event-row{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,auto) auto;gap:12px;align-items:center;padding:9px 0;border-bottom:1px solid var(--fonu-border)}.event-row:last-child{border:0}.event-row>div{display:grid;gap:3px;min-width:0;overflow-wrap:anywhere}.event-row small,.empty-note{font-size:12px;color:var(--fonu-text-secondary)}.empty-note{margin:10px 0 0}@media(max-width:600px){.event-row{grid-template-columns:minmax(0,1fr) auto;gap:5px}.event-row>small{grid-row:2;grid-column:1}.event-row>.n-tag{grid-row:1;grid-column:2}}
</style>
