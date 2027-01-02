import { adminPrefix } from '../utils/adminBase'
import type {
  AccessLogEntry,
  ApiError,
  AppVersion,
  AuthStatus,
  AwarenessLiveSnapshot,
  AnalyticsOverview,
  AnalyticsMetric,
  AnalyticsMetricDetail,
  AwarenessRange,
  CertificateCAOption,
  CertExportPathHints,
  CertExportSettings,
  CertificateRecord,
  DashboardStatus,
  DDNSConfig,
  DDNSSavePayload,
  DDNSTestPayload,
  FRPResponse,
  FRPSavePayload,
  FRPSaveResponse,
  FRPStatus,
  DiscoveredService,
  FsDirListResponse,
  ProxyBusinessState,
  ProxyBusinessChange,
  ProxyClientConn,
  ProxyEntry,
  ProxyEntrySavePayload,
  ProxyRule,
  WAFProfileState,
  WAFProfiles,
  WAFBan,
  ProxySavePayload,
  ProxyTraffic,
  SettingsMap,
  SystemLogEntry,
  NotifyTestPayload,
  DNSHEAccount,
  DNSHEAccountPayload,
  DNSHEDomain,
  DNSHEGift,
  DNSHERegisterResult,
  DNSHERenewResult,
} from './types'

export function asList<T>(value: T[] | null | undefined): T[] {
  return Array.isArray(value) ? value : []
}

const REQUEST_TIMEOUT_MS = 30_000
const CERT_REQUEST_TIMEOUT_MS = 10 * 60_000
const BACKUP_REQUEST_TIMEOUT_MS=10*60_000+5000

async function request<T>(path: string, init?: RequestInit, timeoutMs = REQUEST_TIMEOUT_MS): Promise<T> {
  const controller = new AbortController()
  const timeout = setTimeout(() => controller.abort(), timeoutMs)
  const abort = () => controller.abort()
  if (init?.signal?.aborted) abort()
  else init?.signal?.addEventListener('abort', abort, { once: true })
  try {
    return await requestWithSignal<T>(path, init, controller.signal)
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      throw new Error(
        path.startsWith('/api/backup/') ? '备份操作超时，请检查备份列表或系统日志' : path.startsWith('/api/settings/geo/database/') ? '数据库操作超时，请刷新状态后确认结果' : timeoutMs > REQUEST_TIMEOUT_MS
          ? '证书操作超时，请稍后在证书列表查看状态，或在「日志 → 实时日志」查看运行日志'
          : '请求超时，请检查 Fonu 服务或原生网关状态',
      )
    }
    throw error
  } finally {
    clearTimeout(timeout)
    init?.signal?.removeEventListener('abort', abort)
  }
}

// Keep the WebView proof in memory and send it only on same-origin API writes.
let pageProof = ''

async function requestWithSignal<T>(path: string, init?: RequestInit, signal?: AbortSignal, refreshed = false): Promise<T> {
  const headers = new Headers(init?.headers)
  if (typeof init?.body === 'string' && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  const method = init?.method?.toUpperCase() ?? 'GET'
  const bootstrap = method === 'GET' && path === '/api/auth/status'
  if (bootstrap) headers.set('X-Fonu-Bootstrap', '1')
  if (pageProof && !['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    headers.set('X-Fonu-Page', pageProof)
  }
  const response = await fetch(adminPrefix + path, {
    ...init,
    mode: 'same-origin',
    credentials: 'include',
    signal: signal ?? init?.signal,
    headers,
  })

  // Only replay an explicit pre-handler rejection, never a business failure
  // or a network timeout. A suspended WebView may outlive a server restart.
  if (!refreshed && !bootstrap && response.status === 403 &&
      response.headers.get('X-Fonu-Refresh') === '1' &&
      !['GET', 'HEAD', 'OPTIONS'].includes(method) && (typeof ReadableStream === 'undefined' || !(init?.body instanceof ReadableStream))) {
    await requestWithSignal<AuthStatus>('/api/auth/status', undefined, signal, true)
    if (pageProof) return requestWithSignal<T>(path, init, signal, true)
  }

  if (!response.ok) {
    if (refreshed && response.status === 403 && response.headers.get('X-Fonu-Refresh') === '1') {
      throw new Error('页面验证失败，请允许本站 Cookie，关闭旧窗口后重新打开，或改用独立网页。')
    }
    let message = '请求失败'
    try {
      const body = (await response.json()) as ApiError
      if (body.error) {
        message = body.error
      }
    } catch {
      // ignore
    }
    throw new Error(message)
  }

  if (bootstrap) pageProof = response.headers.get('X-Fonu-Page') ?? ''
  if (response.status === 204) {
    return undefined as T
  }
  return (await response.json()) as T
}

export interface AdminAccessConfig {lan_only:boolean;allowed:string[];trusted_proxies:string[]}
export interface AdminAccessInfo {config:AdminAccessConfig;peer:string;client:string;source_warning?:string}

export interface DDNSNetworkConfig {
  ipv4_method?: 'auto' | 'nic' | 'http'
  ipv6_method?: 'auto' | 'nic' | 'http'
  ipv4_interface?: string
  ipv6_interface?: string
  ipv4_sources: string[]
  ipv6_sources: string[]
  public_dns: 'system' | 'aliyun' | 'cloudflare' | 'google'
}

export interface GeoDatabaseInfo { ready:boolean; size:number; updated_at?:string; source?:'official'|'custom'|'remote'; format?:string; province?:boolean; city?:boolean; district?:boolean; isp?:boolean; selection_error?:string }
export interface GeoProviderInput {kind?:''|'snapshot'|'apnic'|'local'|'local_cidr'|'generated';ipv4_enabled?:boolean;ipv6_enabled?:boolean;url:string;token:string;clear_token:boolean;timeout_seconds:number;update_hours:number}
export interface GeoProviderStatus {kind?:GeoProviderInput['kind'];ipv4_enabled?:boolean;ipv6_enabled?:boolean;country_only?:boolean;preview?:{policies:number;ipv4:number;ipv6:number;previous_ipv4:number;previous_ipv6:number;added_ipv4?:number;removed_ipv4?:number;added_ipv6?:number;removed_ipv6?:number};history?:{version:string;updated_at:string;ipv4:number;ipv6:number;kind?:string}[];mode:'builtin'|'custom';url?:string;has_token:boolean;timeout_seconds:number;update_hours:number;version?:string;updated_at?:string;ipv4:number;ipv6:number;district_v4:boolean;district_v6:boolean;isp_v4:boolean;isp_v6:boolean;error?:string}
export interface GeoPolicyStatus { state?:string; revision?:number; region_policies?:number; region_cidrs_v4?:number; region_cidrs_v6?:number; published_at?:string }
export interface GeoDatabaseStatus { ipv4:GeoDatabaseInfo; ipv6:GeoDatabaseInfo; updating:boolean }
export interface WAFSummary {inspected?:number;inspected_hits?:number;threshold_hits?:number;would_block_hits?:number;score_known?:number;from:string;to:string;detect:number;block:number;whitelist?:number;preview:number;categories:{category:string;count:number}[];trend?:{from:string;detect:number;block:number;whitelist?:number}[];dropped:number}
export interface NativeCompatibility {waf_off?:number;waf_detect?:number;waf_block?:number;rules:number;compatible:number;listeners:number;routes:number;low_ports:number[];issues:{rule_id:number;service:string;code:string;message:string}[];ready:boolean}
export interface NativeLiveStatus {state:string;listeners:number;revision:number;connections?:number;retired_connections?:number;waf_engines?:number;metrics?:{requests:number;active:number;completed:number;forbidden:number;rate_limited:number;bad_gateway:number;unavailable:number;gateway_timeout:number;upstream_5xx:number;waf_requests:number;waf_blocked:number;waf_partial:number;waf_overload:number;waf_micros:number;waf_queued?:number;waf_queue_admitted?:number;waf_queue_full?:number;waf_queue_timeout?:number;waf_queue_canceled?:number;waf_queue_micros?:number;waf_inspection_errors?:number;waf_capacity_service?:number;waf_capacity_engine?:number;waf_capacity_global?:number;waf_capacity_response?:number;waf_capacity_memory?:number;waf_waiting?:number;waf_transactions_active?:number;waf_response_active?:number;whitelist_requests?:number;waf_whitelist_detect?:number;waf_whitelist_skip?:number}}
export interface NativeGatewayStatus {live?:NativeLiveStatus;live_partial?:number;live_partial_blocked?:number;access_completed?:number;access_failed?:number;coraza_version:string;crs_version:string;dropped_events?:number}
export interface NativeGatewayTest {normal_status:number;detect_status:number;block_status:number;rule_ids:number[];detect_rule_ids:number[];passed:boolean}
export type CredentialModule='frp'|'ddns'|'dnshe'|'notify'|'certificate'
export interface CredentialStatusReport {items:{module:CredentialModule;label:string;state:'valid'|'invalid'|'missing'}[];valid:number;invalid:number}
export type McpPlan = {before:Record<string,unknown>;after:Record<string,unknown>;creates_profile:boolean}
export const api = {
  mcpTest: (token:string)=>request<{tools:number}>('/api/settings/mcp/test',{method:'POST',body:JSON.stringify({token})}),
  mcpAudit: (params:string)=>request<{Today:number;Total:number;More:boolean;Clients:Record<string,{Name:string;At:number;Count:number;IP:string}>;Calls:{ID:number;At:number;Name:string;Client:string;Tool:string;IP:string;Kind:string;Service:number;Outcome:string;Ms:number}[]}>('/api/settings/mcp/audit?'+params),
  mcpApprovals: () => request<{id:string;client:string;expires_at:string;plan:McpPlan;rollback_of:number}[]>('/api/settings/mcp/approvals'),
  mcpDecision: (id:string,decision:'approve'|'reject') => request('/api/settings/mcp/approvals',{method:'POST',body:JSON.stringify({id,decision})},120000),
  mcpHistory: (service:number) => request<{id:number;client_name:string;approved:boolean;at:number;plan:McpPlan;rollback_of:number}[]>('/api/settings/mcp/history?service_id='+service),
  mcpRestore: (service:number,change_id:number) => request('/api/settings/mcp/history?service_id='+service,{method:'POST',body:JSON.stringify({change_id})},120000),
  mcpSettings: (change?: { action:'create'|'rotate'|'revoke'; id?:string; name?:string; logs?:boolean; waf_service_ids?:number[]; read_service_id?:number; auto_apply?:boolean; expires_at?:number }) =>
    request<{ enabled:boolean; now:number; token:string; tokens:{id:string;name:string;logs:boolean;waf_service_id:number;waf_service_ids?:number[];read_service_id:number;approval:boolean;expires_at:number}[] }>('/api/settings/mcp',
      change ? { method:'POST', body:JSON.stringify(change) } : undefined),
  getWAFSummary:(serviceId?:number)=>request<WAFSummary>('/api/waf/summary'+(serviceId?`?service_id=${serviceId}`:'')),
  getWAFProfiles:()=>request<WAFProfileState>('/api/waf/profiles'),
  async downloadWAFRule(name:string) {
    const response=await fetch(adminPrefix + '/api/waf/rules/'+encodeURIComponent(name)+'/download',{credentials:'include'})
    if(!response.ok)throw new Error('下载规则文件失败')
    const url=URL.createObjectURL(await response.blob())
    const link=document.createElement('a')
    link.href=url;link.download=name;document.body.appendChild(link)
    link.click();link.remove()
    window.setTimeout(()=>URL.revokeObjectURL(url),1000)
  },
  saveWAFProfiles:(config:WAFProfiles,revision:string,rollback=false)=>request<WAFProfileState>('/api/waf/profiles',{method:'PUT',body:JSON.stringify({config,revision,rollback})},120_000),
  getWAFBans:()=>request<WAFBan[]>('/api/waf/bans'),
  releaseWAFBan:(service_id:number,ip:string)=>request<{released:boolean}>('/api/waf/bans/release',{method:'POST',body:JSON.stringify({service_id,ip})}),
  updateWAFModes:(ids:number[],mode:'inherit'|'off'|'detect'|'block')=>request<ProxyRule[]>('/api/waf/services/mode',{method:'PUT',body:JSON.stringify({ids,mode})}),
  updateWAFPolicies:(ids:number[],changes:{mode?:'inherit'|'off'|'detect'|'block';profile_id?:string;ip_whitelist?:string[];ip_whitelist_waf?:'inherit'|'detect'|'off'})=>request<ProxyRule[]>('/api/waf/services/mode',{method:'PUT',body:JSON.stringify({ids,...changes})}),
  nativeGatewayCompatibility:()=>request<NativeCompatibility>('/api/native-gateway/compatibility'),
  nativeGatewayStatus:()=>request<NativeGatewayStatus>('/api/native-gateway/status'),
  nativeGatewaySelfTest:()=>request<NativeGatewayTest>('/api/native-gateway/self-test',{method:'POST'},60_000),
  getGeoProvider: () => request<GeoProviderStatus>('/api/settings/geo/provider'),
  testGeoProvider: (input:GeoProviderInput&{mode?:'builtin'|'custom'}) => request<GeoProviderStatus>('/api/settings/geo/provider/test',{method:'POST',body:JSON.stringify(input)},300_000),
  saveGeoProvider: (input:GeoProviderInput&{mode:'builtin'|'custom'}) => request<GeoProviderStatus>('/api/settings/geo/provider',{method:'PUT',body:JSON.stringify(input)},300_000),
  importGeoCIDR: (file:File,ipv4:boolean,ipv6:boolean,preview=false) => request<GeoProviderStatus>('/api/settings/geo/provider/local?'+new URLSearchParams({ipv4:String(ipv4),ipv6:String(ipv6),preview:preview?'1':'0'}),{method:'POST',body:file,headers:{'Content-Type':'application/octet-stream'}},300_000),
  importXDB: (file:File,family:string,format:string,sample:string) => request<GeoDatabaseStatus>('/api/settings/geo/xdb/import?'+new URLSearchParams({family,format,sample}),{method:'POST',body:file,headers:{'Content-Type':'application/octet-stream'}},600_000),
  getXDBStatus: () => request<GeoDatabaseStatus>('/api/settings/geo/xdb/status'),
  restoreXDB: (family:string) => request<GeoDatabaseStatus>('/api/settings/geo/xdb/restore?'+new URLSearchParams({family}),{method:'POST'},540_000),
  refreshGeoProvider: () => request<GeoProviderStatus>('/api/settings/geo/provider/refresh',{method:'POST'},300_000),
  getGeoDatabase: () => request<GeoDatabaseStatus>('/api/settings/geo/database'),
  getGitHubProxy: () => request<{proxy:string}>('/api/settings/geo/github-proxy'),
  saveGitHubProxy: (proxy:string) => request<{proxy:string}>('/api/settings/geo/github-proxy',{method:'PUT',body:JSON.stringify({proxy})}),
  refreshGeoDatabase: () => request<{ipv4_error?:string;ipv6_error?:string;status:GeoDatabaseStatus}>('/api/settings/geo/database/refresh',{method:'POST'},840_000),
  getDDNSNetwork: () => request<{config: DDNSNetworkConfig; defaults: DDNSNetworkConfig; interfaces?: string[]}>('/api/ddns/network'),
  saveDDNSNetwork: (config: DDNSNetworkConfig) => request<DDNSNetworkConfig>('/api/ddns/network', {method:'PUT', body:JSON.stringify(config)}),
  testDDNSNetwork: (config: DDNSNetworkConfig) => request<{public_ipv4:string; public_ipv6:string; ipv4_error?:string; ipv6_error?:string; ipv4_source?:string; ipv6_source?:string; ipv4_detail?:string; ipv6_detail?:string; elapsed_ms?:number}>('/api/ddns/network/test', {method:'POST', body:JSON.stringify(config)}, 15_000),
  getVersion: () => request<AppVersion>('/api/version'),
  authStatus: () => request<AuthStatus>('/api/auth/status'),
  setup: (username: string, password: string) =>
    request<{ message: string }>('/api/auth/setup', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  login: (username: string, password: string) =>
    request<{ message: string }>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  logout: () => request<{ message: string }>('/api/auth/logout', { method: 'POST' }),
  updateAccount: (input: {current_password:string;new_username?:string;new_password?:string}) =>
    request<{username:string;relogin:boolean}>('/api/auth/account',{method:'PUT',body:JSON.stringify(input)}),
  changePassword: (old_password: string, new_password: string) =>
    request<{ message: string }>('/api/auth/password', {
      method: 'POST',
      body: JSON.stringify({ old_password, new_password }),
    }),
  changeUsername: (password: string, new_username: string) =>
    request<{ message: string }>('/api/auth/username', {
      method: 'POST',
      body: JSON.stringify({ password, new_username }),
    }),

  getStatus: (localOnly=false) => request<DashboardStatus>('/api/status'+(localOnly?'?local=1':'')),
  getPublicIP: (refresh=false, signal?:AbortSignal) => request<{public_ipv4:string;public_ipv6:string;checked_at:string}>(`/api/public-ip${refresh?'?refresh=1':''}`,{signal}),
  getRuntime: (signal?:AbortSignal) => request<{proxy_engine?:string;native_live?:NativeLiveStatus;access_completed?:number;access_failed?:number;uptime_seconds:number;rss_bytes?:number;heap_bytes:number;goroutines:number;memory_detail?:{heap_inuse_bytes:number;heap_idle_bytes:number;heap_released_bytes:number;stack_inuse_bytes:number;go_sys_bytes:number;go_objects:number;gc_count:number;gc_pause_total_ns:number;go_memory_limit_bytes:number};heap_profile_enabled?:boolean;host_cpu_total?:number;host_cpu_idle?:number;host_memory_total?:number;host_memory_available?:number;versions?:Record<string,string>;processes?:Record<string,{running:boolean;rss_bytes:number;processes:{pid:number;start:number;ticks:number;rss_bytes:number;fd_count?:number}[]}>}>('/api/runtime',{signal}),
  getNotifications: (before=0,filter:"all"|"unread"="all",category="",limit=20,offset=0) => request<{rows:import("./types").NotificationNotice[];unread:number;total:number;next_before?:number}>(`/api/notifications?${new URLSearchParams({before:String(before),filter,category,limit:String(limit),offset:String(offset)})}`),
  readAllNotifications: () => request<{unread:number}>("/api/notifications/read-all",{method:"POST"}),
  clearReadNotifications: () => request<{unread:number}>("/api/notifications/read",{method:"DELETE"}),
  readNotifications: (ids:number[]) => request<{unread:number}>("/api/notifications/read",{method:"POST",body:JSON.stringify({ids})}),
  getNotifyHistory: (signal?:AbortSignal) => request<{at:string;event:string;channel:string;state:string;detail:string}[]>('/api/settings/notify/history',{signal}),
  getAwarenessLive: (range: AwarenessRange = 'today') => {
    const q = range && range !== 'today' ? `?range=${encodeURIComponent(range)}` : ''
    return request<AwarenessLiveSnapshot>(`/api/awareness/live${q}`)
  },
  getAnalyticsDetail: (range: AwarenessRange, metric:AnalyticsMetric, at:string, offset:number, signal?:AbortSignal, limit=50) => request<AnalyticsMetricDetail>('/api/analytics/detail?'+new URLSearchParams({range,metric,at,offset:String(offset),limit:String(limit)}),{signal}),
  getAnalyticsOverview: (range: AwarenessRange = 'today', signal?: AbortSignal, compact=false) => {
    const params=new URLSearchParams()
    if(range!=='today')params.set('range',range)
    if(compact)params.set('scope','summary')
    const q=params.size?'?'+params.toString():''
    return request<AnalyticsOverview>(`/api/analytics/overview${q}`, { signal }, 120_000)
  },
  getProxyBusiness: () => request<ProxyBusinessState>('/api/proxy-groups'),
  changeProxyBusiness: (payload:ProxyBusinessChange) => request<ProxyBusinessState>('/api/proxy-groups',{method:'POST',body:JSON.stringify(payload)}),
  listProxies: () => request<ProxyRule[]>('/api/proxies'),
  listProxyEntries: () => request<ProxyEntry[]>('/api/proxy-entries'),
  createProxyEntry: (payload: ProxyEntrySavePayload) =>
    request<ProxyEntry>('/api/proxy-entries', { method: 'POST', body: JSON.stringify(payload) }),
  updateProxyEntry: (id: number, payload: Partial<ProxyEntrySavePayload>) =>
    request<ProxyEntry>(`/api/proxy-entries/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteProxyEntry: (id: number) => request<void>(`/api/proxy-entries/${id}`, { method: 'DELETE' }),
  cloneProxyEntry: (id: number, payload: ProxyEntrySavePayload) =>
    request<ProxyEntry>(`/api/proxy-entries/${id}/clone`, { method: 'POST', body: JSON.stringify(payload) }),
  reorderProxyEntries: (ids: number[]) =>
    request<void>('/api/proxy-entries/reorder', { method: 'PUT', body: JSON.stringify({ ids }) }),
  saveProxyBatch: (payload: { update_id?: number; update?: Partial<ProxySavePayload>; create: ProxySavePayload[] }) =>
    request<ProxyRule[]>('/api/proxies/batch', { method: 'POST', body: JSON.stringify(payload) }),
  createProxy: (payload: ProxySavePayload) =>
    request<ProxyRule>('/api/proxies', { method: 'POST', body: JSON.stringify(payload) }),
  updateProxy: (id: number, payload: Partial<ProxySavePayload>) =>
    request<ProxyRule>(`/api/proxies/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  accessBlacklist: (payload: {host:string;port:number;ip:string;action:'inspect'|'block'|'unblock';rule_id?:number}) =>
    request<{rule_id:number;rule_name:string;ip:string;exact:boolean;covered:boolean;changed:boolean;whitelist_mode:boolean}>('/api/proxies/access-blacklist',{method:'POST',body:JSON.stringify(payload)}),
  globalBlacklist: (payload: {ip:string;action:'inspect'|'block'|'unblock';confirmed?:boolean}) =>
    request<{ip:string;exact:boolean;covered:boolean;changed:boolean;custom_config:boolean}>('/api/proxies/global-blacklist',{method:'POST',body:JSON.stringify(payload)}),
  logBlacklist: (payload: {host:string;port:number;ip:string;action:'inspect'|'block'|'unblock';scope?:'rule'|'global';rule_id?:number;confirmed?:boolean}) =>
    request<{scope:'rule'|'global';rule_id?:number;rule_name?:string;ip:string;exact:boolean;covered:boolean;changed:boolean;custom_config:boolean;whitelist_mode:boolean}>('/api/proxies/log-blacklist',{method:'POST',body:JSON.stringify(payload)}),
  logBlacklistStatus: (rows: {host:string;port:number;ip:string}[],signal?:AbortSignal) =>
    request<{scope?:'rule'|'global';rule_id?:number;ip?:string;exact:boolean;covered:boolean;global_exact:boolean;global_covered:boolean;error?:string}[]>('/api/proxies/log-blacklist-status',{method:'POST',body:JSON.stringify({rows}),signal}),
  deleteProxy: (id: number) => request<void>(`/api/proxies/${id}`, { method: 'DELETE' }),
  reorderProxies: (ids: number[]) =>
    request<void>('/api/proxies/reorder', { method: 'PUT', body: JSON.stringify({ ids }) }),
  getProxyTraffic: () => request<ProxyTraffic[]>('/api/proxies/traffic'),
  getProxyTrafficSnapshot: (historyRuleId?:number) => request<import('./types').ProxyTrafficSnapshot>('/api/proxies/traffic/snapshot'+(historyRuleId?'?history_rule_id='+encodeURIComponent(String(historyRuleId)):'')),
  getProxyDiagnostics: (id:number,signal?:AbortSignal) => request<import('./types').ProxyDiagnostic[]>(`/api/proxies/${id}/diagnostics`,{signal}),
  runProxyDiagnostic: (id:number,signal?:AbortSignal) => request<import('./types').ProxyDiagnostic>(`/api/proxies/${id}/diagnostics`,{method:'POST',signal}),
  getProxyClients: (id: number,signal?:AbortSignal) => request<ProxyClientConn[]>(`/api/proxies/${id}/clients`,{signal}),

  listDDNS: () => request<DDNSConfig[]>('/api/ddns'),
  listDDNSLite: () => request<DDNSConfig[]>('/api/ddns?lite=1'),
  listDDNSForACME: () => request<DDNSConfig[]>('/api/ddns?for_acme=1'),
  createDDNS: (payload: DDNSSavePayload) =>
    request<DDNSConfig>('/api/ddns', { method: 'POST', body: JSON.stringify(payload) }),
  setDDNSFlags: (ids:number[],flags:Partial<Pick<DDNSConfig,'enabled'|'ipv4_enabled'|'ipv6_enabled'>>) => request<DDNSConfig[]>('/api/ddns/flags',{method:'PATCH',body:JSON.stringify({ids,...flags})}),
  updateDDNS: (id: number, payload: DDNSSavePayload) =>
    request<DDNSConfig>(`/api/ddns/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteDDNS: (id: number) => request<void>(`/api/ddns/${id}`, { method: 'DELETE' }),
  testDDNS: (payload: DDNSTestPayload) =>
    request<{ message: string; origins?: import("./types").DDNSOriginChoice[] | null }>('/api/ddns/test', {
      method: 'POST',
      body: JSON.stringify(payload),
    }, 45_000),
  updateAllDDNS: () => request<{configs:DDNSConfig[];succeeded:number;failed:number;skipped:number;details:{id:number;state:string}[]}>('/api/ddns/update?report=1', { method: 'POST' }),
  updateDDNSOne: (id: number) => request<DDNSConfig>(`/api/ddns/${id}/update`, { method: 'POST' }),

  // ---- DNSHE 多账户 ----
  revealDNSHECredentials: (accountId: string) =>
    request<{ api_key: string; api_secret: string }>(
      `/api/dnshe/accounts/${accountId}/credentials`,
    ),
  pushDNSHEToDDNS: (accountId: string) =>
    request<{ created: string[]; skipped: string[]; message: string }>(
      `/api/dnshe/accounts/${accountId}/push-to-ddns`,
      { method: 'POST' },
    ),
  listDNSHEAccounts: () => request<DNSHEAccount[]>('/api/dnshe/accounts'),
  createDNSHEAccount: (payload: DNSHEAccountPayload) =>
    request<DNSHEAccount>('/api/dnshe/accounts', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateDNSHEAccount: (id: string, payload: DNSHEAccountPayload) =>
    request<DNSHEAccount>(`/api/dnshe/accounts/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteDNSHEAccount: (id: string) =>
    request<{ message: string }>(`/api/dnshe/accounts/${id}`, { method: 'DELETE' }),
  reorderDNSHEAccounts: (ids: string[]) =>
    request<{ message: string }>('/api/dnshe/accounts/reorder', {
      method: 'PUT',
      body: JSON.stringify({ ids }),
    }),
  listDNSHEDomains: (accountId: string) =>
    request<DNSHEDomain[]>(`/api/dnshe/accounts/${accountId}/domains`),
  renewDNSHEDomain: (accountId: string, id: number) =>
    request<DNSHERenewResult>(
      `/api/dnshe/accounts/${accountId}/domains/${id}/renew`,
      { method: 'POST' },
    ),
  deleteDNSHEDomain: (accountId: string, id: number) =>
    request<{ message: string }>(
      `/api/dnshe/accounts/${accountId}/domains/${id}/delete`,
      { method: 'POST' },
    ),
  reorderDNSHEDomains: (accountId: string, ids: number[]) =>
    request<{ message: string }>(
      `/api/dnshe/accounts/${accountId}/domains/reorder`,
      { method: 'PUT', body: JSON.stringify({ ids }) },
    ),
  registerDNSHEDomain: (
    accountId: string,
    payload: { subdomain: string; domain: string },
  ) =>
    request<DNSHERegisterResult>(
      `/api/dnshe/accounts/${accountId}/domains/register`,
      { method: 'POST', body: JSON.stringify(payload) },
    ),
  setDNSHEDomainAutoRenew: (full_domain: string, enabled: boolean) =>
    request<{ message: string }>('/api/dnshe/domains/auto-renew', {
      method: 'PUT',
      body: JSON.stringify({ full_domain, enabled }),
    }),
  listDNSHEGifts: (accountId: string) =>
    request<DNSHEGift[]>(`/api/dnshe/accounts/${accountId}/gifts`),
  initiateDNSHEGift: (accountId: string, subdomain_id: number) =>
    request<DNSHEGift>(`/api/dnshe/accounts/${accountId}/gifts`, {
      method: 'POST',
      body: JSON.stringify({ subdomain_id }),
    }),
  acceptDNSHEGift: (accountId: string, code: string) =>
    request<DNSHEGift>(`/api/dnshe/accounts/${accountId}/gifts/accept`, {
      method: 'POST',
      body: JSON.stringify({ code }),
    }),
  cancelDNSHEGift: (accountId: string, giftId: number) =>
    request<{ message: string }>(
      `/api/dnshe/accounts/${accountId}/gifts/${giftId}/cancel`,
      { method: 'POST' },
    ),

  listCertificates: () => request<CertificateRecord[]>('/api/certificates'),
  probeSSHHostKey:(ssh:Pick<NonNullable<CertExportSettings['ssh']>,'host'|'port'|'proxy_enabled'|'proxy_type'|'proxy_host'|'proxy_port'|'proxy_username'|'proxy_password'>)=>request<{fingerprint:string}>('/api/certificate-ssh-hosts/probe-key',{method:'POST',body:JSON.stringify(ssh)}),
  testSSHHostDraft:(id:number,name:string,ssh:NonNullable<CertExportSettings['ssh']>)=>request<{ok:boolean;key_algorithm?:string}>('/api/certificate-ssh-hosts/test-draft',{method:'POST',body:JSON.stringify({id,name,ssh})}),
  listSSHHosts:()=>request<import('./types').SSHHostRecord[]>('/api/certificate-ssh-hosts'),
  saveSSHHost:(id:number,name:string,ssh:NonNullable<CertExportSettings['ssh']>)=>request<{id:number}>(id?'/api/certificate-ssh-hosts/'+id:'/api/certificate-ssh-hosts',{method:id?'PUT':'POST',body:JSON.stringify({name,ssh})}),
  deleteSSHHost:(id:number)=>request<{ok:boolean}>('/api/certificate-ssh-hosts/'+id,{method:'DELETE'}),
  testSSHHost:(id:number)=>request<{ok:boolean}>('/api/certificate-ssh-hosts/'+id+'/test',{method:'POST'}),
  previewCertificateBundle:(files:{name:string;data:string}[],password:string)=>request<{pairs:{info:import('./types').CertImportPreview;certificate:string;private_key:string;error?:string}[];warnings:string[]}>('/api/certificates/import/bundle-preview',{method:'POST',body:JSON.stringify({files,password})}),
  previewCertificateImport:(payload:{certificate?:string;private_key?:string;cert_path?:string;key_path?:string})=>request<import('./types').CertImportPreview>('/api/certificates/import/preview',{method:'POST',body:JSON.stringify(payload)}),
  getCertificateExportPaths: () => request<CertExportPathHints>('/api/certificates/export-paths'),
  listCertificateCAOptions: () => request<CertificateCAOption[]>('/api/certificates/ca-options'),
  setCertificateAutoRenew: (domain: string, enabled: boolean) => request<CertificateRecord>(`/api/certificates/${encodeURIComponent(domain)}/auto-renew`, { method: 'PUT', body: JSON.stringify({ auto_renew: enabled }) }),
  testCertificateSSH: (domain: string, ssh: NonNullable<CertExportSettings['ssh']>,write_test=false) => request<{ok:boolean}>('/api/certificates/ssh-test', {method:'POST',body:JSON.stringify({domain,ssh,write_test})}),
  testCertificateLocalDirectory:(path:string)=>request<{ok:boolean}>('/api/certificates/local-directory-test',{method:'POST',body:JSON.stringify({path})}),
  listPEMFiles:(path?:string)=>request<FsDirListResponse>('/api/fs/directories?kind=pem'+(path?'&path='+encodeURIComponent(path):'')),
  setCertificateDNSConfig: (domain: string, id: number) => request<CertificateRecord>(`/api/certificates/${encodeURIComponent(domain)}/dns-config`, {method:'PUT',body:JSON.stringify({dns_config_id:id})}),
  listCertificateDeploymentTargets:(domain:string)=>request<{channel:string;target:string;ok:boolean;detail:string;updated_at:string}[]>(`/api/certificates/${encodeURIComponent(domain)}/deployment-targets`),
  listCertificateDeployments: (domain: string) => request<{id:number;domain:string;channel:string;operation:string;ok:boolean;created_at:string;detail?:string}[]>(`/api/certificates/${encodeURIComponent(domain)}/deployment-history`),
  applyCertificate: (payload: {
    replace_domain?: string
    auto_renew?: boolean
    dns_zone?: string
    ddns_config_id?: number
    dns?: {
      provider?: string
      api_token?: string
      api_token_id?: string
      api_secret?: string
    }
    save_dns_profile?: boolean
    dns_profile_name?: string
    domains: string[]
    ca?: string
    email?: string
    name?: string
    export?: CertExportSettings
  }) =>
    request<{ job_id: string }>('/api/certificates/apply', {
      method: 'POST',
      body: JSON.stringify({
        replace_domain: payload.replace_domain ?? '',
        auto_renew: payload.auto_renew,
        dns_zone: payload.dns_zone ?? '',
        ddns_config_id: payload.ddns_config_id ?? 0,
        dns: payload.dns ?? {},
        save_dns_profile: payload.save_dns_profile ?? false,
        dns_profile_name: payload.dns_profile_name ?? '',
        domains: payload.domains,
        ca: payload.ca ?? '',
        email: payload.email ?? '',
        name: payload.name ?? '',
        export: payload.export,
      }),
    }),
  activeCertificateJob:()=>request<{job_id:string}>('/api/certificates/jobs/active'),
  certificateJobStatus:(id:string)=>request<{id:string;started_at:string;done:boolean;events:import('./types').CertificateJobEvent[]}>(`/api/certificates/jobs/${encodeURIComponent(id)}/status`),
  cancelCertificateJob:(id:string)=>request<{ok:boolean}>(`/api/certificates/jobs/${encodeURIComponent(id)}/cancel`,{method:'POST'}),
  certificateApplyStreamURL: (jobId: string) => adminPrefix + `/api/certificates/jobs/${encodeURIComponent(jobId)}/stream`,
  updateCertificate: (
    domain: string,
    payload: {
      name?: string
      export?: CertExportSettings
      certificate?: string
      private_key?: string
      dns_config_id?: number
    },
  ) =>
    request<CertificateRecord>(`/api/certificates/${encodeURIComponent(domain)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  syncCertificateExport: (domain: string) =>
    request<CertificateRecord>(
      `/api/certificates/${encodeURIComponent(domain)}/export/sync`,
      { method: 'POST' },
    ),
  importCertificate: (payload: {
    certificate?: string
    private_key?: string
    cert_path?: string
    key_path?: string
    export?: CertExportSettings
  }) =>
    request<CertificateRecord>('/api/certificates/import', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  async downloadCertificate(domain: string, part: 'zip' | 'cert' | 'key' = 'zip') {
    const response = await fetch(
      adminPrefix + `/api/certificates/${encodeURIComponent(domain)}/download?part=${part}`,
      { credentials: 'include' },
    )
    if (!response.ok) {
      let message = '下载证书失败'
      try {
        const body = (await response.json()) as ApiError
        if (body.error) message = body.error
      } catch {
        // ignore
      }
      throw new Error(message)
    }
    const blob = await response.blob()
    const disposition = response.headers.get('Content-Disposition') ?? ''
    const match = disposition.match(/filename="?([^";\n]+)"?/)
    const filename = match?.[1] ?? `${domain}.zip`
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    link.click()
    URL.revokeObjectURL(url)
  },
  deleteCertificate: (domain: string) =>
    request<{ message: string }>(`/api/certificates/${encodeURIComponent(domain)}`, { method: 'DELETE' }),
  renewCertificate: (domain?: string, ca?: string) =>
    request<CertificateRecord>(
      '/api/certificates/renew',
      {
        method: 'POST',
        body: JSON.stringify({ domain: domain ?? '', ca: ca ?? '' }),
      },
      CERT_REQUEST_TIMEOUT_MS,
    ),

  getSettings: () => request<SettingsMap>('/api/settings'),
  getAdminAccess:()=>request<AdminAccessInfo>('/api/settings/admin-access'),
  saveAdminAccess:(config:AdminAccessConfig)=>request<AdminAccessInfo>('/api/settings/admin-access',{method:'PUT',body:JSON.stringify(config)}),
  saveSettings: (payload: SettingsMap) =>
    request<SettingsMap>('/api/settings', { method: 'PUT', body: JSON.stringify(payload) }),
  getGeoPolicyStatus: () => request<GeoPolicyStatus>('/api/settings/geo/policy'),
  testNotify: (payload: NotifyTestPayload) =>
    request<{ message: string }>('/api/settings/notify/test', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  getFRP: () => request<FRPResponse>('/api/frp'),
  saveFRP: (payload: FRPSavePayload) =>
    request<FRPSaveResponse>('/api/frp', {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  getFRPStatus: (signal?: AbortSignal) => request<FRPStatus>('/api/frp/status', { signal }),
  diagnoseFRP: () => request<{ name: string; state: string; detail: string }[]>('/api/frp/diagnostics', { method: 'POST' }),
  restartFRP: () => request<{ message: string; status: FRPStatus }>('/api/frp/restart', { method: 'POST' }),
  exportFRPSConfig: () => request<{ config: string }>('/api/frp/export-config', { method: 'POST' }),
  getFRPDomainCandidates: () => request<{ domains: string[] }>('/api/frp/domain-candidates'),
  syncFRPDomains: () =>
    request<FRPSaveResponse & { domains: string[] }>('/api/frp/sync-domains', {
      method: 'POST',
    }),
  getFRPLogs: (limit = 200, signal?: AbortSignal) => request<string[]>(`/api/frp/logs?limit=${limit}`, { signal }),

  getWAFReviewTotals:()=>request<{rule_counts:Record<number,number>}>('/api/logs/waf/groups?totals=1'),
  getWAFReviewGroups:()=>request<{from:string;to:string;has_more:boolean;rule_counts:Record<number,number>;total:number;predicted:number;unknown:number;pending:number;groups:{sample_request_id?:string;sample_id:number;service_id:number;service:string;domain:string;port:number;method:string;path:string;rule_ids:number[];matches?:{rule_id:number;name:string;targets?:{variable:string;field?:string;tag?:string}[]}[];action:string;policy_revision:string;count:number;source_ips?:number;first_at_ms?:number;last_at_ms?:number;unreviewed:number;false_positive:number;confirmed_attack:number;would_block:number}[]}>('/api/logs/waf/groups'),
  reviewWAFBatch:(ids:number[],review:string)=>request<{updated:number}>('/api/logs/waf/review-batch',{method:'PATCH',body:JSON.stringify({ids,review})}),
  reviewWAFLog:(id:number,review:string)=>request<{review:string}>('/api/logs/waf/review',{method:'PATCH',body:JSON.stringify({id,review})}),
  clearWAFLogs:()=>request<{deleted:number}>('/api/logs/waf',{method:'DELETE'}),
  clearLogs:(source:'system'|'access'|'frp',clearStats=false)=>request<{cleared:boolean;deleted?:number;statistics_cleared:boolean}>(`/api/logs/${source}?clear_stats=${clearStats?'1':'0'}`,{method:'DELETE'}),
  getLogSummary: (signal?: AbortSignal, force=false) => request<{sources:Record<string,{count:number;error?:string;counted_at?:string}>;updated_at:string}>('/api/logs/summary'+(force?'?force=1':''),{signal}),
  getLogHistory: (params: Record<string,string|number|undefined>, signal?: AbortSignal) => {
    const q=new URLSearchParams()
    for(const [key,value] of Object.entries(params)) if(value!==undefined && value!=='') q.set(key,String(value))
    return request<{rows:unknown[];has_more:boolean;offset:number;limit:number;total?:number}>('/api/logs/history?'+q,{signal})
  },
  getAccessLogs: (params?: {
    limit?: number
    keyword?: string
    status?: number
    kind?: string
    ip?: string
  }) => {
    const q = new URLSearchParams()
    if (params?.limit) q.set('limit', String(params.limit))
    if (params?.keyword) q.set('keyword', params.keyword)
    if (params?.status) q.set('status', String(params.status))
    if (params?.kind) q.set('kind', params.kind)
    if (params?.ip) q.set('ip', params.ip)
    return request<AccessLogEntry[]>(`/api/logs/access?${q}`)
  },
  getSystemLogs: (params?: { limit?: number; level?: string; keyword?: string }) => {
    const q = new URLSearchParams()
    if (params?.limit) q.set('limit', String(params.limit))
    if (params?.level) q.set('level', params.level)
    if (params?.keyword) q.set('keyword', params.keyword)
    return request<SystemLogEntry[]>(`/api/logs/system?${q}`)
  },

  scanDiscovery: (host?: string) => {
    const q = new URLSearchParams()
    if (host) q.set('host', host)
    return request<DiscoveredService[]>(`/api/discovery/scan?${q}`)
  },

  listFsDirectories: (path?: string) => {
    const q = new URLSearchParams()
    if (path?.trim()) q.set('path', path.trim())
    const suffix = q.toString() ? `?${q}` : ''
    return request<FsDirListResponse>(`/api/fs/directories${suffix}`)
  },

  listLocalBackups: (signal?:AbortSignal) => request<{name:string;kind:'manual'|'auto';size:number;created_at:string;credential_warnings?:string[]}[]>('/api/backup/local',{signal}),
  createLocalBackup: () => request<{name:string;credential_warnings?:string[]}>('/api/backup/local',{method:'POST'},BACKUP_REQUEST_TIMEOUT_MS),
  deleteLocalBackup: (name:string) => request<{message:string}>('/api/backup/local/'+encodeURIComponent(name),{method:'DELETE'}),
  restoreLocalBackup: (name:string) => request<{message:string;ignored?:string[]}>('/api/backup/local/'+encodeURIComponent(name)+'/restore',{method:'POST'},BACKUP_REQUEST_TIMEOUT_MS),
  getBackupKey: () => request<{key:string}>('/api/backup/key',{method:'POST'}),
  async exportBackup(): Promise<number> {
    const filename = `fonu-backup-${new Date().toISOString().slice(0, 10)}.tar.gz`
    const url = adminPrefix + `/api/backup/export?t=${Date.now()}`
    if (!window.isSecureContext) {
      // Native download avoids buffering large archives on non-secure NAS origins.
      // The preflight is advisory; the exact snapshot report is embedded in the archive.
      const report=await request<CredentialStatusReport>('/api/credentials/status')
      if(report.invalid>0&&report.valid===0)throw new Error('当前密钥无法解密任何已保存凭据，请先检查凭据配置')
      const link = document.createElement('a')
      link.href = url
      link.download = filename
      document.body.appendChild(link)
      link.click()
      link.remove()
      return report.invalid
    }
    const response = await fetch(url, { credentials: 'include' })
    if (!response.ok) {
      let message = '导出备份失败'
      try {
        const body = (await response.json()) as { error?: string }
        if (body.error) message = body.error
      } catch {
        // ignore
      }
      throw new Error(message)
    }
    const blob = await response.blob()
    if (blob.type.includes('json') || blob.size < 512) {
      try {
        const text = await blob.text()
        const body = JSON.parse(text) as { error?: string }
        if (body.error) throw new Error(body.error)
      } catch (e) {
        if (e instanceof Error && e.message !== '导出备份失败') throw e
      }
      throw new Error('导出备份失败')
    }
    const objectUrl = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = objectUrl
    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    window.setTimeout(() => URL.revokeObjectURL(objectUrl), 1000)
    return Number(response.headers.get('X-Fonu-Credential-Warnings')||0)
  },

  restoreBackup(file: File, onProgress?: (percent: number) => void, originalKey = '') {
    return new Promise<{ message: string; ignored?:string[] }>((resolve, reject) => {
      const form = new FormData()
      form.append('file', file)
      if(originalKey)form.append('original_key',originalKey)
      const xhr = new XMLHttpRequest()
      xhr.open('POST', '/api/backup/restore')
      xhr.withCredentials = true
      xhr.upload.onprogress = (event) => {
        if (!onProgress || !event.lengthComputable || event.total <= 0) return
        onProgress(Math.min(99, Math.round((event.loaded / event.total) * 100)))
      }
      xhr.upload.onload = () => onProgress?.(100)
      xhr.onload = () => {
        let body: { message?: string; error?: string; ignored?:string[] } = {}
        try {
          body = JSON.parse(xhr.responseText) as { message?: string; error?: string; ignored?:string[] }
        } catch {
          body = {}
        }
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve({ message: body.message || '备份已校验。请重启 Fonu，再用备份里的账号登录。', ignored:body.ignored })
          return
        }
        reject(new Error(body.error || '恢复备份失败'))
      }
      xhr.onerror = () => reject(new Error('连接已断开'))
      xhr.onabort = () => reject(new Error('连接已断开'))
      xhr.send(form)
    })
  },
}
