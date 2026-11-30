import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { createRequire } from 'node:module'
import { mkdir } from 'node:fs/promises'
import { resolve } from 'node:path'
const require=createRequire(resolve(process.env.FONU_UI_TEST_ROOT,'package.json'))
const {chromium}=require('playwright')
const base='http://127.0.0.1:4176'
const server=spawn(process.execPath,['node_modules/vite/bin/vite.js','preview','--host','127.0.0.1','--port','4176','--strictPort'],{stdio:'inherit'})
let browser,page
try {
 for(let i=0;i<80;i++){try{if((await fetch(base)).ok)break}catch{}if(i===79)throw Error('Vite preview failed');await new Promise(r=>setTimeout(r,200))}
 await mkdir('ui-screenshots',{recursive:true})
 browser=await chromium.launch({headless:true})
 page=await browser.newPage({viewport:{width:1440,height:980}})
 const errors=[]
 page.on('pageerror',err=>errors.push(err.message))
 const saved={theme:'system',timezone:'Asia/Shanghai',ddns_check_interval_minutes:'5',log_retention_days:'30',analytics_retention_days:'30',notify_type:'telegram',notify_telegram_json:JSON.stringify({chat_id:'123',proxy_url:'',has_bot_token:true}),acme_email:'',zerossl_eab_kid:'********',zerossl_eab_hmac_key:'********'}
 const writes=[]
 let fail=false
 let geoData={ipv4:{ready:true,size:1000000,source:'official',format:'open',district:false},ipv6:{ready:true,size:2000000,source:'official',format:'open',district:false},updating:false}
 let geoProviderFailure=true
 let provider={mode:'builtin',has_token:false,timeout_seconds:30,update_hours:24,ipv4:0,ipv6:0,district_v4:false,district_v6:false,isp_v4:true,isp_v6:true}
 await page.route('**/*',async route=>{
  const url=new URL(route.request().url())
  if(url.origin!==base)return route.abort()
  if(!url.pathname.startsWith('/api/'))return route.continue()
  let data={}
  if(url.pathname==='/api/auth/status')data={initialized:true,authenticated:true,username:'admin'}
  else if(url.pathname==='/api/version')data={version:'2.0.0-beta.42'}
  else if(url.pathname==='/api/settings'){
   if(route.request().method()==='PUT'){
    const body=route.request().postDataJSON();writes.push(body)
    if(fail)return route.fulfill({status:400,json:{error:'模拟保存失败'}})
    Object.assign(saved,body)
   }
   data=saved
  }
  else if(url.pathname==='/api/settings/notify/history')data=Array.from({length:12},(_,i)=>({at:new Date(Date.UTC(2026,10,28,0,i)).toISOString(),event:i===1?'ddns_failure':'test',channel:i===1?'wecom_app':'telegram',state:i===1?'failed':'sent',detail:i===1?'通道未确认接收':'测试消息已获通道确认'}))
  else if(url.pathname==='/api/native-gateway/compatibility')data={rules:2,compatible:1,listeners:1,routes:1,low_ports:[],issues:[{rule_id:2,service:'Test service',code:'custom_rule',message:'历史手动规则需要转换'}],ready:false}
  else if(url.pathname==='/api/native-gateway/status')data={production_engine:'go',state:'disabled',mode:'off',coraza_version:'3.8.1',crs_version:'4.25.0',requests:0,matches:0,blocks:0,partial:0,dropped_events:0,body_limit:131072,live:{state:'running',listeners:1,revision:1,waf_engines:1,metrics:{waf_requests:10,waf_micros:25000,waf_overload:0}}}
  else if(url.pathname==='/api/native-gateway/self-test')data={normal_status:200,detect_status:200,block_status:403,rule_ids:[942100],detect_rule_ids:[942100],passed:true}
  else if(url.pathname==='/api/waf/profiles'){
   const profile={id:'default',name:'默认防护',disabled_files:[],paranoia:1,inbound_threshold:5,body_limit_kib:128,overflow:'reject',webdav:false,ban_hits:0,ban_window_seconds:120,ban_duration_seconds:3600}
   const payload=route.request().method()==='PUT'?route.request().postDataJSON():null
   if(payload){assert.equal(payload.revision,'test-revision');assert.equal(payload.config.profiles.length,2)}
   data={config:payload?.config||{default_id:'default',profiles:[profile]},revision:payload?'next-revision':'test-revision',can_rollback:!!payload,files:[{name:'REQUEST-901-INITIALIZATION.conf',group:901,size:100,locked:true,active:true},{name:'REQUEST-942-APPLICATION-ATTACK-SQLI.conf',group:942,size:200,locked:false,active:true}],crs_version:'4.25.0'}
  }
  else if(url.pathname==='/api/waf/bans')data=[]
  else if(url.pathname==='/api/waf/summary')data={from:'2026-11-30T00:00:00Z',to:'2026-12-01T00:00:00Z',detect:2,block:1,preview:0,categories:[{category:'other',count:3}],trend:[{from:'2026-11-30T00:00:00Z',detect:2,block:1}],dropped:0}
  else if(url.pathname==='/api/proxies')data=[{id:7,name:'Test service',domain:'example.test',listen_port:18080,enabled:true,security:{waf_mode:'inherit'}}]
  else if(url.pathname==='/api/waf/services/mode'){const body=route.request().postDataJSON();assert.deepEqual(body,{ids:[7],mode:'inherit'});data=[{id:7,name:'Test service',domain:'example.test',listen_port:18080,enabled:true,security:{waf_mode:'inherit'}}]}
  else if(url.pathname==='/api/logs/summary')data={sources:{waf:{count:0}},updated_at:''}
  else if(url.pathname==='/api/logs/history')data={rows:[],has_more:false}
  else if(url.pathname==='/api/settings/china-cidr')data={entry_count_v4:0,entry_count_v6:0}
  else if(url.pathname==='/api/settings/geo/database')data=geoData
  else if(url.pathname==='/api/settings/geo/provider/test')data={...provider,mode:'custom',ipv4:12,district_v4:true}
  else if(url.pathname==='/api/settings/geo/provider'){
   if(route.request().method()==='PUT'){
    const input=route.request().postDataJSON()
    if(geoProviderFailure)return route.fulfill({status:400,json:{error:'模拟数据校验失败'}})
    provider={...provider,mode:input.mode,url:input.mode==='custom'?input.url:'',ipv4:input.mode==='custom'?12:0,district_v4:input.mode==='custom'}
    geoData={...geoData,ipv4:{...geoData.ipv4,source:input.mode==='custom'?'remote':'official',district:input.mode==='custom'}}
   }
   data=provider
  }
  return route.fulfill({json:data})
 })
 await page.addInitScript(()=>{localStorage.setItem('fonu-theme','system');localStorage.setItem('fonu-nav-collapsed','true')})
 await page.goto(base+'/settings')
 const save=page.getByTestId('settings-save-bar').getByRole('button',{name:'保存设置',exact:true})
 // Wait for the specific PUT and durable clean state, not overlapping transient toasts.
 const saveBar=page.getByTestId('settings-save-bar')
 async function saveAndWait(expectedStatus=200){
  const count=writes.length
  const [response]=await Promise.all([
   page.waitForResponse(r=>new URL(r.url()).pathname==='/api/settings'&&r.request().method()==='PUT'),
   save.click(),
  ])
  assert.equal(response.status(),expectedStatus)
  assert.equal(writes.length,count+1)
  if(expectedStatus===200){
   await saveBar.getByText('当前配置已保存',{exact:true}).waitFor()
   await page.waitForFunction(()=>document.querySelector('[data-testid="settings-save-bar"] button:last-child')?.disabled===true)
  }else{
   await saveBar.getByText('当前分类有未保存修改',{exact:true}).waitFor()
   await page.waitForFunction(()=>document.querySelector('[data-testid="settings-save-bar"] button:last-child')?.disabled===false)
  }
 }

 await save.waitFor()
 await page.waitForFunction(()=>document.querySelector('[data-testid="settings-save-bar"] button:last-child')?.disabled)
 await page.screenshot({path:'ui-screenshots/settings-general-desktop.png',fullPage:true})
 await page.getByTestId('settings-tab-version').click()
 await page.getByText('当前版本',{exact:true}).first().waitFor()
 await page.getByRole('button',{name:'检查更新',exact:true}).waitFor()
 assert.equal(await page.getByTestId('settings-save-bar').count(),0)
 assert.equal(await page.getByTestId('settings-tab-security').count(),0)
 assert.equal(await page.getByTestId('settings-tab-advanced').count(),0)
 await page.goto(base+'/settings?tab=security')
 await page.getByText('可信代理',{exact:true}).waitFor()
 assert.match(page.url(),/\/security\?tab=access/)
 const regionEditor=page.getByTestId('region-policy-editor')
 await regionEditor.waitFor()
 await regionEditor.locator('.n-select').first().click()
 await page.locator('.n-base-select-option').filter({hasText:'仅允许指定地区'}).click()
 const provinceSelect=regionEditor.getByTestId('region-province')
 await provinceSelect.click()
 await provinceSelect.locator('input').fill('浙江')
 await page.locator('.n-base-select-option').filter({hasText:/^浙江$/}).click()
 const citySelect=regionEditor.getByTestId('region-city')
 await citySelect.click()
 await citySelect.locator('input').fill('杭州')
 await page.locator('.n-base-select-option').filter({hasText:/^杭州市$/}).click()
 assert.equal(await regionEditor.getByTestId('region-district').count(),1)
 await regionEditor.getByRole('button',{name:'添加地区',exact:true}).click()
 await regionEditor.getByText('浙江 · 杭州市',{exact:true}).waitFor()
 await Promise.all([page.waitForResponse(r=>new URL(r.url()).pathname==='/api/settings'&&r.request().method()==='PUT'&&r.status()===200),save.click()])
 assert.deepEqual(JSON.parse(writes.at(-1).global_region_policy_json),{mode:'allow',regions:[{province:'浙江',city:'杭州市'}]})
 await page.getByTestId('settings-save-bar').waitFor({state:'hidden'})
 await page.getByTestId('settings-tab-rules').click()
 await page.getByText('规则组管理',{exact:true}).waitFor()
 await page.getByRole('button',{name:'编辑规则组',exact:true}).first().click()
 await page.getByText('REQUEST-942-APPLICATION-ATTACK-SQLI.conf',{exact:false}).waitFor()
 assert.equal(await page.getByRole('button',{name:/^(查看|下载) REQUEST-/}).count(),0)
 const ruleSwitch=page.getByRole('switch',{name:'REQUEST-942-APPLICATION-ATTACK-SQLI.conf',exact:true})
 assert.equal(await ruleSwitch.getAttribute('aria-checked'),'true')
 await ruleSwitch.click()
 assert.equal(await ruleSwitch.getAttribute('aria-checked'),'false')
 await ruleSwitch.click()
 assert.equal(await ruleSwitch.getAttribute('aria-checked'),'true')
 const levelHelp=page.getByRole('button',{name:'防护等级说明',exact:true})
 await levelHelp.click()
 await page.getByText('PL4 · 极严格',{exact:true}).waitFor()
 const helpBounds=await page.locator('.field-help-content').boundingBox()
 assert.ok(helpBounds&&helpBounds.x>=0&&helpBounds.x+helpBounds.width<=page.viewportSize().width+1,JSON.stringify(helpBounds))
 await levelHelp.click()
 await page.getByPlaceholder('搜索规则名称、编号').fill('no-match')
 await page.getByText('没有匹配的规则文件',{exact:true}).waitFor()
 await page.getByPlaceholder('搜索规则名称、编号').fill('')
 await page.screenshot({path:'ui-screenshots/waf-rules-desktop.png',fullPage:true})
 await page.getByRole('button',{name:'返回列表（保留草稿）',exact:true}).click()
 await page.getByRole('button',{name:'添加规则组',exact:true}).click()
 await page.getByRole('dialog').getByRole('button',{name:'保存规则组',exact:true}).click()
 await Promise.all([page.waitForResponse(r=>new URL(r.url()).pathname==='/api/waf/profiles'&&r.request().method()==='PUT'&&r.status()===200),page.getByRole('button',{name:'确认应用',exact:true}).click()])
 await page.waitForFunction(()=>[...document.querySelectorAll('button')].some(b=>b.textContent?.trim()==='恢复上一版本'&&!b.disabled))
 await page.getByTestId('settings-tab-services').click()
 await page.getByText('全局默认策略',{exact:true}).waitFor()
 assert.equal(await page.getByTestId('waf-default-mode').count(),1)
 assert.equal(await page.locator('.waf-mode-grid').count(),0)
 await page.getByText('Test service',{exact:true}).waitFor()
 await page.getByPlaceholder('搜索服务、域名、端口').fill('no-match')
 await page.getByText('没有匹配的服务',{exact:true}).waitFor()
 await page.getByPlaceholder('搜索服务、域名、端口').fill('')
 const tag=page.locator('.service-mode .n-tag').first()
 assert.ok(await tag.evaluate(el=>el.getBoundingClientRect().width<el.parentElement.getBoundingClientRect().width-2), 'WAF mode tag must not stretch across its column')
 await page.screenshot({path:'ui-screenshots/waf-services-desktop.png',fullPage:true})
 await page.setViewportSize({width:560,height:760})
 assert.ok(await page.locator('.security-services').evaluate(el=>el.scrollWidth<=el.clientWidth+2))
 await page.screenshot({path:'ui-screenshots/waf-services-narrow.png',fullPage:true})
 await page.setViewportSize({width:1440,height:980})
 await page.getByRole('checkbox',{name:'选择 Test service'}).click()
 await page.locator('[aria-label="批量防护模式"]').click()
 await page.locator('.n-base-select-option').filter({hasText:'继承全局'}).click()
 await page.getByRole('button',{name:'批量应用',exact:true}).click()
 await Promise.all([page.waitForResponse(r=>new URL(r.url()).pathname==='/api/waf/services/mode'&&r.status()===200),page.getByRole('button',{name:'确认更新',exact:true}).click()])
 await page.waitForFunction(()=>[...document.querySelectorAll('button')].some(b=>b.textContent?.trim()==='批量应用'&&b.disabled))
 await page.getByRole('button',{name:'编辑 WAF',exact:true}).click()
 await page.getByRole('dialog',{name:'编辑 WAF 策略'}).getByText('防护规则组',{exact:true}).waitFor()
 await page.getByRole('dialog',{name:'编辑 WAF 策略'}).locator('summary').filter({hasText:'高级兼容与误拦截处理'}).click()
 await page.getByRole('dialog',{name:'编辑 WAF 策略'}).getByRole('button',{name:'添加例外',exact:true}).click()
 await page.getByRole('textbox',{name:'例外路径'}).fill('/api/example')
 await page.getByRole('textbox',{name:'例外规则 ID'}).fill('942100')
 await page.getByRole('dialog',{name:'编辑 WAF 策略'}).getByRole('button',{name:'取消',exact:true}).click()
 await page.getByRole('button',{name:'放弃更改',exact:true}).click()
 await page.getByRole('dialog',{name:'编辑 WAF 策略'}).waitFor({state:'hidden'})
 await page.getByTestId('settings-tab-overview').click()
 await page.getByText('3.8.1',{exact:true}).waitFor()
 await page.getByTestId('waf-trend-chart').locator('canvas').first().waitFor()
 await page.getByTestId('waf-category-chart').locator('canvas').first().waitFor()
 const overview=page.getByTestId('waf-overview')
 await overview.getByTestId('waf-metric-matches').getByText('3',{exact:true}).waitFor()
 await overview.getByTestId('waf-metric-coverage').getByText('0 / 1',{exact:true}).waitFor()
 await overview.getByTestId('waf-coverage').waitFor()
 await overview.getByTestId('waf-recent-events').getByText('最近 5 条 · 规则命中记录',{exact:true}).waitFor()
 assert.equal(await overview.getByRole('link',{name:'管理服务策略 →'}).count(),1)
 assert.ok(await overview.evaluate(el=>el.scrollWidth<=el.clientWidth+2),'overview must not overflow')
 await overview.getByText('网关运行中',{exact:true}).waitFor()
 await overview.getByText('2.50 ms',{exact:true}).waitFor()
 await page.screenshot({path:'ui-screenshots/waf-overview-desktop.png',fullPage:true})
 await page.setViewportSize({width:560,height:760})
 await overview.getByTestId('waf-metric-matches').waitFor()
 assert.ok(await overview.evaluate(el=>el.scrollWidth<=el.clientWidth+2),'narrow overview must not overflow')
 await page.screenshot({path:'ui-screenshots/waf-overview-narrow.png',fullPage:true})
 await page.setViewportSize({width:1440,height:980})
 assert.equal(await page.getByRole('button',{name:'运行自检',exact:true}).count(),0)
 await page.getByTestId('settings-tab-services').click()
 await page.getByText('Test service',{exact:true}).waitFor()
 await Promise.all([page.waitForRequest(r=>new URL(r.url()).pathname==='/api/logs/history'&&new URL(r.url()).searchParams.get('service_id')==='7'),page.locator('.security-services .service-row').filter({has:page.getByText('Test service',{exact:true})}).getByRole('button',{name:'安全事件',exact:true}).click()])
 await page.getByText('当前仅查看独立规则 #7 的事件。',{exact:false}).waitFor()
 assert.match(page.url(),/\/logs\?tab=waf&service_id=7/)
 await page.goto(base+'/security?tab=events')
 await page.getByTestId('waf-recent-events').waitFor()
 assert.equal(await page.getByPlaceholder('客户端 IP',{exact:true}).count(),0)
 await page.goto(base+'/settings?tab=account')
 await page.getByTestId('account-workspace').getByText('admin',{exact:true}).waitFor()
 await page.getByRole('button',{name:'修改用户名',exact:true}).click()
 await page.getByRole('textbox',{name:'新用户名',exact:true}).fill('new-admin')
 assert.equal(await page.getByRole('button',{name:'保存用户名',exact:true}).isDisabled(),true)
 await page.getByRole('button',{name:'取消',exact:true}).click()
 await page.getByPlaceholder('输入当前密码',{exact:true}).fill('old-password')
 await page.getByPlaceholder('输入新密码',{exact:true}).fill('new-password')
 await page.getByPlaceholder('再次输入新密码',{exact:true}).fill('different-password')
 await page.getByText('两次输入的新密码不一致',{exact:true}).waitFor()
 assert.equal(await page.getByRole('button',{name:'更新密码',exact:true}).isDisabled(),true)
 await page.getByPlaceholder('再次输入新密码',{exact:true}).fill('new-password')
 assert.equal(await page.getByRole('button',{name:'更新密码',exact:true}).isEnabled(),true)
 await page.getByRole('button',{name:'清空',exact:true}).click()
 await page.goto(base+'/settings')
 await page.getByTestId('settings-tab-general').click()
 const ddns=page.locator('.settings-field').filter({hasText:'DDNS 检查周期'}).locator('input')
 await ddns.fill('15');await ddns.blur()
 await page.getByTestId('settings-tab-acme').click()
 const email=page.getByPlaceholder('admin@example.com',{exact:true})
 await email.fill('invalid-email')
 await page.getByTestId('settings-tab-general').click()
 assert.equal(await ddns.inputValue(),'15')
 await saveAndWait()
 assert.deepEqual(writes.at(-1),{ddns_check_interval_minutes:'15'})
 await page.getByTestId('settings-tab-acme').click()
 assert.equal(await email.inputValue(),'invalid-email')
 const zero=page.locator('.provider-row').filter({hasText:'ZeroSSL'})
 await zero.getByRole('button',{name:'编辑',exact:true}).click()
 await page.getByText('关闭后保留本次输入', {exact:false}).waitFor()
 await page.screenshot({path:'ui-screenshots/settings-acme-editor.png',fullPage:true})
 await page.getByRole('button',{name:'完成编辑',exact:true}).click()
 await page.getByRole('button',{name:'取消修改',exact:true}).click()
 assert.equal(await email.inputValue(),'')
 await page.getByTestId('settings-tab-logs').click()
 assert.equal(await page.getByText('WAF 日志保留天数',{exact:true}).count(),0)
 await page.getByText('IP 数据',{exact:true}).waitFor()
 assert.equal(await page.getByText('中国 IP 段',{exact:true}).count(),0)
 await page.getByTestId('geo-provider').waitFor()
 const retention=page.locator('.settings-field').filter({hasText:'统计保留天数'}).locator('input')
 await retention.fill('45');await retention.blur();fail=true
 await saveAndWait(400)
 await page.getByText('模拟保存失败',{exact:true}).waitFor()
 assert.equal(await retention.inputValue(),'45')
 fail=false;await saveAndWait()
 assert.deepEqual(writes.at(-1),{analytics_retention_days:'45'})
 assert.equal(await page.getByRole('button',{name:'导入 XDB',exact:true}).count(),0)
 const providerPanel=page.getByTestId('geo-provider')
 await providerPanel.getByText('当前生效：内置 ip2region',{exact:true}).waitFor()
 await providerPanel.getByText('自定义 IP 数据服务',{exact:true}).click()
 const providerAddress=providerPanel.getByPlaceholder('http://192.168.1.100:8080/regions',{exact:true})
 await providerAddress.fill('http://192.168.1.100:8080/regions')
 assert.equal(await providerAddress.getAttribute('aria-label'),'IP 数据服务地址')
 await providerPanel.getByRole('button',{name:'测试连接',exact:true}).click()
 await providerPanel.getByText(/校验成功/).waitFor()
 await Promise.all([page.waitForResponse(r=>new URL(r.url()).pathname==='/api/settings/geo/provider'&&r.request().method()==='PUT'&&r.status()===400),providerPanel.getByRole('button',{name:'保存并应用数据源'}).click()])
 await providerPanel.getByText('模拟数据校验失败',{exact:true}).waitFor()
 await providerPanel.getByText('当前生效：内置 ip2region',{exact:true}).waitFor()
 geoProviderFailure=false
 await providerPanel.getByRole('button',{name:'保存并应用数据源'}).click()
 await page.locator('.geo-db-families').getByText('自定义服务 · 区县字段可用',{exact:true}).waitFor()
 await page.waitForFunction(()=>{const b=[...document.querySelectorAll('[data-testid=geo-provider] button')].find(b=>b.textContent?.trim()==='保存并应用数据源');return b&&!b.disabled})
 await providerPanel.getByText('内置 ip2region（默认）',{exact:true}).click()
 await providerPanel.getByRole('button',{name:'保存并应用数据源'}).click()
 await providerPanel.getByText('当前生效：内置 ip2region',{exact:true}).waitFor()
 await page.waitForFunction(()=>{const b=document.querySelector('[data-testid=settings-tab-backup]');return b&&!b.disabled})
 await page.getByTestId('settings-tab-backup').click()
 assert.equal(await page.getByTestId('settings-save-bar').count(),0)
 await page.getByTestId('settings-tab-notify').click()
 await page.getByText('原生网关发布失败',{exact:true}).waitFor()
 assert.equal(await page.getByText('Nginx 重载失败',{exact:true}).count(),0)
 const gatewayAlert=page.getByTestId('notify-event-on_gateway_publication_failure')
 assert.equal(await gatewayAlert.getAttribute('aria-checked'),'true')
 await gatewayAlert.click()
 await saveAndWait()
 assert.equal(writes.at(-1).notify_on_gateway_publication_failure,'0')
 assert.equal(Object.hasOwn(writes.at(-1),'notify_on_nginx_reload_failure'),false)
 assert.equal(await gatewayAlert.getAttribute('aria-checked'),'false')
 await gatewayAlert.click()
 await saveAndWait()
 assert.equal(writes.at(-1).notify_on_gateway_publication_failure,'1')
 assert.equal(await gatewayAlert.getAttribute('aria-checked'),'true')
 await page.getByText('已保留 12 条记录',{exact:true}).waitFor()
 assert.equal(await page.locator('.history-row').count(),10)
 await page.getByRole('group',{name:'筛选通知状态'}).getByRole('button',{name:'发送失败',exact:true}).click()
 await page.waitForFunction(()=>document.querySelectorAll('.history-row').length===1)
 assert.equal(await page.getByTestId('notify-history-pagination').count(),0)
 assert.match(await page.locator('.history-row').innerText(),/企业微信应用/)
 assert.match(await page.locator('.history-row').innerText(),/发送失败/)
 await page.getByRole('group',{name:'筛选通知状态'}).getByRole('button',{name:'全部状态',exact:true}).click()
 await page.waitForFunction(()=>document.querySelectorAll('.history-row').length===10)
 await page.getByTestId('notify-history-pagination').waitFor()
 await page.getByTestId('notify-history-pagination').locator('.n-pagination-item').filter({hasText:/^2$/}).click()
 await page.waitForFunction(()=>document.querySelectorAll('.history-row').length===2)
 await page.getByTestId('notify-history-pagination').locator('.n-pagination-item').filter({hasText:/^1$/}).click()
 await page.waitForFunction(()=>document.querySelectorAll('.history-row').length===10)
 await page.screenshot({path:'ui-screenshots/settings-notify-history.png',fullPage:true})
 assert.equal(await page.locator('.notify-channel-choice').count(),9)
 assert.equal(await page.getByTestId('notify-channel-telegram').getAttribute('aria-pressed'),'true')
 assert.equal(await page.getByPlaceholder('-1001234567890').inputValue(),'123')
 await page.getByTestId('notify-enabled').click()
 assert.equal(await page.getByTestId('notify-enabled').getAttribute('aria-checked'),'false')
 await saveAndWait()
 assert.equal(writes.at(-1).notify_type,'')
 assert.equal(JSON.parse(writes.at(-1).notify_webhook_json).preferred_type,'telegram')
 await page.getByTestId('notify-enabled').click()
 await page.getByTestId('notify-channel-wecom').click()
 await page.getByText('自建应用',{exact:true}).click()
 await page.getByPlaceholder('1000002').waitFor()
 await page.getByPlaceholder('应用标识').fill('corp-test')
 await page.getByPlaceholder('1000002').fill('1000002')
 await page.getByPlaceholder('zhangsan|lisi').fill('test-user')
 await page.getByPlaceholder('请输入应用密钥').fill('test-secret')
 await page.screenshot({path:'ui-screenshots/settings-wecom-app.png',fullPage:true})
 await page.getByRole('button',{name:'取消修改',exact:true}).click()
 assert.equal(await page.getByTestId('notify-channel-telegram').getAttribute('aria-pressed'),'true')
 for(const width of [1440,1100,900,520]){
  await page.setViewportSize({width,height:750})
  const nav=page.locator('.settings-navigation')
  const dims=await nav.evaluate(el=>({width:el.clientWidth,scrollWidth:el.scrollWidth,rows:[...el.querySelectorAll('button')].map(b=>b.getBoundingClientRect().top),pageWidth:document.documentElement.clientWidth,pageScroll:document.documentElement.scrollWidth}))
  assert.equal(dims.rows.length,7)
  assert.equal(await page.getByTestId('settings-tab-acme').locator('br').count(),0)
  assert.equal(await page.getByTestId('settings-tab-acme').locator('.settings-nav-label').evaluate(el=>getComputedStyle(el).whiteSpace),'nowrap')
  assert.ok(Math.max(...dims.rows)-Math.min(...dims.rows)<2,JSON.stringify(dims))
  assert.ok(dims.pageScroll<=dims.pageWidth+2,JSON.stringify(dims))
  if(width===520)assert.ok(dims.scrollWidth>dims.width,JSON.stringify(dims))
  await page.getByTestId('settings-tab-version').click()
  await page.getByRole('button',{name:'检查更新',exact:true}).waitFor()
  await page.getByTestId('settings-tab-general').click()
 }
 await page.getByTestId('settings-tab-general').click()
 await page.screenshot({path:'ui-screenshots/settings-narrow.png',fullPage:true})
 assert.deepEqual(errors,[])
} catch(error){if(page)await page.screenshot({path:'ui-screenshots/settings-failure.png',fullPage:true}).catch(()=>{});throw error}
finally{await browser?.close();server.kill()}
