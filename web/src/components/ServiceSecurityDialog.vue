<script setup lang="ts">
import {computed,reactive,ref} from 'vue'
import {NAlert,NButton,useDialog,useMessage} from 'naive-ui'
import {ShieldCheckmarkOutline} from '@vicons/ionicons5'
import {useRouter,onBeforeRouteLeave,onBeforeRouteUpdate} from 'vue-router'
import ProxyEditorFrame from './proxy/ProxyEditorFrame.vue'
import ProxySecurityEditor from './proxy/ProxySecurityEditor.vue'
import {defaultSecurityForm,loadSecurityDraft,buildSecurityPayload,resolveWAFMode,wafModeLabel} from '../composables/proxy/securityDraft'
import {api} from '../api/client'
import type {ProxyRule,ProxySecurityPayload} from '../api/types'
const props=defineProps<{rule:ProxyRule;section:'waf'|'access';globalMode?:string}>()
const emit=defineEmits<{close:[];saved:[rule:ProxyRule];busy:[value:boolean]}>()
const form=reactive({...defaultSecurityForm(),https_enabled:props.rule.https_enabled})
loadSecurityDraft(form,props.rule)
const baseline=JSON.stringify(form),original=buildSecurityPayload(form),dirty=computed(()=>JSON.stringify(form)!==baseline)
const expanded=ref(props.section==='waf'?['waf']:['ip','auth','traffic'])
const saving=ref(false),error=ref('')
const dialog=useDialog(),message=useMessage(),router=useRouter()
const features=computed(()=>[wafModeLabel(resolveWAFMode(form.waf_mode,props.globalMode)),...(form.china_only||form.region_policy.mode==='china'?['仅大陆']:[]),...(['allow','deny'].includes(form.region_policy.mode)?['省市限制']:[]),...(form.ip_blacklist_mode?['黑名单']:[]),...(form.ip_whitelist_mode?['白名单']:[]),...(form.basic_auth_enabled?['认证']:[]),...(form.rate_limit_enabled?['限流']:[]),...(form.conn_limit_enabled?['并发限制']:[])])
function close(){if(saving.value)return;if(dirty.value)dialog.warning({title:'放弃未保存的配置？',content:'关闭后将丢失当前草稿。',positiveText:'放弃更改',negativeText:'继续编辑',onPositiveClick:()=>emit('close')});else emit('close')}
function preset(){if(!form.rate_limit_enabled){form.rate_limit_enabled=true;form.rate_limit_rate=10;form.rate_limit_burst=20}expanded.value=['traffic']}
async function save(){
 if(saving.value||!dirty.value)return
 saving.value=true;emit('busy',true);error.value=''
 try{
  const p=buildSecurityPayload(form)
  const security:ProxySecurityPayload=props.section==='waf'?{waf_mode:p.waf_mode,waf_profile_id:p.waf_profile_id,waf_exceptions:p.waf_exceptions,waf_large_body_paths:p.waf_large_body_paths}:{ip_blacklist_text:p.ip_blacklist_text,ip_whitelist_text:p.ip_whitelist_text,ip_whitelist_mode:p.ip_whitelist_mode,china_only:p.china_only,region_policy:p.region_policy,basic_auth:p.basic_auth,rate_limit:p.rate_limit,conn_limit:p.conn_limit}
  const changes=Object.fromEntries(Object.entries(security).filter(([key,value])=>JSON.stringify(value)!==JSON.stringify(original[key as keyof ProxySecurityPayload]))) as ProxySecurityPayload
  if(!Object.keys(changes).length){emit('close');return}
  const updated=await api.updateProxy(props.rule.id,{security:changes})
  form.basic_auth_password=''
  message.success('服务策略已保存并发布');emit('saved',updated)
 }catch(e){error.value=e instanceof Error?e.message:'保存失败'}
 finally{saving.value=false;emit('busy',false)}
}
function canNavigate(){if(saving.value)return false;if(!dirty.value)return true;return new Promise<boolean>(resolve=>dialog.warning({title:'放弃未保存的服务策略？',content:'离开后将丢失草稿。',positiveText:'放弃',negativeText:'继续编辑',onPositiveClick:()=>resolve(true),onNegativeClick:()=>resolve(false),onClose:()=>resolve(false),onMaskClick:()=>resolve(false)}))}
onBeforeRouteLeave(canNavigate)
onBeforeRouteUpdate(canNavigate)
function settings(){window.open(router.resolve({name:'security',query:{tab:'access'}}).href,'_blank','noopener,noreferrer')}
</script>
<template>
 <ProxyEditorFrame :show="true" :title="section==='waf'?'编辑 WAF 策略':'编辑访问控制'" :subtitle="(rule.name||rule.domain)+' · '+rule.domain+':'+rule.listen_port" :icon="ShieldCheckmarkOutline" :busy="saving" @close="close">
  <ProxySecurityEditor :section="section" :global-mode="globalMode" :form="form" :active-security-features="features" v-model:security-expanded="expanded" :has-password="!!rule.security?.basic_auth?.has_password" @patch="Object.assign(form,$event)" @preset="preset" @settings="settings"/>
  <n-alert v-if="error" type="error">{{error}}</n-alert>
  <template #footer><span style="margin-right:auto;font-size:12px">{{dirty?'有未保存的配置':'仅修改当前分类'}}</span><n-button :disabled="saving" @click="close">取消</n-button><n-button type="primary" :disabled="!dirty" :loading="saving" @click="save">保存配置</n-button></template>
 </ProxyEditorFrame>
</template>
