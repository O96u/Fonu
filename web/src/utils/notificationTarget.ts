import type { RouteLocationRaw } from 'vue-router'
import type { NotificationNotice } from '../api/types'

export function noticeTarget(n: NotificationNotice): RouteLocationRaw {
  const resource=n.resource||''
  const id=/^[1-9]\d*$/.test(resource)&&Number.isSafeInteger(Number(resource))?resource:undefined
  const marker={notice:String(n.id)}
  switch(n.event){
    case 'public_ip_change': return {name:'ddns',query:marker}
    case 'ddns_failure': case 'ddns_recovery': case 'ddns_ip_change': return {name:'ddns',query:{...marker,task:id}}
    case 'cert_expiry': case 'cert_renew_success': case 'cert_renew_failure':
      return {name:'certificates',query:{...marker,certificate:resource||undefined}}
    case 'waf_block':
      return {name:'logs',query:{...marker,tab:'waf',service_id:id,ip:n.ip||undefined}}
    case 'waf_ban':
      return {name:'security',query:{...marker,tab:'events',ban_service:id,ban_ip:n.ip||undefined}}
    case 'gateway_publication_failure': return {name:'proxies',query:{...marker,diagnostics:'1'}}
    case 'maintenance_failure':
      if(resource==='local_backup'||(!resource&&n.title==='自动备份失败'))return {name:'settings',query:{...marker,tab:'backup'}}
      if(resource==='geo_database')return {name:'settings',query:{...marker,tab:'logs'}}
      if(resource==='dnshe_renew')return {name:'ddns',query:marker}
      return {name:'logs',query:{...marker,tab:'system'}}
    case 'credential_health':
      switch(resource){
        case 'ddns': return {name:'ddns',query:marker}
        case 'certificates': return {name:'certificates',query:marker}
        case 'frp': return {name:'frp',query:marker}
        case 'notify': return {name:'settings',query:{...marker,tab:'notify',section:'push'}}
        case 'acme': return {name:'settings',query:{...marker,tab:'acme'}}
        default: return {name:'settings',query:{...marker,tab:'backup'}}
      }
    case 'login_failure': return {name:'logs',query:{...marker,tab:'system',keyword:n.ip||undefined}}
    case 'ip_frequent_access': case 'suspected_scan': case 'suspected_cc':
      return {name:'logs',query:{...marker,tab:'access',ip:n.ip||undefined}}
    default:
      return {name:['ddns','certificates','proxies','logs','security','settings'].includes(n.route)?n.route:'logs',query:marker}
  }
}

export function noticeCategory(n: NotificationNotice): string {
 if(['public_ip_change','ddns_ip_change','ddns_failure','ddns_recovery'].includes(n.event))return '网络与 DDNS'
 if(n.event.startsWith('cert_'))return '证书'
 if(n.event.startsWith('waf_'))return 'WAF 防护'
 if(['ip_frequent_access','suspected_scan','suspected_cc','login_failure'].includes(n.event))return '访问与账号安全'
 return '系统'
}
