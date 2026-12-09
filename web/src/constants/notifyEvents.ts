export interface NotifyEventOption {
  key: string
  label: string
  hint?: string
  detail?: string
  hasThreshold?: boolean
  thresholdKey?: 'ip_frequent' | 'login_failure'
}

export interface NotifyEventGroup {
  title: string
  events: NotifyEventOption[]
}

export const NOTIFY_EVENT_GROUPS: NotifyEventGroup[] = [
  {
    title: '网络与 DDNS',
    events: [
      {key:'on_public_ip_change',label:'公网 IP 变化',hint:'独立检测公网 IPv4 / IPv6，首次建立基线，不依赖 DNS 写入'},
      {
        key: 'on_ddns_ip_change',
        label: 'DNS 记录同步',
        hint: 'DNS 记录实际更新成功时提醒',
      },
      {
        key: 'on_ddns_failure',
        label: '更新失败',
        hint: 'DDNS 持续探测失败、同步故障及恢复时提醒；不影响安全事件',
      },
    ],
  },
  {
    title: '证书',
    events: [
      {
        key: 'on_cert_expiry',
        label: '即将到期',
        hint: '进入续签阈值后每天提醒一次',
      },
      {
        key: 'on_cert_renew_success',
        label: '续签成功',
      },
      {
        key: 'on_cert_renew_failure',
        label: '续签失败',
        hint: '证书续签失败时提醒',
        detail: '自动或手动续签失败后，检查 DNS 凭证、域名验证和证书状态。',
      },
    ],
  },
  {
    title: 'WAF 防护',
    events: [
      {key:'on_waf_block',label:'WAF 拒绝请求',hint:'真实拒绝，按服务 5 分钟合并提醒；仅检测与白名单不推送'},
      {key:'on_waf_ban',label:'WAF 自动封禁',hint:'达到封禁条件并实际建立封禁时提醒，不重复通知后续拒绝'},
    ],
  },
  {
    title: '访问异常与账号安全',
    events: [
      {
        key: 'on_ip_frequent_access',
        label: '单 IP 高频访问',
        hint: '普通流量提醒，不代表攻击（默认关闭）',
        detail: '未单独设置的服务按同一公网 IP 累计达到阈值时提醒。可在服务访问控制中设置独立阈值或关闭此项提醒。影视切片、后台轮询、共享出口也可触发；已有 15 分钟同 IP 冷却，不自动封禁。建议按业务量调整阈值。',
        hasThreshold: true,
        thresholdKey: 'ip_frequent',
      },
      {
        key:'on_scan',
        label:'访问日志扫描特征',
        hint:'基于访问日志的启发式提醒，不等同 WAF 命中',
        detail: '60 秒内同一公网 IP 命中 5 次探测特征，或单入口累计 20 次；同类告警全局冷却 5 分钟。',
      },
      {
        key:'on_cc',
        label:'疑似 CC / 分布式高频访问',
        hint:'发现异常高频访问时提醒',
        detail: '60 秒内单入口达到 600 次请求且至少 10 个公网 IP，或 1200 次请求（不限来源 IP 数），或 100 次限流；仅告警，不自动封禁。',
      },
      {
        key: 'on_login_failure',
        label: '多次登录失败',
        hint: '连续登录失败时提醒',
        detail: '同一 IP 在设定的统计窗口内达到登录失败次数阈值时告警。',
        hasThreshold: true,
        thresholdKey: 'login_failure',
      },
    ],
  },
  {
    title: '系统',
    events: [
      {
        key: 'on_gateway_publication_failure',
        label: '原生网关发布失败',
        hint: '网关配置应用失败时提醒',
        detail: '收到告警后可在反向代理运行诊断查看状态，并检查系统日志。',
      },
      {key:'on_maintenance_failure',label:'自动维护失败',hint:'自动备份、IP 数据更新或域名续期失败时提醒，同类任务 6 小时去重'},
    ],
  },
]

export const DEFAULT_IP_FREQUENT_THRESHOLD = 100
export const DEFAULT_IP_FREQUENT_WINDOW_SEC = 60
export const DEFAULT_LOGIN_FAILURE_THRESHOLD = 5
export const DEFAULT_LOGIN_FAILURE_WINDOW_SEC = 300
