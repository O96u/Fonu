export interface ProxyHost {
  id: number
  hostname: string
  listen_port?: number | null
}

export interface BasicAuthConfig {
  enabled?: boolean
  username?: string
  has_password?: boolean
}

export interface RateLimitConfig {
  enabled?: boolean
  rate?: number
  burst?: number
}

export interface ConnLimitConfig {
  enabled?: boolean
  max?: number
}

export type WAFMode = 'inherit'|'off'|'detect'|'block'
export type WhitelistWAFMode = 'inherit'|'detect'|'off'
export interface WAFException {exact?:boolean;path:string;method?:string;rule_id:number;variable?:string;field?:string}
export interface CustomWAFRule {name:string;content:string;enabled:boolean}
export interface WAFProfile {scene?:'web'|'nas'|'api'|'upload'|'webdav'|'custom';custom_rules?:CustomWAFRule[];id:string;name:string;disabled_files:string[];detect_only_rules?:number[];paranoia:number;detection_paranoia?:number;inbound_threshold:number;body_limit_kib:number;overflow:"reject"|"partial";webdav?:boolean;response_inspection?:boolean;http_policy?:WAFHTTPPolicy;ban_hits:number;ban_window_seconds:number;ban_duration_seconds:number}
export interface WAFProfiles {default_id:string;profiles:WAFProfile[];crs_version?:string}
export interface WAFRuleInfo {id:number;phase?:number;paranoia?:number;message?:string;severity?:string;control?:boolean;score_only_compatible?:boolean;targets?:string[]}
export interface WAFHTTPPolicy {methods?:string[];content_types?:string[];headers?:string[]}
export interface WAFRuleFile {name:string;group:number;size:number;locked:boolean;active:boolean;rule_ids?:number[];rules?:WAFRuleInfo[]}
export interface WAFProfileState {config:WAFProfiles;revision:string;can_rollback:boolean;files:WAFRuleFile[];crs_version:string;compatibility_issues?:string[]}
export interface WAFBan {service_id:number;ip:string;until:string}
export interface RegionPolicy {mode:"inherit"|"off"|"china"|"allow"|"deny";regions?:{province:string;city?:string;district?:string;isp?:string}[]}
export interface PathAccessRule {path:string;match:"prefix"|"exact"}
export interface PathAccessConfig {enabled:boolean;rules?:PathAccessRule[];root_redirect?:boolean}
export interface ProxySecurityConfig {
  path_access?: PathAccessConfig
  region_policy?: RegionPolicy
  waf_mode?: WAFMode
  waf_profile_id?: string
  waf_large_body_paths?: string[]
  waf_exceptions?: WAFException[]
  frequent_access_threshold?: number
  ip_blacklist?: string[]
  ip_whitelist?: string[]
  ip_whitelist_mode?: boolean
  ip_whitelist_waf?: WhitelistWAFMode
  china_only?: boolean
  basic_auth?: BasicAuthConfig
  rate_limit?: RateLimitConfig
  conn_limit?: ConnLimitConfig
  proxy_ssl_verify_off?: boolean
  proxy_host_upstream?: boolean
  tls_min_13_only?: boolean
  security_headers?: boolean
  safe_headers?: boolean
  block_sensitive_paths?: boolean
  max_body_mb?: number
  allowed_methods?: string[]
}

export interface ProxyRule {
  id: number
  entry_id?: number | null
  domain: string
  upstream: string
  listen_port: number
  listen_ipv4: boolean
  listen_ipv6: boolean
  hosts: ProxyHost[]
  https_enabled: boolean
  http_redirect: boolean
  enabled: boolean
  name: string
  sort_order: number
  security: ProxySecurityConfig
  created_at: string
  updated_at: string
}

export interface ChinaCIDRStatus {
  updated_at?: string
  entry_count_v4: number
  entry_count_v6: number
  last_error?: string
  updating?: boolean
  ready?: boolean
}

export interface ProxyTraffic {
  rule_id: number
  upload_total: number
  download_total: number
  upload_rate: number
  download_rate: number
  connections: number
}

export interface ProxyClientConn {
  ip: string
  last_seen: string
}

export interface ProxySecurityPayload {
  path_access?: PathAccessConfig
  region_policy?: RegionPolicy
  waf_mode?: WAFMode
  waf_profile_id?: string
  waf_large_body_paths?: string[]
  waf_exceptions?: WAFException[]
  frequent_access_threshold?: number
  ip_blacklist?: string[]
  ip_whitelist?: string[]
  ip_whitelist_mode?: boolean
  ip_whitelist_waf?: WhitelistWAFMode
  ip_blacklist_text?: string
  ip_whitelist_text?: string
  china_only?: boolean
  basic_auth?: {
    enabled?: boolean
    username?: string
    password?: string
  }
  rate_limit?: RateLimitConfig
  conn_limit?: ConnLimitConfig
  proxy_ssl_verify_off?: boolean
  proxy_host_upstream?: boolean
  tls_min_13_only?: boolean
  security_headers?: boolean
  safe_headers?: boolean
  block_sensitive_paths?: boolean
  max_body_mb?: number
  allowed_methods?: string[]
}

export interface ProxySavePayload {
  entry_id?: number
  upstream: string
  listen_port?: number
  listen_ipv4?: boolean
  listen_ipv6?: boolean
  hosts: string[]
  https_enabled?: boolean
  http_redirect?: boolean
  enabled?: boolean
  name?: string
  security?: ProxySecurityPayload
}

export interface ProxyEntry {
  id: number
  name: string
  listen_port: number
  listen_ipv4: boolean
  listen_ipv6: boolean
  https_enabled: boolean
  http_redirect: boolean
  sort_order: number
  rule_count: number
  created_at: string
  updated_at: string
}

export interface ProxyEntrySavePayload {
  name?: string
  listen_port: number
  listen_ipv4?: boolean
  listen_ipv6?: boolean
  https_enabled?: boolean
  http_redirect?: boolean
}

export interface AuthStatus {
  initialized: boolean
  authenticated: boolean
  username?: string
}

export interface AppVersion {
  version: string
  gateway_http_port: number
  gateway_https_port: number
}

export interface ApiError {
  error: string
}

export type AwarenessEventKind =
  | 'access'
  | 'blocked'
  | 'rate_limited'
  | 'auth_failed'
  | 'scan_suspected'
  | 'abnormal_burst'

export interface AwarenessEvent {
  at: string
  client_ip: string
  service: string
  domain: string
  path: string
  status: number
  kind: AwarenessEventKind
  summary: string
  geo?: string
}

export interface AwarenessTopIP {
  ip: string
  requests: number
  services: string[]
  kinds: AwarenessEventKind[]
}

export interface AwarenessServiceRow {
  service: string
  requests: number
  unique_ips: number
  blocked: number
  scan_suspected: number
}

export interface AwarenessTodayStats {
  total_requests: number
  unique_ips: number
  safe: number
  blocked_403: number
  rate_limited_429: number
  auth_failed_401: number
  blocked_total: number
  scan_suspected: number
  abnormal_burst: number
}

export type AwarenessRange = '1h' | '24h' | 'today' | '7d' | '30d' | 'all'
export type AnalyticsMetric = 'requests'|'ips'|'blocked'|'scan'
export interface AnalyticsMetricDetail {from:string;to:string;total:number;rows:{at:string;client_ip:string;geo:string;service:string;path:string;status:number;kind:string;requests:number}[]}

export interface AnomalyMetric {
  current: number
  previous: number
  delta: number
  change_rate?: number | null
  share?: number | null
}

export interface AnalyticsAnomaly {
  slow_threshold_ms: number
  total_requests: number
  status_5xx: AnomalyMetric
  status_4xx: AnomalyMetric
  avg_request_ms: AnomalyMetric
  slow_rate: AnomalyMetric
  trend: { label: string; status_4xx: number; status_5xx: number; avg_request_ms: number }[]
  top_urls: {
    path: string
    requests: number
    errors_5xx: number
    errors_5xx_delta: number
    slow: number
    avg_request_ms: number
    avg_request_delta_ms: number
  }[]
}

export interface AnalyticsRealtime {
  qps: number
  traffic_kbps: number
  avg_upstream_ms: number
  window_sec: number
}

export interface AnalyticsKPI {
  total_requests: number
  unique_ips: number
  risk_requests: number
  yesterday_total: number
  request_trend?: number | null
  yesterday_unique_ips: number
  unique_ip_trend?: number | null
  yesterday_risk: number
  risk_trend?: number | null
  bytes_total: number
}

export interface AnalyticsOverview {
  updated_at: string
  timezone: string
  range: AwarenessRange
  retention_days?: number
  range_days?: number
  backfill_active: boolean
  realtime: AnalyticsRealtime
  kpi: AnalyticsKPI
  series: {
    labels: string[]
    requests: number[]
    unique_ips: number[]
    bytes: number[]
    granularity: string
    current_bucket: number
  }
  by_province: { province: string; requests: number; intercept: number }[]
  by_country: { country: string; requests: number; intercept: number }[]
  region_visitors: { region: string; visitors: number }[]
  top_ips: { ip: string; requests: number; bytes: number; geo: string }[]
  clients: { name: string; requests: number }[]
  status_codes: { status: number; count: number }[]
  funnel: {
    safe: number
    blocked_total: number
    blocked_403: number
    rate_limited_429: number
    auth_failed_401: number
    scan_suspected: number
    yesterday_scan: number
    scan_trend?: number | null
  }
  anomaly?: AnalyticsAnomaly
  recent_events?: AwarenessEvent[]
  by_service?: AwarenessServiceRow[]
  /** 本机公网 IP 的归属地，飞线终点按这个落点，不写死城市。 */
  server?: {
    country?: string
    province?: string
    city?: string
    label?: string
  }
}

export interface AwarenessLiveSnapshot {
  updated_at: string
  timezone: string
  range?: AwarenessRange
  trend_granularity?: 'two_hour' | 'daily'
  window_minutes: number
  today: AwarenessTodayStats
  request_yesterday: number
  request_trend?: number | null
  hourly_requests: number[]
  hourly_unique_ips: number[]
  hourly_labels: string[]
  current_hour_bucket: number
  recent_events: AwarenessEvent[]
  top_ips: AwarenessTopIP[]
  by_service: AwarenessServiceRow[]
}

export interface DashboardStatus {
  proxy_engine?: 'go'
  public_ipv4: string
  public_ipv6: string
  public_ip_source?: 'ddns' | 'detect' | 'mixed' | 'none'
  ddns_status: string
  ddns_count: number
  ddns_last_updated?: string
  certificate_status: string
  certificate_days: number
  certificate_count: number
  certificate_summary?: string
  proxy_count: number
  gateway_status: string
  gateway_requests?: number
  access_completed?: number
  access_failed?: number
  request_today: number
  request_yesterday?: number
  request_trend?: number | null
  requests_hourly: number[]
  requests_hourly_labels?: string[]
  error_today: number
  avg_response_ms: number
  started_at: string
  uptime_seconds: number
}

export interface DDNSOriginChoice {
  site_id?: string
  record_id?: string
  domain: string
  ip: string
  ipv4: boolean
  ipv6: boolean
  reason?: string
}

export interface DDNSDomainRecord {
  domain: string
  ipv4?: string
  ipv6?: string
  origin_known?: boolean
  origin_site_id?: string
  origin_record_id?: string
  status: string
  message?: string
}

export interface DDNSConfig {
  id: number
  provider: string
  root_domain: string
  record_name: string
  record_names?: string[]
  remark?: string
  ipv4_enabled: boolean
  ipv6_enabled: boolean
  enabled: boolean
  acme_only?: boolean
  has_token: boolean
  last_ipv4?: string
  last_ipv6?: string
  last_status?: string
  last_error?: string
  domain_records?: DDNSDomainRecord[]
  last_updated_at?: string
}

export interface CertificateCAOption {
  value: string
  label: string
}

export interface CertificateJobDone {
  ok: boolean
  error?: string
  domain?: string
  cert_path?: string
  key_path?: string
  cert_dir?: string
  expires_at?: string
}

export interface CertificateJobEvent {
  type: 'log' | 'done'
  level?: string
  message?: string
  result?: CertificateJobDone
}

export interface CertificateRenewal {
  issued_at?:string;last_checked_at?:string;next_attempt_at?:string;rate_limited_until?:string;completed_at?:string
  failures?:number;issue_error?:string;issue_stage?:string
  gateway?:string;gateway_error?:string;local?:string;local_error?:string;ssh?:string;ssh_error?:string
  threshold_days?:number;next_check_at?:string
}
export interface CertificateRecord {
  renewal?:CertificateRenewal
  export_credential_error?:string
  dns_config_id?: number
  auto_renew: boolean
  id: number
  domain: string
  name?: string
  domains?: string[]
  wildcard: boolean
  acme_ca?: string
  cert_path?: string
  key_path?: string
  status: string
  days_left: number
  last_error?: string
  expires_at?: string
  last_renew_at?: string
  export?: CertExportSettings
}

export interface CertExportPathHints {
  certs_dir: string
  deploy_kind: 'fnos' | 'docker' | 'generic' | string
  run_as_root?: boolean
  data_share_paths: string[]
  accessible_paths: string[]
  suggested_export_targets: string[]
}

export interface FsDirEntry {
  file?:boolean
  name: string
  path: string
}

export interface FsDirListResponse {
  path: string
  parent: string
  entries: FsDirEntry[]
}

export interface SSHHostRecord {id:number;name:string;ssh:CertSSHExportSettings;references:string[];credential_error:boolean;tested_at:string;test_ok:boolean}
export interface CertImportPreview {Primary:string;Domains:string[];Wildcard:boolean;ExpiresAt:string;issuer:string;not_before:string}
export interface CertSSHExportSettings {
  host_id?:number
  enabled: boolean
  host: string
  host_key_fingerprint?: string
  port: number
  username: string
  auth_type: 'password' | 'private_key'
  password?: string
  has_password?: boolean
  private_key?: string
  has_private_key?: boolean
  private_key_path?: string
  private_key_passphrase?: string
  has_passphrase?: boolean
  remote_dir: string
  on_upload_shell: string
  proxy_enabled?: boolean
  proxy_type?: 'socks5' | 'http'
  proxy_host?: string
  proxy_port?: number
  proxy_username?: string
  proxy_password?: string
  has_proxy_password?: boolean
  last_sync_at?: string
  last_error?: string
}

export interface CertExportSettings {
  replace_unreadable_ssh?:boolean
  enabled: boolean
  targets: string[]
  on_change_shell: string
  last_sync_at?: string
  last_error?: string
  ssh?: CertSSHExportSettings
}

export interface AccessLogEntry {
  time: string
  domain: string
  server_port?: number
  method: string
  path: string
  status: number
  response_time: number
  client_ip: string
  upstream: string
  /** Present when loaded with kind/ip filter from API */
  service?: string
  awareness_kind?: AwarenessEventKind | string
  block_reason?: string
  policy_reason?: string
  gateway?: { failure?: string; resource?: string; queue_micros: number; inspection_micros: number; request_id?: string }
  geo?: string
  user_agent?: string
  request_length?: number
  bytes_sent?: number
}

export interface SystemLogEntry {
  time: string
  level: string
  module: string
  message: string
}

export type NotifyType = '' | 'email' | 'webhook' | 'telegram'
export type WebhookProvider = 'bark' | 'ntfy' | 'gotify' | 'wecom' | 'dingtalk' | 'feishu' | 'wecom_app' | 'feishu_app' | 'custom'

export interface NotifyEmailConfig {
  host: string
  port: number
  username: string
  from: string
  to: string[]
  tls: boolean
  has_password?: boolean
}

export interface NotifyWebhookConfig {
  app_id?: string
  agent_id?: string
  recipient?: string
  recipient_type?: string
  api_base?: string
  signed?: boolean
  preferred_type?: NotifyType
  provider: WebhookProvider
  server: string
  key: string
  topic: string
  url: string
  has_secret?: boolean
}

export interface NotifyTelegramConfig {
  chat_id: string
  proxy_url: string
  has_bot_token?: boolean
}

export interface NotifyTestPayload {
  type: NotifyType
  email: NotifyEmailConfig
  webhook: NotifyWebhookConfig
  telegram: NotifyTelegramConfig
  on_ddns_ip_change: boolean
  on_ddns_failure: boolean
  on_cert_expiry: boolean
  on_cert_renew_success: boolean
  on_cert_renew_failure: boolean
  on_ip_frequent_access: boolean
  on_public_ip_change?: boolean
  on_waf_block?: boolean
  on_waf_ban?: boolean
  on_scan: boolean
  on_cc: boolean
  on_login_failure: boolean
  on_maintenance_failure?: boolean
  on_gateway_publication_failure: boolean
  ip_frequent_threshold: number
  ip_frequent_window_sec: number
  login_failure_threshold: number
  login_failure_window_sec: number
  smtp_password?: string
  webhook_secret?: string
  telegram_token?: string
}

export type SettingsMap = Record<string, string>

export interface DNSHEAccount {
  id: string
  name: string
  auto_renew: boolean
  last_run_at?: string
  last_run_info?: string
  next_check_at?: string
}

export interface DNSHEAccountPayload {
  name?: string
  api_key?: string
  api_secret?: string
  auto_renew: boolean
}

export interface DNSHEDomain {
  id: number
  full_domain: string
  status: string
  created_at?: string
  expires_at?: string
  never_expires: boolean
  renewable: boolean
  auto_renew: boolean
  days_left?: number | null
}

export interface DNSHEGift {
  id: number
  code: string
  full_domain: string
  status: string // pending / accepted / cancelled / expired
  from_userid: number
  to_userid: number
  expires_at?: string
  created_at?: string
}

export interface DNSHERegisterResult {
  subdomain_id: number
  full_domain: string
}

export interface DNSHERenewResult {
  full_domain: string
  previous_expires_at?: string
  new_expires_at?: string
  never_expires: boolean
  status?: string
  remaining_days?: number
}

export interface DiscoveredService {
  name: string
  port: number
  host: string
  upstream: string
  detected: boolean
  platform: string
  title?: string
  suggestion?: string
}

export interface DDNSSavePayload {
  provider?: string
  root_domain?: string
  record_name?: string
  record_names?: string[]
  domains?: string[]
  ipv4_enabled?: boolean
  ipv6_enabled?: boolean
  enabled?: boolean
  api_token?: string
  api_token_id?: string
  api_secret?: string
  remark?: string
}

export interface DDNSTestPayload {
  config_id?: number
  provider?: string
  api_token?: string
  api_token_id?: string
  api_secret?: string
}

export interface FRPStatus {
  process_running?: boolean
  tunnel_states?: Record<string, string>
  http_gateway_state?: string
  https_gateway_state?: string
  enabled: boolean
  connected: boolean
  message: string
  last_error?: string
  server_endpoint?: string
  connected_at?: string
  uptime_seconds?: number
  client_version?: string
  http_gateway_enabled?: boolean
  https_gateway_enabled?: boolean
  synced_domain_count?: number
}

export interface FRPTCPProxy {
  id: string
  name: string
  protocol?: 'tcp' | 'udp'
  local_ip: string
  local_port: number
  remote_port: number
  enabled: boolean
}

export interface FRPConfig {
  enabled: boolean
  server_addr: string
  server_port: number
  auth_token: string
  has_auth_token: boolean
  auth_token_state?: 'valid' | 'invalid' | 'missing'
  tls_enabled: boolean
  custom_domains: string[]
  tcp_proxies: FRPTCPProxy[]
}

export interface FRPResponse {
  enabled: boolean
  server_addr: string
  server_port: number
  auth_token: string
  has_auth_token: boolean
  auth_token_state?: 'valid' | 'invalid' | 'missing'
  tls_enabled: boolean
  custom_domains: string[]
  tcp_proxies: FRPTCPProxy[]
  status: FRPStatus
  frps_config: string
  gateway_http_port: number
  gateway_https_port: number
}

export interface FRPSaveResponse {
  message: string
  config: FRPConfig
  status: FRPStatus
  frps_config: string
  gateway_http_port: number
  gateway_https_port: number
}

export interface FRPSavePayload {
  enabled: boolean
  server_addr: string
  server_port: number
  auth_token?: string
  tls_enabled: boolean
  custom_domains: string[]
  tcp_proxies: FRPTCPProxy[]
}

export interface ProxyBusinessGroup { id: number; name: string }
export interface ProxyBusinessState { groups: ProxyBusinessGroup[]; members: {rule_id:number;group_id:number}[] }
export interface ProxyBusinessChange { action:'create'|'rename'|'delete'|'assign'|'reorder'; id?:number; name?:string; rule_ids?:number[]; ids?:number[] }

export interface ProxyTrafficHistory {rule_id:number;points:{at:string;upload_rate:number|null;download_rate:number|null}[]}
export interface ProxyTrafficSnapshot {rules:ProxyTraffic[];total:ProxyTraffic;sampled_at:string;active_window_seconds:number;rate_window_seconds:number;persistence_failed?:boolean;history?:ProxyTrafficHistory}
export interface FrontendDiagnostic {host:string;port:number;ipv4:string[];ipv6:string[];dns_error?:string;warnings:string[];listeners:{family:string;state:string;detail:string;tcp_us?:number;tls_us?:number;tls_version?:string;certificate_expires?:string}[]}
export interface ProxyDiagnostic {id:number;upstream:string;checked_at:string;state:string;duration_ms:number;http_status:number;detail:string;metrics?:{duration_us?:number;dns_us?:number;tcp_us?:number;tls_us?:number;ttfb_us?:number;dns_ms?:number;tcp_ms?:number;tls_ms?:number;ttfb_ms?:number;remote_address?:string;protocol?:string;tls_version?:string;certificate_expires?:string;failure_stage?:string;tls_verification?:string;frontend?:FrontendDiagnostic;frontend_bindings?:FrontendDiagnostic[];frontend_total?:number;frontend_state?:string;rule_updated_at?:string}}

export interface NotificationNotice {id:number;at:string;event:string;title:string;detail:string;route:string;read_at:string;resource?:string;ip?:string;count?:number}

export type WAFEvent={id:number;time:string;service_id:number;service:string;domain:string;port:number;client_ip:string;method:string;rule_ids:number[];category:string;action:'detect'|'block'|'whitelist';score:number;paranoia:number;detection_paranoia?:number;detection_score?:number;level_scores?:[number,number,number,number];review?:string;duration_ms:number;partial?:boolean;geo?:string;inbound_threshold?:number;threshold_reached?:boolean;would_block?:boolean;effective_mode?:string;crs_version?:string;coraza_version?:string;profile_id?:string;profile_name?:string;policy_revision?:string;reason?:string;interrupt_rule_id?:number;response_state?:string;outbound_score?:number;outbound_threshold?:number;path?:string;request_id?:string;matches?:{rule_id:number;name:string;targets?:{variable:string;field?:string}[]}[]}
