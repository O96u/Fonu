import assert from 'node:assert/strict'
import test from 'node:test'
import {readFile} from 'node:fs/promises'
import ts from 'typescript'
const source=await readFile(new URL('../src/utils/proxyServices.ts',import.meta.url),'utf8')
const {outputText}=ts.transpileModule(source,{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022}})
const {buildServiceBlocks,sumServiceTraffic,moveServiceRules,serviceIconIndex}=await import('data:text/javascript;base64,'+Buffer.from(outputText).toString('base64'))
const a={id:1,name:'飞牛影视',upstream:'http://127.0.0.1:8005',enabled:true,security:{china_only:true}}
const b={...a,id:2,enabled:false,security:{}}
const c={...a,id:3,upstream:'http://127.0.0.1:8080'}
const d={...a,id:4,name:''}
const e={...a,id:5}
const state={groups:[{id:1,name:'影视'}],members:[{rule_id:5,group_id:1}]}
test('visual grouping retains independent rule IDs, policies and states',()=>{
 const blocks=buildServiceBlocks([a,b,c,d,e],state)
 assert.equal(blocks.length,4)
 assert.deepEqual(blocks[0].rules,[a,b])
 assert.equal(blocks[0].rules[1].enabled,false)
 assert.deepEqual(blocks[0].rules[1].security,{})
 assert.equal(blocks[3].groupId,1)
})
test('traffic aggregation counts each independent rule once',()=>{
 const traffic={1:{connections:3,upload_rate:1,download_rate:2,upload_total:4,download_total:8},2:{connections:2,upload_rate:2,download_rate:3,upload_total:6,download_total:9}}
 assert.deepEqual(sumServiceTraffic([a,b],traffic),{connections:5,upload_rate:3,download_rate:5,upload_total:10,download_total:17})
})
test('moving service blocks preserves all IDs and relative internal order',()=>{
 const input=[a,b,c,d,e]
 assert.deepEqual(moveServiceRules(input,[1,2],[3]).map(r=>r.id),[3,1,2,4,5])
 assert.deepEqual(moveServiceRules(input,[3],[1,2]).map(r=>r.id),[3,1,2,4,5])
 assert.equal(moveServiceRules(input,[1,2],[2]),input)
})

test('analytics icons use the same first grouped rule and retain disabled services',()=>{
 const nas={id:10,name:'飞牛Nas',upstream:'http://192.0.2.10:5666',enabled:false,updated_at:'2026-12-09'}
 assert.equal(serviceIconIndex([nas,a,b]).get('飞牛Nas'),nas)
 assert.equal(serviceIconIndex([nas,a,b]).get('飞牛影视'),a)
 assert.equal(serviceIconIndex([a,c]).has('飞牛影视'),false)
 assert.equal(serviceIconIndex([{id:12,enabled:true},a]).get('飞牛影视'),a)
})
const wafSource=await readFile(new URL('../src/utils/wafDisplay.ts',import.meta.url),'utf8')
const {outputText:wafJS}=ts.transpileModule(wafSource,{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022}})
const {wafEventSummary,wafEventEvidence,wafEventFinding,wafReviewGuidance}=await import('data:text/javascript;base64,'+Buffer.from(wafJS).toString('base64'))
test('WAF summaries distinguish suspected matches from actual actions and reviews',()=>{
 const event={service:'飞牛影视',client_ip:'192.0.2.5',method:'GET',path:'/api',category:'sql_injection',action:'detect',rule_ids:[942100,949110],score:5,inbound_threshold:5,would_block:true}
 const summary=wafEventSummary(event)
 assert.match(summary,/IP 192\.0\.2\.5 访问 飞牛影视（GET \/api）/)
 assert.match(summary,/疑似SQL 注入/)
 assert.match(summary,/仅检测，未由 WAF 拦截/)
 assert.match(wafEventEvidence(event),/规则 942100 · 拦截评分 5 \/ 5 · 达到预计拦截条件/)
 assert.doesNotMatch(wafEventEvidence(event),/949110/)
 assert.match(wafEventSummary({...event,action:'whitelist'}),/白名单放行/)
 assert.match(wafEventSummary({...event,action:'block'}),/已拦截请求/)
 assert.match(wafEventSummary({...event,review:'false_positive'}),/已人工确认误报/)
 assert.match(wafEventSummary({...event,review:'confirmed_attack'}),/已人工确认攻击/)
 assert.doesNotMatch(wafEventEvidence({...event,score:-1}),/拦截评分/)
})

test('930130 and method-policy findings provide accurate compatibility guidance',()=>{
 const event={service:'飞牛影视',client_ip:'192.0.2.5',method:'GET',path:'/[已隐藏]/api/v1/[已隐藏]/config',category:'lfi',action:'detect',rule_ids:[930130,949110],score:5}
 assert.equal(wafEventFinding(event),'受限制文件访问')
 assert.match(wafEventSummary(event),/疑似受限制文件访问/)
 assert.match(wafReviewGuidance(event),/REQUEST_FILENAME/)
 const method={...event,rule_ids:[911100,949110],category:'method_policy'}
 assert.equal(wafEventFinding(method),'请求方法不符合防护策略')
 assert.match(wafReviewGuidance(method),/独立规则组/)
 assert.equal(wafEventFinding({...event,rule_ids:[930130,942100]}),'本地文件包含')
})
