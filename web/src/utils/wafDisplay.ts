import type {WAFEvent} from '../api/types'
export const wafCategory=(key:string)=>({sql_injection:'SQL 注入',xss:'XSS',path_traversal:'路径穿越',lfi:'本地文件包含',rfi:'远程文件包含',rce:'命令注入',method_policy:'请求方法限制',content_type_policy:'内容类型限制',protocol:'协议检查',protocol_attack:'协议攻击',multipart:'Multipart 攻击',scanner:'扫描与探测',php:'PHP 攻击',generic:'通用应用攻击',session_fixation:'会话固定',java:'Java 攻击',parser:'请求解析异常',custom:'自定义规则',response_leakage:'响应信息泄露',other:'其他规则'} as Record<string,string>)[key]||key
export const wafReviewLabel=(key?:string)=>key==='false_positive'?'已确认误报':key==='confirmed_attack'?'已确认攻击':'未确认'

export function wafEventSummary(row:WAFEvent):string{
  const service=row.service||row.domain||(row.service_id>0?'服务 #'+row.service_id:'未识别服务')
  const source=row.client_ip?'IP '+row.client_ip:'未知来源 IP'
  const request=[row.method,row.path].filter(Boolean).join(' ')
  const category=wafEventFinding(row)
  const finding=row.review==='false_positive'?'已人工确认误报（'+category+'）':row.review==='confirmed_attack'?'已人工确认攻击（'+category+'）':'疑似'+category+'（规则命中，尚未确认）'
  const action=row.action==='block'?'已拦截请求':row.action==='whitelist'?'白名单放行':row.action==='detect'?'仅检测，未由 WAF 拦截':'处置结果未知'
  return source+' 访问 '+service+(request?'（'+request+'）':'')+'，'+finding+'；'+action+'。'
}
export function wafEventEvidence(row:WAFEvent):string{
  const ids=(row.rule_ids||[]).filter(id=>id!==949110&&id!==949111)
  const parts:string[]=[]
  if(ids.length)parts.push('规则 '+ids.join(', '))
  if(typeof row.score==='number'&&row.score>=0)parts.push('拦截评分 '+row.score+(row.inbound_threshold!==undefined?' / '+row.inbound_threshold:''))
  if(row.would_block===true&&row.action==='detect')parts.push('达到预计拦截条件')
  if(row.would_block===false&&row.action==='detect')parts.push('未达到预计拦截条件')
  if(row.partial)parts.push('部分检测')
  return parts.join(' · ')||'无详细命中数据'
}

/** A specific rule's meaning is more useful than its broad CRS category. */
export function wafEventFinding(row:Pick<WAFEvent,'rule_ids'|'category'>):string{
  const ids=(row.rule_ids||[]).filter(id=>id!==949110&&id!==949111)
  if(ids.length===1&&ids[0]===930130)return '受限制文件访问'
  if(ids.length===1&&ids[0]===911100)return '请求方法不符合防护策略'
  return wafCategory(row.category||'other')
}
export function wafReviewGuidance(row:WAFEvent):string{
  const ids=row.rule_ids||[]
  if(ids.includes(930130))return '930130 检查请求文件路径。正常应用 API 也可能命中；请通过关联访问日志或可信应用确认真实路径、请求方法及响应，再决定是否添加仅限此服务的精确路径和 REQUEST_FILENAME 例外。不要排除整个 LFI 规则组。'
  if(ids.includes(911100))return '911100 检查请求方法是否在允许列表。先核对应用是否确实需要该方法；必要时仅针对当前服务的精确方法和路径配置例外，或使用独立规则组调整 HTTP 策略。'
  if(ids.some(id=>id===932235||id===932260||id===931100))return '请核实命中的变量和真实字段名；JSON、URL 等正常业务值也可能触发检测。优先使用精确路径、方法及字段级例外，不要全局关闭规则。'
  return '先核对来源 IP、请求方法、关联访问日志和实际业务，再进行人工审核。脱敏路径和字段不能直接作为例外；一次命中不能证明攻击。'
}
