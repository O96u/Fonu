<template>
  <div class="service-row" :class="{'service-row--child':child,'service-row--card':card,'service-row--group':!!summary}">
    <div class="service-identity">
      <ServiceFavicon :rule-id="rule.id" :revision="rule.updated_at"/>
      <div class="service-identity__body">
        <template v-if="summary">
          <button class="service-name summary-identity" :title="name" type="button" :aria-expanded="summary.expanded" @click="emit('expand')">
            <span class="summary-name">{{name}}</span><n-icon :component="summary.expanded?ChevronDownOutline:ChevronForwardOutline"/>
            <small>{{summary.count}} 条独立规则 · {{summary.domains}} 个域名</small>
          </button>
        </template>
        <template v-else>
        <button v-if="!child" class="service-name" :title="name" type="button" @click="emit('detail')">{{ name }}</button>
        <div class="service-hosts">
          <a class="primary-host" :href="accessUrl(rule,hosts[0]||rule.domain)" target="_blank" rel="noopener noreferrer" :title="accessUrl(rule,hosts[0]||rule.domain)">{{ accessUrl(rule,hosts[0]||rule.domain).replace(/^https?:\/\//, '') }}</a>
          <a class="open-link" :href="accessUrl(rule,hosts[0]||rule.domain)" target="_blank" rel="noopener noreferrer" title="在新窗口打开（含监听端口）" aria-label="在新窗口打开"><n-icon :component="OpenOutline"/></a>
          <n-button size="tiny" quaternary aria-label="复制链接" title="复制链接" @click="emit('copy-link',accessUrl(rule,hosts[0]||rule.domain))"><template #icon><n-icon :component="CopyOutline"/></template></n-button>
          <n-popover v-if="hosts.length>1" trigger="click" placement="bottom-start">
            <template #trigger><n-button size="tiny" quaternary>+{{ hosts.length-1 }} 域名</n-button></template>
            <div class="host-popover" v-for="host in hosts" :key="host"><a :href="accessUrl(rule,host)" target="_blank" rel="noopener noreferrer">{{host}}</a><n-button size="tiny" quaternary @click="emit('copy-link',accessUrl(rule,host))">复制</n-button></div>
          </n-popover>
        </div>
        </template>
      </div>
    </div>
    <div class="service-target"><span :title="rule.upstream">{{ rule.upstream }}</span><small v-if="!summary&&rule.security?.path_access?.enabled" :title="rule.security.path_access.rules?.map(r=>r.path).join(' · ')">路径限制：{{rule.security.path_access.rules?.map(r=>r.path).join(' · ')}}</small><small v-if="summary" :title="summary.listen">{{summary.listen}}</small><small v-else>{{ rule.listen_port }} · {{ rule.https_enabled?'HTTPS':'HTTP' }} · {{ rule.listen_ipv4?'IPv4':'' }}{{ rule.listen_ipv4&&rule.listen_ipv6?'/':'' }}{{ rule.listen_ipv6?'IPv6':'' }}</small></div>
    <button type="button" class="service-visitors" :title="summary?'各独立规则近期访问 IP 数相加，非全局去重':'近期访问 IP 数（非实时 TCP 连接数）'" @click="summary?emit('expand'):emit('detail')"><n-icon :component="PeopleOutline"/><span v-if="card">近期 IP</span><span>{{ traffic?.connections??'—' }}</span></button>
    <ProxyCardTraffic v-if="card" class="service-card-traffic" :upload-rate="traffic?.upload_rate" :download-rate="traffic?.download_rate" :upload-total="traffic?.upload_total" :download-total="traffic?.download_total"/>
    <div v-if="!card" class="service-rate"><span>↑ {{ traffic?formatRate(traffic.upload_rate):'—' }}</span><span>↓ {{ traffic?formatRate(traffic.download_rate):'—' }}</span></div>
    <div v-if="!card" class="service-total"><span :title="formatExactBytes(traffic?.upload_total)">↑ {{ traffic?formatTrafficTotal(traffic.upload_total):'—' }}</span><span :title="formatExactBytes(traffic?.download_total)">↓ {{ traffic?formatTrafficTotal(traffic.download_total):'—' }}</span></div>
    <div class="service-security" :title="tags.map(tag=>securityLabel(tag)).join(' · ') || '未设置安全策略'">
      <span v-for="tag in visibleTags" :key="tag" class="security-chip" :class="'security-chip--'+tagTone(tag)">{{securityLabel(tag)}}</span>
      <span v-if="tags.length>visibleTags.length" class="security-chip security-chip--more">+{{tags.length-visibleTags.length}}</span>
      <span v-if="!tags.length" class="security-none">—</span>
    </div>
    <div class="service-status"><span v-if="summary" class="group-enabled" :class="{'group-enabled--active':summary.enabled>0}" :title="`${summary.enabled} / ${summary.count} 条规则已启用`"><strong>{{summary.enabled}} / {{summary.count}}</strong><small>启用</small></span><n-switch v-else size="small" :value="rule.enabled" :loading="busy" :disabled="toggleLocked" :aria-label="rule.enabled?'停用规则':'启用规则'" @update:value="emit('toggle',$event)"/></div>
    <div class="service-actions">
      <template v-if="!summary">
      <n-button size="small" quaternary title="详情" aria-label="详情" @click="emit('detail')"><template #icon><n-icon :component="InformationCircleOutline"/></template></n-button>
      <n-button size="small" quaternary title="复制规则" aria-label="复制规则" @click="emit('duplicate')"><template #icon><n-icon :component="CopyOutline"/></template></n-button>
      <n-button size="small" quaternary title="编辑规则" aria-label="编辑规则" @click="emit('edit')"><template #icon><n-icon :component="CreateOutline"/></template></n-button>
      </template>
      <n-button v-else size="small" quaternary :aria-label="summary.expanded?'收起规则':'展开规则'" @click="emit('expand')">{{summary.expanded?'收起规则':'展开规则'}}</n-button>
      <n-dropdown trigger="click" :options="menu" @select="selectAction"><n-button size="small" quaternary title="更多操作" aria-label="更多操作"><template #icon><n-icon :component="EllipsisHorizontalOutline"/></template></n-button></n-dropdown>
    </div>
  </div>
</template>
<script setup lang="ts">
import {computed,h} from 'vue'
import {NButton,NDropdown,NIcon,NPopover,NSwitch,type DropdownOption} from 'naive-ui'
import {PeopleOutline,CopyOutline,CreateOutline,InformationCircleOutline,EllipsisHorizontalOutline,OpenOutline,ChevronDownOutline,ChevronForwardOutline} from '@vicons/ionicons5'
import type {ProxyRule,ProxyTraffic,ProxyBusinessGroup} from '../../api/types'
import {formatTrafficTotal,formatExactBytes,formatRate} from '../../utils/format'
import ServiceFavicon from '../ServiceFavicon.vue'
import ProxyCardTraffic from './ProxyCardTraffic.vue'
const props=defineProps<{rule:ProxyRule;name:string;hosts:string[];tags:string[];traffic?:ProxyTraffic;child?:boolean;card?:boolean;summary?:{count:number;domains:number;enabled:number;listen:string;expanded:boolean};busy:boolean;toggleLocked:boolean;groups:ProxyBusinessGroup[];groupId:number;accessUrl:(r:ProxyRule,h:string)=>string}>()
const emit=defineEmits<{expand:[];detail:[];edit:[];duplicate:[];delete:[];toggle:[value:boolean];assign:[id:number];'copy-link':[url:string]}>()
const visibleTags=computed(()=>props.tags.slice(0,props.card?3:2))
function securityLabel(tag:string){return ({Auth:"认证",CN:"大陆 IP",IP:"IP 控制",Limit:"限流"} as Record<string,string>)[tag]||tag}
function tagTone(tag:string){return tag==="WAF 拦截"?"protect":tag==="WAF 仅检测"?"access":tag==="WAF 关闭"||tag==="WAF 未确认"||tag==="服务停用"?"more":tag==="Auth"?"auth":tag==="CN"||tag==="IP"||tag==="路径限制"?"access":tag==="Limit"?"traffic":"protect"}
const menu=computed<DropdownOption[]>(()=>[{label:'移至未分组',key:'group:0',disabled:props.groupId===0},...props.groups.map(g=>({label:'移至 '+g.name,key:'group:'+g.id,disabled:g.id===props.groupId})),...(props.summary?[]:[{type:'divider' as const,key:'divider'},{label:()=>h('span',{style:{color:'var(--fonu-error)'}},'删除规则'),key:'delete'}])])
function selectAction(key:string|number){if(key==='delete')emit('delete');else if(String(key).startsWith('group:'))emit('assign',Number(String(key).slice(6)))}
</script>
<style scoped>
.service-row{display:grid;grid-template-columns:minmax(150px,1.5fr) minmax(120px,1.35fr) 54px minmax(86px,.75fr) minmax(78px,.7fr) minmax(80px,.65fr) 48px 112px;align-items:center;gap:8px;padding:12px 10px;min-width:0}
 .service-identity{display:flex;align-items:center;gap:9px;min-width:0}.service-identity__body{min-width:0;flex:1}
.service-identity :deep(.service-favicon){width:34px;height:34px;border-radius:8px}.service-identity :deep(.service-favicon img){width:26px;height:26px}
.service-name{display:block;max-width:100%;text-align:left;border:0;background:none;padding:0;color:var(--fonu-text);font:inherit;font-weight:650;cursor:pointer;overflow-wrap:anywhere}
.service-hosts{display:flex;align-items:center;flex-wrap:wrap;gap:2px;min-width:0;font-size:12px}.service-hosts a,.host-popover a{color:var(--fonu-brand-text);text-decoration:none;overflow-wrap:anywhere;min-width:0}.service-hosts a:hover,.host-popover a:hover{text-decoration:underline}
.service-target{display:grid;gap:3px;min-width:0;font-size:12px;color:var(--fonu-text-secondary);overflow-wrap:anywhere}.service-target small{font-size:10px}
.service-visitors{display:flex;align-items:center;gap:5px;justify-content:flex-start;background:none;border:0;color:var(--fonu-text);cursor:pointer;font:inherit;font-size:12px;padding:0}
.service-rate,.service-total{display:grid;gap:3px;font-size:11px;line-height:1.4;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}.service-rate span:first-of-type{color:var(--fonu-brand-text)}.service-rate span:last-child{color:var(--fonu-chart-secondary)}.service-total{color:var(--fonu-text-secondary)}
.service-security{display:flex;gap:3px;flex-wrap:wrap;font-size:11px;color:var(--fonu-text-secondary)}.security-chip{font-size:10px;line-height:1.4;white-space:nowrap;padding:3px 6px;border-radius:5px;background:var(--fonu-bg-muted);color:var(--fonu-text-secondary)}.security-chip--auth,.security-chip--access{background:var(--fonu-brand-soft);color:var(--fonu-brand-text)}.security-chip--traffic,.security-chip--protect{background:var(--fonu-bg-muted);color:var(--fonu-text-secondary)}.security-chip--more{font-weight:600}.security-none{color:var(--fonu-text-muted)}.service-hosts .open-link{display:inline-flex;align-items:center;justify-content:center;width:22px;height:22px;flex:0 0 22px;color:var(--fonu-text-secondary);border-radius:4px}.service-hosts .open-link:hover{color:var(--fonu-brand-text);background:var(--fonu-brand-soft)}
.service-actions{display:flex;align-items:center;justify-content:flex-end;gap:1px;flex-wrap:wrap}.service-actions :deep(.n-button){width:26px;padding:0}
.host-popover{display:flex;align-items:center;gap:6px;overflow-wrap:anywhere;max-width:320px}
.service-row--child{background:var(--fonu-surface)}.service-row--child .service-identity{padding-left:12px}.service-row--child .service-identity :deep(.service-favicon){width:24px;height:24px;border-radius:6px}.service-row--child .service-identity :deep(.service-favicon img){width:18px;height:18px}
.service-row--card{grid-template-columns:minmax(0,1fr) minmax(0,auto);grid-template-rows:auto auto 1fr auto auto;gap:8px;padding:12px;min-height:216px}.service-row--card .service-identity{grid-column:1;align-items:flex-start;min-height:48px;align-self:start}.service-row--card .service-identity :deep(.service-favicon){flex:0 0 34px;width:34px;height:34px;margin-top:1px}.service-row--card .service-name{white-space:nowrap;overflow:hidden;text-overflow:ellipsis;line-height:20px}.service-row--card .service-hosts{flex-wrap:nowrap;align-items:center;min-height:23px}.service-hosts .primary-host{display:block;flex:1 1 auto;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;overflow-wrap:normal}.service-hosts :deep(.n-button){flex-shrink:0}.service-row--card .service-hosts :deep(.n-button){width:22px;padding:0}.service-row--card .service-hosts .open-link{width:20px;flex-basis:20px}.service-row--card .service-status{align-self:start;margin-top:8px}.service-row--card .service-status{grid-column:2;grid-row:1}.service-row--card .service-target{grid-column:1/-1}.service-row--card .service-visitors{grid-column:1}.service-row--card .service-security{grid-column:2;justify-content:flex-end}.service-row--card .service-rate{grid-column:1}.service-row--card .service-total{grid-column:2;text-align:right}.service-row--card .service-actions{grid-column:1/-1;border-top:1px solid var(--fonu-border);padding-top:6px}
/* List mode remains a dense list at common fnOS window sizes.
   Explicit areas prevent CSS auto-placement from creating empty rows. */
@container proxy-workspace (max-width:960px){
 .service-row:not(.service-row--card){
  grid-template-columns:minmax(0,1.4fr) minmax(0,1.2fr) minmax(66px,.55fr) minmax(66px,.6fr) 112px;
  grid-template-areas:"identity target rate total status" "identity target visitors security actions";
  grid-template-rows:auto auto;gap:5px 10px;padding:10px;align-content:center;
 }
 .service-row:not(.service-row--card) .service-identity{grid-area:identity;min-width:0}
 .service-row:not(.service-row--card) .service-target{grid-area:target}
 .service-row:not(.service-row--card) .service-visitors{grid-area:visitors}
 .service-row:not(.service-row--card) .service-rate{grid-area:rate}
 .service-row:not(.service-row--card) .service-total{grid-area:total}
 .service-row:not(.service-row--card) .service-security{grid-area:security;justify-content:flex-start}
 .service-row:not(.service-row--card) .service-status{grid-area:status;justify-self:end}
 .service-row:not(.service-row--card) .service-actions{grid-area:actions;flex-wrap:nowrap}
 .service-row:not(.service-row--card) .service-hosts{flex-wrap:nowrap}
 .service-row:not(.service-row--card) .service-target>span{overflow-wrap:anywhere}
}
@container proxy-workspace (max-width:640px){
 .service-row:not(.service-row--card){
  grid-template-columns:minmax(0,1fr) minmax(0,1fr) 112px;
  grid-template-areas:"identity identity status" "target target security" "rate total actions" "visitors visitors actions";
  grid-template-rows:auto auto auto auto;gap:4px 8px;padding:9px;
 }
 .service-row:not(.service-row--card) .service-security{justify-content:flex-end}
 .service-row:not(.service-row--card) .service-rate,.service-row:not(.service-row--card) .service-total{display:flex;flex-wrap:wrap;gap:2px 6px}
 .service-row:not(.service-row--card) .service-actions{align-self:center}
}
@container proxy-workspace (max-width:380px){
 .service-row:not(.service-row--card){
  grid-template-columns:minmax(0,1fr) 112px;
  grid-template-areas:"identity status" "target target" "rate total" "visitors security" "actions actions";
  grid-template-rows:auto;gap:5px;
 }
 .service-row:not(.service-row--card) .service-rate,.service-row:not(.service-row--card) .service-total{display:grid;gap:2px}
 .service-row:not(.service-row--card) .service-identity :deep(.service-favicon){width:26px;height:26px}
 .service-row:not(.service-row--card) .service-identity{gap:5px}
}
/* Compact card: all cells have explicit placement, with no auto-grid
   row expansion or ambiguous rate/total labels. */
.service-row--card{grid-template-columns:minmax(0,1fr) minmax(0,1fr);grid-template-rows:auto auto auto auto auto;grid-template-areas:"identity status" "target target" "visitors security" "traffic traffic" "actions actions";gap:7px 10px;padding:10px 12px;min-height:0;height:100%;box-sizing:border-box;align-content:start;grid-template-rows:auto 1fr auto auto auto}
.service-row--card .service-identity{grid-area:identity;min-height:0;grid-column:1/-1;display:grid;grid-template-columns:34px minmax(0,1fr);gap:5px 8px;align-items:start;padding:0}.service-row--card .service-identity__body{display:contents}.service-row--card .service-identity :deep(.service-favicon){grid-column:1;grid-row:1}.service-row--card .service-name{grid-column:2;grid-row:1;align-self:start;margin-right:48px}.service-row--card .service-hosts{grid-column:1/-1;grid-row:2;width:100%;min-height:22px}
.service-row--card .service-status{grid-area:status;justify-self:end;margin-top:2px;z-index:1}
.service-row--card .service-target{grid-area:target;padding-bottom:6px;border-bottom:1px solid var(--fonu-border)}.service-row--card .service-target small{font-size:11px}
.service-row--card .service-visitors{grid-area:visitors;color:var(--fonu-text-secondary);font-size:11px}
.service-row--card .service-security{grid-area:security;justify-content:flex-end;min-width:0;align-items:center}
.service-row--card .service-card-traffic{grid-area:traffic}
.service-row--card .service-actions{grid-area:actions;padding-top:4px;align-self:end}
.card-metric-label{font-size:11px;color:var(--fonu-text-secondary);font-weight:400}
.service-row--card .service-name{max-width:100%}
.service-row--card .service-hosts .primary-host{flex:1 1 auto}
@container proxy-workspace (max-width:380px){.service-row--card{gap:6px;padding:9px}.service-row--card .service-name{margin-right:44px}}
.service-row--child .service-identity{padding-left:0}.service-row--child .service-hosts{gap:3px}.service-row--child .service-rate,.service-row--child .service-total{white-space:nowrap}.service-row--child .service-security{align-items:center}.service-row--child .service-actions{justify-content:flex-end}
@container proxy-workspace (min-width:641px) and (max-width:960px){.service-row--child:not(.service-row--card){grid-template-columns:minmax(0,1.45fr) minmax(0,1.15fr) minmax(72px,.55fr) minmax(76px,.6fr) 112px;grid-template-areas:"identity target rate total status" "security security visitors visitors actions";grid-template-rows:auto auto;gap:6px 10px}.service-row--child:not(.service-row--card) .service-security{justify-content:flex-start}}
.service-row--group .summary-identity{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:center;gap:3px 5px;width:100%;white-space:normal;min-width:0}
.summary-identity .summary-name{overflow-wrap:anywhere;min-width:0}.summary-identity .n-icon{font-size:12px;color:var(--fonu-text-secondary)}
.summary-identity small{grid-column:1/-1;font-size:11px;line-height:1.45;color:var(--fonu-text-secondary);font-weight:400}
.group-enabled{display:grid;justify-items:end;gap:2px;font-size:11px;line-height:1.3;color:var(--fonu-text-secondary);font-variant-numeric:tabular-nums;white-space:nowrap}
.group-enabled strong{font-size:12px}.group-enabled small{font-size:10px}.group-enabled--active strong{color:var(--fonu-brand-text)}
.service-row--group .service-actions :deep(.n-button:first-child){width:auto;padding:0 5px}
.service-row--card.service-row--group .summary-identity{margin-right:56px;width:auto;overflow:visible;line-height:1.4}
.service-row--card.service-row--group .service-identity{min-height:0}
.service-row--card.service-row--group .service-target{align-content:start}
.service-row--group .service-security .security-chip:first-child{max-width:100%}
</style>
