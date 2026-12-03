<script setup lang="ts">
import {computed,ref,watch,reactive,h} from 'vue'
import {ChevronBackOutline} from '@vicons/ionicons5'
import {NModal,NButton,NInput,NTag,NAlert,NFormItem,NForm,NIcon,NSpace,useMessage,useDialog} from 'naive-ui'
import {api,asList} from '../api/client'
import type {SSHHostRecord} from '../api/types'
import {emptyExportForm,loadExportFormFromSettings,exportPayload} from '../utils/certExportForm'
import CertExportFields from './CertExportFields.vue'
import {keyFormat} from '../utils/sshKeyImport'
const open=defineModel<boolean>('show',{required:true})
const emit=defineEmits<{changed:[hosts:SSHHostRecord[]];certificate:[domain:string]}>()
const hosts=ref<SSHHostRecord[]>([]),query=ref(''),editing=ref(false),id=ref(0),name=ref(''),busy=ref(false),error=ref(''),testing=ref(0)
const loading=ref(false)
const probing=ref(false)
const keyImportBlocked=ref(false)
const verifiedAlgorithm=ref('')
const draftResult=ref<{ok:boolean;detail:string}|null>(null)
const operation=ref<'test'|'save'|null>(null)
const confirming=ref(false)
let request=0
const form=reactive(emptyExportForm())
const message=useMessage(),dialog=useDialog()
const filtered=computed(()=>hosts.value.filter(h=>[h.name,h.ssh.host,h.ssh.username].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())))
const selected=computed(()=>hosts.value.find(h=>h.id===id.value))
function clear(){keyImportBlocked.value=false;verifiedAlgorithm.value='';draftResult.value=null;editing.value=false;id.value=0;name.value='';Object.assign(form,emptyExportForm())}
async function refresh(){const token=++request;loading.value=true;error.value='';try{const rows=asList(await api.listSSHHosts());if(token!==request)return;hosts.value=rows;emit('changed',rows)}catch(e){if(token===request)error.value=e instanceof Error?e.message:'读取主机失败'}finally{if(token===request)loading.value=false}}
watch(open,v=>{if(v){clear();query.value='';void refresh()}else clear()})
function edit(h?:SSHHostRecord){
 clear();id.value=h?.id??0;name.value=h?.name??'';Object.assign(form,h?loadExportFormFromSettings({enabled:false,targets:[],on_change_shell:'',ssh:h.ssh}):emptyExportForm());form.ssh.enabled=true
 if(h?.credential_error){form.ssh.has_password=false;form.ssh.has_private_key=false;form.ssh.has_passphrase=false;form.ssh.has_proxy_password=false}
 editing.value=true
 editorSnapshot.value=snapshot()
}
function connectionSnapshot(){
 const {host,port,proxy_enabled,proxy_type,proxy_host,proxy_port,proxy_username,proxy_password}=form.ssh
 return {host:host.trim(),port,proxy_enabled,proxy_type,proxy_host,proxy_port,proxy_username,proxy_password}
}
watch(()=>[form.ssh.host,form.ssh.port],(next,previous)=>{
 if(editing.value&&previous&&(next[0]!==previous[0]||next[1]!==previous[1]))form.ssh.host_key_fingerprint=''
},{flush:'sync'})
const editorSnapshot=ref('')
function snapshot(){return JSON.stringify({name:name.value,ssh:exportPayload(form).ssh})}
watch(()=>snapshot(),()=>{verifiedAlgorithm.value='';draftResult.value=null},{flush:'sync'})
function back(){
 if(busy.value||probing.value||confirming.value)return
 if(snapshot()===editorSnapshot.value){clear();return}
 dialog.warning({title:'放弃未保存修改？',content:'当前 SSH 主机配置尚未保存。',positiveText:'放弃修改',negativeText:'继续编辑',onPositiveClick:clear})
}
async function persist(testOnly=false){
 busy.value=true;operation.value=testOnly?'test':'save';draftResult.value=null;verifiedAlgorithm.value=''
 const before=snapshot()
 try{
  if(testOnly){
   const result=await api.testSSHHostDraft(id.value,name.value,exportPayload(form).ssh!)
   if(snapshot()!==before||!editing.value)return
   verifiedAlgorithm.value=result.key_algorithm||''
   draftResult.value={ok:true,detail:'连接验证通过（未保存，未测试部署目录权限）'}
   message.success(draftResult.value.detail);return
  }
  await api.saveSSHHost(id.value,name.value,exportPayload(form).ssh!);message.success('连接验证通过，远程服务器已保存');clear();await refresh()
 }catch(e){
  const detail=e instanceof Error?e.message:testOnly?'连接测试失败':'保存失败'
  if(editing.value&&snapshot()===before)draftResult.value={ok:false,detail}
  message.error(detail)
 }finally{busy.value=false;operation.value=null}
}
async function save(testOnly=false){
 if(busy.value||probing.value||confirming.value)return
 if(!name.value.trim()||!form.ssh.host.trim()||!form.ssh.username.trim()){message.warning('请填写主机名称、地址及用户名');return}
 if(form.ssh.auth_type==='private_key'){
  if(keyImportBlocked.value){message.warning('请完成私钥文件选择或取消此次导入');return}
  const content=form.ssh.private_key.trim()
  if(content&&(!keyFormat(content)||keyFormat(content)==='PPK')){message.warning('请选择有效的 OpenSSH 或 PEM 私钥；PPK 请先转换');return}
  if(!content&&!form.ssh.has_private_key&&!form.ssh.private_key_path){message.warning('请导入或粘贴 SSH 私钥');return}
 }else if(!form.ssh.password&&!form.ssh.has_password){message.warning('请填写 SSH 密码');return}
 if(form.ssh.host_key_fingerprint.trim()){await persist(testOnly);return}
 const connection=connectionSnapshot()
 if(connection.proxy_enabled&&form.ssh.has_proxy_password&&!connection.proxy_password){message.warning('请重新填写代理密码，以便获取主机指纹');return}
 const before=snapshot()
 draftResult.value=null;verifiedAlgorithm.value='';operation.value=testOnly?'test':'save';probing.value=true
 try{
  const {fingerprint}=await api.probeSSHHostKey(connection)
  if(!editing.value||snapshot()!==before){message.warning('连接配置已改变，请重新获取指纹');return}
  confirming.value=true
  dialog.warning({title:'首次信任 SSH 主机',content:()=>h('div',{style:'display:grid;gap:10px'},[
   h('div',connection.host+':'+connection.port+' 返回以下主机指纹：'),
   h('code',{style:'overflow-wrap:anywhere;user-select:all'},fingerprint),
   h('div','首次连接尚无法确认服务器身份。请确认这是你的服务器，建议通过云服务器控制台核对指纹；如不确定，请取消。确认后将固定该指纹，后续变化会阻止连接。')
  ]),positiveText:testOnly?'确认信任并测试':'确认信任并保存',negativeText:'取消',maskClosable:false,onPositiveClick:async()=>{
   confirming.value=false
   if(!editing.value||snapshot()!==before){message.warning('配置已改变，请重新获取');return}
   form.ssh.host_key_fingerprint=fingerprint
   await persist(testOnly)
  },onNegativeClick:()=>{confirming.value=false},onClose:()=>{confirming.value=false}})
 }catch(e){const detail=e instanceof Error?e.message:'获取主机指纹失败';draftResult.value={ok:false,detail};message.error(detail)}
 finally{probing.value=false;if(!busy.value)operation.value=null}
}
async function test(h:SSHHostRecord){
 testing.value=h.id
 try{await api.testSSHHost(h.id);message.success('主机身份及认证验证通过，未测试部署目录权限')}
 catch(e){message.error(e instanceof Error?e.message:'连接失败')}
 finally{testing.value=0;await refresh()}
}
function remove(h:SSHHostRecord){
 dialog.warning({title:'删除远程服务器',content:'确定删除 '+h.name+'？不会删除远程文件。',positiveText:'删除',negativeText:'取消',onPositiveClick:async()=>{try{await api.deleteSSHHost(h.id);await refresh()}catch(e){message.error(e instanceof Error?e.message:'删除失败')}}})
}
</script>
<template>
 <n-modal v-model:show="open" preset="card" title="远程部署管理" :style="{width:'min(760px,94vw)',maxHeight:'calc(100dvh - 32px)'}" :content-style="{overflowY:'auto',maxHeight:'calc(100dvh - 140px)'}" :mask-closable="!busy&&!probing&&!confirming&&!editing" :close-on-esc="!busy&&!probing&&!confirming&&!editing" :closable="!editing&&!busy">
  <div v-if="!editing" class="host-list">
   <small>管理用于证书自动上传的远程服务器，通过 SSH / SFTP 连接，不提供 SSH 终端。</small>
   <div class="host-toolbar"><n-input v-model:value="query" placeholder="搜索名称、地址或用户名" clearable/><n-button type="primary" @click="edit()">添加服务器</n-button></div>
   <div v-if="loading" class="host-empty" role="status">正在加载远程服务器…</div>
   <n-alert v-if="error" type="error">{{error}} <n-button text @click="refresh">重试</n-button></n-alert>
   <div v-for="host in filtered" :key="host.id" class="host-row">
    <div class="host-head"><div><strong>{{host.name}}</strong><small>{{host.ssh.username}}@{{host.ssh.host}}:{{host.ssh.port}}</small></div><n-tag size="small" :type="host.credential_error?'warning':!host.tested_at?'default':host.test_ok?'success':'error'">{{host.credential_error?'凭据失效':!host.tested_at?'未验证':host.test_ok?'最近测试通过':'最近测试失败'}}</n-tag></div>
    <small>{{host.ssh.auth_type==='private_key'?'私钥认证':'密码认证'}} · 关联 {{host.references?.length||0}} 张证书</small>
    <details v-if="host.references?.length"><summary>查看关联证书</summary><div class="host-references"><n-button v-for="domain in host.references" :key="domain" text type="primary" size="small" @click="emit('certificate',domain)">{{domain}}</n-button></div></details>
    <small v-if="host.tested_at">最近测试：{{new Date(host.tested_at).toLocaleString()}}</small>
    <n-space justify="end"><n-button size="small" quaternary :loading="testing===host.id" @click="test(host)">测试连接</n-button><n-button size="small" quaternary @click="edit(host)">编辑</n-button><n-button size="small" quaternary type="error" :disabled="!!host.references?.length" @click="remove(host)">删除</n-button></n-space>
   </div>
   <div v-if="!filtered.length&&!error&&!loading" class="host-empty">{{hosts.length ? '没有匹配的主机' : '暂无远程服务器，请添加'}}</div>
  </div>
  <div v-else class="host-editor">
   <div class="host-editor-heading"><n-button quaternary circle aria-label="返回服务器列表" title="返回服务器列表" :disabled="busy||probing||confirming" @click="back"><template #icon><n-icon :component="ChevronBackOutline"/></template></n-button><div><strong>{{id ? '编辑服务器' : '添加服务器'}}</strong><small>填写连接信息，首次保存时确认主机身份</small></div></div>
   <n-form label-placement="top" :disabled="busy||probing||confirming">
   <n-form-item label="服务器名称" required><n-input v-model:value="name" placeholder="例如：家庭服务器" data-testid="ssh-host-name"/></n-form-item>
   <n-alert v-if="selected?.credential_error" type="warning">历史凭据无法解密，保存时必须重新填写认证信息。</n-alert>
   <CertExportFields :form="form" :host-busy="busy||probing||confirming" host-editor @key-import-state="keyImportBlocked=$event" @update:form="Object.assign(form,$event)"/>
   <n-alert v-if="draftResult" :type="draftResult.ok?'success':'error'" :bordered="false" data-testid="remote-connection-result">{{draftResult.detail}}<template v-if="draftResult.ok&&verifiedAlgorithm"> · 密钥算法：{{verifiedAlgorithm}}</template></n-alert>
   </n-form>
  </div>
  <template #footer v-if="editing"><div class="host-footer"><n-button :disabled="busy||probing||confirming" @click="back">取消</n-button><n-button :loading="(busy||probing)&&operation==='test'" :disabled="busy||probing||confirming" @click="save(true)">测试连接</n-button><n-button type="primary" :loading="(busy||probing)&&operation==='save'" :disabled="busy||probing||confirming" @click="save(false)">保存服务器</n-button></div></template>
 </n-modal>
</template>
<style scoped>
.host-list{display:grid;gap:12px}.host-list small,.host-row small{display:block;color:var(--fonu-text-muted);overflow-wrap:anywhere}.host-toolbar,.host-head{display:flex;justify-content:space-between;align-items:center;gap:10px}.host-toolbar :deep(.n-input){flex:1;min-width:0}.host-row{border:1px solid var(--fonu-border);border-radius:10px;padding:12px;display:grid;gap:7px}.host-row summary{cursor:pointer;font-size:12px}.host-empty{text-align:center;padding:24px;color:var(--fonu-text-muted)}.host-editor{display:grid;gap:12px}.host-editor-heading{display:flex;gap:10px;align-items:center;padding:0 0 12px;border-bottom:1px solid var(--fonu-border)}.host-editor-heading strong{display:block;font-size:16px}.host-editor-heading small{display:block;color:var(--fonu-text-muted);margin-top:3px}.host-footer{display:flex;justify-content:flex-end;gap:8px;flex-wrap:wrap}.host-references{display:flex;flex-wrap:wrap;gap:8px;margin-top:6px}@media(max-width:480px){.host-toolbar{flex-wrap:wrap}.host-toolbar :deep(.n-input){min-width:100%}}
</style>
