<script setup lang="ts">
import {onMounted,onUnmounted,ref,watch} from 'vue'
import {isNavigationFailure,NavigationFailureType,useRouter} from 'vue-router'
import {NButton,NSelect,NTag,NSpin,useDialog,useMessage} from 'naive-ui'
import FonuCard from './FonuCard.vue'
import {api} from '../api/client'
import type {NotificationNotice} from '../api/types'
import {noticeTarget,noticeCategory} from '../utils/notificationTarget'
const router=useRouter(),dialog=useDialog(),message=useMessage()
const rows=ref<NotificationNotice[]>([]),unread=ref(0),total=ref(0),next=ref(0),busy=ref(false),loading=ref(false),error=ref('')
const filter=ref<'all'|'unread'>('all'),category=ref(''),cursors=ref([0])
const statusOptions=[{label:'全部状态',value:'all'},{label:'未读消息',value:'unread'}]
const categoryOptions=[{label:'全部类型',value:''},{label:'网络与 DDNS',value:'network'},{label:'证书',value:'certificate'},{label:'WAF 防护',value:'waf'},{label:'访问与账号安全',value:'security'},{label:'系统',value:'system'}]
let generation=0,active=true,timer:number|undefined
function changed(){window.dispatchEvent(new Event('fonu-inbox-changed'))}
function date(at:string){const d=new Date(at);return Number.isNaN(d.getTime())?at:d.toLocaleString('zh-CN',{hour12:false})}
async function load(){
 const token=++generation
 loading.value=true;error.value=''
 try{
  const data=await api.getNotifications(cursors.value[cursors.value.length-1],filter.value,category.value)
  if(!active||token!==generation)return
  rows.value=Array.isArray(data.rows)?data.rows:[];unread.value=data.unread;total.value=data.total??rows.value.length;next.value=data.next_before||0
  if(!rows.value.length&&cursors.value.length>1){cursors.value=cursors.value.slice(0,-1);await load()}
 }catch{if(active&&token===generation)error.value='读取消息失败，请刷新重试。'}finally{if(active&&token===generation)loading.value=false}
}
function first(){cursors.value=[0];next.value=0;void load()}
watch([filter,category],()=>{rows.value=[];first()})
function forward(){if(next.value&&!loading.value&&!busy.value){cursors.value=[...cursors.value,next.value];void load()}}
function backward(){if(cursors.value.length>1&&!loading.value&&!busy.value){cursors.value=cursors.value.slice(0,-1);void load()}}
async function mark(n:NotificationNotice){if(n.read_at)return;await api.readNotifications([n.id]);changed()}
async function act(n:NotificationNotice,go:boolean){
 if(busy.value)return
 busy.value=true
 try{
  if(go){const failure=await router.push(noticeTarget(n));if(failure&&!isNavigationFailure(failure,NavigationFailureType.duplicated))return}
  await mark(n)
  if(active)await load()
 }catch{message.error('消息操作失败，请重试')}finally{busy.value=false}
}
async function manage(action:'read'|'clear'){
 if(busy.value)return false
 busy.value=true
 try{if(action==='read')await api.readAllNotifications();else await api.clearReadNotifications();changed();if(active)first();return true}
 catch{message.error('更新消息失败，请重试');return false}finally{busy.value=false}
}
function clearRead(){dialog.warning({title:'清理已读消息？',content:'将删除所有已读站内消息，不影响未读消息和推送记录。',positiveText:'清理',negativeText:'取消',onPositiveClick:()=>manage('clear')})}
function externalChange(){if(active&&!busy.value)void load()}
onMounted(()=>{void load();window.addEventListener('fonu-inbox-changed',externalChange);timer=window.setInterval(()=>{if(!busy.value&&!loading.value&&cursors.value.length===1)void load()},15000)})
onUnmounted(()=>{active=false;generation++;window.removeEventListener('fonu-inbox-changed',externalChange);if(timer!==undefined)window.clearInterval(timer)})
</script>
<template>
 <FonuCard title="站内消息" subtitle="查看系统事件、已读状态和关联任务；不依赖第三方推送" data-testid="notification-inbox">
  <template #header><n-button size="small" :loading="loading" :disabled="busy" @click="first">刷新</n-button></template>
  <div class="inbox-tools"><div class="inbox-filters"><n-select v-model:value="filter" :options="statusOptions" size="small" aria-label="消息状态" :disabled="busy"/><n-select v-model:value="category" :options="categoryOptions" size="small" aria-label="消息类型" :disabled="busy"/></div><div class="inbox-actions"><span>{{unread}} 条未读</span><n-button size="small" :disabled="!unread||busy" @click="manage('read')">全部已读</n-button><n-button size="small" :disabled="busy" @click="clearRead">清理已读</n-button></div></div>
  <p v-if="error" role="alert" class="inbox-error">{{error}}</p>
  <n-spin :show="loading">
   <div v-if="rows.length" class="inbox-table-wrap"><table class="inbox-table"><thead><tr><th>消息内容</th><th>类型</th><th>状态</th><th>时间</th><th>操作</th></tr></thead><tbody>
    <tr v-for="n in rows" :key="n.id" :class="{'inbox-unread':!n.read_at}" data-testid="inbox-row">
     <td><button class="inbox-title" type="button" :disabled="busy" @click="act(n,true)">{{n.title}}</button><p>{{n.detail}}</p><small v-if="(n.count||1)>1">合并 {{n.count}} 次</small></td>
     <td>{{noticeCategory(n)}}</td><td><n-tag size="small" :type="n.read_at?'default':'info'">{{n.read_at?'已读':'未读'}}</n-tag></td><td class="inbox-time">{{date(n.at)}}</td>
     <td><div class="inbox-row-actions"><n-button text type="primary" size="small" :disabled="busy" @click="act(n,true)">查看</n-button><n-button v-if="!n.read_at" text size="small" :disabled="busy" @click="act(n,false)">标记已读</n-button></div></td>
    </tr></tbody></table></div>
   <p v-else-if="!loading&&!error" class="inbox-empty">暂无符合条件的消息。</p>
  </n-spin>
  <div class="inbox-footer"><span>共 {{total}} 条消息 · 第 {{cursors.length}} 页</span><div><n-button size="small" :disabled="cursors.length===1||loading||busy" @click="backward">上一页</n-button><n-button size="small" :disabled="!next||loading||busy" @click="forward">下一页</n-button></div></div>
  <p class="inbox-note">已读消息保留 30 天，最多保留 1,000 条；未读消息优先保留。清理不会删除第三方推送记录。</p>
 </FonuCard>
</template>
<style scoped>
.inbox-tools,.inbox-footer{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap}.inbox-filters,.inbox-actions,.inbox-footer>div,.inbox-row-actions{display:flex;align-items:center;gap:8px;flex-wrap:wrap}.inbox-filters .n-select{width:148px;max-width:100%}.inbox-actions>span,.inbox-footer,.inbox-note{font-size:12px;color:var(--fonu-text-secondary)}.inbox-table-wrap{overflow-x:auto;max-width:100%;margin-top:10px}.inbox-table{width:100%;min-width:700px;border-collapse:collapse;font-size:12px;text-align:left}.inbox-table th,.inbox-table td{padding:10px 8px;border-bottom:1px solid var(--fonu-border);vertical-align:middle}.inbox-table th{font-weight:500;color:var(--fonu-text-secondary);background:var(--fonu-bg-muted)}.inbox-table td:first-child{width:43%;overflow-wrap:anywhere}.inbox-title{font:inherit;font-weight:600;color:var(--fonu-text);background:none;border:0;padding:0;text-align:left;cursor:pointer}.inbox-title:hover{color:var(--fonu-brand-text)}.inbox-table p{margin:4px 0;color:var(--fonu-text-secondary);line-height:1.5;white-space:pre-wrap}.inbox-table small,.inbox-time{color:var(--fonu-text-secondary)}.inbox-time{white-space:nowrap}.inbox-unread .inbox-title::before{content:'';display:inline-block;width:7px;height:7px;background:var(--fonu-brand);border-radius:50%;margin-right:6px}.inbox-footer{padding:12px 0 4px}.inbox-note{margin:6px 0 0;line-height:1.5}.inbox-error{color:var(--fonu-error)}.inbox-empty{text-align:center;padding:30px;color:var(--fonu-text-secondary)}
</style>
