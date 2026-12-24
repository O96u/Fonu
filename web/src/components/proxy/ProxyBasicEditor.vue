<template>
  <n-form label-placement="top" class="basic-editor">
    <section class="editor-section">
      
      <div v-if="copySource" class="source-note"><n-icon :component="CopyOutline"/><div><strong>复制来源：{{copySource.name||copySource.domain}}</strong><small>{{copySource.domain}} · {{copySource.upstream}}</small><small>请填写新域名。访问认证凭据不会复制；未迁移的历史手动配置不可复制。其他安全策略可独立修改。</small></div></div>
      <div class="field-grid">
        <n-form-item label="服务名称"><ProxyDraftInput :value="form.name" :maxlength="100" label="服务名称" placeholder="例如：飞牛影视" @update:value="emit('patch',{name:$event})"/></n-form-item>
        <n-form-item label="业务分组"><n-select :value="businessGroup" :options="businessOptions" @update:value="emit('business',$event)"/></n-form-item>
      </div>
      <n-form-item label="前端域名" required>
        <div class="field-stack"><ProxyDraftInput :value="form.hostsSelected.join('\n')" type="textarea" :rows="3" label="前端域名" placeholder="s.example.com&#10;api.example.com&#10;example.com:6893" @update:value="emit('patch',{hostsSelected:$event.split(/\r?\n/)})"/><n-select :value="null" filterable clearable :loading="ddnsHostsLoading" :options="hostSelectOptions" :filter="filterDdnsHostOption" placeholder="从 DDNS 选择域名（可选）" @update:value="appendHost" @focus="emit('loadHosts')"/>
          <small>每行一个域名，可包含端口。无需回车确认，每个域名创建独立规则。</small>
          <small v-if="form.hostsSelected.filter(h=>h.trim()).length>1" class="domain-count">本次涉及 {{form.hostsSelected.filter(h=>h.trim()).length}} 条独立规则</small>
        </div>
      </n-form-item>
        <div class="field-grid"><n-form-item label="监听端口" required><n-input-number :value="form.listen_port" :min="1" :max="65535" @update:value="emit('patch',{listen_port:$event??0})"/></n-form-item><n-form-item label="IP 协议"><div class="ip-options"><n-checkbox :checked="form.listen_ipv4" @update:checked="emit('patch',{listen_ipv4:$event})">IPv4</n-checkbox><n-checkbox :checked="form.listen_ipv6" @update:checked="emit('patch',{listen_ipv6:$event})">IPv6</n-checkbox></div></n-form-item></div>
      <n-alert v-if="lowPorts.length" type="warning" :bordered="false" data-testid="low-port-warning">监听 {{lowPorts.join('、')}} 需要系统低端口绑定权限。普通 FPK 建议使用空闲的非特权端口；必须直接监听低端口时，可使用对应 Root 版（仍需端口未被占用）。实际权限以保存时的监听结果为准。</n-alert>
      <n-form-item label="目标地址" required><div class="field-stack"><ProxyDraftInput :value="form.upstream" label="目标地址" placeholder="http://192.168.1.100:8005" @update:value="emit('patch',{upstream:$event})"/><small>支持 HTTP / HTTPS 内网服务。无需连接测试即可保存。</small><div class="target-action"><n-button size="small" :disabled="!validTarget" @click="openTarget">在浏览器打开目标</n-button><small>仅测试当前浏览器能否访问，不代表 Fonu 后端连通。</small></div></div></n-form-item>
      <n-form-item label="代理范围">
        <div class="field-stack">
          <n-radio-group :value="form.path_access_enabled?'path':'all'" @update:value="emit('patch',{path_access_enabled:$event==='path'})">
            <n-space><n-radio value="all">全部路径</n-radio><n-radio value="path">指定路径</n-radio></n-space>
          </n-radio-group>
          <small v-if="!form.path_access_enabled">代理目标服务的全部路径。共用端口的多个应用可选择指定路径，避免暴露其他服务。</small>
          <div v-else class="path-panel">
            <div class="path-header"><span>允许路径</span><span>匹配方式</span><span></span></div>
            <div v-for="(row,index) in form.path_access_rules" :key="index" class="path-row">
              <ProxyDraftInput :value="row.path" :label="'允许路径 '+(index+1)" placeholder="/music/" @update:value="patchPath(index,{path:$event})"/>
              <n-select :value="row.match" :options="matchOptions" @update:value="patchPath(index,{match:$event})"/>
              <n-button quaternary :disabled="form.path_access_rules.length===1" aria-label="删除路径" @click="removePath(index)"><template #icon><n-icon :component="TrashOutline"/></template></n-button>
            </div>
            <n-button dashed block :disabled="form.path_access_rules.length>=64" @click="addPath">+ 添加路径</n-button>
            <small>前缀匹配按完整路径分段匹配，精确匹配仅允许所填路径。路径保持原样转发，拒绝异常编码与分隔符。</small>
            <div class="option-row"><div><strong>根路径自动跳转</strong><small>访问 / 时跳转至第一条允许路径（仅 GET / HEAD）。</small></div><n-switch :value="form.path_root_redirect" @update:value="emit('patch',{path_root_redirect:$event})"/></div>
            <n-alert type="info" :bordered="false">其余路径返回 403，不会向上游发起请求。路径限制独立于 WAF 和 IP 白名单。启用或调整限制后，该监听端口的现有连接可能需要重连。</n-alert>
          </div>
          <div class="path-example" data-testid="path-access-example">
            <strong>访问示例</strong>
            <template v-if="form.path_access_enabled">
              <small>例如共用端口的飞牛音乐：目标地址 http://192.168.1.100:5666，允许路径 /music/（前缀匹配）。</small>
              <template v-if="previewPath"><small>外部访问（允许）</small><span class="example-url">{{previewBase}}{{previewPath}}</span><small>转发至上游</small><span class="example-url">{{previewTarget}}{{previewPath}}</span><small>根路径：{{form.path_root_redirect?'跳转至 '+previewPath:rootAllowed?'允许代理':'403 禁止访问'}}；其他未匹配路径：403。</small></template>
              <small v-else>填写有效路径后，将展示当前配置的访问地址与上游地址。</small>
            </template>
            <template v-else><small>外部访问</small><span class="example-url">{{previewBase}}/</span><small>转发至上游</small><span class="example-url">{{previewTarget}}/</span></template>
          </div>
        </div>
      </n-form-item>
        <div class="option-row"><div><strong>启用 HTTPS</strong><small>使用匹配前端域名的有效证书。</small></div><n-switch :value="form.https_enabled" @update:value="emit('patch',{https_enabled:$event})"/></div>
        <div class="option-row"><div><strong>HTTP 跳转 HTTPS</strong><small>将 HTTP 请求跳转至 HTTPS。</small></div><n-switch :value="form.http_redirect" :disabled="!form.https_enabled" @update:value="emit('patch',{http_redirect:$event})"/></div>
      <div class="option-row"><div><strong>启用规则</strong><small>保存后应用该独立代理规则。</small></div><n-switch :value="form.enabled" @update:value="emit('patch',{enabled:$event})"/></div>
      <div v-if="form.https_enabled" class="section-tip"><n-icon :component="LockClosedOutline"/><div class="field-stack"><span>证书根据域名自动匹配。以下为证书列表预览，最终以服务器实际证书校验为准。</span><small v-if="certificatesLoading">正在读取证书…</small><small v-else-if="certificatesError">暂时无法读取证书列表，请稍后重试。</small><template v-else><small v-if="!certificatePreview.length">填写前端域名后查看匹配状态。</small><div v-for="item in certificatePreview" :key="item.host"><strong>{{item.host}}</strong><small v-if="item.cert">候选证书：{{item.cert.name || item.cert.domain}} · 到期 {{item.cert.expires_at?.slice(0,10)}}</small><small v-else>证书列表中没有未过期的匹配证书</small></div></template><router-link :to="{name:'certificates'}" target="_blank" rel="noopener noreferrer">打开证书管理（申请或导入）</router-link></div></div>
    </section>
  </n-form>
</template>
<script setup lang="ts">
import {computed} from 'vue'
import ProxyDraftInput from './ProxyDraftInput.vue'
import {NForm,NFormItem,NInputNumber,NSelect,NCheckbox,NSwitch,NButton,NIcon,NAlert,NRadio,NRadioGroup,NSpace,type SelectGroupOption} from 'naive-ui'
import {CopyOutline,LockClosedOutline,TrashOutline} from '@vicons/ionicons5'
import type {CertificateRecord,ProxyRule,PathAccessRule} from '../../api/types'
import type {DdnsHostSelectOption} from '../../utils/ddnsHosts'
import {previewProxyCertificates} from '../../utils/proxyCertificates'
interface BasicDraft {name:string;hostsSelected:string[];listen_port:number;listen_ipv4:boolean;listen_ipv6:boolean;https_enabled:boolean;http_redirect:boolean;tls_min_13_only:boolean;upstream:string;enabled:boolean;path_access_enabled:boolean;path_access_rules:PathAccessRule[];path_root_redirect:boolean}
const props=defineProps<{certificates:CertificateRecord[];certificatesLoading:boolean;certificatesError:boolean;form:BasicDraft;businessGroup:number;businessOptions:{label:string;value:number}[];copySource:ProxyRule|null;ddnsHostsLoading:boolean;hostSelectOptions:SelectGroupOption[];filterDdnsHostOption:(pattern:string,option:DdnsHostSelectOption)=>boolean}>()
const emit=defineEmits<{patch:[value:Partial<BasicDraft>];loadHosts:[];business:[value:number]}>()
const matchOptions=[{label:'前缀匹配',value:'prefix'},{label:'精确匹配',value:'exact'}]
function patchPath(index:number,patch:Partial<PathAccessRule>){emit('patch',{path_access_rules:props.form.path_access_rules.map((r,i)=>i===index?{...r,...patch}:r)})}
function addPath(){emit('patch',{path_access_rules:[...props.form.path_access_rules,{path:'',match:'prefix'}]})}
function removePath(index:number){emit('patch',{path_access_rules:props.form.path_access_rules.filter((_,i)=>i!==index)})}
const previewBase=computed(()=>{const host=props.form.hostsSelected.find(h=>h.trim())?.trim()||'example.com';const protocol=props.form.https_enabled?'https':'http';const port=props.form.listen_port;return protocol+'://'+host+(!/:\d+$/.test(host)&&port&&port!==(protocol==='https'?443:80)?':'+port:'')})
const previewTarget=computed(()=>props.form.upstream.trim().replace(/\/$/,'')||'http://192.168.1.100:5666')
const previewPath=computed(()=>{const path=props.form.path_access_rules[0]?.path.trim();return path?.startsWith('/')?path:''})
const rootAllowed=computed(()=>props.form.path_access_rules.some(r=>r.match==='exact'&&r.path.trim()==='/'))
function appendHost(value:string|null){if(!value)return;const hosts=props.form.hostsSelected.filter(h=>h.trim());if(!hosts.some(h=>h.trim().toLowerCase()===value.toLowerCase()))emit('patch',{hostsSelected:[...hosts,value]})}
const lowPorts=computed(()=>{
 const ports=new Set<number>()
 if(props.form.listen_port>0&&props.form.listen_port<1024)ports.add(props.form.listen_port)
 for(const host of props.form.hostsSelected){const match=host.trim().match(/:(\d{1,5})$/);if(match){const port=Number(match[1]);if(port>0&&port<1024)ports.add(port)}}
 return [...ports].sort((a,b)=>a-b)
})
const certificatePreview=computed(()=>previewProxyCertificates(props.form.hostsSelected,props.certificates))
const validTarget=computed(()=>{try{const u=new URL(props.form.upstream);return ['http:','https:'].includes(u.protocol)&&!u.username&&!u.password}catch{return false}})
function openTarget(){if(validTarget.value)window.open(props.form.upstream,'_blank','noopener,noreferrer')}
</script>
<style scoped>
.basic-editor{width:100%;min-width:0}.editor-section{display:grid;gap:12px;text-align:left;min-width:0}.section-heading h3{margin:0;font-size:15px}.section-heading p{margin:5px 0 0;font-size:12px;color:var(--fonu-text-secondary)}.field-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}.field-stack{display:grid;gap:6px;width:100%;min-width:0}.field-stack small,.option-row small,.source-note small{display:block;font-size:12px;color:var(--fonu-text-secondary);line-height:1.5;overflow-wrap:anywhere}
.basic-editor :deep(.n-form-item){margin:0;min-width:0}.basic-editor :deep(.n-input-number),.basic-editor :deep(.n-select){width:100%;min-width:0}.domain-count{color:var(--fonu-brand-text)!important}.source-note,.section-tip{display:flex;align-items:flex-start;gap:8px;border:1px solid var(--fonu-border);border-radius:8px;background:var(--fonu-bg-muted);padding:12px;font-size:12px;line-height:1.6;overflow-wrap:anywhere}.source-note strong{display:block;font-size:13px}.source-note :deep(.n-icon),.section-tip :deep(.n-icon){font-size:17px;color:var(--fonu-brand-text);flex-shrink:0;margin-top:2px}
.option-row{display:flex;align-items:center;justify-content:space-between;gap:12px;border:1px solid var(--fonu-border);border-radius:8px;padding:12px;background:var(--fonu-bg)}.option-row strong{font-size:13px;font-weight:600}.option-row :deep(.n-switch){flex-shrink:0}.ip-options,.target-action{display:flex;gap:10px;align-items:center;flex-wrap:wrap}.target-action small{flex:1 1 180px}
@container proxy-editor(max-width:520px){.field-grid{grid-template-columns:1fr;gap:2px}.editor-section{gap:10px}}
.path-panel,.path-example{display:grid;gap:8px;border:1px solid var(--fonu-border);border-radius:8px;padding:12px;background:var(--fonu-bg-muted);min-width:0}.path-header,.path-row{display:grid;grid-template-columns:minmax(0,1fr) minmax(108px,132px) 32px;align-items:center;gap:8px}.path-header{font-size:12px;color:var(--fonu-text-secondary)}.example-url{font-size:12px;color:var(--fonu-brand-text);overflow-wrap:anywhere}.path-example strong{font-size:13px}
@container proxy-editor(max-width:380px){.path-header,.path-row{grid-template-columns:minmax(0,1fr) 100px 28px;gap:4px}.path-panel,.path-example{padding:8px}}
</style>
