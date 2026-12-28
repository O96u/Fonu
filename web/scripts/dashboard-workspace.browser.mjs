import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { createRequire } from 'node:module'
import { mkdir } from 'node:fs/promises'
import { resolve } from 'node:path'
const require=createRequire(resolve(process.env.FONU_UI_TEST_ROOT,'package.json'))
const { chromium }=require('playwright')
const base='http://127.0.0.1:4177'
const server=spawn(process.execPath,['node_modules/vite/bin/vite.js','preview','--host','127.0.0.1','--port','4177','--strictPort'],{stdio:'inherit'})
let browser,page
try {
 for(let i=0;i<80;i++){try{if((await fetch(base)).ok)break}catch{}if(i===79)throw Error('Vite preview failed');await new Promise(r=>setTimeout(r,200))}
 await mkdir('ui-screenshots',{recursive:true})
 browser=await chromium.launch({headless:true})
 page=await browser.newPage({viewport:{width:1720,height:980}})
 const errors=[]
 const mapRequests={world:0,china:0}
 let failWorldOnce=true
 let releaseIP
 const firstIPGate=new Promise(resolve=>{releaseIP=resolve})
 let initialIPPending=false
 page.on('pageerror',e=>errors.push(e.message))
 const now=new Date().toISOString()
 const change={current:1,previous:0,delta:1,change_rate:100,share:0}
 const anomaly={slow_threshold_ms:1000,total_requests:1200,status_5xx:change,status_4xx:change,avg_request_ms:change,slow_rate:change,trend:Array.from({length:7},(_,i)=>({label:'12-'+(i+1),status_4xx:i+1,status_5xx:0,avg_request_ms:100+i*10})),top_urls:Array.from({length:5},(_,i)=>({path:'/images/demo-'+i+'.webp',requests:100,errors_5xx:0,avg_request_ms:1500,slow:10,errors_5xx_delta:0,avg_request_delta_ms:100}))}
 const analytics={anomaly,updated_at:now,timezone:'Asia/Shanghai',range:'1h',retention_days:30,range_days:1,backfill_active:false,realtime:{},kpi:{total_requests:1200,unique_ips:520,risk_requests:15,yesterday_total:1000,yesterday_unique_ips:400,yesterday_risk:20,bytes_total:1000},series:{labels:['00:00','02:00','04:00'],requests:[30,120,60],unique_ips:[10,55,30],bytes:[0,0,0],granularity:'minute',current_bucket:2},by_province:[{province:'四川省',requests:1200,intercept:15}],by_country:[{country:'中国',requests:1200,intercept:0}],region_visitors:[],top_ips:[],clients:[],status_codes:[],funnel:{safe:1185,blocked_total:15,blocked_403:15,rate_limited_429:0,auth_failed_401:0,scan_suspected:5,yesterday_scan:10},recent_events:[{at:now,service:'demo-service',domain:'demo.example.com',client_ip:'192.0.2.10',geo:'中国',path:'/',status:200,kind:'normal'}],by_service:[{service:'demo-service',requests:1200,bytes:1000,unique_ips:520}]}
 await page.route('**/*',async route=>{
  const url=new URL(route.request().url())
  if(url.origin!==base)return route.abort()
  const geoAsset=url.pathname.match(/\/assets\/(world|china)-[^/]+\.json$/)
  if(geoAsset){
   mapRequests[geoAsset[1]]++
   if(geoAsset[1]==='world'&&failWorldOnce){failWorldOnce=false;return route.fulfill({status:503,body:'temporary map failure'})}
   return route.continue()
  }
  if(!url.pathname.startsWith('/api/'))return route.continue()
  let data={}
  switch(url.pathname){
   case '/api/auth/status':data={initialized:true,authenticated:true,username:'admin'};break
   case '/api/version':data={version:'2.0.0'};break
   case '/api/settings':data={theme:'light',timezone:'Asia/Shanghai',waf_default_mode:'detect'};break
   case '/api/waf/summary':data={from:now,to:now,detect:1,block:0,whitelist:0,trend:[],categories:[]};break
   case '/api/waf/bans':data=[];break
   case '/api/status':assert.equal(url.searchParams.get('local'),'1');data={public_ipv4:'',public_ipv6:'',public_ip_source:'none',ddns_status:'ok',ddns_count:0,certificate_status:'ok',certificate_count:1,certificate_days:15,proxy_count:2,gateway_status:'running',requests_hourly:[],request_today:1200,error_today:0,avg_response_ms:20,started_at:now,uptime_seconds:1000};break
   case '/api/public-ip':initialIPPending=true;await firstIPGate;initialIPPending=false;data={public_ipv4:'192.0.2.1',public_ipv6:'2001:db8::1',checked_at:now};break
   case '/api/analytics/overview':data={...analytics,range:url.searchParams.get('range')||'1h',series:{...analytics.series,granularity:url.searchParams.get('range')==='24h'?'hour':url.searchParams.get('range')==='7d'?'rolling_day':'minute'}};break
   case '/api/analytics/detail':assert.equal(url.searchParams.get('at'),now);data={from:now,to:now,total:1,rows:[{at:now,client_ip:'192.0.2.10',geo:'中国',service:'demo-service',path:'/',status:403,kind:'blocked',requests:2}]};break
   case '/api/runtime':data={uptime_seconds:1000,rss_bytes:40000000,heap_bytes:4000000,goroutines:25,versions:{fonu:'2.0.0',go:'go1.27.5',nginx:'1.30.8',frpc:'0.72.0'},processes:{},nginx_errors:[]};break
   case '/api/certificates':data=[{id:1,domain:'demo.example.com',days_left:15,status:'ok'}];break
   case '/api/proxies':data=[{id:1,enabled:true,name:'demo-service',domain:'demo.example.com',upstream:'http://192.0.2.20:8080',listen_port:8080,listen_ipv4:true,listen_ipv6:false,hosts:[{id:1,hostname:'demo.example.com'}],https_enabled:false,http_redirect:false,sort_order:0,created_at:now,updated_at:now,security:{waf_mode:'inherit'}},{id:2,enabled:true,security:{waf_mode:'inherit'}}];break
   case '/api/ddns':case '/api/dnshe/accounts':data=[];break
   case '/api/ddns/network':data={config:{ipv4_sources:['https://example.test/v4'],ipv6_sources:['https://example.test/v6'],public_dns:'system'},defaults:{ipv4_sources:['https://example.test/v4'],ipv6_sources:['https://example.test/v6'],public_dns:'system'}};break
   case '/api/ddns/network/test':data={public_ipv4:'8.8.4.4',public_ipv6:'',ipv6_error:'探测超时',elapsed_ms:1200};break
  }
  return route.fulfill({json:data})
 })
 await page.addInitScript(()=>{localStorage.setItem('fonu-theme','light')})
 await page.goto(base+'/dashboard')
 await page.getByRole('link',{name:'GitHub 项目',exact:true}).waitFor()
 // Leave the external lookup unresolved; local status and navigation must work.
 await page.locator('.stats-row .stat-card').filter({hasText:'证书'}).getByText('1 个',{exact:true}).waitFor()
 assert.equal(initialIPPending,true)
 await page.getByText('正在探测',{exact:false}).first().waitFor()
 releaseIP()
 await page.locator('.stats-row .stat-card').filter({hasText:'公网 IP'}).getByText('192.0.2.1',{exact:true}).waitFor()
 assert.equal(await page.locator('.sider-footer a[href*="github.com"]').count(),0)
 assert.equal(await page.locator('.sider-footer').getByText('运行中',{exact:true}).count(),0)
 assert.equal(await page.locator('.sider-footer__version-chip').count(),1)
 await page.getByTestId('dashboard-recent').getByText('demo-service',{exact:true}).waitFor()
 // A valid service must render even when another enabled proxy has missing metadata.
 const serviceRank=page.getByTestId('dashboard-service-rank')
 await serviceRank.getByText('demo-service',{exact:true}).waitFor()
 assert.equal(await serviceRank.locator('.service-rank').count(),1)
 assert.deepEqual(errors,[])
 assert.equal(await page.locator('.rank-placeholder').count(),0)
 assert.equal(await page.locator('.stats-row .stat-card').count(),3)
 const ranges=page.getByRole('tablist',{name:'时间范围'})
 assert.deepEqual(await ranges.locator('button').allTextContents(),['1 小时','24 小时','7 天'])
 await page.locator('.workspace-side').getByText('运行状态',{exact:true}).waitFor()
 for(const label of ['24 小时','7 天','1 小时']){await ranges.getByRole('button',{name:label,exact:true}).click();await page.getByText('当前展示：'+label,{exact:true}).waitFor()}
 for(const [label,metric] of [['请求','requests'],['独立 IP','ips'],['拦截','blocked'],['疑似扫描','scan']]){const [response]=await Promise.all([page.waitForResponse(r=>new URL(r.url()).pathname==='/api/analytics/detail'),page.getByRole('button',{name:label+'明细',exact:true}).click()]);assert.equal(new URL(response.url()).searchParams.get('metric'),metric);assert.equal(new URL(response.url()).searchParams.get('range'),'1h');await page.locator('.detail-scroll').getByText('192.0.2.10',{exact:false}).waitFor();assert.equal(await page.locator('.fonu-pagination').count(),0);assert.match(await page.getByRole('link',{name:'查看访问日志 →'}).getAttribute('href'),/tab=access/);await page.keyboard.press('Escape');await page.locator('.detail-scroll').waitFor({state:'hidden'})}
 for(const width of [1720,1100,760,375]){
  await page.setViewportSize({width,height:800})
  // A responsive navigation update can briefly recreate the overview.
  // Wait for every measured card and capture its geometry in the same
  // browser evaluation, not in a second evaluation after the readiness check.
  const selectors={grid:'.workspace-grid',main:'.workspace-main',side:'.workspace-side',trend:'.workspace-main .traffic-panel',source:'[data-testid="dashboard-source-rank"]',service:'[data-testid="dashboard-service-rank"]',recent:'[data-testid="dashboard-recent"]',runtime:'.workspace-side > :nth-child(1)',quick:'.workspace-side > :nth-child(2)',pending:'.workspace-side > :nth-child(3)'}
  for(const [name,selector] of Object.entries(selectors)){
   await page.locator(selector).waitFor({state:'visible',timeout:10000}).catch(e=>{throw new Error('Missing overview card '+name+' at '+width+'px',{cause:e})})
  }
  const measured=await page.waitForFunction(({selectors,width})=>{
   const elements=Object.fromEntries(Object.entries(selectors).map(([k,s])=>[k,document.querySelector(s)]))
   if(Object.values(elements).some(e=>!e||!e.getBoundingClientRect().width))return false
   if(getComputedStyle(elements.grid).gridTemplateColumns.split(' ').length!==(width<=760?1:2))return false
   const rect=e=>{const r=e.getBoundingClientRect();return {x:r.x,y:r.y,right:r.right,bottom:r.bottom,width:r.width}}
   return {...Object.fromEntries(Object.entries(elements).map(([k,e])=>[k,rect(e)])),scrollWidth:elements.grid.scrollWidth,clientWidth:elements.grid.clientWidth}
  },{selectors,width},{timeout:10000})
  const b=await measured.jsonValue()
  await measured.dispose()
  if(width<=760)assert.ok(b.main.bottom<=b.side.y+1&&Math.abs(b.main.width-b.side.width)<=2,JSON.stringify(b))
  else assert.ok(b.main.right<=b.side.x+1&&Math.abs(b.main.y-b.side.y)<=2,JSON.stringify(b))
  if(width===375)assert.ok(b.source.bottom<=b.service.y+1&&b.service.bottom<=b.recent.y+1,JSON.stringify(b))
  else assert.ok(b.source.right<=b.service.x+1&&Math.abs(b.source.y-b.service.y)<=2,JSON.stringify(b))
  assert.ok(b.trend.bottom<=b.source.y+1&&b.source.bottom<=b.recent.y+1,JSON.stringify(b))
  assert.ok(Math.abs(b.recent.width-b.main.width)<=2&&b.runtime.bottom<=b.quick.y+1&&b.quick.bottom<=b.pending.y+1,JSON.stringify(b))
  assert.ok(b.scrollWidth<=b.clientWidth+2,JSON.stringify(b))
  await page.screenshot({path:'ui-screenshots/dashboard-'+width+'.png',fullPage:true})
 }
 // Test the actual overview icon and status badge while changing accent in place.
 await page.setViewportSize({width:1100,height:800})
 const statusColors=()=>page.evaluate(()=>{
  const icon=document.querySelector('.stats-row .stat-card__icon')
  const badge=document.querySelector('.stats-row .status-badge.success')
  const target=document.createElement('span')
  target.style.color='var(--fonu-brand-text)'
  document.body.append(target)
  const c={icon:getComputedStyle(icon).color,brand:getComputedStyle(target).color,status:getComputedStyle(badge).color}
  target.remove()
  return c
 })
 await page.locator('.stats-row .stat-card__icon').first().waitFor()
 await page.locator('.stats-row .status-badge.success').first().waitFor()
 const initial=await statusColors()
 await page.getByRole('button',{name:'主题颜色',exact:true}).click()
 await page.locator('.appearance-grid button').filter({hasText:'石墨灰'}).click()
 await page.waitForFunction(()=>document.documentElement.dataset.accent==='graphite')
 const graphite=await statusColors()
 assert.equal(graphite.icon,graphite.brand)
 assert.notEqual(graphite.icon,initial.icon)
 assert.equal(graphite.status,initial.status)
 await page.screenshot({path:'ui-screenshots/dashboard-graphite.png',fullPage:true})
 // No map is fetched in overview. Retry the first failed world request, then verify each scope.
 assert.deepEqual(mapRequests,{world:0,china:0})
 await page.getByRole('button',{name:'访问分析',exact:true}).click()
 const map=page.locator('.access-map')
 await map.getByRole('alert').getByText('地图加载失败',{exact:false}).waitFor()
 await map.getByRole('button',{name:'重试',exact:true}).click()
 await map.locator('.access-map__stage canvas').first().waitFor()
 assert.deepEqual(mapRequests,{world:2,china:0})
 for(const scope of ['国内','全球','国内','全球']){
  await map.getByRole('button',{name:scope,exact:true}).click()
  await map.getByRole('button',{name:scope,exact:true}).filter({hasText:scope}).waitFor()
  await page.waitForFunction(()=>document.querySelector('.access-map__toolbar')?.getAttribute('aria-busy')==='false')
  await map.locator('.access-map__stage canvas').first().waitFor()
  assert.equal(await map.getByRole('alert').count(),0)
 }
 assert.deepEqual(mapRequests,{world:2,china:1})
 // Dashboard has no engine slot: coverage spans the entire row.
 await page.setViewportSize({width:1720,height:980})
 await page.getByRole('button',{name:'安全分析',exact:true}).click()
 await page.getByTestId('waf-coverage').waitFor()
 await page.locator('.anomaly__chart canvas').first().waitFor()
 await page.waitForFunction(()=>{
  const row=document.querySelector('.waf-bottom'),card=row?.firstElementChild,stage=document.querySelector('.anomaly__chart-stage'),chart=document.querySelector('.anomaly__chart'),panel=document.querySelector('.anomaly__panel--trend')
  if(!row||!card||!stage||!chart||!panel)return false
  const r=e=>e.getBoundingClientRect()
  return Math.abs(r(row).width-r(card).width)<2&&r(stage).height>280&&Math.abs(r(chart).height-r(stage).height)<2&&r(panel).bottom-r(chart).bottom<20
 })
 await page.screenshot({path:'ui-screenshots/dashboard-security-wide.png',fullPage:true})
 await page.setViewportSize({width:760,height:800})
 await page.waitForFunction(()=>{
  const grid=document.querySelector('.anomaly__grid'),stage=document.querySelector('.anomaly__chart-stage')
  return grid&&stage&&getComputedStyle(grid).gridTemplateColumns.split(' ').length===1&&stage.getBoundingClientRect().height>=280
 })
 await page.getByRole('button',{name:'概览',exact:true}).click()
 await page.getByTestId('dashboard-recent').waitFor()
 // The FPK application is rendered inside an iframe, unlike Docker.
 await page.route(base+'/fpk-preview',route=>route.fulfill({contentType:'text/html',body:'<html><body style="margin:0"><iframe title="Fonu FPK" src="/dashboard" style="display:block;width:100vw;height:100vh;border:0"></iframe></body></html>'}))
 await page.setViewportSize({width:1100,height:800})
 await page.goto(base+'/fpk-preview')
 const frame=page.frameLocator('iframe[title="Fonu FPK"]')
 await frame.locator('.app-layout--fpk .side-nav').waitFor()
 const nav=frame.locator('.side-nav')
 await nav.getByRole('button',{name:'动态域名',exact:true}).waitFor()
 assert.equal(await nav.locator('.n-icon').count(),8)
 assert.equal(await nav.getByRole('button',{name:'WAF 防护',exact:true}).count(),1)
 assert.equal(await frame.locator('.brand').count(),0)
 assert.equal(await frame.locator('.topbar__page').innerText(),'仪表盘')
 const rail=await frame.locator('.app-sider').boundingBox()
 assert.ok(rail&&rail.width>=174&&rail.width<=178,JSON.stringify(rail))
 const toggle=frame.locator('.app-sider .n-layout-toggle-bar')
 await toggle.click()
 await frame.locator('.app-layout--fpk.app-layout--compact').waitFor()
 await toggle.click()
 await frame.locator('.app-layout--fpk:not(.app-layout--compact)').waitFor()
 await frame.getByTestId('dashboard-recent').getByText('demo-service',{exact:true}).waitFor()
 await page.screenshot({path:'ui-screenshots/dashboard-fpk-1100.png',fullPage:true})
 await nav.getByRole('button',{name:'动态域名',exact:true}).click()
 await frame.getByRole('button',{name:'网络设置',exact:true}).click()
 const footerPadding=await frame.locator('.network-footer').evaluate(el=>({top:parseFloat(getComputedStyle(el).paddingTop),bottom:parseFloat(getComputedStyle(el).paddingBottom)}))
 assert.ok(footerPadding.top>=10&&footerPadding.bottom>=10,JSON.stringify(footerPadding))
 const test=frame.getByRole('button',{name:'测试取址',exact:true})
 await test.click()
 const feedback=frame.getByTestId('ddns-probe-feedback')
 await feedback.getByText('部分检测成功',{exact:true}).waitFor()
 await feedback.getByText('探测超时',{exact:true}).waitFor()
 const feedbackBox=await feedback.boundingBox()
 assert.ok(feedbackBox&&feedbackBox.y+feedbackBox.height<=800,JSON.stringify(feedbackBox))
 assert.deepEqual(errors,[])
} catch(e){if(page){await page.screenshot({path:'ui-screenshots/dashboard-failure.png',fullPage:true}).catch(()=>{});console.error('Dashboard page errors:',await page.evaluate(()=>({url:location.href,cards:[...document.querySelectorAll('.fonu-card__title')].map(e=>e.textContent)})).catch(()=>null));}throw e}
finally{await browser?.close();server.kill()}
