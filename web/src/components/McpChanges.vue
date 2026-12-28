<template>
  <div class="review">
    <small v-if="error" role="alert">{{ error }}</small>
    <template v-if="tab">
      <div class="bar">
        <n-select v-if="tab==='history'" v-model:value="service" :options="services" filterable placeholder="选择服务" aria-label="历史记录所属服务" :disabled="busy" @update:value="refresh"/>
        <small v-else>仅显示有效申请，预览生成后 5 分钟过期。</small>
        <n-button text :disabled="busy" @click="refresh">刷新</n-button>

      </div>
      <small v-if="!busy && !error && !entries.length">{{ tab==='pending'?'暂无待审批变更':'每个服务最多保留最近 20 条 MCP 发布记录。' }}</small>
      <details v-for="entry in entries" :key="entry.key">
        <summary>{{ entry.client }} · {{ entry.plan.after.domain }} #{{ entry.plan.after.service_id }} · {{ entry.when }}</summary>
        <small v-if="entry.rollback">恢复变更 #{{ entry.rollback }} 之前的配置</small>
        <small v-if="entry.plan.creates_profile">此次变更将创建专属规则组。</small>
        <div v-for="field in fields(entry.plan)" :key="field" class="delta">
          <strong>{{ labels[field] || field }}</strong>
          <div>原值　{{ format(entry.plan.before[field]) }}</div>
          <div>新值　{{ format(entry.plan.after[field]) }}</div>
        </div>
        <div class="actions">
          <template v-if="entry.pendingID">
            <n-button :disabled="busy" @click="decide(entry.pendingID,'reject')">拒绝</n-button>
            <n-button type="primary" :disabled="busy" @click="decide(entry.pendingID,'approve')">批准并发布</n-button>
          </template>
          <n-button v-else-if="!entry.rollback" :disabled="busy" @click="restore(entry.changeID)">恢复变更前配置</n-button>
        </div>
      </details>
    </template>
  </div>
</template>
<script setup lang="ts">
import { computed,onMounted,onUnmounted,ref } from 'vue'
import { NButton,NSelect,useDialog,useMessage } from 'naive-ui'
import { api,type McpPlan } from '../api/client'
const emit=defineEmits<{count:[number]}>()
const props=defineProps<{tab:'pending'|'history'|null;services:{value:number;label:string}[]}>()
const dialog=useDialog()
const message=useMessage()
const service=ref<number|null>(null)
const tab=computed(()=>props.tab)
const busy=ref(false)
const error=ref('')
const pending=ref<Awaited<ReturnType<typeof api.mcpApprovals>>>([])
const history=ref<Awaited<ReturnType<typeof api.mcpHistory>>>([])
const labels:Record<string,string>={mode:'服务模式',effective_mode:'生效模式',exceptions:'规则例外',paranoia:'拦截等级',detection_paranoia:'检测等级',inbound_threshold:'入站阈值',profile_id:'规则组 ID',profile_name:'规则组',inherited_profile:'继承默认组',disabled_files:'禁用文件',detect_only:'仅检测规则'}
const format=(v:unknown)=>v===null?'无':typeof v==='string'?v||'继承':JSON.stringify(v,null,2)
const fields=(p:McpPlan)=>Object.keys(p.before).filter(k=>k!=='policy_revision' && JSON.stringify(p.before[k])!==JSON.stringify(p.after[k]))
const entries=computed(()=>tab.value==='pending'
  ?pending.value.map(x=>({key:x.id,pendingID:x.id,changeID:0,client:x.client,when:new Date(x.expires_at).toLocaleTimeString()+' 到期',plan:x.plan,rollback:x.rollback_of}))
  :history.value.map(x=>({key:String(x.id),pendingID:'',changeID:x.id,client:'#'+x.id+' '+x.client_name+(x.approved?'（人工）':'（自动）'),when:new Date(x.at*1000).toLocaleString(),plan:x.plan,rollback:x.rollback_of})))
async function refresh(){
  if(busy.value)return
  busy.value=true
  try{
    error.value=''
    pending.value=await api.mcpApprovals()
    emit("count",pending.value.length)
    history.value=[]
    if(tab.value==='history' && service.value)history.value=await api.mcpHistory(service.value)
  }catch(e){error.value=e instanceof Error?e.message:'加载失败'}
  finally{busy.value=false}
}

async function run(action:()=>Promise<unknown>){
  busy.value=true
  try{await action();message.success('操作已完成')}
  catch(e){message.error(e instanceof Error?e.message:'操作失败')}
  finally{busy.value=false;await refresh()}
}
function decide(id:string,decision:'approve'|'reject'){
  dialog.warning({title:decision==='approve'?'确认发布这份 WAF 配置？':'拒绝本次申请？',content:'处理后此申请立即失效。',positiveText:'确认',negativeText:'取消',onPositiveClick:()=>run(()=>api.mcpDecision(id,decision))})
}
function restore(change:number){
  const id=service.value
  if(!id)return
  dialog.warning({title:'恢复服务 #'+id+' 的配置？',content:'将恢复变更 #'+change+' 之前的 WAF 配置。若当前策略与记录不符，系统将拒绝恢复。',positiveText:'确认恢复',negativeText:'取消',onPositiveClick:()=>run(()=>api.mcpRestore(id,change))})
}
onMounted(refresh)
const timer=window.setInterval(()=>{if(!document.hidden && tab.value!=='history')void refresh()},30000)
onUnmounted(()=>window.clearInterval(timer))
</script>
<style scoped>
.review{display:grid;gap:10px;min-width:0;grid-template-columns:minmax(0,1fr)}
.bar,.actions{display:flex;flex-wrap:wrap;gap:8px;align-items:center}
.bar strong,.bar small{margin-right:auto}
.bar .n-select{flex:1;min-width:140px}
.actions{justify-content:flex-end;margin-top:12px}
details{border:1px solid var(--fonu-border);border-radius:10px;padding:12px;overflow-wrap:anywhere}
summary{cursor:pointer;font-weight:550}
.delta{padding:8px 0;border-bottom:1px solid var(--fonu-border);font-size:13px;white-space:pre-wrap}
small{color:var(--fonu-text-secondary)}
[role=alert]{color:var(--fonu-error)}
</style>
