<script setup lang="ts">
import {computed,ref,watch,reactive} from 'vue'
import {NModal,NButton,NInput,NTag,NAlert,NFormItem,NSpace,useMessage,useDialog} from 'naive-ui'
import {api,asList} from '../api/client'
import type {SSHHostRecord} from '../api/types'
import {emptyExportForm,loadExportFormFromSettings,exportPayload} from '../utils/certExportForm'
import CertExportFields from './CertExportFields.vue'
const open=defineModel<boolean>('show',{required:true})
const emit=defineEmits<{changed:[hosts:SSHHostRecord[]];certificate:[domain:string]}>()
const hosts=ref<SSHHostRecord[]>([]),query=ref(''),editing=ref(false),id=ref(0),name=ref(''),busy=ref(false),error=ref(''),testing=ref(0)
const loading=ref(false)
let request=0
const form=reactive(emptyExportForm())
const message=useMessage(),dialog=useDialog()
const filtered=computed(()=>hosts.value.filter(h=>[h.name,h.ssh.host,h.ssh.username].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())))
const selected=computed(()=>hosts.value.find(h=>h.id===id.value))
function clear(){editing.value=false;id.value=0;name.value='';Object.assign(form,emptyExportForm())}
async function refresh(){const token=++request;loading.value=true;error.value='';try{const rows=asList(await api.listSSHHosts());if(token!==request)return;hosts.value=rows;emit('changed',rows)}catch(e){if(token===request)error.value=e instanceof Error?e.message:'读取主机失败'}finally{if(token===request)loading.value=false}}
watch(open,v=>{if(v){clear();query.value='';void refresh()}else clear()})
function edit(h?:SSHHostRecord){
 clear();id.value=h?.id??0;name.value=h?.name??'';Object.assign(form,h?loadExportFormFromSettings({enabled:false,targets:[],on_change_shell:'',ssh:h.ssh}):emptyExportForm());form.ssh.enabled=true
 if(h?.credential_error){form.ssh.has_password=false;form.ssh.has_private_key=false;form.ssh.has_passphrase=false;form.ssh.has_proxy_password=false}
 editing.value=true
}
async function save(){
 busy.value=true
 try{await api.saveSSHHost(id.value,name.value,exportPayload(form).ssh!);message.success('SSH 主机已保存');clear();await refresh()}
 catch(e){message.error(e instanceof Error?e.message:'保存失败')}
 finally{busy.value=false}
}
async function test(h:SSHHostRecord){
 testing.value=h.id
 try{await api.testSSHHost(h.id);message.success('主机身份及认证验证通过，未测试部署目录权限')}
 catch(e){message.error(e instanceof Error?e.message:'连接失败')}
 finally{testing.value=0;await refresh()}
}
function remove(h:SSHHostRecord){
 dialog.warning({title:'删除 SSH 主机',content:'确定删除 '+h.name+'？不会删除远程文件。',positiveText:'删除',negativeText:'取消',onPositiveClick:async()=>{try{await api.deleteSSHHost(h.id);await refresh()}catch(e){message.error(e instanceof Error?e.message:'删除失败')}}})
}
</script>
<template>
 <n-modal v-model:show="open" preset="card" title="SSH 主机管理" :style="{width:'min(760px,94vw)',maxHeight:'calc(100dvh - 32px)'}" :content-style="{overflowY:'auto',maxHeight:'calc(100dvh - 140px)'}" :mask-closable="!busy">
  <div v-if="!editing" class="host-list">
   <small>集中管理远程部署主机，证书仅保存主机引用及部署目录。</small>
   <div class="host-toolbar"><n-input v-model:value="query" placeholder="搜索名称、地址或用户名" clearable/><n-button type="primary" @click="edit()">添加主机</n-button></div>
   <div v-if="loading" class="host-empty" role="status">正在加载 SSH 主机…</div>
   <n-alert v-if="error" type="error">{{error}} <n-button text @click="refresh">重试</n-button></n-alert>
   <div v-for="host in filtered" :key="host.id" class="host-row">
    <div class="host-head"><div><strong>{{host.name}}</strong><small>{{host.ssh.username}}@{{host.ssh.host}}:{{host.ssh.port}}</small></div><n-tag size="small" :type="host.credential_error?'warning':!host.tested_at?'default':host.test_ok?'success':'error'">{{host.credential_error?'凭据失效':!host.tested_at?'未验证':host.test_ok?'最近测试通过':'最近测试失败'}}</n-tag></div>
    <small>{{host.ssh.auth_type==='private_key'?'私钥认证':'密码认证'}} · 关联 {{host.references?.length||0}} 张证书</small>
    <details v-if="host.references?.length"><summary>查看关联证书</summary><div class="host-references"><n-button v-for="domain in host.references" :key="domain" text type="primary" size="small" @click="emit('certificate',domain)">{{domain}}</n-button></div></details>
    <small v-if="host.tested_at">最近测试：{{new Date(host.tested_at).toLocaleString()}}</small>
    <n-space justify="end"><n-button size="small" quaternary :loading="testing===host.id" @click="test(host)">测试连接</n-button><n-button size="small" quaternary @click="edit(host)">编辑</n-button><n-button size="small" quaternary type="error" :disabled="!!host.references?.length" @click="remove(host)">删除</n-button></n-space>
   </div>
   <div v-if="!filtered.length&&!error&&!loading" class="host-empty">{{hosts.length ? '没有匹配的主机' : '暂无 SSH 主机，请添加'}}</div>
  </div>
  <div v-else>
   <n-button text @click="clear">返回主机列表</n-button>
   <n-form-item label="主机名称" required><n-input v-model:value="name" placeholder="例如：家庭服务器" data-testid="ssh-host-name"/></n-form-item>
   <n-alert v-if="selected?.credential_error" type="warning">历史凭据无法解密，保存时必须重新填写认证信息。</n-alert>
   <CertExportFields :form="form" host-editor @update:form="Object.assign(form,$event)"/>
   <n-space justify="end" class="host-footer"><n-button :disabled="busy" @click="clear">取消</n-button><n-button type="primary" :loading="busy" @click="save">保存主机</n-button></n-space>
  </div>
 </n-modal>
</template>
<style scoped>
.host-list{display:grid;gap:12px}.host-list small,.host-row small{display:block;color:var(--fonu-text-muted);overflow-wrap:anywhere}.host-toolbar,.host-head{display:flex;justify-content:space-between;align-items:center;gap:10px}.host-toolbar :deep(.n-input){flex:1;min-width:0}.host-row{border:1px solid var(--fonu-border);border-radius:10px;padding:12px;display:grid;gap:7px}.host-row summary{cursor:pointer;font-size:12px}.host-empty{text-align:center;padding:24px;color:var(--fonu-text-muted)}.host-footer{margin-top:16px}.host-references{display:flex;flex-wrap:wrap;gap:8px;margin-top:6px}@media(max-width:480px){.host-toolbar{flex-wrap:wrap}.host-toolbar :deep(.n-input){min-width:100%}}
</style>
