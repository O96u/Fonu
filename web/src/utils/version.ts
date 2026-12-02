import { GITHUB_REPO } from '../constants/app'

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

export function normalizeVersion(version:string):string {
  return version.replace(/^v/i,'').trim()
}
const versionPattern=/^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$/
function parseVersion(version: string) {
  const match=versionPattern.exec(normalizeVersion(version))
  return match ? {core:match.slice(1,4).map(Number),pre:match[4]?.split('.')??[]} : {core:[0,0,0],pre:[] as string[]}
}
export function isValidVersion(version:string):boolean{return versionPattern.test(normalizeVersion(version))}
export function formatVersionDisplay(version:string):{core:string;label:string}{
  const raw=normalizeVersion(version),match=versionPattern.exec(raw)
  if(!match)return {core:raw?'v'+raw:'—',label:''}
  const pre=match[4]||'',known=/^(beta|rc|pr|alpha)(?:[.-](.+))?$/i.exec(pre)
  const names:Record<string,string>={beta:'Beta',rc:'RC',pr:'PR',alpha:'Alpha'}
  return {core:'v'+match.slice(1,4).join('.'),label:known?names[known[1].toLowerCase()]+(known[2]?' '+known[2]:''):pre}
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
  return all.filter(item=>isValidVersion(item.version)&&sameReleaseTrack(item.version,current)&&(isPrerelease(current)||(!item.prerelease&&!isPrerelease(item.version))))
    .sort((a,b)=>compareVersions(b.version,a.version))
}
export function isNewerVersion(latest:string,current:string):boolean{
  if(!isValidVersion(latest)||!isValidVersion(current)||(!isPrerelease(current)&&isPrerelease(latest)))return false
  if(!sameReleaseTrack(latest,current))return false
  return compareVersions(latest,current)>0
}

function escapeHtml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function renderInline(escaped: string): string {
  // A single token pass prevents generated markup from being reinterpreted in attributes.
  return escaped.replace(/`([^`]+)`|\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)|\*\*([^*]+)\*\*|__([^_]+)__/g,
    (_, code, label, href, bold, underlineBold) => {
      if (code !== undefined) return '<code>' + code + '</code>'
      if (href !== undefined) return '<a href="' + href + '" target="_blank" rel="noopener noreferrer">' + label + '</a>'
      return '<strong>' + (bold ?? underlineBold) + '</strong>'
    })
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
  const cur = normalizeVersion(current)
  if (!/^\d+\.\d+/.test(cur)) return top
  if (top.some((item) => normalizeVersion(item.version) === cur)) return top
  const found = all.find((item) => normalizeVersion(item.version) === cur)
  return found ? [...top, found] : top
}

/** 最近若干次发布，失败时返回 null，由调用方保留最近成功结果。 */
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
    if(!Array.isArray(data))return null
    const notes = data
      .filter((item) => !item.draft && typeof item.tag_name==='string' && isValidVersion(item.tag_name) && typeof item.html_url==='string' && item.html_url.startsWith('https://github.com/'+GITHUB_REPO+'/releases/tag/'))
      .map((item) => ({
        version: normalizeVersion(item.tag_name!),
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
