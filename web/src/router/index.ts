import { adminPrefix } from '../utils/adminBase'
import { createRouter, createWebHistory } from 'vue-router'
import { ref, readonly } from 'vue'
import { api } from '../api/client'

const loadLayout = () => import('../layouts/AppLayout.vue')
const loadDashboard = () => import('../views/DashboardView.vue')
const loadLogin = () => import('../views/LoginView.vue')
const loadSetup = () => import('../views/SetupView.vue')

const router = createRouter({
  history: createWebHistory(adminPrefix || '/'),
  routes: [
    { path: '/setup', name: 'setup', component: loadSetup, meta: { public: true } },
    { path: '/login', name: 'login', component: loadLogin, meta: { public: true } },
    {
      path: '/',
      component: loadLayout,
      meta: { requiresAuth: true },
      children: [
        { path: '', redirect: '/dashboard' },
        {
          path: 'dashboard',
          name: 'dashboard',
          component: loadDashboard,
          meta: { title: '仪表盘', description: '查看 Fonu 运行状态与关键指标' },
        },
        {
          path: 'ddns',
          name: 'ddns',
          component: () => import('../views/DdnsView.vue'),
          meta: { title: '动态域名', description: '自动同步公网 IP 到 DNS 解析或边缘加速源站' },
        },
        { path: 'dnshe-domains', redirect: { name: 'ddns' } },
        {
          path: 'certificates',
          name: 'certificates',
          component: () => import('../views/CertificatesView.vue'),
          meta: { title: '证书管理', description: '通过 ACME 自动申请和续签证书' },
        },
        {
          path: 'proxies',
          name: 'proxies',
          component: () => import('../views/ProxyView.vue'),
          meta: { title: '反向代理', description: '管理通过域名访问的 NAS 服务' },
        },
        {
          path: 'frp',
          name: 'frp',
          component: () => import('../views/FrpView.vue'),
          meta: { title: '内网穿透', description: '通过 FRP 将公网流量转发到 Fonu 网关' },
        },
        {
          path: 'security',
          name: 'security',
          component: () => import('../views/SecurityView.vue'),
          meta: { title: 'WAF 防护', description: '统一管理网关防护策略与安全事件' },
        },
        {
          path: 'logs',
          name: 'logs',
          component: () => import('../views/LogsView.vue'),
          meta: { title: '日志中心', description: '查看系统、访问、FRP 与安全事件' },
        },
        {
          path: 'settings',
          name: 'settings',
          component: () => import('../views/SettingsView.vue'),
          meta: { title: '系统设置', description: '配置系统参数与运行策略' },
        },
      ],
    },
    // Old bookmarks and unknown desktop paths must resolve through the auth guard.
    { path: '/:pathMatch(.*)*', redirect: { name: 'dashboard' } },
  ],
})

// Reuse the same verified result during redirect chains and initial layout mount.
let lastStatus: Awaited<ReturnType<typeof api.authStatus>> | undefined
let statusAt = 0
let pending: ReturnType<typeof api.authStatus> | undefined
let authGeneration = 0
const username = ref('')
export const routeAuthUsername = readonly(username)
export function setRouteAuthUsername(value:string){ invalidateRouteAuth(); username.value=value }
export function invalidateRouteAuth() {
  authGeneration++
  lastStatus = undefined
  statusAt = 0
  pending = undefined
}
export function routeAuthStatus(): ReturnType<typeof api.authStatus> {
  if (lastStatus && Date.now() - statusAt < 1500) return Promise.resolve(lastStatus)
  if (!pending) {
    const generation = authGeneration
    const request = api.authStatus().then(status => {
      if (generation !== authGeneration) return routeAuthStatus()
      lastStatus = status
      username.value = status.authenticated ? status.username ?? '' : ''
      statusAt = Date.now()
      return status
    }).finally(() => {
      if (pending === request) pending = undefined
    })
    pending = request
  }
  return pending
}

router.beforeEach(async (to) => {
  const status = await routeAuthStatus()
  if (!status.initialized && to.name !== 'setup') {
    return { name: 'setup' }
  }
  if (status.initialized && to.name === 'setup') {
    return { name: 'login' }
  }
  if (to.meta.requiresAuth && !status.authenticated) return { name: 'login' }
  if ((to.name === 'login' || to.name === 'setup') && status.authenticated) {
    return { name: 'dashboard' }
  }
  if (to.name === 'settings' && to.query.tab === 'security') return {name:'security',query:{tab:'access'},replace:true}
  if (to.name === 'settings' && to.query.tab === 'advanced') return {name:'proxies',query:{diagnostics:'1'},replace:true}
  // Preserve old filtered WAF event deep links after consolidating log search.
  if (to.name === 'security' && to.query.tab === 'events' && ['service_id','ip','kind','keyword'].some(key => to.query[key] != null)) return {name:'logs',query:{...to.query,tab:'waf'},replace:true}
  return true
})

// Code-only prefetch while the initial auth guard is running. Never render or
// fetch protected data before the guard confirms the session.
export function preloadInitialRoute() {
  const path = window.location.pathname.slice(adminPrefix.length) || '/'
  if (path === '/' || path === '/dashboard') {
    void Promise.all([loadLayout(), loadDashboard()]).catch(() => {})
  } else if (path === '/login') {
    void loadLogin().catch(() => {})
  } else if (path === '/setup') {
    void loadSetup().catch(() => {})
  }
}

export default router
