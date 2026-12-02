<script setup lang="ts">
import {ref} from 'vue'
import {NButton,NPopover,useMessage} from 'naive-ui'
import ServiceFavicon from './ServiceFavicon.vue'
import {api} from '../api/client'
const props=defineProps<{ruleId:number;revision?:string}>()
const emit=defineEmits<{changed:[id:number,revision:string]}>()
const input=ref<HTMLInputElement|null>(null),busy=ref(false),show=ref(false)
const message=useMessage()
async function upload(event:Event){
 const target=event.target as HTMLInputElement,file=target.files?.[0]
 target.value=''
 if(!file||busy.value)return
 if(file.size>256*1024){message.error('图标最大 256 KiB');return}
 const id=props.ruleId
 busy.value=true
 try{const result=await api.setProxyFavicon(id,file);emit('changed',id,result.updated_at);show.value=false;message.success('服务图标已更新')}
 catch(e){message.error(e instanceof Error?e.message:'上传图标失败')}finally{busy.value=false}
}
async function reset(){
 if(busy.value)return
 const id=props.ruleId
 busy.value=true
 try{const result=await api.resetProxyFavicon(id);emit('changed',id,result.updated_at);show.value=false;message.success('已恢复自动图标')}
 catch(e){message.error(e instanceof Error?e.message:'恢复图标失败')}finally{busy.value=false}
}
</script>
<template>
 <n-popover trigger="click" v-model:show="show" placement="bottom-start">
  <template #trigger><button type="button" class="service-icon-edit" aria-label="更换服务图标" title="更换服务图标"><ServiceFavicon :rule-id="ruleId" :revision="revision"/></button></template>
  <div class="icon-editor"><strong>服务图标</strong><small>PNG / JPEG / GIF · 256 KiB · 512×512 以内</small><n-button size="small" :disabled="busy" @click="input?.click()">上传图标</n-button><n-button size="small" :loading="busy" @click="reset">恢复自动图标</n-button></div>
 </n-popover>
 <input ref="input" type="file" accept="image/png,image/jpeg,image/gif" hidden @change="upload"/>
</template>
<style scoped>
.service-icon-edit{display:inline-grid;place-items:center;border:0;padding:0;background:none;border-radius:7px;cursor:pointer;flex-shrink:0}.service-icon-edit:focus-visible{outline:2px solid var(--fonu-brand)}.icon-editor{display:grid;gap:8px;max-width:260px}.icon-editor small{color:var(--fonu-text-secondary);font-size:12px}
</style>
