<script setup lang="ts">
import {computed,nextTick,onMounted,ref,watch} from 'vue'
import {useRoute,useRouter} from 'vue-router'
import {NAlert,NButton,NSpin,useDialog,useMessage} from 'naive-ui'
import FonuCard from './FonuCard.vue'
import {api,asList} from '../api/client'
import type {WAFBan} from '../api/types'
const rows=ref<WAFBan[]>([]),loading=ref(false),error=ref(''),busy=ref(false)
const dialog=useDialog(),message=useMessage()
const route=useRoute(),router=useRouter()
const panel=ref<HTMLElement|null>(null)
const targetService=computed(()=>typeof route.query.ban_service==='string'?Number(route.query.ban_service):0)
const targetIP=computed(()=>typeof route.query.ban_ip==='string'?route.query.ban_ip:'')
const targeted=computed(()=>Boolean(targetService.value||targetIP.value))
const visibleRows=computed(()=>targeted.value?rows.value.filter(row=>(!targetService.value||row.service_id===targetService.value)&&(!targetIP.value||row.ip===targetIP.value)):rows.value)
function clearTarget(){const query={...route.query};delete query.ban_service;delete query.ban_ip;void router.replace({name:'security',query})}
async function focusTarget(){if(!targeted.value)return;await nextTick();panel.value?.scrollIntoView({block:'nearest'})}
watch(()=>route.fullPath,()=>{if(route.name==='security'&&route.query.tab==='events'&&targeted.value){void load();void focusTarget()}})
async function load(){
 if(loading.value)return
 loading.value=true;error.value=''
 try{rows.value=asList(await api.getWAFBans())}catch(e){error.value=e instanceof Error?e.message:'读取封禁失败'}finally{loading.value=false}
}
function release(row:WAFBan){
 dialog.warning({title:'解除自动封禁？',content:row.ip+' · 服务 #'+row.service_id+'。手动黑名单与其他访问控制不变。',positiveText:'确认解除',negativeText:'取消',onPositiveClick:async()=>{
  if(busy.value)return false
  busy.value=true
  try{await api.releaseWAFBan(row.service_id,row.ip);await load();message.success('已解除自动封禁');return true}catch(e){message.error(e instanceof Error?e.message:'解除失败');return false}finally{busy.value=false}
 }})
}
onMounted(()=>{void load();void focusTarget()})
</script>
<template><FonuCard title="自动封禁" subtitle="按服务临时封禁；进程重启清除，不改写手动黑名单">
 <div ref="panel" class="ban-row"><span>{{targeted?visibleRows.length+' 条匹配封禁':rows.length+' 条有效封禁'}}</span><div class="ban-actions"><n-button v-if="targeted" size="small" @click="clearTarget">查看全部</n-button><n-button size="small" :loading="loading" @click="load">刷新</n-button></div></div>
 <n-alert v-if="error" type="error">{{error}}</n-alert>
 <n-spin :show="loading"><p v-if="!loading&&!error&&!visibleRows.length">{{targeted?'对应封禁已解除或到期，可在 WAF 日志中查看历史事件。':'暂无自动封禁。'}}</p>
 <div v-for="row in visibleRows" :key="row.service_id+'-'+row.ip" class="ban-row"><div><strong>{{row.ip}}</strong><small>服务 #{{row.service_id}} · 到期 {{new Date(row.until).toLocaleString()}}</small></div><n-button size="small" :disabled="busy||loading" @click="release(row)">解除封禁</n-button></div>
</n-spin>
</FonuCard></template>
<style scoped>.ban-row{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;padding:8px 0}.ban-row>div{display:grid;gap:4px}.ban-row>.ban-actions{display:flex;align-items:center;gap:8px}.ban-row small{font-size:12px;color:var(--fonu-text-secondary)}</style>
