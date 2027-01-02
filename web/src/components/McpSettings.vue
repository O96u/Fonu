<template>
  <div class="workspace">
    <nav aria-label="MCP 管理">
      <n-button v-for="(title,key) in titles" :key="key" :type="tab===key?'primary':'default'" :secondary="tab===key" :bordered="false" :aria-current="tab===key?'page':undefined" @click="tab=key">{{title}}<b v-if="key==='pending'&&count">{{count}}</b></n-button>
    </nav>
  <FonuCard :title="titles[tab]" subtitle="Streamable HTTP · Bearer 认证">
    <template #header>
      <StatusBadge v-if="state" :kind="active ? 'success' : 'disabled'" :text="active ? active+' 个有效令牌' : '无有效令牌'" />
    </template>
    <div class="mcp-panel">
      <McpChanges v-show="!!review" :key="tab" :tab="review" :services="services" @count="count=$event" />
      <McpAudit v-if="tab==='audit'" :services="services" @report="usage=$event"/>
      <template v-if="tab==='clients'">
      <div class="pair scope-head">
        <span>今日调用 <strong>{{ usage?.Today ?? '—' }}</strong> 次 · 待审批 <strong>{{count}}</strong> 项</span>
        <div class="mcp-actions">
          <n-button @click="refreshUsage">刷新统计</n-button>
          <n-button @click="connect=true">连接配置</n-button>
          <n-button type="primary" :disabled="busy || !!secret" @click="edit()">新建客户端令牌</n-button>
        </div>
      </div>
      <div v-if="endpoint" class="address">
        <code>{{ endpoint }}</code>
        <n-button @click="copy(endpoint)">复制地址</n-button>
      </div>
      <small v-if="adminPrefix">飞牛桌面地址需要 NAS 登录。请在连接配置中填写指向 Fonu 管理端口的 HTTPS 地址，路径为 /mcp。</small>
      <small>远程连接请使用 HTTPS。通过 Tailscale Serve 接入时，请用 Serve 域名和端口替换本机地址。</small>
      <p v-if="error" role="alert">{{ error }} <n-button text :disabled="busy" @click="load()">刷新</n-button></p>
      <template v-if="state">
        <div v-if="secret" class="secret">
          <strong>请保存 {{ issuedTo }} 的新令牌</strong>
          <small>仅本次显示，请妥善保管，勿分享截图。</small>
          <div v-if="endpoint" class="address">
            <code>{{ visible ? secret : '••••••••••••••••' }}</code>
            <n-button @click="visible = !visible">{{ visible ? '隐藏' : '显示' }}</n-button>
            <n-button type="primary" @click="copy(secret)">复制令牌</n-button>
          </div>
          <div class="mcp-actions">
            <n-button @click="probe=secret;connect=true">测试与配置</n-button>
            <n-button @click="secret = ''; visible = false">已保存，收起</n-button>
          </div>
        </div>
        <div v-for="item in state.tokens" :key="item.id" class="pair scope">
          <div class="identity">
            <strong>{{ item.name }}</strong>
            <small>{{ item.read_service_id ? '服务 #'+item.read_service_id : '全实例' }} · {{ item.logs ? '含日志' : '基础查询' }} · {{ writeIDs(item).length ? (item.approval ? '审批写入 #' : '自动写入 #')+writeIDs(item).join('、#') : '只读' }}</small>
            <small v-if="usage">{{activity(item.id)}}</small>
            <small :class="{expired:expired(item)}">{{ item.expires_at ? (expired(item) ? '已过期 · ' : '到期 · ')+new Date(item.expires_at*1000).toLocaleString() : '永不过期' }}</small>
          </div>
          <div class="mcp-actions">
            <n-button :disabled="busy || !!secret" @click="edit(item)">修改并轮换</n-button>
            <n-button type="error" ghost :disabled="busy || editing" @click="revoke(item)">吊销</n-button>
          </div>
        </div>
        <small v-if="!state.tokens.length">暂无令牌。创建第一把令牌后即可连接。</small>
        <n-modal v-model:show="editing" preset="card" :mask-closable="!busy" :closable="!busy" :close-on-esc="!busy" :style="tokenStyle" :content-style="{overflowY:'auto',minHeight:0}" :title="id?'修改权限并轮换令牌':'新建客户端令牌'">
         <div class="token-form">
          <div class="token-field">
            <strong>客户端名称</strong>
            <n-input v-model:value="name" :maxlength="64" placeholder="例如 NAS 巡检助手" aria-label="客户端名称"/>
          </div>
          <div class="token-field">
            <strong>服务读取范围</strong>
            <n-select v-model:value="readID" to="body" filterable clearable :options="services" placeholder="全部服务" aria-label="服务读取范围"/>
            <small>查询和预览无需审批。{{ readID ? '仅可读取所选服务。证书列表和全局访问计数不可用。' : '可读取全部服务。下方的写入授权不会缩小读取范围。' }}</small>
          </div>
          <div class="pair token-toggle"><span>读取范围内的 WAF 和访问日志</span><n-switch v-model:value="logs" aria-label="读取日志"/></div>
          <div class="token-field">
            <strong>WAF 写入范围（可多选）</strong>
            <n-tree-select :value="targets" multiple checkable cascade check-strategy="child" default-expand-all
              to="body" :max-tag-count="2" filterable clearable :options="writeOptions"
              :virtual-scroll="false" :disabled="serviceError" @update:value="setTargets"
              placeholder="不授权写入（默认）" aria-label="WAF 写入范围"/>
            <small v-if="serviceError" role="alert">服务加载失败，请刷新页面后重试。</small>
            <small v-else-if="invalidTargets" role="alert">存在超出读取范围或已删除的规则。<n-button text type="primary" @click="targets=targets.filter(id=>writable.some(s=>s.value===id))">移除无效选择</n-button></small>
            <small v-else>勾选服务可选中组内全部规则，也可按域名单选。每次变更只修改一条规则。</small>
          </div>
          <div v-if="targets.length" class="pair token-toggle">
            <div><strong>自动发布</strong><small>{{ automatic ? '无需审批，客户端可以直接修改防护配置。' : '变更需管理员在「待审批」中确认。' }}</small></div>
            <n-switch v-model:value="automatic" aria-label="自动发布"/>
          </div>
          <div class="token-field">
            <strong>过期时间（本地时间）</strong>
            <n-date-picker v-model:value="expires" to="body" placement="top-start" type="datetime" clearable placeholder="留空表示永不过期" style="width:100%"/>
            <small v-if="expires !== null && expires <= now" class="expired">请选择将来时间，或清空过期时间。</small>
          </div>
          <small v-if="error" role="alert">{{error}}</small>
         </div>
         <template #footer>
          <div class="mcp-actions">
            <n-button :disabled="busy" @click="editing=false">取消</n-button>
            <n-button type="primary" :loading="busy" :disabled="busy || (!!readID && !services.some(s=>s.value===readID)) || (invalidTargets) || !name.trim() || (expires !== null && expires <= now)" @click="save">{{ id ? '确认轮换' : '生成令牌' }}</n-button>
          </div>
         </template>
        </n-modal>
      </template>
      </template>
    </div>
  </FonuCard>
  <n-modal v-model:show="connect" preset="card" title="连接配置" :style="modalStyle" @after-leave="probe='';result=''">
    <div class="write-scope">
      <span>接入地址</span>
      <n-input v-model:value="address" aria-label="接入地址"/>
      <small>远程连接请填写 HTTPS 地址，末尾保留 /mcp。模板不含真实令牌。</small>
      <n-select v-model:value="format" :options="formats" aria-label="配置格式"/>
      <pre>{{config}}</pre>
      <n-button :disabled="!validURL" @click="copy(config)">复制配置</n-button>
      <small>{{format==='json'?'将 YOUR_TOKEN 替换为已保存的客户端令牌。':'在客户端环境变量 FONU_MCP_TOKEN 中设置令牌。'}}</small>
      <strong>本机连接测试</strong>
      <small>使用当前 Fonu 实例验证令牌并查询工具列表。不会向上方地址发送令牌，也不验证远程网络。</small>
      <n-input v-model:value="probe" type="password" :input-props="{autocomplete:'off'}" placeholder="粘贴要验证的令牌" aria-label="测试令牌" @update:value="result=''"/>
      <small role="status">{{result}}</small>
      <div class="mcp-actions"><n-button @click="connect=false">关闭</n-button><n-button type="primary" :loading="testing" :disabled="!probe.trim()" @click="test">测试连接</n-button></div>
    </div>
  </n-modal>
  </div>
</template>
<script setup lang="ts">
import { adminPrefix } from '../utils/adminBase'

import { computed, onMounted, onUnmounted, ref } from 'vue'
import { NModal, NButton, NDatePicker, NInput, NSelect, NTreeSelect, NSwitch, useDialog, useMessage } from 'naive-ui'
import { api } from '../api/client'
import { buildServiceBlocks } from '../utils/proxyServices'
import McpAudit from "./McpAudit.vue"
import McpChanges from "./McpChanges.vue"
import FonuCard from './FonuCard.vue'
import StatusBadge from './StatusBadge.vue'
import { copyToClipboard } from '../utils/clipboard'

type State = Awaited<ReturnType<typeof api.mcpSettings>>
type Client = State['tokens'][number]
type Change = Parameters<typeof api.mcpSettings>[0]
const dialog = useDialog()
const message = useMessage()
const endpoint = adminPrefix ? '' : location.origin + '/mcp'
const titles={clients:'客户端管理',pending:'待审批',history:'变更历史',audit:'调用审计'}
const tab=ref<keyof typeof titles>('clients')
const review=computed(()=>tab.value==='pending'||tab.value==='history'?tab.value:null)
const count=ref(0)
const usage=ref<Awaited<ReturnType<typeof api.mcpAudit>>>()
const tokenStyle={width:'min(560px, calc(100vw - 24px))',maxHeight:'calc(100dvh - 32px)'}
const modalStyle={width:'min(560px, calc(100vw - 24px))',maxHeight:'90dvh',overflowY:'auto' as const}
const connect=ref(false),probe=ref(''),result=ref(''),testing=ref(false)
const address=ref(endpoint),format=ref('json')
const formats=[{value:'json',label:'HTTP JSON'},{value:'codex',label:'Codex TOML'}]
const validURL=computed(()=>{
 try{
 const u=new URL(address.value)
 return !u.username&&!u.password&&!u.search&&!u.hash&&u.pathname==='/mcp'&&(u.protocol==='https:'||(u.protocol==='http:'&&['127.0.0.1','localhost','[::1]'].includes(u.hostname)))
 }catch{return false}
})
const config=computed(()=>!validURL.value?'请输入有效的 HTTPS 或本机回环地址':format.value==='json'?JSON.stringify({mcpServers:{fonu:{type:'http',url:address.value,headers:{Authorization:'Bearer YOUR_TOKEN'}}}},null,2):'[mcp_servers.fonu]\nurl = '+JSON.stringify(address.value)+'\nbearer_token_env_var = "FONU_MCP_TOKEN"')
async function test(){
 testing.value=true
 try{result.value='连接成功，返回 '+(await api.mcpTest(probe.value.trim())).tools+' 个工具'}
 catch(e){result.value=e instanceof Error?e.message:'测试失败'}
 finally{probe.value='';testing.value=false}
}
async function refreshUsage(){
 try{usage.value=await api.mcpAudit('summary=1')}
 catch{message.error('无法加载调用统计')}
}
function activity(id:string){
 const u=usage.value?.Clients[id]
 return u?'留存调用 '+u.Count+' 次 · 最近 '+new Date(u.At*1000).toLocaleString()+' · '+(u.IP||'来源未知'):'暂无调用记录'
}
const state = ref<State>()
const error = ref('')
const busy = ref(false)
const editing = ref(false)
const visible = ref(false)
const secret = ref('')
const issuedTo = ref('')
const id = ref('')
const name = ref('')
const logs = ref(false)
const readID = ref<number|null>(null)
const automatic = ref(false)
const targets = ref<number[]>([])
const expires = ref<number|null>(null)
const now = ref(Date.now())
let skew = 0
const clock = window.setInterval(() => { now.value = Date.now()+skew },1000)
onUnmounted(() => window.clearInterval(clock))
const expired = (item:Client) => !!item.expires_at && item.expires_at*1000 <= now.value
const active = computed(() => state.value?.tokens.filter(t=>!expired(t)).length || 0)
const services = ref<{label:string; value:number; name:string; address:string; group:number}[]>([])
function writeIDs(item?:Client){return item?.waf_service_ids ?? (item?.waf_service_id ? [item.waf_service_id] : [])}
const writable=computed(()=>services.value.filter(s=>!readID.value||readID.value===s.value))
const writeOptions = computed(() => {
  const groups = new Map<number, typeof services.value>()
  for (const item of writable.value) {
    const group = groups.get(item.group)
    if (group) group.push(item)
    else groups.set(item.group, [item])
  }
  return Array.from(groups, ([key, items]) => {
    const first = items[0]
    if (items.length === 1) return {key:first.value, label:first.label}
    return {
      key:'group-'+key, label:first.name+' · '+items.length+' 条规则',
      children:items.map(item=>({key:item.value,label:item.address+' · #'+item.value}))
    }
  })
})
function setTargets(keys:(string|number)[] | null) {
  targets.value = (keys ?? []).filter((key): key is number => typeof key === 'number')
}
const invalidTargets=computed(()=>targets.value.some(id=>!writable.value.some(s=>s.value===id)))
const selected=computed(()=>writable.value.filter(s=>targets.value.includes(s.value)).map(s=>s.label).join('、'))
const serviceError = ref(false)
async function copy(value:string) {
  if (await copyToClipboard(value)) message.success('已复制到剪贴板')
  else message.error('复制失败，请手动复制')
}
function edit(item?:Client) {
  id.value=item?.id || ''
  name.value=item?.name || ''
  readID.value=item?.read_service_id || null
  automatic.value=!!item && writeIDs(item).length>0 && !item.approval
  targets.value=[...writeIDs(item)]
  logs.value=!!item?.logs
  expires.value=item?.expires_at ? item.expires_at*1000 : null
  editing.value=true
}
function revoke(item:Client) {
  dialog.warning({title:'吊销客户端令牌？',content:'「'+item.name+'」将立即失去访问权限。其他客户端不受影响。',positiveText:'吊销',negativeText:'取消',onPositiveClick:()=>load({action:'revoke',id:item.id})})
}
function save() {
  const change: Change = {action:id.value?'rotate':'create',id:id.value,name:name.value.trim(),logs:logs.value,read_service_id:readID.value||0,auto_apply:automatic.value,waf_service_ids:targets.value,expires_at:Math.floor((expires.value||0)/1000)}
  if (!id.value && !targets.value.length) return load(change)
  dialog.warning({title:id.value?'轮换此客户端令牌？':'授权修改 WAF？',
    content:(id.value?'该客户端的旧令牌立即失效。':'')+(selected.value?(automatic.value?'新令牌可直接修改 ':'新令牌可提交变更，需人工审批。目标为 ')+selected.value+' 的防护配置。':'其他客户端不受影响。'),
    positiveText:'确认',negativeText:'取消',onPositiveClick:()=>load(change)})
}
async function load(change?:Change) {
  if (busy.value) return
  busy.value=true
  error.value=''
  try {
    const result=await api.mcpSettings(change)
    skew=result.now*1000-Date.now()
    now.value=result.now*1000
    state.value={...result,token:''}
    if (change) {
      editing.value=false
      if (change.action !== 'revoke' || !result.tokens.some(t => t.name === issuedTo.value)) {
        secret.value=result.token
        issuedTo.value=change.name||''
      }
      visible.value=false
      if (change.action==='revoke') message.success('已吊销令牌')
    }
  } catch(e) {error.value=e instanceof Error?e.message:'操作失败，请刷新确认状态'}
  finally {busy.value=false}
}
onMounted(async () => {
  void refreshUsage()
  void load()
  try {
    const [rules,business] = await Promise.all([api.listProxies(),api.getProxyBusiness().catch(()=>null)])
    // A missing business group must never broaden a group selection.
    const groups = new Map<number,number>()
    if (business) {
      for (const block of buildServiceBlocks(rules,business)) {
        for (const rule of block.rules) groups.set(rule.id,block.rules[0].id)
      }
    }
    services.value=rules.map(r=>{
      const name=r.name?.trim() || '未命名服务'
      const address=r.hosts?.length
        ? r.hosts.map(h=>h.hostname+':'+(h.listen_port || r.listen_port)).join('、')
        : r.domain+':'+r.listen_port
      return {value:r.id,group:groups.get(r.id) ?? r.id,name,address,label:'#'+r.id+' '+name+' · '+address}
    })
  } catch { serviceError.value=true }
})
</script>
<style scoped>
.token-form,.token-field { display:grid; grid-template-columns:minmax(0,1fr); gap:8px; }
.token-form { padding-top:18px; gap:18px; }
.token-toggle { padding:12px 14px; border-radius:8px; background:var(--fonu-bg-muted); border:1px solid var(--fonu-border); }
.token-toggle small { margin-top:4px; }

.workspace{display:grid;gap:14px;grid-template-columns:minmax(0,1fr)}
nav{display:flex;gap:4px;overflow-x:auto}
nav b{margin-left:6px;padding:2px 6px;border-radius:10px;background:var(--fonu-bg);font-size:12px}
.scope-head{flex-wrap:wrap}
pre{white-space:pre-wrap;overflow-wrap:anywhere;background:var(--fonu-bg);border-radius:8px;padding:12px;margin:0}
.identity { min-width:0; overflow-wrap:anywhere }
.scope { flex-wrap:wrap }
.expired,[role=alert] { color:var(--fonu-error) }
.mcp-panel { display:grid; gap:16px; grid-template-columns:minmax(0,1fr); color:var(--fonu-text); }
strong { font-weight: 550; }
small { display:block; font-size:12px; color:var(--fonu-text-secondary); line-height:1.6; }
.pair, .address, .mcp-actions { display:flex; align-items:center; gap:8px; justify-content:space-between; }
.address { margin:7px 0; border:1px solid var(--fonu-border); border-radius:8px; padding:6px 8px 6px 12px; background:var(--fonu-bg); }
code { flex:1; min-width:0; overflow-wrap:anywhere; user-select:all; font-size:13px; }
.scope { border-top:1px solid var(--fonu-border); padding:14px 0 0; }
.scope small,.secret small { margin-top:4px; }
.write-scope { display:grid; grid-template-columns:minmax(0,1fr); gap:8px; }
.secret { padding:12px; border-radius:8px; background:rgba(234,163,34,.09); }
.mcp-actions { justify-content:flex-end; flex-wrap:wrap; min-width:0; }
.scope .mcp-actions { margin-inline-start:auto; }
.write-scope .mcp-actions { margin-top:4px; }
@container(max-width:460px){
  .secret .address { flex-wrap:wrap; justify-content:flex-end; }
  .secret code { flex-basis:100%; }
}
</style>
