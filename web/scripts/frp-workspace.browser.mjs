import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { createRequire } from 'node:module'
import { mkdir } from 'node:fs/promises'
import { resolve } from 'node:path'

const require = createRequire(resolve(process.env.FONU_UI_TEST_ROOT, 'package.json'))
const { chromium } = require('playwright')
const base = 'http://127.0.0.1:4174'
const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', 'preview', '--host', '127.0.0.1', '--port', '4174', '--strictPort'], { stdio: 'inherit' })
let browser, page
try {
  for (let i = 0; i < 80; i++) {
    try { if ((await fetch(base)).ok) break } catch {}
    if (i === 79) throw Error('Vite preview failed')
    await new Promise(r => setTimeout(r, 200))
  }
  await mkdir('ui-screenshots', { recursive: true })
  browser = await chromium.launch({ headless: true })
  page = await browser.newPage({ viewport: { width: 1440, height: 980 } })
  const errors = [], saves = []
  page.on('pageerror', err => errors.push(err.message))
  let cfg = {
    enabled: true, server_addr: 'frp.example.com', server_port: 7000,
    auth_token: '********', has_auth_token: true, auth_token_state: 'valid', tls_enabled: true,
    custom_domains: ['nas.example.com'],
    tcp_proxies: [
      { id: 'ssh1', name: 'ssh', protocol: 'tcp', local_ip: '192.168.1.10', local_port: 22, remote_port: 60022, enabled: true },
      { id: 'dns1', name: 'dns', protocol: 'udp', local_ip: '192.168.1.10', local_port: 53, remote_port: 6053, enabled: true }
    ]
  }
  const status = { enabled: true, connected: true, process_running: true, message: '已连接', http_gateway_enabled: true, https_gateway_enabled: true, http_gateway_state: 'registered', https_gateway_state: 'registered', tunnel_states: { ssh1: 'registered', dns1: 'failed' }, server_endpoint: 'frp.example.com:7000' }
  const meta = { status, frps_config: 'token = "********"', gateway_http_port: 80, gateway_https_port: 443 }
  let restartCount = 0, failSave = false
  await page.route('**/*', async route => {
    const url = new URL(route.request().url())
    if (url.origin !== base) return route.abort()
    if (!url.pathname.startsWith('/api/')) return route.continue()
    const method = route.request().method()
    let data = []
    if (url.pathname === '/api/auth/status') data = { initialized: true, authenticated: true, username: 'admin' }
    else if (url.pathname === '/api/version') data = { version: '2.0.0-beta.25', gateway_http_port: 80, gateway_https_port: 443 }
    else if (url.pathname === '/api/settings') data = {}
    else if (url.pathname === '/api/frp' && method === 'GET') data = { ...cfg, ...meta }
    else if (url.pathname === '/api/frp' && method === 'PUT') {
      const payload = route.request().postDataJSON()
      saves.push(payload)
      if (failSave) { failSave = false; return route.fulfill({ status: 400, json: { error: '模拟保存失败' } }) }
      cfg = { ...cfg, ...payload, auth_token: '********', has_auth_token: true }
      data = { message: '配置已保存', config: cfg, ...meta }
    } else if (url.pathname === '/api/frp/status') data = status
    else if (url.pathname === '/api/frp/restart') { restartCount++; data = { message: 'FRP 已重启', status } }
    else if (url.pathname === '/api/frp/domain-candidates') data = { domains: ['nas.example.com', 'media.example.com'] }
    else if (url.pathname === '/api/frp/logs') data = ['[INFO] login success', '[WARN] test warning']
    else if (url.pathname === '/api/frp/diagnostics') data = [{ name: '控制端口', state: 'success', detail: 'TCP 可连接' }]
    return route.fulfill({ json: data })
  })
  await page.addInitScript(() => { localStorage.setItem('fonu-theme','light'); localStorage.setItem('fonu-nav-collapsed','true') })
  // Invalid saved credentials must be visible even when the service is disabled.
  const goodCfg={...cfg}
  cfg={...cfg,enabled:false,auth_token:'',has_auth_token:false,auth_token_state:'invalid'}
  await page.goto(base + '/frp')
  await page.getByText('FRP 认证 Token 无法解密。',{exact:false}).waitFor()
  cfg=goodCfg
  await page.reload()
  await page.getByTestId('frp-dashboard').waitFor({ state: 'visible' })
  await page.locator('.dash-web .dash-service-row').filter({ hasText: 'nas.example.com' }).waitFor()
  await page.locator('.dash-log-preview').filter({ hasText: 'login success' }).waitFor()
  // Accent changes affect interaction icons, not semantic status indicators.
  const accentTrigger=page.getByRole('button',{name:'主题颜色',exact:true})
  const colors=()=>page.evaluate(()=>{
    const root=getComputedStyle(document.documentElement)
    const resolve=(token)=>{const el=document.createElement('span');el.style.color='var('+token+')';document.body.append(el);const c=getComputedStyle(el).color;el.remove();return c}
    return {accent:document.documentElement.dataset.accent,brand:resolve('--fonu-brand-text'),success:resolve('--fonu-success'),warning:resolve('--fonu-warning'),error:resolve('--fonu-error'),icon:getComputedStyle(document.querySelector('.hero-kpi .n-icon')).color,heading:getComputedStyle(document.querySelector('.dash-heading h3 .n-icon')).color}
  })
  const initial=await colors()
  const accents=[['ice','冰川蓝'],['teal','青蓝绿'],['forest','经典翠绿'],['blue','科技蓝'],['purple','星空紫'],['orange','暖橙色'],['graphite','石墨灰'],['brand','经典品牌绿']]
  for(const [value,label] of accents){
    const choice=page.locator('.appearance-grid button').filter({hasText:label})
    if(!await choice.isVisible())await accentTrigger.click()
    await choice.click()
    await page.waitForFunction(value=>document.documentElement.dataset.accent===value,value)
    const c=await colors()
    assert.equal(c.icon,c.brand,'FRP KPI icon follows '+value)
    assert.equal(c.heading,c.brand,'FRP heading follows '+value)
    assert.equal(c.success,initial.success)
    assert.equal(c.warning,initial.warning)
    assert.equal(c.error,initial.error)
  }
  await page.keyboard.press('Escape')
  if(await page.locator('.appearance-grid').isVisible())await accentTrigger.click()
  const aligned = await page.locator('.dash-web, .dash-tcp').evaluateAll(els => els.map(el => el.getBoundingClientRect().bottom))
  assert.ok(Math.abs(aligned[0]-aligned[1]) < 2, 'FRP summary cards must align')
  assert.equal(await page.locator('.dash-web .dash-service-row, .dash-web .dash-preview-placeholder').count(), 3)
  assert.equal(await page.locator('.dash-tcp .dash-service-row, .dash-tcp .dash-preview-placeholder').count(), 3)
  await page.screenshot({ path: 'ui-screenshots/frp-overview-desktop.png', fullPage: true })
  await page.setViewportSize({ width: 1071, height: 520 })
  await page.getByTestId('frp-add-tunnel').click()
  const editor = page.getByTestId('frp-tunnel-editor')
  await editor.waitFor({ state: 'visible' })
  await editor.getByRole('button', { name: 'DNS', exact: true }).click()
  assert.match(await editor.getByPlaceholder('如 ssh、dns').inputValue(), /^dns/)
  const saveBounds = await page.getByTestId('frp-save-tunnel').boundingBox()
  assert.ok(saveBounds.y >= 0 && saveBounds.y + saveBounds.height <= 520, 'save button stays in viewport')
  await page.screenshot({ path: 'ui-screenshots/frp-tunnel-editor-short.png', fullPage: true })
  await editor.getByRole('button', { name: '取消', exact: true }).click()
  await editor.waitFor({ state: 'hidden' })
  await page.setViewportSize({ width: 1440, height: 980 })
  assert.ok((await page.getByTestId('frp-overview').boundingBox()).height < 330, 'desktop overview should stay compact')
  await page.getByTestId('frp-tab-web').click()
  await page.locator('.domain-row').first().waitFor()
  assert.equal(await page.locator('.domain-row').count(), 1)
  assert.equal(await page.locator('.domain-row a').getAttribute('href'), 'https://nas.example.com')
  await page.getByTestId('frp-tab-connection').click()
  await page.getByPlaceholder('127.0.0.1 或 frp.example.com').fill('draft.example.com')
  await page.getByTestId('frp-tab-web').click()
  await page.getByTestId('frp-sync-domains').click()
  const importButton = page.getByTestId('frp-import-selected')
  await importButton.waitFor({ state: 'visible' })
  assert.match(await importButton.innerText(), /导入\s*1\s*个域名/)
  const [importResponse] = await Promise.all([page.waitForResponse(r => new URL(r.url()).pathname === '/api/frp' && r.request().method() === 'PUT'), importButton.click()])
  assert.equal(importResponse.status(), 200)
  await importButton.waitFor({ state: 'hidden' })
  await page.locator('.domain-row').filter({ hasText: 'media.example.com' }).waitFor()
  assert.equal(saves.at(-1).server_addr, 'frp.example.com')
  assert.equal(saves.at(-1).auth_token, undefined)
  await page.getByTestId('frp-tab-connection').click()
  assert.equal(await page.getByPlaceholder('127.0.0.1 或 frp.example.com').inputValue(), 'draft.example.com')
  await page.setViewportSize({ width: 1071, height: 900 })
  const overview = await page.getByTestId('frp-overview').boundingBox()
  assert.ok(overview.height < 380, 'FPK overview should stay compact')
  await page.screenshot({ path: 'ui-screenshots/frp-connection-fpk.png', fullPage: true })
  await page.setViewportSize({ width: 1440, height: 980 })
  const before = saves.length
  await Promise.all([page.waitForResponse(r => r.url().endsWith('/api/frp/restart') && r.request().method() === 'POST'), page.getByTestId('frp-restart').click()])
  await page.getByTestId('frp-restart').waitFor({ state: 'visible' })
  assert.equal(restartCount, 1)
  assert.equal(saves.length, before)
  await page.getByTestId('frp-tab-tcp').click()
  await page.locator('.frp-table-mode').waitFor({ state: 'visible' })
  await page.screenshot({ path: 'ui-screenshots/frp-desktop.png', fullPage: true })
  await page.setViewportSize({ width: 520, height: 780 })
  await page.locator('.frp-card-mode').waitFor({ state: 'visible' })
  assert.equal(await page.locator('.tunnel-card').count(), 2)
  await page.getByPlaceholder('搜索名称、地址、端口').fill('60022')
  await page.waitForFunction(() => document.querySelectorAll('.tunnel-card').length === 1)
  await page.getByPlaceholder('搜索名称、地址、端口').fill('')
  await page.waitForFunction(() => document.querySelectorAll('.tunnel-card').length === 2)
  const ssh = page.getByTestId('frp-tunnel-ssh1')
  failSave = true
  const [failedResponse] = await Promise.all([page.waitForResponse(r => new URL(r.url()).pathname === '/api/frp' && r.request().method() === 'PUT'), ssh.getByRole('switch').click()])
  assert.equal(failedResponse.status(), 400)
  await page.getByText('模拟保存失败', { exact: true }).waitFor()
  await page.waitForFunction(() => document.querySelector('[data-testid="frp-tunnel-ssh1"] [role=switch]')?.getAttribute('aria-checked') === 'true')
  assert.equal(cfg.tcp_proxies.find(t => t.id === 'ssh1').enabled, true)
  assert.equal(saves.at(-1).tcp_proxies.find(t => t.id === 'ssh1').enabled, false)
  await page.screenshot({ path: 'ui-screenshots/frp-narrow.png', fullPage: true })
  const sizes = await page.locator('.tunnel-card').evaluateAll(els => els.map(el => ({ w: el.clientWidth, scroll: el.scrollWidth })))
  assert.ok(sizes.every(x => x.scroll <= x.w + 2), JSON.stringify(sizes))
  await page.getByTestId('frp-tab-diagnostics').click()
  await page.getByTestId('frp-diagnose').click()
  await page.getByText('TCP 可连接', { exact: true }).waitFor()
  await page.screenshot({ path: 'ui-screenshots/frp-diagnostics-tab.png', fullPage: true })
  await page.getByTestId('frp-tab-logs').click()
  await page.locator('.log-view--panel').filter({ hasText: 'test warning' }).waitFor({ state: 'visible' })
  await page.getByPlaceholder('搜索日志').fill('test warning')
  await page.waitForFunction(() => document.querySelector('.log-view--panel')?.textContent.includes('test warning') && !document.querySelector('.log-view--panel')?.textContent.includes('login success'))
  await page.screenshot({ path: 'ui-screenshots/frp-diagnostics.png', fullPage: true })
  cfg = { ...cfg, enabled: false }
  Object.assign(status, { enabled: false, connected: false, process_running: false })
  await page.setViewportSize({ width: 1071, height: 900 })
  await page.reload()
  await page.getByTestId('frp-dashboard').waitFor({ state: 'visible' })
  await page.screenshot({ path: 'ui-screenshots/frp-overview-disabled-fpk.png', fullPage: true })
  await page.getByTestId('frp-tab-connection').click()
  await page.getByTestId('frp-connection-panel').waitFor({ state: 'visible' })
  assert.equal(await page.getByPlaceholder('127.0.0.1 或 frp.example.com').isEnabled(), true)
  assert.ok((await page.getByTestId('frp-overview').boundingBox()).height < 380)
  await page.screenshot({ path: 'ui-screenshots/frp-disabled-fpk.png', fullPage: true })
  assert.deepEqual(errors, [])
} catch (error) {
  if (page) await page.screenshot({ path: 'ui-screenshots/frp-test-failure.png', fullPage: true }).catch(() => {})
  throw error
} finally {
  await browser?.close()
  server.kill()
}
