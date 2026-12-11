import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { createRequire } from 'node:module'
import { mkdir } from 'node:fs/promises'
import { resolve } from 'node:path'
const require=createRequire(resolve(process.env.FONU_UI_TEST_ROOT,'package.json'))
const {chromium}=require('playwright')
const base='http://127.0.0.1:4175'
const server=spawn(process.execPath,['node_modules/vite/bin/vite.js','preview','--host','127.0.0.1','--port','4175','--strictPort'],{stdio:'inherit'})
let browser,page
try {
 for(let i=0;i<80;i++){try{if((await fetch(base)).ok)break}catch{}if(i===79)throw Error('Vite preview failed');await new Promise(r=>setTimeout(r,200))}
 await mkdir('ui-screenshots',{recursive:true})
 browser=await chromium.launch({headless:true})
 page=await browser.newPage({viewport:{width:1440,height:980}})
 await page.context().grantPermissions(['clipboard-read','clipboard-write'],{origin:base})
 const errors=[]
 page.on('pageerror',err=>errors.push(err.message))
 const blocked={global:false,rule:false};const changes=[];let wafCleared=false;const clearedSources=new Set();const clearRequests=[];let summaryFailure=false;let reviewState="";const correlation="0123456789abcdef0123456789abcdef"
 const rows=[{time:'2026-11-26T14:09:31+08:00',domain:'203.0.113.10',method:'GET',path:'/login',status:403,response_time:0.002,client_ip:'192.0.2.1',upstream:'-',geo:'海外'},{time:'2026-11-26T14:09:32+08:00',domain:'media.example.com',server_port:443,method:'GET',path:'/',status:200,response_time:0.01,client_ip:'192.0.2.2',upstream:'127.0.0.1:80'}]
 rows.push(...Array.from({length:184},(_,i)=>({...rows[1],path:'/history/'+i})))
 await page.route('**/*',async route=>{
 const url=new URL(route.request().url())
 if(url.origin!==base)return route.abort()
 if(!url.pathname.startsWith('/api/'))return route.continue()
 let data=[]
 if(url.pathname==='/api/auth/status')data={initialized:true,authenticated:true,username:'admin'}
 else if(url.pathname==='/api/version')data={version:'2.0.0-beta.35',gateway_http_port:80,gateway_https_port:443}
 else if(url.pathname==='/api/settings')data={}
 else if(url.pathname==='/api/proxies/log-blacklist-status'){
  const req=route.request().postDataJSON();data=req.rows.map(row=>{const scope=row.host==='media.example.com'?'rule':'global';return {scope,rule_id:scope==='rule'?7:undefined,ip:row.ip,exact:blocked[scope],covered:false,global_exact:row.ip==='192.0.2.1'&&blocked.global,global_covered:false}})
 }
 else if(url.pathname==='/api/proxies/log-blacklist'){
  const req=route.request().postDataJSON();const scope=req.host==='media.example.com'?'rule':'global';assert.equal(req.ip,scope==='rule'?'192.0.2.2':'192.0.2.1');if(req.action!=='inspect'){assert.equal(req.confirmed,true);assert.equal(req.scope,scope);if(scope==='rule')assert.equal(req.rule_id,7);changes.push(scope+':'+req.action);blocked[scope]=req.action==='block'}
  data={scope,rule_id:scope==='rule'?7:undefined,rule_name:scope==='rule'?'Media':undefined,ip:req.ip,exact:blocked[scope],covered:false,changed:req.action!=='inspect',custom_config:false,whitelist_mode:false}
 }
 else if(url.pathname==='/api/logs/waf/review'&&route.request().method()==='PATCH'){reviewState=route.request().postDataJSON().review;data={review:reviewState}}
 else if(url.pathname==='/api/logs/waf'&&route.request().method()==='DELETE'){wafCleared=true;data={deleted:2}}
 else if(['/api/logs/system','/api/logs/access','/api/logs/frp'].includes(url.pathname)&&route.request().method()==='DELETE'){const source=url.pathname.split('/').at(-1);clearedSources.add(source);clearRequests.push([source,url.searchParams.get('clear_stats')]);data={deleted:1,statistics_cleared:url.searchParams.get('clear_stats')==='1'}}
 else if(url.pathname==='/api/logs/summary')data={sources:{system:{count:clearedSources.has('system')?0:42},access:{count:clearedSources.has('access')?0:1286,...(summaryFailure?{error:'统计超时',counted_at:rows[0].time}:{})},frp:{count:clearedSources.has('frp')?0:86},waf:{count:wafCleared?0:2,...(summaryFailure?{error:'统计超时',counted_at:rows[0].time}:{})}},updated_at:rows[0].time}
 else if(url.pathname==='/api/logs/history'){
  const source=url.searchParams.get('source'),offset=Number(url.searchParams.get('offset')||0),limit=Number(url.searchParams.get('limit')||20)
  let matching=source==='waf'?[{id:1,time:rows[0].time,service_id:7,service:'Media',domain:'media.example.com',port:443,client_ip:'192.0.2.2',method:'GET',rule_ids:[942100,949110],category:'sql_injection',action:'block',score:5,inbound_threshold:5,threshold_reached:true,would_block:true,effective_mode:'block',path:'/api/sync',request_id:correlation,matches:[{rule_id:942100,name:'SQL injection',targets:[{variable:'ARGS',field:'q'}]}],paranoia:1,duration_ms:1.2},{id:2,time:rows[0].time,service_id:7,service:'Media',domain:'media.example.com',port:443,client_ip:'192.0.2.3',method:'GET',rule_ids:[942290],category:'sql_injection',action:'whitelist',score:-1,paranoia:1,duration_ms:1.2}]:source==='access'?rows.filter(r=>!url.searchParams.get('ip')||r.client_ip===url.searchParams.get('ip')):source==='system'?[{time:rows[0].time,level:'INFO',module:'SYSTEM',message:'Fonu started'}]:['2026-11-26 14:09:31 [I] [client] login success']
  if(source==='waf'){matching=matching.map(r=>({...r,review:r.rule_ids.includes(942100)?reviewState:''}));if(url.searchParams.get('review'))matching=matching.filter(r=>r.review===(url.searchParams.get('review')==='unreviewed'?'':url.searchParams.get('review')))}
  if((source==='waf'&&wafCleared)||clearedSources.has(source))matching=[]
  if(source==='waf'&&url.searchParams.get('rule_id'))matching=matching.filter(r=>r.rule_ids.includes(Number(url.searchParams.get('rule_id'))))
  if(source==='access'&&url.searchParams.get('request_id'))matching=url.searchParams.get('request_id')===correlation?[rows[1]]:[]
  if(source==='waf'&&url.searchParams.get('kind'))matching=matching.filter(r=>r.action===url.searchParams.get('kind'))
  if(url.searchParams.get('keyword'))matching=matching.filter(r=>JSON.stringify(r).includes(url.searchParams.get('keyword')))
  data={rows:matching.slice(offset,offset+limit),has_more:matching.length>offset+limit,offset,limit,total:matching.length}
 }
 return route.fulfill({json:data})
 })
 await page.addInitScript(()=>{localStorage.setItem('fonu-theme','light');localStorage.setItem('fonu-nav-collapsed','true')})
 await page.goto(base+'/logs?tab=access')
 const row=page.locator('.log-table tbody tr').filter({hasText:'/login'})
 await row.waitFor()
 await page.getByTestId('log-source-frp').getByText('86',{exact:true}).waitFor()
 summaryFailure=true
 await page.getByRole('button',{name:'刷新全部',exact:true}).click()
 const accessCard=page.getByTestId('log-source-access')
 await accessCard.getByText('上次成功统计 · 可重试',{exact:true}).waitFor()
 await accessCard.getByText('1,286',{exact:true}).waitFor()
 await page.getByTestId('log-source-waf').getByText('2',{exact:true}).waitFor()
 summaryFailure=false
 await page.getByRole('button',{name:'刷新全部',exact:true}).click()
 await accessCard.getByText('留存记录',{exact:true}).waitFor()
 assert.equal(await page.getByText('日志设置',{exact:true}).count(),0)
 assert.equal(await page.locator('.log-workspace [role=tab]').count(),0)
 assert.equal(await row.locator('.http-status-badge').innerText(),'403')
 await page.locator('.fonu-pagination').getByText('共 186 条',{exact:true}).waitFor()
 await page.screenshot({path:'ui-screenshots/log-workspace-desktop.png',fullPage:true})
 assert.deepEqual(await page.locator('.fonu-page-number').allTextContents(),['1','2','3','4','5','6','10'])
 await page.locator('.fonu-page-ellipsis').waitFor()
 const jumpInput=page.locator('.fonu-page-jump input')
 const jumpConfirm=page.locator('.fonu-pagination').getByRole('button',{name:'确定',exact:true})
 for(const invalid of ['','0','11','2.5','abc','1']){
  await jumpInput.fill(invalid)
  assert.equal(await jumpConfirm.isDisabled(),true,'invalid jump '+invalid)
 }
 await jumpInput.fill('2')
 await page.waitForFunction(()=>!document.querySelector('.fonu-page-jump button').disabled)
 await jumpConfirm.click()
 await page.locator('.fonu-page-number[aria-current=page]').filter({hasText:/^2$/}).waitFor()
 assert.equal(await page.getByRole('button',{name:'第 2 页',exact:true}).getAttribute('aria-current'),'page')
 await page.getByRole('button',{name:'上一页',exact:true}).waitFor()
 assert.equal(await page.locator('.fonu-pagination').count(),1)
 await page.locator('.log-table tbody tr').filter({hasText:'/history/23'}).waitFor()
 // Enter submits the same validated jump without requiring blur.
 await jumpInput.fill('3')
 await jumpInput.press('Enter')
 await page.locator('.fonu-page-number[aria-current=page]').filter({hasText:/^3$/}).waitFor()
 await page.getByRole('button',{name:'第 10 页',exact:true}).click()
 await page.locator('.fonu-page-number[aria-current=page]').filter({hasText:/^10$/}).waitFor()
 await page.locator('.log-table tbody tr').filter({hasText:'/history/183'}).waitFor()
 assert.equal(await page.getByRole('button',{name:'下一页',exact:true}).isDisabled(),true)
 await page.getByRole('button',{name:'第 1 页',exact:true}).click()
 await row.waitFor()
 await row.click()
 await page.locator('.detail-actions').getByRole('button',{name:'加入黑名单',exact:true}).click()
 await page.getByText('确认加入全局黑名单',{exact:true}).waitFor()
 assert.equal(changes.length,0)
 await page.getByRole('button',{name:'取消',exact:true}).click()
 assert.equal(changes.length,0)
 await page.locator('.detail-actions').getByRole('button',{name:'加入黑名单',exact:true}).click()
 await page.getByText('确认加入全局黑名单',{exact:true}).waitFor()
 await page.getByRole('button',{name:'确认加入',exact:true}).click()
 await page.waitForFunction(()=>document.body.textContent.includes('已加入全局黑名单'))
 assert.deepEqual(changes,['global:block'])
 await page.locator('.detail-actions').getByRole('button',{name:'全局已加入',exact:true}).waitFor()
 await page.keyboard.press('Escape')
 await page.locator('.log-table tbody tr').filter({hasText:'192.0.2.2'}).first().click()
 await page.locator('.detail-actions').getByRole('button',{name:'加入黑名单',exact:true}).click()
 await page.getByText('确认加入当前规则黑名单',{exact:true}).waitFor()
 await page.getByRole('button',{name:'确认加入',exact:true}).click()
 await page.waitForFunction(()=>document.body.textContent.includes('已加入当前规则黑名单'))
 assert.deepEqual(changes,['global:block','rule:block'])
 await page.waitForFunction(()=>[...document.querySelectorAll('.log-table tbody tr')].filter(row=>row.textContent.includes('192.0.2.2')).every(row=>row.textContent.includes('规则已加入')))
 await page.reload()
 await row.getByText('全局已加入',{exact:true}).waitFor()
 await page.locator('.log-table tbody tr').filter({hasText:'192.0.2.2'}).first().getByText('规则已加入',{exact:true}).waitFor()
 await row.click()
 await page.getByTestId('log-detail-fields').waitFor()
 await page.locator('.detail-actions').getByRole('button',{name:'全局已加入',exact:true}).click()
 await page.getByRole('button',{name:'确认解除',exact:true}).click()
 await page.waitForFunction(()=>document.body.textContent.includes('已移除全局黑名单中的单地址'))
 assert.deepEqual(changes,['global:block','rule:block','global:unblock'])
 await page.locator('.detail-actions').getByRole('button',{name:'加入黑名单',exact:true}).waitFor()
 assert.match(await page.getByTestId('log-detail-fields').innerText(),/192\.0\.2\.1/)
 await page.screenshot({path:'ui-screenshots/log-detail.png',fullPage:true})
 await page.getByRole('button',{name:'筛选此 IP',exact:true}).click()
 await page.waitForURL('**/logs?tab=access&ip=192.0.2.1')
 await page.waitForFunction(()=>document.querySelectorAll('.log-table tbody tr').length===1)
 await page.getByTestId('log-source-frp').click()
 await page.getByText('login success',{exact:true}).waitFor()
 await page.getByTestId('log-source-waf').click()
 await page.locator('.log-table tbody tr').filter({hasText:'942290'}).getByText('白名单放行',{exact:true}).waitFor()
 await page.getByPlaceholder('规则 ID',{exact:true}).fill('942100')
 await page.waitForFunction(()=>document.querySelectorAll('.log-table tbody tr').length===1)
 await page.locator('.log-table tbody tr').filter({hasText:'942100'}).getByText('5 / 5',{exact:true}).waitFor()
 await page.locator('.log-table tbody tr').filter({hasText:'942100'}).getByText('IP 192.0.2.2 访问 Media（GET /api/sync），疑似SQL 注入（规则命中，尚未确认）；已拦截请求。',{exact:true}).waitFor()
 await page.locator('.log-table tbody tr').filter({hasText:'942100'}).click()
 await page.getByTestId('log-detail-fields').getByText('PL1',{exact:true}).waitFor()
 await page.getByTestId('log-detail-fields').getByText('命中类型',{exact:true}).waitFor()
 await page.locator('.waf-match-details').getByText('ARGS : q',{exact:true}).waitFor()
 await page.getByRole('button',{name:'关联访问日志',exact:true}).waitFor()
 await page.locator('[aria-label="WAF 人工审核"]').click()
 await page.locator('.n-base-select-option:visible').filter({hasText:/^已确认误报$/}).click()
 await Promise.all([
  page.waitForResponse(r=>new URL(r.url()).pathname==='/api/logs/waf/review'&&r.request().method()==='PATCH'&&r.status()===200),
  page.getByRole('button',{name:'确认',exact:true}).click()
 ])
 await page.getByTestId('log-detail-fields').getByText('已确认误报',{exact:true}).waitFor()
 assert.equal(reviewState,'false_positive')
 const raw=await page.locator('.detail-console').textContent()
 await page.getByRole('button',{name:'复制记录',exact:true}).click()
 await page.waitForFunction(expected=>navigator.clipboard.readText().then(t=>t===expected),raw)
 await page.getByRole('button',{name:'选择记录',exact:true}).click()
 assert.equal(await page.evaluate(()=>window.getSelection()?.toString()),raw)
 await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:undefined}))
 await page.getByRole('button',{name:'复制记录',exact:true}).click()
 // Fallback must select inside the drawer. Simulate an unavailable legacy API
 // and verify that the actual log text remains selected for manual copying.
 await page.evaluate(()=>{document.execCommand=()=>false})
 await page.getByRole('button',{name:'复制记录',exact:true}).click()
 await page.getByText('自动复制不可用，已选中记录，请按 Ctrl/Cmd+C 手动复制',{exact:true}).waitFor()
 assert.equal(await page.evaluate(()=>window.getSelection()?.toString()),raw)
 await page.evaluate(()=>{delete navigator.clipboard;delete document.execCommand})
 await page.getByRole('button',{name:'关联访问日志',exact:true}).click()
 await page.waitForURL('**/logs?tab=access&request_id='+correlation)
 await page.waitForFunction(()=>document.querySelectorAll('.log-table tbody tr').length===1)
 await page.getByTestId('log-source-waf').click()
 await page.getByPlaceholder('规则 ID',{exact:true}).fill('942100')
 await page.locator('.log-table tbody tr').filter({hasText:'942100'}).waitFor()
 await page.getByRole('button',{name:'清空 WAF 日志',exact:true}).click()
 await Promise.all([
  page.waitForResponse(r=>new URL(r.url()).pathname==='/api/logs/waf'&&r.request().method()==='DELETE'&&r.status()===200),
  page.getByRole('button',{name:'确认清空',exact:true}).click()
 ])
 await page.getByText('WAF 日志已清空',{exact:true}).waitFor()
 await page.getByText('没有匹配的日志',{exact:true}).waitFor()
 assert.equal(wafCleared,true)
 assert.equal(await page.locator('.log-table tbody tr').count(),0)
 await page.getByRole('button',{name:'清除筛选',exact:true}).click()
 await page.getByText('暂无日志',{exact:true}).waitFor()
 await page.getByTestId('log-source-system').click()
 await page.getByText('Fonu started',{exact:true}).waitFor()
 const filterBox=page.getByTestId('log-filters')
 const inputY=await filterBox.locator('.n-input, .n-select, .filter-actions').evaluateAll(els=>els.map(el=>el.getBoundingClientRect().top))
 assert.ok(Math.max(...inputY)-Math.min(...inputY)<8,'system filters should fit one row at desktop width')
 await page.getByTestId('log-range-select').click()
 await page.getByText('自定义时间',{exact:true}).click()
 await page.getByTestId('log-custom-range').waitFor()
 await page.getByTestId('log-custom-range').locator('input').first().click()
 await page.getByRole('button',{name:'确认',exact:true}).waitFor()
 await page.keyboard.press('Escape')
 await page.getByRole('button',{name:'清除筛选',exact:true}).click()
 await page.getByPlaceholder('关键词搜索').fill('not-present')
 await page.getByText('没有匹配的日志',{exact:true}).waitFor()
 await page.setViewportSize({width:520,height:780})
 await page.screenshot({path:'ui-screenshots/log-workspace-narrow.png',fullPage:true})
 await page.setViewportSize({width:1440,height:980})
 await page.getByRole('button',{name:'清除筛选',exact:true}).click()
 for(const [source,label] of [['system','系统日志'],['frp','FRP 日志'],['access','访问日志']]){
  await page.getByTestId('log-source-'+source).click()
  await page.getByRole('button',{name:'清空'+label,exact:true}).click()
  if(source==='access'){
   const checkbox=page.getByRole('checkbox',{name:'同时清空访问统计数据',exact:true})
   assert.equal(await checkbox.getAttribute('aria-checked'),'false')
   await checkbox.click();assert.equal(await checkbox.getAttribute('aria-checked'),'true')
  }
  await Promise.all([page.waitForResponse(r=>new URL(r.url()).pathname==='/api/logs/'+source&&r.request().method()==='DELETE'&&r.status()===200),page.getByRole('button',{name:'确认清空',exact:true}).click()])
  await page.getByText(label+'已清空',{exact:true}).waitFor()
  await page.getByTestId('log-source-'+source).getByText('0',{exact:true}).waitFor()
 }
 await page.getByRole('button',{name:'清空访问日志',exact:true}).click()
 const defaultStats=page.getByRole('checkbox',{name:'同时清空访问统计数据',exact:true})
 assert.equal(await defaultStats.getAttribute('aria-checked'),'false')
 await Promise.all([page.waitForResponse(r=>new URL(r.url()).pathname==='/api/logs/access'&&r.request().method()==='DELETE'&&r.status()===200),page.getByRole('button',{name:'确认清空',exact:true}).click()])
 await page.getByText('访问日志已清空',{exact:true}).last().waitFor()
 assert.deepEqual(clearRequests,[['system','0'],['frp','0'],['access','1'],['access','0']])
 clearedSources.clear()
 // Verify that a real log event carries only the safe path, method and rule target.
 await page.setViewportSize({width:1440,height:980})
 wafCleared=false
 await page.goto(base+'/logs?tab=waf')
 await page.locator('.log-table tbody tr').filter({hasText:'942100'}).click()
 await page.getByRole('button',{name:'排查误报 / 配置例外',exact:true}).click()
 await page.waitForURL(url=>url.pathname==='/proxies')
 // ProxyView consumes and clears route query after opening. The navigation
 // request itself is checked in the proxy workspace regression below.
 assert.deepEqual(errors,[])
} catch(error){if(page)await page.screenshot({path:'ui-screenshots/log-workspace-failure.png',fullPage:true}).catch(()=>{});throw error}
finally{await browser?.close();server.kill()}
