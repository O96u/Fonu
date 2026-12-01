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
// 2.0 (Nginx) and 2.1 (native Go) are maintained independently.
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
  try {
    const response = await fetch(`https://api.github.com/repos/${GITHUB_REPO}/releases?per_page=${limit}`, {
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
  }
}
