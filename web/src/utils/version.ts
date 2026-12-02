import { GITHUB_REPO } from '../constants/app'

const GITHUB_RELEASES = `https://github.com/${GITHUB_REPO}/releases`

export interface LatestRelease {
  version: string
  url: string
}

export interface ReleaseNote {
  version: string
  date: string
  url: string
  /** GitHub Release 正文，保留 Markdown。 */
  markdown: string
  prerelease?: boolean
}

/** 非 null 时只在本地假装有这条新版本，不发布到 GitHub。 */
export const LOCAL_PREVIEW_RELEASE: ReleaseNote | null = null

export function withLocalPreview(notes: ReleaseNote[]): ReleaseNote[] {
  const preview = LOCAL_PREVIEW_RELEASE
  if (!preview) return notes
  if (notes.some((item) => item.version === preview.version)) return notes
  return [preview, ...notes]
}

/** 连不上 GitHub 时仍能展示最近五次发版说明。 */
export const FALLBACK_RELEASE_NOTES: ReleaseNote[] = [
  {version:'3.0.0-beta.11',date:'',prerelease:true,url:GITHUB_RELEASES+'/tag/v3.0.0-beta.11',markdown:"# Fonu v3.0.0-beta.11\n\n> **版本提醒：v3 是基于 Go 原生反向代理重新构建的版本，目前仍处于 Beta 测试阶段，非正式版，不建议普通用户更新。**\n> 日常使用请继续安装或保留 [v2 正式版](https://github.com/O96u/Fonu/releases/latest)。如需体验 v3，请先完整备份，在独立测试环境使用，避免直接替换生产服务。\n\n本轮主要修复 beta.10 访问事件采集问题，并优化仪表盘、账户安全、访问控制和 IP 数据管理界面。\n\n## 仪表盘与访问统计\n\n- 首页和访问分析统一提供最近 1 小时、24 小时、7 天三个滚动统计窗口，分别按分钟、小时和 24 小时分桶；默认最近 1 小时，每 5 秒刷新。\n- 请求、独立 IP、拦截、疑似扫描四项指标支持点击查看对应时间范围的分页明细；独立 IP 按地址汇总。\n- 拦截统计与疑似扫描区分，避免将未拒绝的风险请求计作拦截。\n- 新增分钟粒度分组查询，减少短时间窗口的重复 SQL 查询。\n- 修复原生网关未匹配域名的请求、HTTP 跳转等场景遗漏访问事件的问题；SQLite 批量写入增加临时写锁重试，仪表盘增加写入失败提醒。\n- 统计基于已提交的 SQLite 访问事实，仍可能存在短暂延迟；本轮修复不保证恢复此前未采集的日志。\n\n## 系统设置与账户安全\n\n- 用户名和密码合并为一张表单，使用统一的「取消修改」「保存设置」操作；新用户名或新密码留空保留原值。\n- 新增统一账户更新接口，一次验证当前密码并通过数据库事务更新实际修改的字段，避免部分保存；修改密码后需重新登录。\n- IP 数据拆分为数据源、数据库状态、地域规则状态及归属地查询；自定义配置使用自适应两列布局，区分未应用修改和当前生效数据源。\n- 数据源支持取消草稿、连接测试和独立应用；刷新当前数据不覆盖未应用草稿。仅归属地查询改为开关式配置，沿用系统设置底部保存。\n\n## 访问控制及界面统一\n\n- 可信代理、地域访问控制、全局 IP 名单分别独占一行，避免地域选择器在窄窗口被挤压。\n- 精简地域策略重复说明，仅保留一个 IP 数据跳转入口，详细规则通过问号查看。\n- 通知管理、反代安全设置、WAF、证书、FRP、数据管理等同类设置统一使用 FieldHelp 详情组件；告警阈值和防护逻辑保持不变。\n\n## 文档与安装\n\n- 更新访问日志、IP 数据、升级与维护指南，移除过时开发文档；新增统一 UI 说明规范。\n- FPK 应用介绍突出 Fonu 的反向代理工具定位，明确 v3 测试版属性。\n- 简化普通安装文档，不再将反代预设端口列为安装必需配置；实际反代监听仍由启用的规则决定。\n- 继续提供 amd64 / arm64 普通权限及 Root FPK 与 SHA256 校验文件。推荐普通权限包；本测试版不覆盖 Docker Hub 稳定镜像。\n\n## 升级及验证\n\n升级前完整备份数据库、配置、证书、密钥及 geo 目录。重点验证首页统计与日志中心是否一致、时间范围和指标明细、账户组合修改与失败回滚、IP 数据源刷新和窄窗口布局。自动化构建与回归检查通过后才发布安装包；真实 NAS 升级、数据完整性和长期运行仍需测试。普通用户请继续使用 v2 正式版。\n\n[文档索引](https://github.com/O96u/Fonu/tree/v3/docs) · [升级指南](https://github.com/O96u/Fonu/blob/v3/docs/v3-upgrade.md) · [问题反馈](https://github.com/O96u/Fonu/issues)\n"},
  {version:'3.0.0-beta.10',date:'',prerelease:true,url:GITHUB_RELEASES+'/tag/v3.0.0-beta.10',markdown:"# Fonu v3.0.0-beta.10\n\n> **版本提醒：v3 是基于 Go 原生反向代理重新构建的版本，目前仍处于 Beta 测试阶段，非正式版，不建议普通用户更新。**\n> 日常使用请继续安装或保留 [v2 正式版](https://github.com/O96u/Fonu/releases/latest)。如需体验 v3，请先完整备份，在独立测试环境使用，避免直接替换生产服务。\n\n- 地域策略预生成内存 CIDR，支持省市区县运营商组合及原子更新。\n- 统一 IP 数据管理，移除旧中国 CIDR 与手动 XDB 导入入口，增加自定义地域数据服务。\n- 新访问日志批量直写 SQLite，统一实时分发，保留旧日志查询及升级迁移。\n- 测试版，升级前备份数据库及 geo 目录。详见 GitHub Release 完整说明。"},
  {version:'3.0.0-beta.5',date:'',prerelease:true,url:GITHUB_RELEASES+'/tag/v3.0.0-beta.5',markdown:"# Fonu v3.0.0-beta.5\n\n- 反代和 WAF 工作区交互重构，四分类服务编辑、服务安全详情、规则组卡片及批量绑定。\n- 精简防护模式、服务列表、概览和访问控制布局，优化窄窗口。\n- 修复旧反代残留、网关通知和 FRP 注册状态。\n- 测试版，升级前备份；详见 GitHub Release 完整说明。"},
  {version:'3.0.0-beta.1',date:'',prerelease:true,url:GITHUB_RELEASES+'/tag/v3.0.0-beta.1',markdown:"# Fonu v3.0.0-beta.1 · Go 原生网关首个公开测试版\n\n> 这是架构大版本升级的首个 Beta，不是正式版。v2.0.x 继续维护 Nginx 稳定版，不会自动升级至 v3。建议在独立测试环境使用，勿直接替换关键生产服务。\n\n## 核心变更：Go 原生反代\n\n- 使用 Go net/http、httputil.ReverseProxy 替换 Nginx，直接在 Fonu 进程内完成 HTTP/HTTPS 监听、反向代理、TLS 证书选择及热更新。\n- 移除 Nginx 二进制、配置生成器、进程管理、配置编辑器、旧 API、专用错误日志入口及安装缓存目录；不再生成 nginx.conf，也不执行 Nginx reload。\n- FPK 和 Docker 源码不再依赖额外 Nginx；保留普通权限与 Root FPK 两种安装形式，默认推荐普通权限高位端口。\n- 配置通过 SQLite 事务发布：先编译候选配置并预绑定监听，再提交数据库并原子切换；失败时保留旧快照，不留下部分提交。\n- 支持 HTTP/2、WebSocket、SSE、Range 下载与 WebDAV 流式传输；已增加相关自动回归测试，旧监听退役时有界回收连接。\n- 证书 SAN、私钥匹配、有效期和可信代理策略统一由公共模块处理；支持按服务 TLS 策略及真实客户端 IP 解析。\n\n## 新增：WAF 防护\n\n- 内嵌 Coraza 3.8.1 + OWASP CRS 4.25.0，无需独立 WAF 进程。\n- 全局默认关闭，可配置仅检测或拦截，各服务可继承或覆盖；建议先启用仅检测，评估误报后再使用拦截。\n- 独立 WAF 日志展示真实命中规则 ID、类别、结果、耗时、服务及 IP；不记录原始请求体、Cookie 或认证头。\n- 支持精确路径与规则 ID 的有限例外；不允许排除最终阻断控制规则。\n- 请求体检测上限 128 KiB。拦截模式下超限默认拒绝；显式配置的大上传路径允许前缀检测和流式转发，未检测部分不等于安全。WebDAV 方法如被误拦截需按服务精确配置例外。\n- 相同 WAF 配置复用编译引擎；每引擎最多 16、进程最多 32 个同时检测事务，满载返回 503，不绕过检查。目前最多 8 组不同的启用配置。\n\n## 安全策略、性能与稳定性\n\n- 保留全局/服务 IP 黑白名单、中国 IP 段、可信代理、Basic Auth、安全响应头、请求方法和请求体限制。\n- 按服务与真实 IP 限流、并发请求限制；相同服务 ID 和未改变的限流策略在热更新时延续计数，策略变更或重启会重置。\n- 网关自身生成 403、429、502、503、504 安全错误响应，浏览器支持 HTML；上游自己的错误响应原样透传。连接失败返回 502、超时返回 504。\n- 按 TLS 校验策略隔离上游连接池，复用 32 KiB 流式复制缓冲；快照退役关闭空闲连接。新增 SSE 热更新、WAF 容量保护、端口冲突回滚和分配基准测试。\n- 系统设置新增原生网关运行状态、配置版本、监听/连接数、累计请求、网关错误、上游 5xx、WAF 检测/容量/平均耗时等指标，支持兼容性检查和独立引擎自检。\n\n## 配置、接口与界面变化\n\n- 日志中心调整为系统、访问、WAF、FRP 日志；旧错误日志文件不会自动删除。\n- 旧 nginx_status、nginx_http_port、nginx_https_port 接口字段替换为 gateway_status、gateway_http_port、gateway_https_port；外部调用需调整。\n- 通知事件改为 gateway_publication_failure，并迁移旧通知设置及历史记录。\n- 默认反代端口环境变量改为 FONU_PROXY_HTTP_PORT / FONU_PROXY_HTTPS_PORT，旧变量仅用于升级兼容。无需设置 FONU_PROXY_ENGINE。\n- 原生运行数据使用 gateway/china_cidr.txt 和 pending-publication.json；旧 CIDR 数据与未完成事务按迁移逻辑恢复，旧手动配置不会执行。\n- 备份恢复支持 gateway 目录和历史备份；旧手动配置只保留迁移保护。DDNS、ACME、证书部署、FRP、流量分析、通知和备份等原有功能继续保留。\n\n## 安装、升级及回滚（必读）\n\n- fnOS：按 CPU 架构下载 amd64 或 arm64 FPK；优先普通权限包，确有特权需求才选择 Root 包。使用 SHA256SUMS.txt 校验。\n- 本次仅发布 GitHub FPK 测试包，不发布 Docker Hub 的 latest 或稳定标签；Docker 测试可使用本标签源码自行构建，并使用独立数据卷。\n- 升级前停止旧服务，备份完整数据目录、SQLite 数据库、证书、加密密钥、环境配置及历史手动规则。确认旧反代进程已退出、监听端口可用、HTTPS 证书可用。\n- 任意 Nginx 手写指令不能自动转换为原生策略。请先在 v2 将这些规则转换为结构化配置；存在不兼容项时 v3 拒绝发布/启动，不会默默忽略安全规则。\n- 升级后核对域名、端口、TLS、可信代理、黑白名单、限流和 WAF 行为。回滚必须停止 v3，恢复升级前的 v2 数据和密钥备份，再启动 v2；不能把迁移后的数据库直接交给 v2。\n\n## 验证范围及已知限制\n\n- P0–P1 基线已通过 Go 单元/集成、Race、前端构建、Chromium、FPK 生命周期及性能基准 CI；本版本仍须通过 Release 的完整验证、依赖安全审计及双架构 FPK 构建才会发布。\n- 真机安装/覆盖升级、长时间高并发、真实 NAS 服务、Docker 多架构运行与生产误报率尚未完整验收。没有承诺吞吐或内存提升的具体百分比。\n- WAF 不检查响应体；请求体部分检测、并发容量、手动配置兼容以及低端口权限仍需关注。\n- 欢迎反馈：设备架构、安装方式、原版本、复现步骤、相关状态码/规则 ID 和脱敏日志。请勿提交密码、Cookie、令牌、完整请求体或私钥。\n\n[与 v2.0.2 的完整变更](https://github.com/O96u/Fonu/compare/v2.0.2...v3.0.0-beta.1) · [问题反馈](https://github.com/O96u/Fonu/issues)\n"},
  {version:'2.0.2',date:'2026-11-30',url:GITHUB_RELEASES+'/tag/v2.0.2',markdown:"### 动态域名与证书\n\n- DDNS 统一显示为「动态域名」，新增网络设置，可自定义 IPv4 / IPv6 探测源及公共 DNS，支持恢复默认和独立测试反馈。\n- 新增百度云公网 DNS，支持 A/AAAA 动态解析及 ACME DNS-01 证书验证。\n- DDNS 成功通知按实际修改的 DNS 记录生成，先保存同步结果，再发送通知；优化通知发送历史分页。\n\n### IP 数据与统计\n\n- ip2region 本地离线查询支持 IPv4 / IPv6，可选可信自建 API（兼容 ip-api 批量格式）；默认本地查询，不向外部 API 发送访客 IP。\n- 统一管理中国 IP 段库和 IP 归属地库，展示数据库状态并支持手动更新。\n- 国内归属地显示国家、省市及数据源实际提供的区县；国外显示国家，不推测缺失区县。\n- 首页访问趋势时间范围随统计保留天数调整，日志文件与统计数据分别保留。\n\n### 界面与稳定性\n\n- 优化飞牛 FPK 侧栏、图标、折叠、滚动与仪表盘布局；移除冗余运行提示。\n- 优化反代服务列表和端口分组在不同窗口宽度下的布局，统一删除操作危险色。\n- 设置分类保持单排，新增独立更新日志，优化弹窗间距与分页。\n- 正式版仅提示正式版更新，测试版可接收测试版及正式版更新；修正预发布版本排序。\n- 并行化验证流程，升级 GitHub Actions 运行时。\n\n### 版本边界\n\n- 本版继续采用 Nginx 反代与现有 IP 访问控制，不包含 Coraza / OWASP CRS WAF；Go 原生反代及 WAF 在 v3 测试线独立开发。\n- 百度云真实账户、不同网络环境下的 DDNS 通知与 FPK 真机体验仍欢迎反馈。"},
  {version:'2.0.2-beta.3',date:'2026-11-30',url:GITHUB_RELEASES+'/tag/v2.0.2-beta.3',markdown:'### 测试版\n\n- [完整变更记录](https://github.com/O96u/Fonu/compare/v2.0.2-beta.2...v2.0.2-beta.3)'},
  {version:'2.0.1',date:'2026-11-28',url:GITHUB_RELEASES+'/tag/v2.0.1',markdown:'### 稳定性与使用体验\n\n- 恢复端口分组、记忆服务视图；优化 HTTPS 候选证书及主题。\n- 修复 DDNS 域名与 DNSPod 首次记录创建，调整阿里云 DNS-01 TTL。\n- 通知历史持久化、SMTP 中文主题编码、访问日志黑名单快捷管理。'},
  {version:'2.0.0',date:'2026-11-26',url:GITHUB_RELEASES+'/tag/v2.0.0',markdown:'### V2 正式版\n\n- 全新响应式界面、反向代理服务分组与运行诊断、内置 FRP。\n- DDNS、ACME、证书部署、访问分析、通知与备份恢复。'},
  {version:'1.3.11',date:'2026-11-25',url:GITHUB_RELEASES+'/tag/v1.3.11',markdown:'### 安全与稳定性\n\n- 管理后台原生 HTTPS、会话令牌摘要与随机密钥迁移。\n- Nginx 发布回滚、备份恢复、DDNS 及 ACME 改进。'},
  {
    version: '1.3.10',
    date: '2026-11-17',
    url: `${GITHUB_RELEASES}/tag/v1.3.10`,
    markdown: [
      '### 修复',
      '',
      '- 飞牛窗口里页面高度跟应用窗口一致，收起侧栏的图标回到正中，展开时不再顿一下',
    ].join('\n'),
  },
  {
    version: '1.3.9',
    date: '2026-11-17',
    url: `${GITHUB_RELEASES}/tag/v1.3.9`,
    markdown: [
      '### 修复',
      '',
      '- 反代详情的实时流量和最近访问按「域名:端口」统计，不再一直是 0',
      '- 证书 30 天内到期显示为「即将过期」',
      '- 飞牛应用内嵌页面默认收起侧栏',
      '',
      '### 变更',
      '',
      '- 已失效的 FreeSSL ACME 目录不再保留为常量，并改用 LiteSSL 目录',
    ].join('\n'),
  },
  {
    version: '1.3.8',
    date: '2026-11-10',
    url: `${GITHUB_RELEASES}/tag/v1.3.8`,
    markdown: [
      '### 变更',
      '',
      '- DDNS 与证书申请新增华为云 DNS',
      '',
      '### 修复',
      '',
      '- 腾讯云、DNSPod 申请证书时 TXT 的 TTL 改为 600 秒',
    ].join('\n'),
  },
  {
    version: '1.3.7',
    date: '2026-11-06',
    url: `${GITHUB_RELEASES}/tag/v1.3.7`,
    markdown: [
      '### 修复',
      '',
      '- 根域名与泛域名同时申请时，同一 `_acme-challenge` 保留两条 TXT，不再互相覆盖',
      '- 反代详情流量图与最近访问留在卡片内；停用规则操作列不再透出底色',
      '- 内网穿透地址与端口同一行；状态区改为两行各两张卡片',
    ].join('\n'),
  },
  {
    version: '1.3.6',
    date: '2026-11-06',
    url: `${GITHUB_RELEASES}/tag/v1.3.6`,
    markdown: [
      '### 修复',
      '',
      '- DNSPod ACME：写入验证 TXT 前先清除同主机名下旧记录，修复传播超时',
    ].join('\n'),
  },
  {
    version: '1.3.5',
    date: '2026-11-06',
    url: `${GITHUB_RELEASES}/tag/v1.3.5`,
    markdown: [
      '### 变更',
      '',
      '- 证书映射说明按 Docker / 飞牛 Root 包 / 普通包区分',
      '- 仪表盘去掉实时流量块；访问地图可缩放平移，窄屏布局优化',
      '- 异常访问、FRP 页在较窄视口下纵向排列',
      '',
      '### 修复',
      '',
      '- HTTP 下导出备份改为直接下载',
    ].join('\n'),
  },
  {
    version: '1.3.4',
    date: '2026-11-06',
    url: `${GITHUB_RELEASES}/tag/v1.3.4`,
    markdown: [
      '### 修复',
      '',
      '- 证书 DNS-01 修复根域名与独立子域 zone（Cloudflare、腾讯云、DNSPod、阿里云）',
      '',
      '### 变更',
      '',
      '- GitHub Issue 固定反馈表单',
    ].join('\n'),
  },
  {
    version: '1.3.3',
    date: '2026-11-04',
    url: `${GITHUB_RELEASES}/tag/v1.3.3`,
    markdown: [
      '### 变更',
      '',
      '- 反代默认带上客户端 Host、Origin 和 Referer',
      '- 飞牛额外提供 root 安装包，只在 GitHub Release，不上架飞牛商店',
      '',
      '### 修复',
      '',
      '- 备份改为数据库快照；恢复先校验，再在下次启动时替换',
      '- 恢复完成后自动退出并重新登录',
    ].join('\n'),
  },
  {
    version: '1.3.2',
    date: '2026-11-02',
    url: `${GITHUB_RELEASES}/tag/v1.3.2`,
    markdown: [
      '### 变更',
      '',
      '- 仪表盘离开后保留页面，回来先显示上次结果',
      '- 首页统计合成一次请求，并缓存 15 秒',
      '- 独立 IP、拦截、疑似扫描补上较昨日',
      '',
      '### 修复',
      '',
      '- 访问日志不再被重复计入今天',
      '- 平均耗时不再被 WebSocket 长连接拉高',
    ].join('\n'),
  },
  {
    version: '1.3.1',
    date: '2026-11-02',
    url: `${GITHUB_RELEASES}/tag/v1.3.1`,
    markdown: [
      '### 新增',
      '',
      '- 访问日志增量写入 SQLite，首页展示请求、独立 IP、拦截和访问地图',
      '- 今天的 5xx、4xx、耗时和慢请求，以及问题 URL',
      '- 系统设置增加 **版本** 页，展示最近五次更新说明',
      '',
      '### 变更',
      '',
      '- 首页去掉横幅和重复统计；登录页 logo 改为小图',
    ].join('\n'),
  },
  {
    version: '1.3.0',
    date: '2026-11-02',
    url: `${GITHUB_RELEASES}/tag/v1.3.0`,
    markdown: ['### 新增', '', '- 首页动态感知、拦截记录，以及离线 IP 归属地', '- 侧栏版本号；检测到 GitHub 新版本时显示更新提示', '', '### 变更', '', '- 访问日志增加 User-Agent；构建工具链升级到 Go 1.27.3'].join('\n'),
  },
]

function parseVersion(version: string) {
  const clean=version.replace(/^v/i,'').trim()
  const match=/^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$/.exec(clean)
  return match ? {core:match.slice(1,4).map(Number),pre:match[4]?.split('.')??[]} : {core:[0,0,0],pre:[] as string[]}
}
export function compareVersions(a:string,b:string):number {
  const left=parseVersion(a),right=parseVersion(b)
  for(let i=0;i<3;i++){if(left.core[i]!==right.core[i])return left.core[i]>right.core[i]?1:-1}
  if(!left.pre.length||!right.pre.length)return Number(!left.pre.length)-Number(!right.pre.length)
  for(let i=0;i<Math.max(left.pre.length,right.pre.length);i++){
    const x=left.pre[i],y=right.pre[i]
    if(x===y)continue
    if(x===undefined)return -1
    if(y===undefined)return 1
    const xn=/^\d+$/.test(x),yn=/^\d+$/.test(y)
    if(xn&&yn)return Number(x)>Number(y)?1:-1
    if(xn!==yn)return xn?-1:1
    return x>y?1:-1
  }
  return 0
}
export function isPrerelease(version:string):boolean{return parseVersion(version).pre.length>0}
// v2 stable and v3 native Go are maintained independently; keep historical 2.x track isolation.
function sameReleaseTrack(candidate:string,current:string):boolean{
  const a=parseVersion(candidate).core,b=parseVersion(current).core
  if(!b[0])return true
  return a[0]===b[0]&&(b[0]!==2||a[1]===b[1])
}
export function releaseChannelNotes(all:ReleaseNote[],current:string):ReleaseNote[]{
  return all.filter(item=>sameReleaseTrack(item.version,current)&&(isPrerelease(current)||(!item.prerelease&&!isPrerelease(item.version))))
    .sort((a,b)=>compareVersions(b.version,a.version))
}
export function isNewerVersion(latest:string,current:string):boolean{
  if(!latest||(!isPrerelease(current)&&isPrerelease(latest)))return false
  if(!sameReleaseTrack(latest,current))return false
  return compareVersions(latest,current)>0
}

export async function fetchLatestRelease(current=''): Promise<LatestRelease | null> {
  if(parseVersion(current).core[0]){
    const notes=await fetchRecentReleases(30)
    const latest=notes&&releaseChannelNotes(notes,current)[0]
    return latest?{version:latest.version,url:latest.url}:null
  }
  try {
    const response = await fetch(`https://api.github.com/repos/${GITHUB_REPO}/releases/latest`, {
      headers: { Accept: 'application/vnd.github+json' },
    })
    if (!response.ok) {
      return previewLatest()
    }

    const data = (await response.json()) as { tag_name?: string; html_url?: string }
    if (!data.tag_name || !data.html_url) {
      return previewLatest()
    }

    const remote = {
      version: data.tag_name.replace(/^v/i, ''),
      url: data.html_url,
    }
    const preview = LOCAL_PREVIEW_RELEASE
    if (preview && compareVersions(preview.version, remote.version) > 0) {
      return { version: preview.version, url: preview.url }
    }
    return remote
  } catch {
    return previewLatest()
  }
}

function previewLatest(): LatestRelease | null {
  if (!LOCAL_PREVIEW_RELEASE) return null
  return { version: LOCAL_PREVIEW_RELEASE.version, url: LOCAL_PREVIEW_RELEASE.url }
}

function escapeHtml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function renderInline(escaped: string): string {
  return escaped
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)/g, '<a href="$2" target="_blank" rel="noreferrer">$1</a>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/__([^_]+)__/g, '<strong>$1</strong>')
}

/** 把 Release 正文渲染成预览。先转义 HTML，再还原常用 Markdown。 */
export function renderReleaseMarkdown(source: string): string {
  const lines = escapeHtml(source.replace(/\r\n/g, '\n')).split('\n')
  const out: string[] = []
  let inList = false
  let inCode = false
  const closeList = () => {
    if (!inList) return
    out.push('</ul>')
    inList = false
  }
  for (const raw of lines) {
    const line = raw.trim()
    if (line.startsWith('```')) {
      closeList()
      if (inCode) {
        out.push('</code></pre>')
        inCode = false
      } else {
        out.push('<pre><code>')
        inCode = true
      }
      continue
    }
    if (inCode) {
      out.push(`${raw}\n`)
      continue
    }
    if (!line || line.startsWith('&lt;!--')) {
      closeList()
      continue
    }
    const heading = line.match(/^(#{1,6})\s+(.+)/)
    if (heading) {
      closeList()
      const level = Math.min(heading[1].length, 4)
      out.push(`<h${level}>${renderInline(heading[2])}</h${level}>`)
      continue
    }
    const item = line.match(/^[-*]\s+(.+)/)
    if (item) {
      if (!inList) {
        out.push('<ul>')
        inList = true
      }
      out.push(`<li>${renderInline(item[1])}</li>`)
      continue
    }
    closeList()
    out.push(`<p>${renderInline(line)}</p>`)
  }
  closeList()
  if (inCode) out.push('</code></pre>')
  return out.join('') || '<p>详见 GitHub Release 说明</p>'
}

/**
 * 默认取最新 limit 条。当前版本比这更老时，把它补在列表末尾，避免「当前版本」标识被截掉。
 */
export function pickReleaseNotes(all: ReleaseNote[], current: string, limit = 5): ReleaseNote[] {
  all=releaseChannelNotes(all,current)
  const top = all.slice(0, limit)
  const cur = current.replace(/^v/i, '').trim()
  if (!/^\d+\.\d+/.test(cur)) return top
  if (top.some((item) => item.version.replace(/^v/i, '') === cur)) return top
  const found = all.find((item) => item.version.replace(/^v/i, '') === cur)
  return found ? [...top, found] : top
}

/** 最近若干次发布，供版本页挑选。失败时返回 null，由页面改用本地说明。 */
export async function fetchRecentReleases(limit = 20): Promise<ReleaseNote[] | null> {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 10_000)
  try {
    const response = await fetch(`https://api.github.com/repos/${GITHUB_REPO}/releases?per_page=${limit}`, {
      signal: controller.signal,
      headers: { Accept: 'application/vnd.github+json' },
    })
    if (!response.ok) return null
    const data = (await response.json()) as {
      draft?: boolean
      prerelease?: boolean
      tag_name?: string
      html_url?: string
      body?: string
      published_at?: string
    }[]
    const notes = data
      .filter((item) => !item.draft && item.tag_name && item.html_url)
      .map((item) => ({
        version: item.tag_name!.replace(/^v/i, ''),
        prerelease: item.prerelease===true,
        date: (item.published_at ?? '').slice(0, 10),
        url: item.html_url!,
        markdown: (item.body ?? '').trim() || '详见 GitHub Release 说明',
      }))
    return notes.length ? notes : null
  } catch {
    return null
  } finally {
    clearTimeout(timer)
  }
}
