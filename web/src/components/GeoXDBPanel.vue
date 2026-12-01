<script setup lang="ts">
import {computed,onMounted,ref} from 'vue'
import {NButton,NSelect,NInput,NAlert,useDialog} from 'naive-ui'
import {api,type GeoDatabaseStatus} from '../api/client'
const props=defineProps<{busy:boolean}>()
const emit=defineEmits<{changed:[];busy:[boolean]}>()
const dialog=useDialog()
const status=ref<GeoDatabaseStatus|null>(null),family=ref('ipv4'),format=ref('open'),sample=ref(''),url=ref(''),file=ref<File|null>(null),working=ref(false),result=ref(''),failed=ref(false)
const disabled=computed(()=>props.busy||working.value)
const formats=[{label:'开源格式',value:'open'},{label:'标准（含区县）',value:'standard'},{label:'完整（含区县）',value:'full'},{label:'紧凑',value:'compact'}]
async function load(){try{const data=await api.getXDBStatus();status.value=data.ipv4&&data.ipv6?data:null}catch{status.value=null}}
function pick(e:Event){file.value=(e.target as HTMLInputElement).files?.[0]||null}
function restore(){dialog.warning({title:'恢复内置 XDB？',content:'只恢复所选地址族。已有地域策略依赖的能力会在发布前检查。',positiveText:'恢复',negativeText:'取消',onPositiveClick:()=>run('restore')})}
async function run(action:'file'|'url'|'restore'){
 if(disabled.value)return
 working.value=true;emit('busy',true);result.value='';failed.value=false
 try{
  if(action==='file'&&file.value)await api.importXDB(file.value,family.value,format.value,sample.value.trim())
  else if(action==='url')await api.downloadXDB(family.value,format.value,sample.value.trim(),url.value.trim())
  else if(action==='restore')await api.restoreXDB(family.value)
  else return
  result.value='已校验并应用 XDB';file.value=null;await load();emit('changed')
 }catch(e){failed.value=true;result.value=e instanceof Error?e.message:'XDB 操作失败'}finally{working.value=false;emit('busy',false);if(failed.value)emit('changed')}
}
onMounted(load)
</script>
<template>
 <div class="xdb-panel">
  <p>日志及归属地查询可继续使用 XDB。自定义库按 IPv4 / IPv6 分别导入，字段格式必须与实际文件一致。自定义下载地址为手动获取，不会自动覆盖已导入文件。</p>
  <div v-if="status" class="xdb-status"><span>IPv4：{{status.ipv4.ready?(status.ipv4.source==='custom'?'自定义':'内置'):'未就绪'}}</span><span>IPv6：{{status.ipv6.ready?(status.ipv6.source==='custom'?'自定义':'内置'):'未就绪'}}</span></div>
  <div class="xdb-row"><n-select v-model:value="family" :disabled="disabled" :options="[{label:'IPv4',value:'ipv4'},{label:'IPv6',value:'ipv6'}]"/><n-select v-model:value="format" :disabled="disabled" :options="formats"/></div>
  <n-input v-model:value="sample" :disabled="disabled" placeholder="已知归属的中国大陆公网测试 IP（匹配地址族）"/>
  <div class="xdb-row"><input type="file" accept=".xdb" :disabled="disabled" @change="pick"/><n-button :loading="working" :disabled="disabled||!file||!sample.trim()" @click="run('file')">导入并应用</n-button></div>
  <div class="xdb-row"><n-input v-model:value="url" :disabled="disabled" placeholder="自定义 XDB 下载地址"/><n-button :disabled="disabled||!url.trim()||!sample.trim()" @click="run('url')">下载并应用</n-button></div>
  <n-button size="small" :disabled="disabled" @click="restore">恢复所选地址族内置库</n-button>
  <n-alert v-if="result" :type="failed?'error':'success'">{{result}}</n-alert>
 </div>
</template>
<style scoped>
.xdb-panel{display:grid;gap:10px;min-width:0}.xdb-panel p{font-size:12px;line-height:1.6;color:var(--fonu-text-secondary);margin:0}.xdb-row,.xdb-status{display:flex;gap:8px;flex-wrap:wrap;align-items:center}.xdb-row :deep(.n-select),.xdb-row :deep(.n-input){flex:1;min-width:140px}.xdb-row input{flex:1;min-width:0;max-width:100%}.xdb-status{font-size:12px;color:var(--fonu-text-secondary)}
</style>
