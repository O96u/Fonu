import type {WAFMode,WhitelistWAFMode,ProxyRule,ProxySecurityPayload,RegionPolicy,PathAccessRule} from '../../api/types'
export const defaultSecurityForm = () => ({
  path_access_enabled: false,
  path_access_rules: [{path:'',match:'prefix'}] as PathAccessRule[],
  path_root_redirect: false,
  waf_mode: 'inherit' as WAFMode,
  waf_profile_id: '',
  frequent_access_threshold: 0,
  waf_exceptions: [] as {exact?:boolean;path:string;method?:string;rule_id:string;variable?:string;field?:string}[],
  waf_large_body_paths_text: '',
  ip_blacklist_text: '',
  ip_blacklist_mode: false,
  ip_whitelist_text: '',
  ip_whitelist_mode: false,
  ip_whitelist_waf: 'inherit' as WhitelistWAFMode,
  china_only: false,
  region_policy: {mode:"inherit",regions:[]} as RegionPolicy,
  basic_auth_enabled: false,
  basic_auth_username: '',
  basic_auth_password: '',
  rate_limit_enabled: false,
  rate_limit_rate: 10,
  rate_limit_burst: 20,
  conn_limit_enabled: false,
  conn_limit_max: 20,
  proxy_ssl_verify_off: false,
  proxy_host_upstream: false,
  tls_min_13_only: false,
  security_headers: false,
  safe_headers: false,
  block_sensitive_paths: false,
  max_body_mb: 0,
  allowed_methods: [] as string[],
})

export type ProxySecurityDraft = ReturnType<typeof defaultSecurityForm>

export function loadSecurityDraft(form:ProxySecurityDraft,rule?: ProxyRule | null) {
  Object.assign(form,defaultSecurityForm())
  const sec = rule?.security ?? {}
  form.path_access_enabled=sec.path_access?.enabled??false
  form.path_access_rules=sec.path_access?.rules?.length?sec.path_access.rules.map(r=>({...r})):[{path:'',match:'prefix'}]
  form.path_root_redirect=sec.path_access?.root_redirect??false
  form.ip_blacklist_text = (sec.ip_blacklist ?? []).join('\n')
  form.ip_blacklist_mode = (sec.ip_blacklist?.length ?? 0) > 0
  form.ip_whitelist_text = (sec.ip_whitelist ?? []).join('\n')
  form.ip_whitelist_mode = sec.ip_whitelist_mode ?? false
  form.ip_whitelist_waf = sec.ip_whitelist_waf || 'inherit'
  form.china_only = false
  form.region_policy={mode:sec.region_policy?.mode||(sec.china_only?"china":"inherit"),regions:(sec.region_policy?.regions||[]).map(r=>({...r}))}
  form.basic_auth_enabled = sec.basic_auth?.enabled ?? false
  form.basic_auth_username = sec.basic_auth?.username ?? ''
  form.basic_auth_password = ''
  form.rate_limit_enabled = sec.rate_limit?.enabled ?? false
  form.rate_limit_rate = sec.rate_limit?.rate ?? 10
  form.rate_limit_burst = sec.rate_limit?.burst ?? 20
  form.conn_limit_enabled = sec.conn_limit?.enabled ?? false
  form.conn_limit_max = sec.conn_limit?.max ?? 20
  form.proxy_ssl_verify_off = sec.proxy_ssl_verify_off ?? false
  form.proxy_host_upstream = sec.proxy_host_upstream ?? false
  form.tls_min_13_only = sec.tls_min_13_only ?? false
  form.security_headers = sec.security_headers ?? false
  form.safe_headers = sec.safe_headers ?? false
  form.block_sensitive_paths = sec.block_sensitive_paths ?? false
  form.max_body_mb = sec.max_body_mb ?? 0
  form.allowed_methods = [...(sec.allowed_methods ?? [])]
  form.frequent_access_threshold=sec.frequent_access_threshold??0
  form.waf_mode=sec.waf_mode||'inherit'
  form.waf_profile_id=sec.waf_profile_id||''
  form.waf_large_body_paths_text=(sec.waf_large_body_paths||[]).join('\n')
  form.waf_exceptions=(sec.waf_exceptions||[]).map(e=>({exact:e.exact,path:e.path,method:e.method||'',rule_id:String(e.rule_id),variable:e.variable||'',field:e.field||''}))
}

export function buildSecurityPayload(form:ProxySecurityDraft) {
  const payload: ProxySecurityPayload = {
    path_access: form.path_access_enabled
      ? {enabled:true,rules:form.path_access_rules.map(r=>({...r,path:r.path.trim()})),root_redirect:form.path_root_redirect}
      : {enabled:false},
    ip_blacklist_text: form.ip_blacklist_mode ? form.ip_blacklist_text : '',
    ip_whitelist_text: form.ip_whitelist_text,
    ip_whitelist_mode: form.ip_whitelist_mode,
    ip_whitelist_waf: form.ip_whitelist_waf,
    china_only: form.china_only,
    region_policy:form.region_policy,
    proxy_ssl_verify_off: form.proxy_ssl_verify_off,
    proxy_host_upstream: form.proxy_host_upstream,
    tls_min_13_only: form.tls_min_13_only,
    security_headers: form.security_headers,
    safe_headers: form.safe_headers,
    block_sensitive_paths: form.block_sensitive_paths,
    max_body_mb: form.max_body_mb,
    allowed_methods: form.allowed_methods,
    waf_mode:form.waf_mode,
    frequent_access_threshold:form.frequent_access_threshold,
    waf_profile_id:form.waf_profile_id,
    waf_large_body_paths:form.waf_large_body_paths_text.split('\n').map(s=>s.trim()).filter(Boolean),
    waf_exceptions:form.waf_exceptions.map(e=>({exact:e.exact,path:e.path.trim(),method:e.method||undefined,rule_id:/^\d+$/.test(e.rule_id.trim())?Number(e.rule_id):0,variable:e.variable||undefined,field:e.field?.trim()||undefined})),
    basic_auth: {
      enabled: form.basic_auth_enabled,
      username: form.basic_auth_username.trim(),
    },
    rate_limit: form.rate_limit_enabled
      ? { enabled: true, rate: form.rate_limit_rate, burst: form.rate_limit_burst }
      : { enabled: false },
    conn_limit: form.conn_limit_enabled
      ? { enabled: true, max: form.conn_limit_max }
      : { enabled: false },
  }
  if (form.basic_auth_password.trim()) {
    payload.basic_auth!.password = form.basic_auth_password
  }
  return payload
}


export function resolveWAFMode(mode:WAFMode|undefined,globalMode:string|undefined):'off'|'detect'|'block'|'unknown' {
 const value=mode&&mode!=='inherit'?mode:globalMode
 return value==='off'||value==='detect'||value==='block'?value:'unknown'
}
export function wafModeLabel(mode:string){return ({off:'WAF 关闭',detect:'WAF 仅检测',block:'WAF 拦截',unknown:'WAF 未确认'} as Record<string,string>)[mode]||'WAF 未确认'}
