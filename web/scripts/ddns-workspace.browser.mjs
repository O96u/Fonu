import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { createRequire } from 'node:module'
import { mkdir } from 'node:fs/promises'
import { resolve } from 'node:path'

const require = createRequire(resolve(process.env.FONU_UI_TEST_ROOT, 'package.json'))
const { chromium } = require('playwright')
const base = 'http://127.0.0.1:4177'
const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', 'preview', '--host', '127.0.0.1', '--port', '4177', '--strictPort'], { stdio: 'inherit' })
let browser
try {
  for (let i = 0; i < 80; i++) {
    try { if ((await fetch(base)).ok) break } catch {}
    if (i === 79) throw Error('Vite preview failed')
    await new Promise(r => setTimeout(r, 200))
  }
  await mkdir('ui-screenshots', { recursive: true })
  browser = await chromium.launch({ headless: true, ...(process.env.FONU_CHROMIUM_PATH ? { executablePath: process.env.FONU_CHROMIUM_PATH } : {}) })
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  page.setDefaultTimeout(12000)
  const errors = [], writes = [], tests = []
  page.on('pageerror', err => errors.push(err.message))
  const now = new Date().toISOString()
  const domains = [
    { domain: 'nas.example.com', ip: '8.8.8.8', ipv4: true, ipv6: false },
    { domain: 's.example.com', ip: '2606:4700::1111', ipv4: false, ipv6: true },
    { domain: 'other.example.com', ip: '9.9.9.9', ipv4: true, ipv6: false },
    { domain: 'unsupported.example.com', ip: 'backend.example.com', ipv4: false, ipv6: false, reason: '仅支持直接 IP 源站' },
  ]
  const asTask = (id, body) => ({
    id, provider: body.provider, remark: body.remark, root_domain: 'example.com', record_name: body.domains[0], record_names: body.domains,
    enabled: body.enabled, ipv4_enabled: body.ipv4_enabled, ipv6_enabled: body.ipv6_enabled, has_token: true, last_status: 'pending',
    domain_records: body.domains.map(domain => ({ domain, status: 'pending', origin_known: body.provider === 'esa', ipv4: domains.find(d => d.domain === domain)?.ipv4 ? domains.find(d => d.domain === domain).ip : '', ipv6: domains.find(d => d.domain === domain)?.ipv6 ? domains.find(d => d.domain === domain).ip : '' })),
  })
  let tasks = [asTask(1, { provider: 'alidns', remark: 'DNS 解析任务', domains: ['nas.example.com'], enabled: true, ipv4_enabled: true, ipv6_enabled: false })]
  tasks[0].last_updated_at = new Date(Date.now() - 28 * 60_000).toISOString()
  const paused = asTask(3, { provider: 'esa', remark: '暂停的 ESA', domains: ['paused.example.com'], enabled: false, ipv4_enabled: true, ipv6_enabled: false })
  paused.last_status = 'error'
  paused.domain_records[0].status = 'error'
  paused.domain_records[0].message = 'historical failure'
  paused.last_updated_at = tasks[0].last_updated_at
  let settings = { theme: 'light', timezone: 'Asia/Shanghai', ddns_check_interval_minutes: '5' }
  const network = { ipv4_sources: ['https://example.test/v4'], ipv6_sources: ['https://example.test/v6'], public_dns: 'system' }
  await page.addInitScript(() => localStorage.setItem('fonu-theme', 'light'))
  await page.route('**/*', async route => {
    const request = route.request()
    const url = new URL(request.url())
    if (url.origin !== base) return route.abort()
    if (!url.pathname.startsWith('/api/')) return route.continue()
    let data = {}
    switch (url.pathname) {
      case '/api/auth/status': data = { initialized: true, authenticated: true, username: 'admin' }; break
      case '/api/version': data = { version: '3.0.4-beta.2' }; break
      case '/api/settings':
        if (request.method() !== 'GET') { writes.push(request.postDataJSON()); settings = { ...settings, ...request.postDataJSON() } }
        data = settings; break
      case '/api/public-ip': data = { public_ipv4: '8.8.8.8', public_ipv6: '2606:4700::1111', checked_at: now }; break
      case '/api/ddns':
        if (request.method() === 'POST') { const body = request.postDataJSON(); writes.push(body); data = asTask(2, body); tasks.push(data) }
        else data = [...tasks, paused]
        break
      case '/api/ddns/test': tests.push(request.postDataJSON()); data = { message: '连接成功', origins: domains }; break
      case '/api/ddns/2':
        assert.equal(request.method(), 'PUT')
        writes.push(request.postDataJSON())
        data = asTask(2, { ...tasks[1], ...request.postDataJSON() })
        tasks[1] = data
        break
      case '/api/ddns/network': data = { config: network, defaults: network, interfaces: [] }; break
      case '/api/dnshe/accounts': data = []; break
      case '/api/frp': data = { enabled: false }; break
      default: break
    }
    return route.fulfill({ json: data })
  })
  await page.goto(base + '/ddns')
  const pausedCard = page.locator('.task-card').filter({ hasText: '暂停的 ESA' })
  await pausedCard.getByRole('button', { name: /暂停的 ESA/ }).click()
  await pausedCard.getByText('历史失败：historical failure', { exact: true }).waitFor()
  assert.equal(await pausedCard.locator('.alert--error').count(), 0)
  assert.equal(await pausedCard.getByText('暂停', { exact: true }).count(), 2)
  assert.equal(await pausedCard.getByText('28 分钟前', { exact: true }).count(), 1)
  assert.match(await pausedCard.locator('.task-card__identity').innerText(), /28 分钟前/)

  await page.getByRole('button', { name: '添加任务', exact: true }).click()
  const drawer = page.locator('.n-drawer').filter({ hasText: '添加动态域名任务' })
  await drawer.getByRole('button', { name: /边缘源站同步/ }).click()
  await drawer.getByPlaceholder('选填，便于区分多个任务').fill('家庭 NAS 源站同步')
  await drawer.getByPlaceholder('AccessKey ID', { exact: true }).fill('fixture-id')
  await drawer.getByPlaceholder('AccessKey Secret', { exact: true }).fill('fixture-secret')
  await drawer.getByRole('button', { name: '测试连接', exact: true }).click()
  const row = d => drawer.locator('.origin-row').filter({ has: page.getByRole('checkbox', { name: d, exact: true }) })
  await row('nas.example.com').waitFor()
  assert.equal(await row('unsupported.example.com').locator('.n-checkbox--disabled').count(), 1)
  await row('nas.example.com').getByRole('checkbox').click()
  await row('s.example.com').getByRole('checkbox').click()
  // Mixed source families require both task flags.
  await drawer.locator('.settings-switch').filter({ hasText: 'IPv6' }).getByRole('switch').click()
  await page.screenshot({ path: 'ui-screenshots/ddns-create.png' })
  await drawer.getByRole('button', { name: '创建任务', exact: true }).click()
  await page.getByText('家庭 NAS 源站同步', { exact: true }).waitFor()
  assert.equal(writes.length, 1)
  assert.equal(writes[0].provider, 'esa')
  assert.deepEqual(writes[0].domains.sort(), ['nas.example.com', 's.example.com'])
  assert.equal(writes[0].ipv4_enabled, true)
  assert.equal(writes[0].ipv6_enabled, true)
  await page.getByRole('button', { name: '添加加速域名', exact: true }).click()
  const addDrawer = page.locator('.n-drawer').filter({ hasText: '刷新云端域名' })
  await addDrawer.getByText('other.example.com', { exact: true }).waitFor()
  assert.equal(await addDrawer.getByText('nas.example.com', { exact: true }).count(), 0)
  assert.equal(tests.at(-1).config_id, 2)
  assert.ok(!tests.at(-1).api_token)
  await addDrawer.locator('.origin-row').filter({ hasText: 'other.example.com' }).getByRole('checkbox').click()
  await addDrawer.getByRole('button', { name: '添加域名', exact: true }).click()
  await page.getByText('other.example.com', { exact: true }).waitFor()
  assert.equal(writes[1].remark, '家庭 NAS 源站同步')
  assert.deepEqual(writes[1].domains.sort(), ['nas.example.com', 'other.example.com', 's.example.com'])
  await page.getByRole('button', { name: '网络设置', exact: true }).click()
  await page.getByText('全局同步周期', { exact: true }).waitFor()
  const interval = page.locator('.n-modal .n-input-number input')
  await interval.fill('10')
  await interval.blur()
  await page.getByRole('button', { name: '保存周期', exact: true }).click()
  await page.getByText('全局同步周期已保存', { exact: true }).waitFor()
  assert.deepEqual(writes[2], { ddns_check_interval_minutes: '10' })
  await page.screenshot({ path: 'ui-screenshots/ddns-network.png' })
  assert.deepEqual(errors, [])
  console.log('DDNS drawer, batch origin selection and global interval verified')
} finally {
  if (browser) await browser.close()
  server.kill()
}
