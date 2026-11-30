<script setup lang="ts">
import {onMounted,ref} from 'vue'
import {NAlert,NButton,NSpin,useDialog,useMessage} from 'naive-ui'
import FonuCard from './FonuCard.vue'
import {api,asList} from '../api/client'
import type {WAFBan} from '../api/types'
const rows=ref<WAFBan[]>([]),loading=ref(false),error=ref(''),busy=ref(false)
const dialog=useDialog(),message=useMessage()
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
onMounted(()=>void load())
</script>
<template><FonuCard title="自动封禁" subtitle="按服务临时封禁；进程重启清除，不改写手动黑名单">
 <div class="ban-row"><span>{{rows.length}} 条有效封禁</span><n-button size="small" :loading="loading" @click="load">刷新</n-button></div>
 <n-alert v-if="error" type="error">{{error}}</n-alert>
 <n-spin :show="loading"><p v-if="!loading&&!error&&!rows.length">暂无自动封禁。</p>
 <div v-for="row in rows" :key="row.service_id+'-'+row.ip" class="ban-row"><div><strong>{{row.ip}}</strong><small>服务 #{{row.service_id}} · 到期 {{new Date(row.until).toLocaleString()}}</small></div><n-button size="small" :disabled="busy||loading" @click="release(row)">解除封禁</n-button></div>
</n-spin>
</FonuCard></template>
<style scoped>.ban-row{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;padding:8px 0}.ban-row>div{display:grid;gap:4px}.ban-row small{font-size:12px;color:var(--fonu-text-secondary)}</style>
