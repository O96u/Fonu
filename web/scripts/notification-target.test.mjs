import assert from 'node:assert/strict'
import test from 'node:test'
import {readFile} from 'node:fs/promises'
import ts from 'typescript'
const source=await readFile(new URL('../src/utils/notificationTarget.ts',import.meta.url),'utf8')
const {outputText}=ts.transpileModule(source,{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022}})
const {noticeTarget}=await import('data:text/javascript;base64,'+Buffer.from(outputText).toString('base64'))
const n=(event,resource='',ip='',route='logs')=>({id:7,event,resource,ip,route,title:'',detail:'',at:'',read_at:''})
test('notification target locates task, cert, service and ban without parsing display text',()=>{
 assert.deepEqual(noticeTarget(n('ddns_failure','42')),{name:'ddns',query:{notice:'7',task:'42'}})
 assert.deepEqual(noticeTarget(n('cert_renew_failure','example.test')),{name:'certificates',query:{notice:'7',certificate:'example.test'}})
 assert.deepEqual(noticeTarget(n('waf_block','12','192.0.2.1')),{name:'logs',query:{notice:'7',tab:'waf',service_id:'12',ip:'192.0.2.1'}})
 assert.deepEqual(noticeTarget(n('waf_ban','12','192.0.2.1')),{name:'security',query:{notice:'7',tab:'events',ban_service:'12',ban_ip:'192.0.2.1'}})
})
test('legacy and missing resource metadata degrade to existing pages',()=>{
 assert.equal(noticeTarget(n('ddns_failure')).name,'ddns')
 assert.equal(noticeTarget(n('ddns_failure','invalid')).query.task,undefined)
 assert.equal(noticeTarget(n('cert_expiry')).name,'certificates')
 assert.equal(noticeTarget(n('credential_health')).name,'settings')
 assert.equal(noticeTarget(n('credential_health','frp')).name,'frp')
 assert.equal(noticeTarget(n('maintenance_failure','local_backup')).query.tab,'backup')
 assert.equal(noticeTarget(n('gateway_publication_failure')).query.diagnostics,'1')
 assert.equal(noticeTarget(n('unknown','','','not-a-route')).name,'logs')
})

test('credential notification opens push settings directly',()=>{assert.equal(noticeTarget(n('credential_health','notify')).query.section,'push')})
