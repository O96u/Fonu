<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NAlert, NButton, NCheckbox, NSelect, NSpin, NTag, useDialog, useMessage } from 'naive-ui'
import { api, asList } from '../api/client'
import type { ProxyRule, WAFMode } from '../api/types'
const props=defineProps<{globalMode:string;rulesOnly?:boolean}>()
const rows=ref<ProxyRule[]>([]),loading=ref(false),error=ref('')
const selected=ref<number[]>([]),batchMode=ref<WAFMode>('inherit'),saving=ref(false)
const dialog=useDialog(),message=useMessage()
const modeOptions=[{label:'继承全局',value:'inherit'},{label:'关闭',value:'off'},{label:'仅检测',value:'detect'},{label:'检测并拦截',value:'block'}]
const modes:Record<string,string>={off:'关闭',detect:'仅检测',block:'检测并拦截'}
const inherited=(rule:ProxyRule)=>!rule.security?.waf_mode||rule.security.waf_mode==='inherit'
const effective=(rule:ProxyRule)=>inherited(rule)?props.globalMode:(rule.security.waf_mode||'off')
const protectedCount=computed(()=>rows.value.filter(r=>r.enabled&&effective(r)!=='off').length)
async function load(){
 if(loading.value||saving.value)return
 loading.value=true;error.value=''
 try{rows.value=asList(await api.listProxies());selected.value=selected.value.filter(id=>rows.value.some(rule=>rule.id===id))}catch(e){error.value=e instanceof Error?e.message:'读取服务策略失败'}finally{loading.value=false}
}
function toggle(id:number,checked:boolean){
 if(checked){if(!selected.value.includes(id))selected.value=[...selected.value,id]}
 else selected.value=selected.value.filter(value=>value!==id)
}
function applyBatch(){
 if(saving.value||loading.value||!selected.value.length)return
 const ids=[...selected.value],mode=batchMode.value
 dialog.warning({title:'确认批量更新防护模式',content:'将同时更新 '+ids.length+' 个服务的 WAF 模式为「'+(modeOptions.find(item=>item.value===mode)?.label||mode)+'」。其他安全策略不变。',positiveText:'确认更新',negativeText:'取消',onPositiveClick:async()=>{
  if(saving.value)return false
  saving.value=true
  try{
   const changed=await api.updateWAFModes(ids,mode)
   const byId=new Map(changed.map(rule=>[rule.id,rule]))
   rows.value=rows.value.map(rule=>byId.get(rule.id)||rule)
   selected.value=[];message.success('防护策略已更新');return true
  }catch(e){message.error(e instanceof Error?e.message:'批量更新失败');return false}
  finally{saving.value=false}
 }})
}
onMounted(()=>void load())
</script>
<template>
 <div class="security-services">
  <div class="service-head"><span v-if="!rulesOnly">已启用且配置 WAF 的服务：{{protectedCount}} / {{rows.length}}（不代表运行健康）</span><span v-else>服务级规则例外与上传路径</span><n-button size="small" :loading="loading" @click="load">刷新</n-button></div>
  <div v-if="!rulesOnly" class="service-head batch-actions"><n-checkbox :checked="rows.length>0&&selected.length===rows.length" :indeterminate="selected.length>0&&selected.length<rows.length" :disabled="loading||saving||!rows.length" @update:checked="checked=>selected=checked?rows.map(rule=>rule.id):[]">全选（{{selected.length}}）</n-checkbox><n-select v-model:value="batchMode" :options="modeOptions" :disabled="saving" style="width:160px"/><n-button type="primary" :loading="saving" :disabled="loading||!selected.length||selected.length>100" @click="applyBatch">批量应用</n-button></div>
  <n-alert v-if="error" type="error">{{error}}</n-alert>
  <n-spin :show="loading">
   <p v-if="!rows.length&&!loading&&!error">暂无反向代理服务。</p>
   <div v-for="rule in rows" :key="rule.id" class="service-row">
    <n-checkbox v-if="!rulesOnly" :checked="selected.includes(rule.id)" :disabled="saving" :aria-label="'选择 '+(rule.name||rule.domain)" @update:checked="checked=>toggle(rule.id,checked)"/>
    <div class="service-name"><strong>{{rule.name||rule.domain}}</strong><small>{{rule.domain}}:{{rule.listen_port}} · {{rule.enabled?'已启用':'已停用'}}</small></div>
    <div v-if="!rulesOnly" class="service-info"><n-tag size="small" :type="effective(rule)==='block'?'success':effective(rule)==='detect'?'warning':'default'">{{modes[effective(rule)]||'未知'}} · {{inherited(rule)?'继承全局':'独立配置'}}</n-tag><small>规则组：{{rule.security?.waf_profile_id||'继承全局'}} · 地域：{{rule.security?.china_only?'仅中国大陆（含例外）':'不限'}} · 限流：{{rule.security?.rate_limit?.enabled?'开启':'关闭'}} · 并发限制：{{rule.security?.conn_limit?.enabled?'开启':'关闭'}}</small></div>
    <div v-else class="service-info"><small>规则例外 {{rule.security?.waf_exceptions?.length||0}} 条 · 上传路径 {{rule.security?.waf_large_body_paths?.length||0}} 条</small><small v-for="e in rule.security?.waf_exceptions||[]" :key="e.path+' '+e.rule_id">{{e.path}} · {{e.rule_id}}</small><small v-for="path in rule.security?.waf_large_body_paths||[]" :key="path">上传：{{path}}</small></div>
    <router-link :to="{name:'proxies',query:{edit:String(rule.id),section:rulesOnly?'waf':'ip'}}">编辑策略 →</router-link>
   </div>
  </n-spin>
 </div>
</template>
<style scoped>
.security-services{display:grid;gap:12px;min-width:0}.service-head,.service-row{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}.service-row{padding:12px 0;border-bottom:1px solid var(--fonu-border)}.service-name,.service-info{display:grid;gap:5px;min-width:0;overflow-wrap:anywhere}.service-info{flex:1;min-width:180px}.service-name small,.service-info small,.service-head{font-size:12px;color:var(--fonu-text-secondary)}.service-row a{color:var(--fonu-primary);text-decoration:none;white-space:nowrap}
</style>
