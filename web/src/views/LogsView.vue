<template>
  <PageHeader v-if="!props.securityOnly" title="日志中心" description="运行记录、访问请求与异常排查">
    <template #actions><n-button size="small" :loading="summaryLoading || loading" @click="refreshAll(true)">刷新全部</n-button></template>
  </PageHeader>
  <div class="log-workspace">
    <div v-if="!props.securityOnly" class="log-source-grid">
      <button v-for="item in sourceCards" :key="item.key" type="button" class="log-source" :data-testid="'log-source-'+item.key" :class="{ 'is-active': tab === item.key }" :aria-pressed="tab === item.key" @click="selectSource(item.key)">
        <span class="source-heading"><n-icon :component="item.icon" />{{ item.label }}<n-icon v-if="tab === item.key" :component="CheckmarkCircleOutline" class="source-check" /></span>
        <strong v-if="summary[item.key] && (!summary[item.key].error || summary[item.key].counted_at)">{{ summary[item.key].count.toLocaleString() }}</strong>
        <strong v-else>—</strong>
        <small :title="summary[item.key]?.error ? summary[item.key].error+(summary[item.key].counted_at?' · 上次成功 '+formatLogTime(summary[item.key].counted_at,{timeZone:logTimeZone}):'') : undefined">{{ summary[item.key]?.error ? (summary[item.key].counted_at?'上次成功统计 · 可重试':'统计失败 · 可重试') : summaryLoading && !summary[item.key] ? '统计中…' : '留存记录' }}</small>
      </button>
    </div>
    <div v-if="!props.securityOnly" class="summary-caption"><span>{{ summaryError || (summaryAt ? '统计更新于 '+formatLogTime(summaryAt,{timeZone:logTimeZone}) : '正在统计日志') }}</span><span>统计范围：留存日志与 WAF 事件库</span></div>
    <FonuCard flush class="logs-card">
      <div class="log-workspace-head">
        <div><strong>{{ sourceCards.find(item => item.key === tab)?.label }}</strong><small>{{ sourceDescriptions[tab] }}</small></div>
        <div class="log-head-actions">
          <n-button v-if="tab==='waf'" size="small" secondary @click="toggleGroups">{{ groupsOpen?'收起命中分析':'命中分析' }}</n-button>
          <n-button size="small" type="error" secondary :loading="clearingLogs" :disabled="exporting" @click="confirmClearLogs">清空{{tab==='waf'?' WAF 日志':sourceCards.find(item=>item.key===tab)?.label}}</n-button>
          <n-button size="small" :loading="exporting" :disabled="loading || !activeRows.length" @click="exportHistory">导出筛选结果</n-button>
          <n-button size="small" :type="autoRefresh ? 'primary' : 'default'" secondary @click="autoRefresh = !autoRefresh">{{ autoRefresh ? '自动刷新已开启' : '自动刷新' }}</n-button>
        </div>
      </div>
      <div v-if="tab==='waf'&&groupsOpen" class="waf-review-groups">
        <div class="filter-row"><strong>最近 24 小时 · 高频命中组</strong><n-button size="small" :loading="groupsLoading" @click="loadGroups">刷新分析</n-button></div>
        <p class="filter-note">按服务、入口、请求方法、脱敏路径、命中规则及字段和策略归组。仅用于辅助审核，不代表已确认误报；不会自动放行。最多展示 30 组。隐藏字段后的编号仅在同一服务和进程生命周期内可比。</p>
        <p v-if="groups&&!groupsError" class="filter-note">近 24 小时生产告警 {{groups.total}} 条，预计拦截 {{groups.predicted}} 条（其中待审核 {{groups.pending}} 条），判断未知 {{groups.unknown}} 条。预计拦截已扣除白名单，仅反映告警样本，不能推算全站误拦率。</p>
        <p v-if="groupsError" class="filter-note">{{groupsError}}</p>
        <p v-else-if="groups&&!groups.groups.length" class="filter-note">暂无生产事件。</p>
        <div v-if="ruleRollups.length" class="filter-note">
          <strong>同服务同规则汇总（跨路径）</strong>
          <p>基于当前返回的命中组；{{groups?.has_more?'仅覆盖部分命中组，':'覆盖本次返回范围，'}}多规则事件可分别计入不同规则，不代表独立攻击数。</p>
          <div v-for="item in ruleRollups" :key="item.key" class="filter-row"><span>{{item.service}} · 规则 {{item.ruleId}} · {{item.count}} 条 · {{item.groups}} 组</span><n-button size="tiny" text @click="openSameRule(item.serviceId,[item.ruleId])">查看相关事件</n-button></div>
        </div>
        <div v-for="g in groups?.groups||[]" :key="g.sample_id" class="waf-review-group">
          <div><strong>{{g.service||g.domain}} · {{g.method}} {{g.path||'—'}}</strong><small>{{g.rule_ids.filter(id=>id!==949110&&id!==949111).join(', ')||'—'}} · {{g.matches?.flatMap(m=>(m.targets||[]).map(t=>t.variable+(t.field?':'+t.field:'')+(t.tag?' #'+t.tag.slice(0,8):''))).join(' · ')||'未采集字段'}}</small><small>实际 {{g.action==='block'?'拦截':g.action==='whitelist'?'白名单放行':'仅检测'}} · 预计拒绝 {{g.would_block}} · 待审核 {{g.unreviewed}} · 误报 {{g.false_positive}} · 攻击 {{g.confirmed_attack}}</small><small v-if="g.source_ips!==undefined">{{g.source_ips}} 个来源 IP<span v-if="g.first_at_ms&&g.last_at_ms"> · {{formatLogTime(new Date(g.first_at_ms).toISOString(),{timeZone:logTimeZone})}} — {{formatLogTime(new Date(g.last_at_ms).toISOString(),{timeZone:logTimeZone})}}</span></small></div>
          <div><n-button v-if="g.sample_request_id" size="small" text @click="openRelatedAccess(g.sample_request_id)">样本访问日志</n-button><n-button size="small" @click="openGroup(g.sample_id)">{{g.count}} 条 · 查看记录</n-button><n-button v-if="g.rule_ids.some(id=>id>=911000&&id<=944999)" size="small" text @click="openSameRule(g.service_id,g.rule_ids)">查看同服务同规则</n-button><n-button v-if="g.service_id>0&&g.confirmed_attack===0&&g.rule_ids.some(isExceptionRule)" size="small" text @click="editWAFEvent(g)">排查 / 生成例外草稿</n-button></div>
        </div>
        <p v-if="groups?.has_more" class="filter-note">还有其他命中组，请使用下方日志筛选。</p>
      </div>
      <div class="history-filters">
        <div class="filter-row compact-filters" :class="{ 'compact-filters--access': tab==='access', 'compact-filters--waf': tab==='waf' }" data-testid="log-filters">
          <n-input v-if="tab==='waf'" v-model:value="current.ruleId" class="waf-rule-filter" placeholder="规则 ID" clearable />
          <n-input v-model:value="current.keyword" class="keyword" placeholder="关键词搜索" clearable />
          <n-input v-model:value="current.service" class="service-filter" :placeholder="tab==='access'?'服务或域名':tab==='system'?'模块名称':tab==='frp'?'隧道或来源':'服务或域名'" clearable />
          <n-input v-if="tab==='access'||tab==='waf'" v-model:value="current.ip" class="ip-filter" placeholder="客户端 IP" clearable />
          <n-select v-model:value="current.range" :options="rangeOptions" class="range-select" data-testid="log-range-select" />
          <n-select v-if="tab==='access'" v-model:value="current.status" :options="statusOptions" placeholder="全部状态" clearable class="status-select"/>
          <n-select v-else-if="tab!=='waf'" v-model:value="current.level" :options="levelOptions" placeholder="全部级别" clearable class="status-select"/>
          <n-select v-if="tab==='access'" v-model:value="current.kind" :options="kindOptions" placeholder="访问类型" clearable class="kind-filter" />
          <n-select v-if="tab==='waf'" v-model:value="current.kind" :options="wafActions" placeholder="全部结果" clearable class="kind-filter"/>
          <n-select v-if="tab==='waf'" v-model:value="current.review" :options="reviewOptions" placeholder="全部审核状态" clearable class="kind-filter"/>
          <div class="filter-actions"><n-button size="small" :loading="loading" @click="loadHistory()">刷新</n-button><n-button text size="small" @click="resetFilters">清除筛选</n-button></div>
        </div>
        <div v-if="current.range==='custom'" class="custom-range-row">
          <span>时间范围</span>
          <n-date-picker v-model:value="current.custom" type="datetimerange" start-placeholder="开始日期和时间" end-placeholder="结束日期和时间" clearable data-testid="log-custom-range"/>
        </div>
        <p v-if="tab==='access' && current.requestId" class="filter-note">正在查看 WAF 关联请求（仅匹配同一请求，未完成或已清理的访问日志可能暂不可见）。<n-button text size="small" @click="resetFilters">清除关联筛选</n-button></p>
         <p v-if="tab==='waf'&&current.groupId" class="filter-note">正在查看同一脱敏命中组的原始事件。<n-button text size="small" @click="resetFilters">清除分组筛选</n-button></p>
         <p v-if="tab==='waf' && current.serviceId" class="filter-note">当前仅查看独立规则 #{{current.serviceId}} 的事件。<n-button text size="small" @click="resetFilters">清除服务筛选</n-button></p>
         <p v-if="tab==='access' && current.kind" class="filter-note">拦截及扫描类型由日志字段推断，不代表已确认命中的具体规则。</p>
        <p v-if="current.range==='custom'" class="filter-note">自定义时间按当前浏览器时区输入，列表按 Fonu 设置的时区显示。</p>
      </div>
      <p v-if="tab==='waf'" class="filter-note">仅 Go 原生网关执行 WAF。独立测试监听的真实命中标记为「原生网关测试」；自检不写入日志。</p>
      <div v-if="tab==='waf'&&selectedWAF.length" class="filter-row waf-batch"><span>已选择 {{selectedWAF.length}} 条当前页记录</span><n-button size="small" :disabled="reviewingWAF" @click="batchReview('false_positive')">确认误报</n-button><n-button size="small" :disabled="reviewingWAF" @click="batchReview('confirmed_attack')">确认攻击</n-button><n-button size="small" text @click="selectedWAF=[]">取消选择</n-button></div>
      <div v-if="error" class="log-error"><span>{{ error }}</span><n-button size="small" @click="loadHistory()">重试</n-button></div>
      <div v-if="loading && !activeRows.length" class="log-loading"><n-spin size="small" /> 正在读取日志…</div>
      <template v-if="activeRows.length">
        <n-data-table v-if="tab==='system'" class="log-table" :columns="systemColumns" :data="systemLogs" :loading="loading" :bordered="false" :scroll-x="650" :row-class-name="systemRowClassName" :row-props="row => detailRowProps('system',row)"/>
        <n-data-table v-else-if="tab==='access'" class="log-table" :columns="accessColumns" :data="accessLogs" :loading="loading" :bordered="false" :scroll-x="showAccessBlockReason?1280:1080" :row-class-name="accessRowClassName" :row-props="row => detailRowProps('access',row)"/>
        <n-data-table v-else-if="tab==='waf'" class="log-table" :columns="wafColumns" :data="wafLogs" :row-key="wafRowKey" :checked-row-keys="selectedWAF" @update:checked-row-keys="selectWAFRows" :loading="loading" :bordered="false" :scroll-x="1470" :row-props="row => detailRowProps('waf',row)"/>
        <n-data-table v-else class="log-table" :columns="frpColumns" :data="frpLogs" :loading="loading" :bordered="false" :scroll-x="720" :row-class-name="frpRowClassName" :row-props="row => detailRowProps('frp',row)"/>
      </template>
      <EmptyState v-else-if="!loading && !error" :title="awaitingCustomRange ? '请选择时间范围' : hasFilters ? '没有匹配的日志' : '暂无日志'" :description="awaitingCustomRange ? '选择开始与结束时间并确认后自动查询。' : hasFilters ? '请调整时间范围或筛选条件。' : '当前日志文件及归档中暂无记录。'"/>
      <div class="history-footer">
        <FonuPagination :page="Math.floor(offset/pageSize)+1" v-model:page-size="pageSize" :page-sizes="[10,20,50,100]" :total="historyTotal" :disabled="loading||awaitingCustomRange" @update:page="changeHistoryPage"/>
        <small v-if="autoRefresh && offset>0">历史页暂停自动刷新</small>
      </div>
    </FonuCard>
  </div>
  <n-drawer v-model:show="showDetail" :width="'min(520px, 94vw)'">
    <n-drawer-content title="日志详情" closable>
      <template v-if="detail">
        <div class="detail-fields" data-testid="log-detail-fields"><div v-for="field in detail.fields" :key="field.label"><span>{{ field.label }}</span><strong>{{ field.value || '—' }}</strong></div></div>
        <template v-if="detail.waf">
          <p class="detail-waf-note">{{wafReviewGuidance(detail.waf)}}</p>
           <p class="detail-waf-note">命中仅表示可疑特征，不代表攻击已确认。评分评估规则不是独立攻击。路径及字段名可能已脱敏，不保存命中值。</p>
          <div class="detail-review"><span>人工审核（不改变防护策略）</span><n-select :value="detail.waf.review||'unreviewed'" :options="reviewOptions" :disabled="reviewingWAF" aria-label="WAF 人工审核" @update:value="reviewWAF(detail.waf,$event)"/></div>
          <div v-if="detail.waf.matches?.length" class="waf-match-details"><h4>命中详情</h4><div v-for="(match,i) in detail.waf.matches" :key="i" class="waf-match-row"><strong>{{match.rule_id===949110||match.rule_id===949111?'入站评分达到阈值 · '+match.rule_id:match.rule_id+' · '+match.name}}</strong><small v-for="(target,j) in match.targets||[]" :key="j">{{target.variable}}{{target.field?' : '+target.field:''}}{{targetTag(target)?' · '+(target.variable==='REQUEST_FILENAME'?'路径':'字段')+'指纹 '+targetTag(target).slice(0,12):''}}</small></div></div>
          <div v-if="impact.length" class="waf-match-details">
            <h4>兼容策略预估 · 当前页同服务同策略</h4>
            <p v-for="line in impact" :key="line" class="detail-waf-note">{{line}}</p>
            <small>仅估算同方法、同路径和相同命中字段的完整样本，假设每条对应规则减少 5 分。未模拟其他请求或回放业务。指纹重启后轮换，不能用作例外。</small>
          </div>
         </template><h4>{{ detail.rawLabel }}</h4><pre ref="detailRawEl" tabindex="0" class="fonu-log-console detail-console">{{ detail.raw }}</pre>
        <div class="detail-actions"><n-button size="small" @click="copyDetail">复制记录</n-button><n-button size="small" @click="selectDetail">选择记录</n-button><n-button v-if="detail.ip" size="small" type="primary" secondary @click="filterDetailIP">筛选此 IP</n-button><n-button v-if="detail.access" size="small" type="warning" secondary :loading="blacklistBusy" :disabled="!detail.access.client_ip" @click="manageBlacklist(detail.access)">{{blacklistLabel(detail.access, true)}}</n-button><n-button v-if="detail.waf?.request_id" size="small" @click="openRelatedAccess(detail.waf.request_id)">关联访问日志</n-button><template v-if="detail.waf&&detail.waf.service_id>0"><n-button size="small" type="warning" secondary :loading="blacklistBusy" @click="manageWAFBlacklist(detail.waf)">当前服务黑名单</n-button><n-button size="small" @click="editWAFEvent(detail.waf)">排查误报 / 配置例外</n-button></template></div>
      </template>
    </n-drawer-content>
  </n-drawer>
</template>

<script setup lang="ts">
import { computed, h, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  NButton,
  NCheckbox,
  NDataTable,
  NDrawer,
  NDrawerContent,
  NIcon,
  NSpin,
  NInput,
  NDatePicker,
  NSelect,
  NTag,
  useMessage,
  useDialog,
  type DataTableColumns,
} from 'naive-ui'
import { api } from '../api/client'
import type { AccessLogEntry, SystemLogEntry } from '../api/types'
import EmptyState from '../components/EmptyState.vue'
import FonuCard from '../components/FonuCard.vue'
import FonuPagination from '../components/FonuPagination.vue'
import PageHeader from '../components/PageHeader.vue'
import {
  accessServiceTooltip,
  buildProxyBindingIndex,
  resolveAccessServiceLabel,
} from '../utils/accessService'
import { useAppTimezone } from '../composables/useAppTimezone'
import { formatLogTime, formatAccessDuration } from '../utils/format'
import { displayGeoLabel } from '../utils/geoDisplay'
import {
  frpLevelTagType,
  latencyClass,
  parseFrpLogLine,
  type ParsedFrpLog,
  displaySystemLog,
  systemLevelTagType,
  systemModuleTagType,
} from '../utils/logDisplay'
import HttpStatusBadge from '../components/HttpStatusBadge.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { copyToClipboard } from '../utils/clipboard'
import { DesktopOutline, GlobeOutline, GitNetworkOutline, CheckmarkCircleOutline, ShieldOutline } from '@vicons/ionicons5'


const props=defineProps<{securityOnly?:boolean}>()
type LogTab = 'system'|'access'|'frp'|'waf'
import type { WAFEvent } from '../api/types'
import {safeEventPath,safeEventField,safeEventVariable} from '../composables/proxy/wafEventDraft'
import {wafReviewLabel,wafEventSummary,wafEventEvidence,wafEventFinding,wafReviewGuidance} from '../utils/wafDisplay'
type LogFilter = {groupId:number|null;serviceId:number|null;ruleId:string;requestId:string;review:string|null;keyword:string;service:string;ip:string;kind:string|null;status:number|null;level:string|null;range:string;custom:[number,number]|null}
const makeFilter=():LogFilter=>({groupId:null,serviceId:null,ruleId:'',requestId:'',review:null,keyword:'',service:'',ip:'',kind:null,status:null,level:null,range:'all',custom:null})
const filters=reactive<Record<LogTab,LogFilter>>({system:makeFilter(),access:makeFilter(),frp:makeFilter(),waf:makeFilter()})
const route=useRoute(),router=useRouter(),message=useMessage(),dialog=useDialog(),logTimeZone=useAppTimezone()
const blacklistBusy=ref(false)
function resolveTab(value:unknown):LogTab{
 if(props.securityOnly)return 'waf'
 if(value==='error')return 'system'
 if(value==='stream')return 'access'
 if(value==='access'||value==='frp'||value==='system'||value==='waf')return value
 return route.query.ip||route.query.kind?'access':'system'
}
const tab=ref<LogTab>(resolveTab(route.query.tab))
const current=computed(()=>filters[tab.value])
const awaitingCustomRange=computed(()=>current.value.range==='custom'&&!current.value.custom)
const sourceCards=[{key:'system' as const,label:'系统日志',icon:DesktopOutline},{key:'access' as const,label:'访问日志',icon:GlobeOutline},{key:'waf' as const,label:'WAF 日志',icon:ShieldOutline},{key:'frp' as const,label:'FRP 日志',icon:GitNetworkOutline}]
const sourceDescriptions={system:'应用运行、DDNS、证书与维护记录（常规 HTTP INFO 噪声已排除）',access:'Go 原生网关的反代访问请求',frp:'frpc 连接、代理与隧道记录',waf:'实际命中防护规则的请求事件，不根据 HTTP 状态推测攻击'}
const rangeOptions=[{label:'全部留存时间',value:'all'},{label:'最近 24 小时',value:'24h'},{label:'最近 7 天',value:'7d'},{label:'最近 30 天',value:'30d'},{label:'自定义时间',value:'custom'}]
const statusOptions=[200,201,204,301,302,304,400,401,403,404,408,429,499,500,502,503,504].map(value=>({value,label:String(value)}))
const levelOptions=[{label:'信息',value:'INFO'},{label:'警告',value:'WARN'},{label:'错误',value:'ERROR'},{label:'调试',value:'DEBUG'},{label:'未知',value:'UNKNOWN'}]
const kindOptions=[{label:'正常访问',value:'access'},{label:'策略拦截',value:'intercept'},{label:'403 拒绝',value:'403'},{label:'429 限流',value:'429'},{label:'401 未授权',value:'401'},{label:'疑似扫描',value:'scan'}]
const wafActions=[{label:'已拦截',value:'block'},{label:'仅检测',value:'detect'},{label:'白名单放行',value:'whitelist'}]
const reviewOptions=[{label:'未确认',value:'unreviewed'},{label:'已确认误报',value:'false_positive'},{label:'已确认攻击',value:'confirmed_attack'}]
const summary=ref<Record<string,{count:number;error?:string;counted_at?:string}>>({}),summaryAt=ref(''),summaryError=ref(''),summaryLoading=ref(false)
const loading=ref(false),error=ref(''),exporting=ref(false),autoRefresh=ref(true)
const offset=ref(0),pageSize=ref(20),historyTotal=ref<number|undefined>(undefined)
const wafLogs=ref<WAFEvent[]>([])
const selectedWAF=ref<number[]>([])
const wafRowKey=(row:WAFEvent)=>row.id
function selectWAFRows(keys:Array<string|number>){selectedWAF.value=keys.filter((key):key is number=>typeof key==='number'&&wafLogs.value.some(row=>row.id===key))}
const accessLogs=ref<AccessLogEntry[]>([]),systemLogs=ref<SystemLogEntry[]>([]),frpLogs=ref<ParsedFrpLog[]>([])
type LogBlacklistStatus = Awaited<ReturnType<typeof api.logBlacklistStatus>>[number]
const blacklistStatuses=ref<Record<string,LogBlacklistStatus>>({})
let blacklistStatusController:AbortController|undefined,blacklistStatusGeneration=0
function blacklistInput(row:AccessLogEntry){return {host:row.domain||'',port:row.server_port||0,ip:row.client_ip||''}}
function blacklistKey(row:AccessLogEntry){return JSON.stringify(blacklistInput(row))}
function blacklistStatus(row:AccessLogEntry){return blacklistStatuses.value[blacklistKey(row)]}
function blacklistLabel(row:AccessLogEntry,detail=false){
 const s=blacklistStatus(row)
 if(!s||s.error)return detail?'管理 IP 黑名单':'黑名单'
 if(s.exact)return s.scope==='global'?'全局已加入':'规则已加入'
 if(s.covered)return '网段已覆盖'
 return detail?'加入黑名单':'加入黑名单'
}
async function loadBlacklistStatuses(){
 const id=++blacklistStatusGeneration
 blacklistStatusController?.abort()
 if(disposed||tab.value!=='access'){blacklistStatuses.value={};return}
 const unique=new Map(accessLogs.value.map(row=>[blacklistKey(row),blacklistInput(row)]))
 const keys=[...unique.keys()]
 if(!keys.length){blacklistStatuses.value={};return}
 const ctl=new AbortController();blacklistStatusController=ctl
 try{
  const rows=await api.logBlacklistStatus([...unique.values()],ctl.signal)
  if(disposed||id!==blacklistStatusGeneration)return
  if(!Array.isArray(rows)||rows.length!==keys.length)throw Error('invalid blacklist status response')
  blacklistStatuses.value=Object.fromEntries(keys.map((key,i)=>[key,rows[i]]))
 }catch{if(!disposed&&id===blacklistStatusGeneration)blacklistStatuses.value={}}
}
function updateBlacklistStatuses(row:AccessLogEntry,result:Awaited<ReturnType<typeof api.logBlacklist>>){
 const next={...blacklistStatuses.value}
 const clicked=blacklistKey(row)
 for(const [key,s] of Object.entries(next)){
  if(s.ip!==result.ip)continue
  if(result.scope==='global')next[key]={...s,global_exact:result.exact,global_covered:result.covered,...(s.scope==='global'?{exact:result.exact,covered:result.covered}:{})}
  else if(s.scope==='rule'&&s.rule_id===result.rule_id)next[key]={...s,exact:result.exact,covered:result.covered}
 }
 const previous=next[clicked]
 next[clicked]={...previous,scope:result.scope,rule_id:result.rule_id,ip:result.ip,exact:result.exact,covered:result.covered,global_exact:result.scope==='global'?result.exact:previous?.global_exact??false,global_covered:result.scope==='global'?result.covered:previous?.global_covered??false,error:undefined}
 blacklistStatuses.value=next
}
const activeRows=computed(()=>({access:accessLogs.value,system:systemLogs.value,frp:frpLogs.value,waf:wafLogs.value})[tab.value])
const proxyBindingIndex=ref(buildProxyBindingIndex([]))
const showAccessBlockReason=computed(()=>Boolean(current.value.kind)||accessLogs.value.some(row=>Boolean(row.block_reason)))
const hasFilters=computed(()=>{const c=current.value;return Boolean(c.groupId||c.serviceId||c.ruleId.trim()||c.requestId||c.review||c.keyword||c.service||c.ip||c.kind||c.status||c.level||c.range!=='all')})
function queryParams(){
 const c=current.value
 let from:string|undefined,to:string|undefined
 if(c.range==='custom'&&c.custom){from=new Date(c.custom[0]).toISOString();to=new Date(c.custom[1]).toISOString()}
 else if(c.range!=='all'&&c.range!=='custom'){
  const hours=c.range==='24h'?24:c.range==='7d'?168:720
  from=new Date(Date.now()-hours*3600000).toISOString()
 }
 return {source:tab.value,group_id:tab.value==='waf'?c.groupId??undefined:undefined,review:tab.value==='waf'?c.review||undefined:undefined,rule_id:tab.value==='waf'?c.ruleId.trim()||undefined:undefined,request_id:tab.value==='access'?c.requestId||undefined:undefined,service_id:tab.value==='waf'?c.serviceId??undefined:undefined,keyword:c.keyword.trim(),service:c.service.trim(),ip:tab.value==='access'||tab.value==='waf'?c.ip.trim():undefined,kind:tab.value==='access'||tab.value==='waf'?c.kind||undefined:undefined,status:tab.value==='access'?c.status??undefined:undefined,level:tab.value!=='access'&&tab.value!=='waf'?c.level||undefined:undefined,from,to}
}
let disposed=false,generation=0,historyController:AbortController|undefined,summaryController:AbortController|undefined,exportController:AbortController|undefined
let debounce:ReturnType<typeof setTimeout>|undefined,timer:ReturnType<typeof setInterval>|undefined
let nextSummaryAt=0
let pageSnapshot=''
let snapshotParams:ReturnType<typeof queryParams>|undefined
let nextHistoryRefreshAt=0
function clearRows(){selectedWAF.value=[];blacklistStatusGeneration++;blacklistStatusController?.abort();blacklistStatuses.value={};accessLogs.value=[];systemLogs.value=[];frpLogs.value=[];wafLogs.value=[];historyTotal.value=undefined}
async function loadSummary(force=false){
 if(disposed||(!force&&summaryLoading.value))return
 summaryController?.abort()
 const ctl=new AbortController();summaryController=ctl
 summaryLoading.value=true;summaryError.value=''
 try{
  const r=await api.getLogSummary(ctl.signal,force)
  if(!disposed&&summaryController===ctl){
   summary.value=r.sources;summaryAt.value=r.updated_at
   const partial=Object.values(r.sources).some(s=>!!s.error)
   nextSummaryAt=Date.now()+(partial?5000:30000)
   if(partial)summaryError.value='部分日志统计暂不可用，已保留可用的上次成功统计'
  }
 }
 catch(e){if(!disposed&&summaryController===ctl&&!ctl.signal.aborted){summaryError.value=(e instanceof Error?e.message:'统计失败')+' · 保留上次显示结果';nextSummaryAt=Date.now()+10000}}
 finally{if(summaryController===ctl)summaryLoading.value=false}
}
async function loadHistory(target=offset.value,navigation=false){
 if(disposed)return
 clearTimeout(debounce)
 if(awaitingCustomRange.value){loading.value=false;error.value='';return}
 historyController?.abort()
 const ctl=new AbortController();historyController=ctl
 const id=++generation,source=tab.value
 const recount=!navigation||!snapshotParams||historyTotal.value===undefined
 const requestedSnapshot=recount?new Date().toISOString():pageSnapshot
 const requestedParams=recount?queryParams():snapshotParams
 if(recount)nextHistoryRefreshAt=Date.now()+30000
 loading.value=true;error.value=''
 try{
  const r=await api.getLogHistory({...requestedParams,offset:target,limit:pageSize.value,snapshot:requestedSnapshot,count:recount?1:0},ctl.signal)
  if(disposed||id!==generation)return
  if(recount){
   if(typeof r.total!=='number'||!Number.isSafeInteger(r.total)||r.total<0)throw new Error('未能取得匹配日志总数，请刷新重试。')
   pageSnapshot=requestedSnapshot;snapshotParams=requestedParams;historyTotal.value=r.total
  }
  if(target>0&&!r.rows.length){if(recount){void loadHistory(0);return}message.warning('该页记录已变化，正在刷新统计。');void loadHistory(0);return}
  offset.value=target
  if(source==='access'){accessLogs.value=r.rows as AccessLogEntry[];void loadBlacklistStatuses()}
  else if(source==='system')systemLogs.value=r.rows as SystemLogEntry[]
  else if(source==='waf'){wafLogs.value=r.rows as WAFEvent[];selectedWAF.value=[]}
  else frpLogs.value=(r.rows as string[]).map(parseFrpLogLine)

 }catch(e){if(!disposed&&id===generation)error.value=e instanceof Error?e.message:'读取历史日志失败'}
 finally{if(id===generation)loading.value=false}
}
function refreshAll(force=false){void loadSummary(force);void loadHistory()}
function selectSource(key:LogTab){
 if(key===tab.value)return
 const c=filters[key]
 void router.replace({name:'logs',query:{tab:key,...((key==='access'||key==='waf')?{ip:c.ip||undefined,kind:c.kind||undefined,keyword:c.keyword||undefined}:{}),...(key==='waf'?{rule_id:c.ruleId.trim()||undefined,service_id:c.serviceId??undefined,review:c.review||undefined}:{})}})
}
function resetFilters(){
 Object.assign(current.value,makeFilter())
 if(props.securityOnly)void router.replace({name:'security',query:{tab:'events'}})
 else if(tab.value==='access'||tab.value==='waf')void router.replace({name:'logs',query:{tab:tab.value}})
}
function changeHistoryPage(page:number){const target=(page-1)*pageSize.value;if(loading.value||historyTotal.value===undefined||!Number.isSafeInteger(page)||page<1||page>Math.max(1,Math.ceil(historyTotal.value/pageSize.value)))return;void loadHistory(target,true)}
let linkedAccessRange=false
function applyRoute(){
 tab.value=resolveTab(route.query.tab)
 if(tab.value==='system')filters.system.keyword=typeof route.query.keyword==='string'?route.query.keyword:''
 if(tab.value==='access'){
  const from=typeof route.query.from==='string'?Date.parse(route.query.from):NaN,to=typeof route.query.to==='string'?Date.parse(route.query.to):NaN
  const hasRange=Number.isFinite(from)&&Number.isFinite(to)&&from<=to
  if(hasRange||linkedAccessRange)Object.assign(filters.access,makeFilter())
  linkedAccessRange=hasRange
  filters.access.requestId=typeof route.query.request_id==='string'?route.query.request_id:''
  filters.access.ip=typeof route.query.ip==='string'?route.query.ip:''
  filters.access.kind=typeof route.query.kind==='string'?route.query.kind:null
  filters.access.keyword=typeof route.query.keyword==='string'?route.query.keyword:''
  if(hasRange){filters.access.range='custom';filters.access.custom=[from,to]}
 }else if(tab.value==='waf'){
  filters.waf.ruleId=typeof route.query.rule_id==='string'?route.query.rule_id:''
  filters.waf.review=typeof route.query.review==='string'?route.query.review:null
  const id=Number(route.query.service_id);filters.waf.serviceId=Number.isSafeInteger(id)&&id>0?id:null
  filters.waf.ip=typeof route.query.ip==='string'?route.query.ip:''
  filters.waf.kind=typeof route.query.kind==='string'?route.query.kind:null
  filters.waf.keyword=typeof route.query.keyword==='string'?route.query.keyword:''
 }
}
async function exportHistory(){
 if(exporting.value||loading.value)return
 exporting.value=true
 const ctl=new AbortController();exportController=ctl
 const source=tab.value
 try{
  const r=await api.getLogHistory({...queryParams(),offset:0,limit:10000,export:1},ctl.signal)
  if(disposed)return
  if(r.has_more){message.warning('匹配记录超过 10000 条，请缩小时间范围后导出');return}
  const blob=new Blob([JSON.stringify(r.rows,null,2)],{type:'application/json;charset=utf-8'})
  const url=URL.createObjectURL(blob),a=document.createElement('a')
  a.href=url;a.download='fonu-'+source+'-logs.json';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000)
  message.success('已导出 '+r.rows.length+' 条匹配记录')
 }catch(e){if(!disposed)message.error(e instanceof Error?e.message:'导出失败')}
 finally{exporting.value=false}
}
applyRoute()
watch(()=>route.fullPath,()=>{if(route.name==='logs'||(props.securityOnly&&route.name==='security'&&route.query.tab==='events'))applyRoute()})
watch(()=>JSON.stringify([tab.value,current.value,pageSize.value]),()=>{
 historyController?.abort();generation++;offset.value=0;clearRows();error.value='';loading.value=true
 clearTimeout(debounce);debounce=setTimeout(()=>void loadHistory(),250)
})
onMounted(()=>{
 refreshAll()
 timer=setInterval(()=>{
  if(disposed||document.hidden||(props.securityOnly?route.name!=='security'||route.query.tab!=='events':route.name!=='logs'))return
  if(clearingLogs.value)return
  if(Date.now()>=nextSummaryAt)void loadSummary()
  if(autoRefresh.value&&!selectedWAF.value.length&&offset.value===0&&!loading.value&&!awaitingCustomRange.value&&Date.now()>=nextHistoryRefreshAt)void loadHistory()
 },10000)
})
onUnmounted(()=>{disposed=true;generation++;blacklistStatusController?.abort();historyController?.abort();summaryController?.abort();exportController?.abort();clearTimeout(debounce);if(timer)clearInterval(timer)})
const methodTagType = (method: string) => {
  const map: Record<string, 'success' | 'info' | 'warning' | 'error' | 'default'> = {
    GET: 'success',
    POST: 'info',
    PUT: 'warning',
    DELETE: 'error',
  }
  return map[method] ?? 'default'
}

function levelBadge(type: string, text: string) { return h(StatusBadge, { kind: type === 'error' ? 'error' : type === 'warning' ? 'warning' : 'unknown', text }) }
const logTimeCell = (time: string) =>
  h('span', { class: 'log-time' }, formatLogTime(time, { timeZone: logTimeZone.value }))

function accessRowClassName(row: AccessLogEntry) {
  if (row.status >= 500) return 'log-row log-row--error'
  if (row.status >= 400) return 'log-row log-row--warn'
  return 'log-row'
}

function frpRowClassName(row: ParsedFrpLog) {
  const type = frpLevelTagType(row.level)
  if (type === 'error') return 'log-row log-row--error'
  if (type === 'warning') return 'log-row log-row--warn'
  return 'log-row'
}

function systemRowClassName(row: SystemLogEntry) {
  const display = displaySystemLog(row)
  if (display.displayLevel === '错误') return 'log-row log-row--error'
  if (display.displayLevel === '警告') return 'log-row log-row--warn'
  return 'log-row'
}

const accessColumns = computed<DataTableColumns<AccessLogEntry>>(() => {
  const cols: DataTableColumns<AccessLogEntry> = [
  { title: '时间', key: 'time', width: 168, render: (row) => logTimeCell(row.time) },
  {
    title: '服务',
    key: 'service',
    width: 128,
    render: (row) => {
      const tooltip = accessServiceTooltip(row, proxyBindingIndex.value)
      const label = resolveAccessServiceLabel(row, proxyBindingIndex.value)
      return h('span', { class: 'log-service nowrap', title: tooltip }, label)
    },
  },
  {
    title: '方法',
    key: 'method',
    width: 68,
    render: (row) => h(NTag, { size: 'small', bordered: false, type: methodTagType(row.method) }, () => row.method),
  },
  {
    title: '路径',
    key: 'path',
    width: 220,
    ellipsis: { tooltip: true },
    render: (row) => h('span', { class: 'log-path mono nowrap', title: row.path }, row.path),
  },
  {
    title: '状态',
    key: 'status',
    width: 68,
    render: (row) => h(HttpStatusBadge, { code: row.status }),
  },
  ]

  if (showAccessBlockReason.value) {
    cols.push({
      title: '拦截原因',
      key: 'block_reason',
      width: 200,
      ellipsis: { tooltip: true },
      render: (row) =>
        h(
          'span',
          { class: 'log-block-reason', title: row.block_reason || '—' },
          row.block_reason?.trim() || '—',
        ),
    })
  }

  cols.push(
  {
    title: '总耗时',
    key: 'response_time',
    width: 120,
    render: (row) => h('span', { class: row.status===101?'':latencyClass(row.response_time), title:row.status===101?'协议升级连接持续时间，不是响应延迟':'请求完成总耗时' }, (row.status===101?'连接 · ':'')+formatAccessDuration(row.response_time)),
  },
  {
    title: '来源 IP',
    key: 'client_ip',
    width: 168,
    render: (row) => {
      const geoRaw = row.geo?.trim()
      const geo = geoRaw ? displayGeoLabel(geoRaw) : ''
      return h('div', { class: 'ip-geo-cell' }, [
        h('span', { class: 'mono ip-geo-cell__ip', title: row.client_ip }, row.client_ip),
        geo
          ? h('span', { class: 'ip-geo-cell__geo', title: geoRaw }, geo)
          : h('span', { class: 'ip-geo-cell__geo ip-geo-cell__geo--empty' }, '—'),
      ])
    },
  },
  )
  cols.push({title:'黑名单状态',key:'access_actions',width:120,render:row=>{
    const s=blacklistStatus(row)
    return h('div',{class:'log-blacklist-action'},[
      s?.exact||s?.covered?h('span',{class:'log-blacklist-global',title:'当前配置状态，点击记录查看详情及管理'},blacklistLabel(row)):h('span',{class:'log-blacklist-neutral'},s&&!s.error?'未限制':'—'),
      s?.scope==='rule'&&(s.global_exact||s.global_covered)?h('small',{class:'log-blacklist-global',title:'该 IP 同时受全局黑名单限制'},'全局已限制'):null
    ])
  }})
  return cols
})

const frpColumns: DataTableColumns<ParsedFrpLog> = [
  { title: '时间', key: 'time', width: 170, render: (row) => logTimeCell(row.time || '-') },
  {
    title: '级别',
    key: 'level',
    width: 88,
    render: (row) =>
      levelBadge(frpLevelTagType(row.level), row.level === 'unknown' ? '未知' : row.level),
  },
  {
    title: '来源',
    key: 'source',
    width: 180,
    ellipsis: { tooltip: true },
    render: (row) =>
      h('span', { class: 'mono nowrap', title: row.source }, row.source || '—'),
  },
  {
    title: '消息',
    key: 'message',
    ellipsis: { tooltip: true },
    render: (row) => h('span', { class: 'log-message mono' }, row.message),
  },
]

const systemColumns: DataTableColumns<SystemLogEntry> = [
  { title: '时间', key: 'time', width: 168, render: (row) => logTimeCell(row.time) },
  {
    title: '级别',
    key: 'level',
    width: 80,
    render: (row) => {
      const display = displaySystemLog(row)
      return levelBadge(systemLevelTagType(display.displayLevel), display.displayLevel)
    },
  },
  {
    title: '模块',
    key: 'module',
    width: 108,
    render: (row) => {
      const display = displaySystemLog(row)
      return h(
        NTag,
        {
          size: 'small',
          bordered: false,
          type: systemModuleTagType(display.displayModule),
          class: 'log-module-tag',
        },
        () => display.displayModule,
      )
    },
  },
  {
    title: '消息',
    key: 'message',
    ellipsis: { tooltip: true },
    render: (row) => {
      const display = displaySystemLog(row)
      return h('span', { class: 'log-message' }, display.message)
    },
  },
]


function wafScore(row:WAFEvent){return row.score<0?'未采集':row.inbound_threshold?row.score+' / '+row.inbound_threshold:String(row.score)}
function wafPrediction(row:WAFEvent){
 if(row.action==='block')return '已拒绝请求'
 if(row.action==='whitelist')return row.would_block===true?'白名单豁免（达到拦截条件）':'白名单豁免'
 if(row.would_block===true)return '预计拦截'
 if(row.would_block===false)return '预计放行'
 return '未确定'
}
const reviewingWAF=ref(false)
const groupsOpen=ref(false),groupsLoading=ref(false),groupsError=ref('')
let groupsGeneration=0
const groups=ref<Awaited<ReturnType<typeof api.getWAFReviewGroups>>|null>(null)
const ruleRollups=computed(()=>{
 const rows=new Map<string,{key:string;service:string;serviceId:number;ruleId:number;count:number;groups:number}>()
 for(const g of groups.value?.groups||[]){
  for(const ruleId of new Set(g.rule_ids.filter(id=>id>=911000&&id<=944999))){
   const key=g.service_id+':'+ruleId
   const entry=rows.get(key)||{key,service:g.service||g.domain,serviceId:g.service_id,ruleId,count:0,groups:0}
   entry.count+=g.count;entry.groups++;rows.set(key,entry)
  }
 }
 return [...rows.values()].filter(r=>r.groups>1).sort((a,b)=>b.count-a.count).slice(0,10)
})
async function loadGroups(){
 if(groupsLoading.value)return
 const id=++groupsGeneration
 groupsLoading.value=true;groupsError.value=''
 try{const result=await api.getWAFReviewGroups();if(id===groupsGeneration)groups.value=result}
 catch(e){if(id===groupsGeneration)groupsError.value=e instanceof Error?e.message:'读取命中分析失败'}
 finally{if(id===groupsGeneration)groupsLoading.value=false}
}
function toggleGroups(){groupsOpen.value=!groupsOpen.value;if(groupsOpen.value)void loadGroups()}
function openSameRule(serviceId:number,ids:number[]){
 const id=ids.find(id=>id>=911000&&id<=944999)
 if(!groups.value||!id)return
 Object.assign(filters.waf,makeFilter(),{serviceId,ruleId:String(id),range:'custom',custom:[Date.parse(groups.value.from),Date.parse(groups.value.to)]})
}
function openGroup(id:number){
 if(!groups.value)return
 Object.assign(filters.waf,makeFilter(),{groupId:id,range:'custom',custom:[Date.parse(groups.value.from),Date.parse(groups.value.to)]})
}
function batchReview(review:string){
 const ids=selectedWAF.value.filter(id=>wafLogs.value.some(row=>row.id===id))
 if(reviewingWAF.value||!ids.length)return
 dialog.warning({title:'确认批量人工审核？',content:'仅将所选 '+ids.length+' 条事件标记为「'+wafReviewLabel(review)+'」，可能覆盖已有审核。请逐条核实；不会修改防护规则、封禁或访问控制。',positiveText:'确认',negativeText:'取消',onPositiveClick:async()=>{
  reviewingWAF.value=true
  try{const result=await api.reviewWAFBatch(ids,review);selectedWAF.value=[];await loadHistory();if(groupsOpen.value)void loadGroups();message.success('已审核 '+result.updated+' 条');return true}
  catch(e){message.error(e instanceof Error?e.message:'批量审核失败');return false}
  finally{reviewingWAF.value=false}
 }})
}
function reviewWAF(row:WAFEvent,value:string){
 if(reviewingWAF.value)return
 const review=value==='unreviewed'?'':value
 if((row.review||'')===review)return
 dialog.warning({title:'确认人工审核？',content:'将该事件标记为「'+wafReviewLabel(review)+'」。此操作不修改规则、封禁或访问控制。',positiveText:'确认',negativeText:'取消',onPositiveClick:async()=>{
  reviewingWAF.value=true
  try{await api.reviewWAFLog(row.id,review);if(detail.value?.waf?.id===row.id)openDetail('waf',{...row,review});await loadHistory();message.success('审核状态已更新');return true}
  catch(e){message.error(e instanceof Error?e.message:'审核失败');return false}
  finally{reviewingWAF.value=false}
 }})
}
const clearingLogs=ref(false)
function confirmClearLogs(){
 if(clearingLogs.value)return
 const source=tab.value
 const label=sourceCards.find(item=>item.key===source)?.label||'日志'
 const clearStats=ref(false)
 const notes={system:'仅删除系统历史日志，不修改设置或运行状态。新的系统事件仍会记录。',access:'删除旧版文件及 SQLite 中的访问明细。默认保留仪表盘访问统计。',waf:'删除 WAF 事件及审核记录，不删除访问日志、修改防护策略或解除封禁。新的命中仍会记录。',frp:'仅删除 FRP 历史日志，不修改配置。运行中的 frpc 持有日志文件，请先停止 FRP 后再清空；不会自动中断穿透。'}
 dialog.warning({title:'清空全部 '+label+'？',content:()=>h('div',{class:'clear-log-dialog'},[
  h('p','将清空该类型全部历史记录，不限当前筛选。此操作不可撤销，建议先导出需要保留的记录。'),
  h('p',notes[source]),
  source==='access'?h(NCheckbox,{checked:clearStats.value,'onUpdate:checked':(value:boolean)=>clearStats.value=value},{default:()=> '同时清空访问统计数据'}):null,
  source==='access'&&clearStats.value?h('p',{class:'clear-log-warning'},'历史 PV、UV、访问趋势及聚合统计将被清除，独立运行状态与流量计数不受影响。'):null
 ]),positiveText:'确认清空',negativeText:'取消',onPositiveClick:async()=>{
  clearingLogs.value=true
  try{
   if(source==='waf')await api.clearWAFLogs();else await api.clearLogs(source,clearStats.value)
   historyController?.abort();generation++;showDetail.value=false;detail.value=null
   if(source==='waf'){groupsGeneration++;groupsLoading.value=false;groups.value=null;groupsOpen.value=false;groupsError.value=''}
   offset.value=0;pageSnapshot='';snapshotParams=undefined;clearRows()
   // Invalidate in-flight summary requests before recounting.
   summaryController?.abort();summary.value={...summary.value,[source]:{count:0}}
   await loadHistory();await loadSummary(true)
   message.success(label+'已清空');return true
  }catch(e){message.error(e instanceof Error?e.message:'清空失败');void loadHistory();void loadSummary(true);return false}
  finally{clearingLogs.value=false}
 }})
}
function openRelatedAccess(id:string){
 showDetail.value=false
 filters.access=makeFilter()
 void router.push({name:'logs',query:{tab:'access',request_id:id}})
}
const wafColumns:DataTableColumns<WAFEvent>=[
 {type:'selection'},
 {title:'时间',key:'time',width:158,render:row=>logTimeCell(row.time)},
 {title:'服务',key:'service',width:130,render:row=>h('span',{title:row.domain},row.service||row.domain)},
 {title:'来源 IP',key:'client_ip',width:160,render:row=>h('div',[h('div',row.client_ip),h('small',{class:'text-muted'},displayGeoLabel(row.geo||''))])},
 {title:'事件说明',key:'event_summary',width:280,render:row=>h('div',{style:'white-space:normal;overflow-wrap:anywhere'},[h('div',wafEventSummary(row)),h('small',{class:'text-muted'},wafEventEvidence(row))])},
 {title:'命中类型',key:'category',width:104,render:row=>wafEventFinding(row)},
 {title:'规则 ID',key:'rule_ids',width:110,render:row=>row.rule_ids.filter(id=>id!==949110&&id!==949111).join(', ')+(row.partial?' · 部分检测':'')||'—'},
 {title:'结果',key:'action',width:96,render:row=>h(NTag,{size:'small',type:row.action==='block'?'error':row.action==='whitelist'?'success':'warning',bordered:false},()=>row.action==='block'?'已拦截':row.action==='whitelist'?'白名单放行':'仅检测')},
 {title:'拦截评分',key:'score',width:100,render:row=>h('span',{title:row.score<0?'旧记录或本次未取得评分':wafPrediction(row),style:row.threshold_reached?'color:var(--fonu-warning)':''},wafScore(row))},
 {title:'拦截判断',key:'would_block',width:140,render:row=>wafPrediction(row)},
 {title:'人工审核',key:'review',width:116,render:row=>wafReviewLabel(row.review)}
]
const showDetail = ref(false)
const detailRawEl=ref<HTMLElement|null>(null)
const detail = ref<{ fields: {label:string;value:string}[]; raw:string; rawLabel:string; ip?:string; access?:AccessLogEntry; waf?:WAFEvent } | null>(null)
function detailRowProps(kind: LogTab, row: unknown) {
  const open = () => openDetail(kind, row)
  return { tabindex:0, style:'cursor:pointer', onClick:(event:MouseEvent)=>{if(!(event.target as HTMLElement)?.closest?.('button,input,[role=checkbox],.n-checkbox'))open()}, onKeydown:(event:KeyboardEvent) => { if (event.target===event.currentTarget&&(event.key === 'Enter' || event.key === ' ')) { event.preventDefault();open() } } }
}
function openDetail(kind: LogTab, row: unknown) {
  const fields: { label:string;value:string }[] = []
  const add = (label:string, value:unknown) => fields.push({label,value:String(value ?? '')})
  let raw = JSON.stringify(row,null,2) ?? '', rawLabel = '记录字段（JSON）', ip:string|undefined
  if (kind === 'access') {
    const r = row as AccessLogEntry
    add('访问时间', formatLogTime(r.time,{timeZone:logTimeZone.value}));add('服务',resolveAccessServiceLabel(r,proxyBindingIndex.value));add('域名',r.domain);add('端口',r.server_port);add('请求方法',r.method);add('路径',r.path);add('客户端 IP',r.client_ip);add('归属地',r.geo ? displayGeoLabel(r.geo) : '');add('HTTP 状态',r.status);add(r.status===101?'连接持续时间':'请求总耗时',formatAccessDuration(r.response_time));add('上游',r.upstream);add('User-Agent',r.user_agent);add('请求字节',r.request_length);add('响应字节',r.bytes_sent);add(r.policy_reason?'拦截原因':'拦截原因（推测）',r.block_reason);if(r.gateway){const g=r.gateway;const failures:Record<string,string>={waf_capacity:'WAF 容量不足',waf_queue_full:'WAF 队列已满',waf_queue_timeout:'WAF 排队超时',waf_inspection_error:'WAF 请求检测异常',waf_inspection_timeout:'WAF 请求检测超时',waf_response_inspection_error:'WAF 响应检测异常',upstream_503:'上游服务返回 503'};const resources:Record<string,string>={service:'单服务请求并发',engine:'引擎事务并发',global:'全局事务并发',response:'响应事务并发',memory:'请求缓冲预算',response_memory:'响应缓冲预算'};if(g.failure)add('故障原因',failures[g.failure]||g.failure);if(g.resource)add('资源限制',resources[g.resource]||g.resource);add('WAF 排队耗时',(g.queue_micros/1000).toFixed(2)+' ms');add('WAF 检测耗时',(g.inspection_micros/1000).toFixed(2)+' ms');add('诊断请求 ID',g.request_id)}ip=r.client_ip
  } else if(kind==='waf'){
    const r=row as WAFEvent
    add('事件说明',wafEventSummary(r));add('命中依据',wafEventEvidence(r));
    add('时间',formatLogTime(r.time,{timeZone:logTimeZone.value}));add('服务',r.service);add('域名',r.domain);add('端口',r.port);add('来源 IP',r.client_ip);add('归属地',displayGeoLabel(r.geo||''));add('请求方法',r.method);add('请求路径（脱敏）',r.path);add('实际模式',r.effective_mode==='detect'?'仅检测':r.effective_mode==='block'?'检测并拦截':'未记录');add('规则集版本',r.crs_version||'未记录');add('引擎版本',r.coraza_version||'未记录');add('生效规则组',r.profile_name||r.profile_id||'未记录');add('策略指纹',r.policy_revision||'未记录');add('决策原因',({inbound_threshold:'入站评分阈值',body_limit:'请求体超限',request_parser:'请求解析限制',custom_rule:'自定义规则',rule_interruption:'规则拒绝',outbound_threshold:'出站评分阈值',response_rule:'响应规则拒绝'} as Record<string,string>)[r.reason||'']||'未记录');add('决策规则 ID',r.interrupt_rule_id||'未记录');add('响应检测',({complete:'已完成响应体检测（限定范围）',headers_only:'仅响应头 · 未检测响应体',unavailable:'未完成 · 无可用上游响应',failed:'未完成 · 检测失败',pending:'未完成 · 等待响应'} as Record<string,string>)[r.response_state||'']||'未启用或历史记录未标记');if(r.response_state){add('出站异常评分 / 阈值',r.outbound_score===undefined?'未采集':String(r.outbound_score)+' / '+(r.outbound_threshold??'未采集'))}add('命中类型',wafEventFinding(r));add('规则 ID',r.rule_ids.join(', '));add('结果',r.action==='block'?'已拦截':r.action==='whitelist'?'白名单放行':'仅检测');add('拦截异常评分 / 阈值',wafScore(r));add('检测异常评分',r.detection_score??'未采集');if(r.level_scores)r.level_scores.forEach((score,i)=>add('PL'+(i+1)+' 评分',score));add('人工审核',wafReviewLabel(r.review));add('达到评分阈值',r.threshold_reached===undefined?'未确定':r.threshold_reached?'是':'否');add('拦截判断',wafPrediction(r));add('拦截防护等级','PL'+r.paranoia);add('检测防护等级',r.detection_paranoia?'PL'+r.detection_paranoia:'未采集');add('检测耗时',r.duration_ms+' ms');add('请求体检测',r.partial?'部分检测':'未标记超限');ip=r.client_ip;rawLabel='结构化事件（不含原始请求内容）'
  } else if (kind === 'system') {
    const r = displaySystemLog(row as SystemLogEntry)
    add('时间',formatLogTime(r.time,{timeZone:logTimeZone.value}));add('级别',r.displayLevel);add('模块',r.displayModule);add('消息',r.message)
  } else {
    const r = row as ParsedFrpLog
    add('时间',r.time ? formatLogTime(r.time,{timeZone:logTimeZone.value}) : '');add('级别',r.level);if ('source' in r) add('来源',r.source);add('消息',r.message);raw=r.raw;rawLabel='原始日志'
  }
  detail.value={fields,raw,rawLabel,ip,access:kind==='access'?row as AccessLogEntry:undefined,waf:kind==='waf'?row as WAFEvent:undefined};showDetail.value=true
}
function selectDetail() {
  const el=detailRawEl.value, selection=window.getSelection()
  if(!el||!selection)return
  el.focus({preventScroll:true})
  const range=document.createRange()
  range.selectNodeContents(el)
  selection.removeAllRanges()
  selection.addRange(range)
}
async function copyDetail() {
  if (!detail.value) return
  if (await copyToClipboard(detail.value.raw,detailRawEl.value?.parentElement)) {
    message.success('已提交复制，请粘贴确认')
  } else {
    selectDetail()
    message.warning('自动复制不可用，已选中记录，请按 Ctrl/Cmd+C 手动复制')
  }
}
function filterDetailIP() {
  if (!detail.value?.ip) return
  showDetail.value=false
  const source=tab.value==='waf'?'waf':'access'
  filters[source].ip=detail.value.ip
  void router.replace({name:props.securityOnly?'security':'logs',query:{tab:props.securityOnly?'events':source,ip:detail.value.ip,...(source==='waf'&&filters.waf.serviceId?{service_id:String(filters.waf.serviceId)}:{})}})
}

function isExceptionRule(id:number){
 return id>=911000&&id<=944999
}

function targetTag(target:unknown):string{
 const tag=(target as {tag?:unknown})?.tag
 return typeof tag==='string'&&/^[a-f0-9]{24}$/.test(tag)?tag:''
}
function impactKey(row:WAFEvent){
 if(!row.coraza_version||!row.policy_revision||!['4.31.0','4.32.0'].includes(row.crs_version||'')||row.partial||row.action==='whitelist'||row.reason!=='inbound_threshold'||row.would_block!==true||!row.inbound_threshold||row.score!==row.detection_score||row.paranoia!==1)return ''
 const ids=row.rule_ids.filter(id=>id!==949110&&id!==949111).sort((a,b)=>a-b)
 if(!ids.length||row.score!==5*ids.length||!ids.every(id=>[930130,930120,931100,932235,932260].includes(id)))return ''
 const targets:string[]=[]
 for(const id of ids){
  const ts=row.matches?.find(m=>m.rule_id===id)?.targets
  if(ts?.length!==1)return ''
  const t=ts[0],tag=targetTag(t)
  if(id===930130){
   if(row.method!=='GET'||t.variable!=='REQUEST_FILENAME'||!tag)return ''
  }else if(t.variable!=='ARGS'||(!tag&&!safeEventField(t.variable,t.field)))return ''
  targets.push([id,t.variable,tag||t.field].join(':'))
 }
 const path=safeEventPath(row.path)
 if(!path&&!ids.includes(930130))return ''
 return JSON.stringify([row.service_id,row.policy_revision,row.coraza_version,row.crs_version,row.method,path,row.inbound_threshold,targets])
}
const impact=computed(()=>{
 const row=detail.value?.waf
 if(!row)return []
 const ids=row.rule_ids.filter(id=>[930130,930120,931100,932235,932260].includes(id))
 if(!ids.length)return []
 const key=impactKey(row)
 if(!key)return [ids.includes(930120)&&ids.includes(931100)?
  '无法确认原始路径或完整计分。若两条规则各计 5 分，仅处理一条仍有 5 分。请核实两条规则是否命中同一参数。':
  '路径或字段信息不足、计分不完整或已调整，无法可靠估算。请先核对真实请求。']
 const count=wafLogs.value.filter(x=>impactKey(x)===key).length
 if(!count)return ['当前页无可比样本。']
 const choices=ids.map(id=>[id])
 if(ids.length>1)choices.push(ids)
 return choices.map(choice=>{
  const after=row.score-5*choice.length
  return choice.join(' + ')+' · 分数 '+row.score+' → '+after+'，阈值 '+row.inbound_threshold+'，预计达到阈值 '+count+' → '+(after>=row.inbound_threshold! ? count:0)+' 条'
 })
})

function editWAFEvent(row:Pick<WAFEvent,'service_id'|'method'|'rule_ids'|'matches'|'path'>){
 const rules=[...new Set(row.rule_ids.filter(isExceptionRule))].slice(0,16)
 const targets=rules.flatMap(id=>{
  const matches=(row.matches||[]).filter(match=>match.rule_id===id).flatMap(match=>match.targets||[])
  const variables=[...new Set(matches.map(target=>target.variable))]
  const variable=variables.length===1?safeEventVariable(variables[0]):''
  if(!variable)return []
  const fields=[...new Set(matches.map(target=>target.field||''))]
  const field=fields.length===1?safeEventField(variable,fields[0]):''
  return [id+':'+variable+(field?':'+field:'')]
 })
 showDetail.value=false
 void router.push({name:'proxies',query:{
  edit:String(row.service_id),section:'waf',event_method:row.method,
  event_rules:rules.join(','),event_targets:targets.join(','),event_path:safeEventPath(row.path)
 }})
}
async function manageWAFBlacklist(row:WAFEvent){
 if(blacklistBusy.value||row.service_id<1)return
 const input={host:row.domain,port:row.port,ip:row.client_ip}
 blacklistBusy.value=true
 try{
  const current=await api.accessBlacklist({...input,action:'inspect'})
  if(disposed)return
  if(current.rule_id!==row.service_id){message.warning('历史事件对应服务已变化，请手动确认，不会自动封禁');return}
  if(current.covered&&!current.exact){message.info('已被当前服务网段覆盖，请在服务访问控制中管理 CIDR');return}
  const remove=current.exact
  dialog.warning({title:remove?'解除当前服务单地址黑名单？':'加入当前服务黑名单？',content:'规则 #'+row.service_id+' · '+current.rule_name+' · '+current.ip+'。请确认是真实客户端而非代理或共享出口；不会扩大到全局。',positiveText:remove?'确认解除':'确认加入',negativeText:'取消',onPositiveClick:async()=>{
   if(blacklistBusy.value||disposed)return false
   blacklistBusy.value=true
   try{await api.accessBlacklist({...input,rule_id:row.service_id,action:remove?'unblock':'block'});message.success('当前服务黑名单已更新');return true}catch(e){message.error(e instanceof Error?e.message:'操作失败');return false}finally{blacklistBusy.value=false}
  }})
 }catch(e){message.warning(e instanceof Error?e.message:'无法确认历史事件对应服务')}finally{blacklistBusy.value=false}
}
async function manageBlacklist(row:AccessLogEntry){
  if(blacklistBusy.value||!row.client_ip)return
  const input={host:row.domain||'',port:row.server_port||0,ip:row.client_ip}
  blacklistBusy.value=true
  try{
    const current=await api.logBlacklist({...input,action:'inspect'})
    if(disposed)return
    const global=current.scope==='global'
    const scopeLabel=global?'全局黑名单':'当前规则黑名单'
    if(current.covered&&!current.exact){
      dialog.info({title:'该 IP 已被'+scopeLabel+'中的网段覆盖',content:'IP：'+current.ip+'。请在'+(global?'WAF 防护 → 访问控制':'当前反代规则的安全设置')+'中管理对应 CIDR，快捷操作不会删除整个网段。',positiveText:'知道了'})
      return
    }
    const removing=current.exact
    dialog.warning({
      title:(removing?'确认解除':'确认加入')+scopeLabel,
      content:()=>h('div',{class:'blacklist-confirm'},[
        h('p','来源 IP：'+current.ip),
        h('p','日志入口：'+(row.domain||'未识别入口')+(row.server_port?'（端口 '+row.server_port+'）':'')),
        h('p',global?'未匹配当前启用的反代规则。作用范围：全局反代 IP 策略。':'当前规则：'+(current.rule_name||('#'+current.rule_id))+'。作用范围：该规则下的所有域名，不影响其他独立规则。'),
        h('p',removing?'仅移除该范围内的单地址条目；其他黑名单、网段限制或安全策略仍可能拒绝访问。':global?'加入后可能无法访问所有反代服务，直到手动解除。':'加入后该 IP 将受到当前规则的黑名单限制，直到手动解除。'),
        h('p','请确认此 IP 是真实客户端地址，而非路由器、CDN、转发代理或共享出口。'),
        current.custom_config?h('p','存在尚未转换的历史配置，请先完成迁移。'):null,
        current.whitelist_mode?h('p','当前规则启用了白名单；黑名单优先于白名单。'):null
      ]),
      positiveText:removing?'确认解除':'确认加入',negativeText:'取消',
      onPositiveClick:async()=>{
        if(blacklistBusy.value||disposed)return false
        blacklistBusy.value=true
        try{
          const result=await api.logBlacklist({...input,ip:current.ip,scope:current.scope,rule_id:current.rule_id,action:removing?'unblock':'block',confirmed:true})
          if(!disposed){updateBlacklistStatuses(row,result);void loadBlacklistStatuses();message.success(result.changed?(removing?(result.covered?'已移除单地址，仍受网段限制':'已移除'+scopeLabel+'中的单地址'):'已加入'+scopeLabel):'黑名单状态已更新，无需重复修改')}
          return true
        }catch(e){if(!disposed)message.error(e instanceof Error?e.message:'黑名单更新失败');return false}
        finally{blacklistBusy.value=false}
      }
    })
  }catch(e){if(!disposed)message.warning(e instanceof Error?e.message:'无法确认黑名单作用范围')}
  finally{blacklistBusy.value=false}
}

</script>
<style scoped>
.log-blacklist-neutral{color:var(--fonu-text-secondary);font-size:12px}.log-blacklist-action{display:flex;align-items:flex-start;flex-direction:column;gap:2px}.log-blacklist-global{font-size:11px;color:var(--fonu-error)}
.logs-card :deep(.n-tabs-nav) {
  padding: var(--fonu-space-4) var(--fonu-space-5) 0;
}

.logs-card :deep(.n-tabs-tab) {
  font-size: 14px;
}

.logs-card :deep(.n-tab-pane) {
  padding-top: var(--fonu-space-2);
}

.tab-hint {
  margin: 0 var(--fonu-space-5) var(--fonu-space-3);
  font-size: 13px;
  color: var(--fonu-text-muted);
}

.access-filter-banner {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--fonu-space-2);
  padding: var(--fonu-space-2) var(--fonu-space-3);
  border-radius: 8px;
  background: var(--fonu-surface-muted, rgba(0, 0, 0, 0.04));
  border: 1px solid var(--fonu-border);
  color: var(--fonu-text);
}

.access-filter-clear {
  margin-left: auto;
  font-size: 13px;
  color: var(--fonu-primary);
  text-decoration: none;
}

.access-filter-clear:hover {
  text-decoration: underline;
}

.log-pagination {
  display: flex;
  justify-content: flex-end;
  padding: var(--fonu-space-4) var(--fonu-space-5);
  border-top: 1px solid var(--fonu-border);
}

.logs-card :deep(.log-table .n-data-table-th) {
  font-size: 13px;
  font-weight: 600;
  color: var(--fonu-text-secondary);
}

.logs-card :deep(.log-table .n-data-table-base-table) {
  table-layout: fixed;
}

.logs-card :deep(.log-table .n-data-table-td) {
  font-size: 13px;
  padding-top: 10px;
  padding-bottom: 10px;
}

.nowrap {
  white-space: nowrap;
}

.logs-card :deep(.log-table .n-data-table-tr.log-row--error .n-data-table-td) {
  background: color-mix(in srgb, var(--fonu-error) 7%, transparent);
}

.logs-card :deep(.log-table .n-data-table-tr.log-row--warn .n-data-table-td) {
  background: color-mix(in srgb, var(--fonu-warning) 7%, transparent);
}

.logs-card :deep(.log-table .n-data-table-tr.log-row:hover .n-data-table-td) {
  background: color-mix(in srgb, var(--fonu-brand) 5%, var(--fonu-surface));
}

.log-time {
  white-space: nowrap;
  color: var(--fonu-text-secondary);
  font-variant-numeric: tabular-nums;
}

.log-service {
  font-weight: 500;
}

.log-path {
  color: var(--fonu-text-secondary);
}

.log-message {
  line-height: 1.5;
}

.mono {
  font-family: var(--fonu-mono);
  font-size: 12px;
}

.logs-card :deep(.ip-geo-cell) {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  width: 100%;
}

.logs-card :deep(.ip-geo-cell__ip) {
  display: block;
  width: 100%;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.logs-card :deep(.ip-geo-cell__geo) {
  display: block;
  width: 100%;
  font-size: 11px;
  color: var(--fonu-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.logs-card :deep(.ip-geo-cell__geo--empty) {
  opacity: 0.45;
}

.ip-geo-cell {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 3px;
  min-width: 0;
  max-width: 100%;
}

.ip-geo-cell__ip {
  display: block;
  white-space: nowrap;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ip-geo-cell__geo {
  display: block;
  font-size: 11px;
  line-height: 1.35;
  color: var(--fonu-text-muted);
  white-space: nowrap;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
}

.log-duration {
  font-variant-numeric: tabular-nums;
}

.log-duration--slow {
  color: var(--fonu-warning);
  font-weight: 600;
}

.log-duration--critical {
  color: var(--fonu-error);
  font-weight: 600;
}

.logs-card :deep(.log-module-tag) {
  white-space: nowrap;
}
@media (max-width: 760px) {
  .logs-card { min-width: 0; }
}
.logs-card :deep(.fonu-card__header) { padding-bottom:10px; }
.logs-card :deep(.n-tabs-nav) { background:var(--fonu-bg-muted); padding:8px 12px 0; }
.logs-card :deep(.log-table .n-data-table-td) { padding-top:7px; padding-bottom:7px; font-size:12px; }
.logs-card :deep(.log-table .n-data-table-tr.log-row--error .n-data-table-td) { background:color-mix(in srgb,var(--fonu-error) 7%,transparent); }
.logs-card :deep(.log-table .n-data-table-tr.log-row--warn .n-data-table-td) { background:color-mix(in srgb,var(--fonu-warning) 7%,transparent); }

.log-workspace { display:grid; gap:12px; min-width:0; container-type:inline-size; }
.log-source-grid { display:grid; grid-template-columns:repeat(5,minmax(0,1fr)); gap:10px; }
.log-source { min-width:0; display:grid; gap:6px; padding:14px; border:1px solid var(--fonu-border); border-radius:var(--fonu-radius); background:var(--fonu-surface); text-align:left; color:var(--fonu-text); font:inherit; cursor:pointer; }
.log-source.is-active { border-color:var(--fonu-brand); background:color-mix(in srgb,var(--fonu-brand-soft) 45%,var(--fonu-surface)); }
.source-heading { display:flex; align-items:center; gap:7px; font-size:13px; color:var(--fonu-text-secondary); }
.source-heading .n-icon { font-size:18px; color:var(--fonu-brand-text); }
.source-check { margin-left:auto; }
.log-source strong { font-size:23px; line-height:1.2; font-variant-numeric:tabular-nums; }
.log-source small { font-size:11px; color:var(--fonu-text-secondary); }
.log-workspace-head { display:flex; align-items:center; justify-content:space-between; gap:12px; padding:16px; flex-wrap:wrap; border-bottom:1px solid var(--fonu-border); }
.log-workspace-head strong { font-size:16px; }
.log-workspace-head small { display:block; margin-top:4px; font-size:12px; color:var(--fonu-text-secondary); }
.log-head-actions { display:flex; gap:8px; flex-wrap:wrap; }
.log-error,.log-loading { display:flex; align-items:center; gap:10px; padding:12px 16px; color:var(--fonu-text-secondary); font-size:12px; }
.log-error { color:var(--fonu-error); }
.waf-rule-filter{max-width:130px;min-width:90px}.waf-match-details{margin-top:12px}.waf-match-row{display:grid;gap:4px;padding:8px 0;border-bottom:1px solid var(--fonu-border);overflow-wrap:anywhere}.waf-match-row small{color:var(--fonu-text-secondary)}
.detail-fields { display:grid; gap:0; }
.detail-fields > div { display:grid; grid-template-columns:105px minmax(0,1fr); gap:12px; padding:10px 0; border-bottom:1px solid var(--fonu-border); font-size:13px; }
.detail-fields span { color:var(--fonu-text-secondary); }
.detail-fields strong { font-weight:500; overflow-wrap:anywhere; }
.detail-console { padding:12px; max-height:260px; margin:0; user-select:text; cursor:text; }
.detail-review{display:flex;flex-wrap:wrap;align-items:center;gap:8px;justify-content:space-between;margin:12px 0}.detail-review .n-select{width:180px;max-width:100%}.detail-waf-note{font-size:12px;line-height:1.6;color:var(--fonu-text-secondary);margin:10px 0;}
.detail-actions { display:flex; gap:8px; margin-top:12px; flex-wrap:wrap; }
@container(max-width:840px) { .log-source-grid {grid-template-columns:repeat(3,minmax(0,1fr))} }
@container(max-width:680px) { .log-source-grid {grid-template-columns:repeat(2,minmax(0,1fr))} .log-source{padding:10px} .logs-card :deep(.n-tabs-nav){padding-inline:12px} }

.log-workspace { gap:10px; }
.waf-review-groups{display:grid;gap:8px;padding:12px 16px;border-bottom:1px solid var(--fonu-border);max-height:420px;overflow:auto}.waf-review-group{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;border-bottom:1px solid var(--fonu-border);padding:6px 0}.waf-review-group>div{min-width:0;flex:1 1 220px;overflow-wrap:anywhere}.waf-review-group small{display:block;color:var(--fonu-text-secondary);font-size:12px;line-height:1.5}.waf-batch{padding:8px 16px}
.log-source-grid { gap:10px; }
.log-source { padding:12px; }
.summary-caption { display:flex; justify-content:space-between; flex-wrap:wrap; gap:8px; font-size:11px; color:var(--fonu-text-secondary); }
.history-filters { display:grid; gap:9px; padding:12px 16px; border-bottom:1px solid var(--fonu-border); }
.filter-row { display:flex; align-items:center; gap:8px; flex-wrap:wrap; }
.filter-row > .n-input { flex:1 1 180px; min-width:0; width:auto; }
.filter-row > .n-select { width:145px; }
.filter-row > .range-select { width:150px; }
.filter-row > .n-date-picker { flex:1 1 300px; min-width:0; }
.filter-note { margin:0; color:var(--fonu-text-secondary); font-size:11px; }
.history-footer { display:flex; align-items:center; justify-content:space-between; gap:12px; flex-wrap:wrap; padding:12px 16px; border-top:1px solid var(--fonu-border); font-size:12px; color:var(--fonu-text-secondary); }
.history-footer small { display:block; font-size:11px; }
/* One compact row at normal FPK widths; wrap rather than overflow in narrow windows. */
.compact-filters { display:flex; flex-wrap:wrap; gap:8px; align-items:center; }
.compact-filters > .n-input { flex:1 1 110px; min-width:100px; width:auto; }
.compact-filters > .keyword { flex:2 1 150px; min-width:130px; }
.compact-filters > .range-select { flex:0 1 144px; width:144px; min-width:130px; }
.compact-filters > .status-select,.compact-filters > .kind-filter { flex:0 1 116px; width:116px; min-width:105px; }
.filter-actions { display:flex; align-items:center; gap:10px; flex:0 0 auto; white-space:nowrap; }
.custom-range-row { display:flex; align-items:center; gap:10px; flex-wrap:wrap; font-size:12px; color:var(--fonu-text-secondary); }
.custom-range-row > .n-date-picker { flex:0 1 420px; width:100%; min-width:0; }
@container(min-width:780px) { .compact-filters:not(.compact-filters--access):not(.compact-filters--waf) { flex-wrap:nowrap; } }
@container(min-width:1080px) { .compact-filters--access { flex-wrap:nowrap; } }
@container(min-width:1520px) { .compact-filters--waf { flex-wrap:nowrap; } }
@container(max-width:550px) { .history-filters,.history-footer {padding:10px} .compact-filters > .n-select {flex:1 1 120px;width:auto} .compact-filters > .keyword {flex-basis:100%} }
</style>


<style>
.clear-log-dialog{display:grid;gap:10px;line-height:1.65}.clear-log-dialog p{margin:0}.clear-log-warning{color:var(--fonu-error)}

.log-workspace,.history-filters { grid-template-columns:minmax(0,1fr); }
@container(max-width:640px) {
  .summary-caption { gap:2px; flex-direction:column; overflow-wrap:anywhere; }
  .log-workspace-head,.history-filters { padding:12px; gap:10px; }
  .compact-filters { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:8px; }
  .compact-filters > .n-input,.compact-filters > .n-select { width:100%; min-width:0; max-width:none; }
  .compact-filters:not(.compact-filters--waf) > .keyword,.compact-filters .filter-actions { grid-column:1/-1; }
  .compact-filters--waf > .kind-filter:last-of-type { min-width:0; }
  .compact-filters--waf > .n-select:nth-last-child(2) { grid-column:1/-1; }
  .filter-actions { justify-content:flex-end; gap:16px; }
  .log-head-actions { width:100%; display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); }
  .log-head-actions :deep(.n-button),.filter-actions :deep(.n-button) { min-height:34px; }
  .logs-card,.history-filters,.log-workspace-head > div { min-width:0; }
}
@container(max-width:320px) {
  .compact-filters { grid-template-columns:minmax(0,1fr); }
  .log-head-actions { display:flex; flex-wrap:wrap; }
}

</style>
