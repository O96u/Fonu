<script setup lang="ts">
import {computed,onMounted,onUnmounted,onActivated,onDeactivated,ref} from 'vue'
import {NAlert,NButton,NTag} from 'naive-ui'
import {api,type CredentialModule,type CredentialStatusReport} from '../api/client'
const props=defineProps<{modules?:CredentialModule[];issuesOnly?:boolean}>()
const report=ref<CredentialStatusReport|null>(null),error=ref(''),busy=ref(false),expanded=ref(false)
const items=computed(()=>Array.isArray(report.value?.items)?report.value.items.filter(x=>!props.modules||props.modules.includes(x.module)):[])
const invalid=computed(()=>items.value.filter(x=>x.state==='invalid'))
let active=false,controller:AbortController|undefined
async function refresh(){
 if(!active)return
 controller?.abort();const c=new AbortController();controller=c
 busy.value=true;error.value=''
 try{
  const data=await api.getCredentialStatus(c.signal)
  if(!Array.isArray(data?.items))throw new Error('凭据状态不可用')
  if(active&&!c.signal.aborted){report.value=data;if(data.items.some(x=>x.state==='invalid'&&(!props.modules||props.modules.includes(x.module))))expanded.value=true}
 }catch{if(active&&!c.signal.aborted){report.value=null;error.value='无法读取凭据状态'}}
 finally{if(controller===c){controller=undefined;busy.value=false}}
}
function activate(){if(active)return;active=true;window.addEventListener('fonu:credentials-changed',refresh);void refresh()}
function deactivate(){active=false;window.removeEventListener('fonu:credentials-changed',refresh);controller?.abort()}
onMounted(activate);onActivated(activate);onUnmounted(deactivate);onDeactivated(deactivate)
</script>
<template>
  <div v-if="!issuesOnly||error||invalid.length" class="credential-status" data-testid="credential-status">
    <div class="credential-status__head">
      <span>{{issuesOnly?'部署凭据检查':'加密凭据'}}</span>
      <n-tag v-if="error" size="small" :bordered="false">状态未知</n-tag>
      <n-tag v-else-if="busy&&!report" size="small" :bordered="false">检查中</n-tag>
      <n-tag v-else-if="invalid.length" size="small" type="warning" :bordered="false">{{invalid.length}} 项失效</n-tag>
      <n-tag v-else-if="items.length" size="small" type="success" :bordered="false">{{items.length}} 项可解密</n-tag>
      <n-tag v-else size="small" :bordered="false">未配置加密凭据</n-tag>
      <n-button size="tiny" quaternary :loading="busy" @click="refresh">刷新检查</n-button>
      <n-button v-if="items.length" size="tiny" quaternary @click="expanded=!expanded">{{expanded?'收起':'详情'}}</n-button>
    </div>
    <n-alert v-if="invalid.length" type="warning" :bordered="false">{{issuesOnly?'部分远程部署凭据无法解密，请在远程部署中重新填写。':'部分凭据无法解密，请在对应配置中重新填写。'}}此检查仅验证本地解密，不代表连接成功。</n-alert>
    <small v-if="error">{{error}}，请重试。</small>
    <div v-if="expanded" class="credential-status__items">
      <div v-for="(item,i) in items" :key="item.label+'-'+i" class="credential-status__item">
        <span>{{item.label}}</span><n-tag size="small" :bordered="false" :type="item.state==='invalid'?'warning':item.state==='valid'?'success':'default'">{{item.state==='invalid'?'凭据失效':item.state==='valid'?'可解密':'未配置'}}</n-tag>
      </div>
      <small>仅检测本地加密凭据，不发送网络请求验证 Token。</small>
    </div>
  </div>
</template>
<style scoped>
.credential-status{display:grid;gap:8px;padding:10px 12px;margin-bottom:12px;border:1px solid var(--fonu-border);border-radius:8px;background:var(--fonu-surface);font-size:12px}.credential-status__head,.credential-status__item{display:flex;align-items:center;gap:8px;flex-wrap:wrap}.credential-status__head>span:first-child{font-weight:600}.credential-status__items{display:grid;gap:6px}.credential-status__item{justify-content:space-between}.credential-status small{color:var(--fonu-text-secondary)}
</style>
