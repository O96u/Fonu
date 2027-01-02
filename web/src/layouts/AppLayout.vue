<template>
  <component :is="embedded ? 'div' : NLayout" v-bind="embedded ? {} : { hasSider: true }" class="app-layout" :class="{ 'app-layout--compact': collapsed, 'app-layout--fpk': embedded }">
    <n-layout-sider v-if="!narrowOverlay"
      class="app-sider"
      bordered
      collapse-mode="width"
      :collapsed-width="56"
      :width="embedded ? 176 : 208"
      :collapsed="collapsed"
       show-trigger="bar"
      @collapse="setNavigation(true)"
      @expand="setNavigation(false)"
    >
      <router-link
        v-if="!collapsed && !embedded"
        class="brand"
        :class="{ 'brand--collapsed': collapsed }"
        :to="{ name: 'dashboard' }"
      >
        <img class="brand__logo" :src="logoImg" alt="Fonu" />
        <div v-if="!collapsed" class="brand__text">
          <div class="brand__name">Fonu</div>
          <div class="brand__tagline">让 NAS 访问更简单</div>
        </div>
      </router-link>

      <nav class="side-nav" aria-label="主导航"><button v-for="item in menuDefs" :key="item.key" type="button" :title="item.label" :aria-label="item.label" :aria-current="activeKey === item.key ? 'page' : undefined" @click="handleMenu(item.key)"><n-icon :component="item.icon"/><span v-if="!collapsed">{{ item.label }}</span></button></nav>

      <div class="sider-footer" :class="{'sider-footer--compact':collapsed}">
        <router-link class="sider-footer__version-chip"
          :to="{name:'settings',query:{tab:'version'}}"
          :title="versionTitle" :aria-label="versionTitle" data-testid="sidebar-version" @click="narrowExpanded=false">
          <span v-if="!collapsed" class="sider-footer__version">{{ versionDisplay.core }}</span>
          <span v-if="!collapsed && versionDisplay.label" class="sider-footer__channel">{{ versionDisplay.label }}</span>
          <n-icon v-if="hasUpdate" class="sider-footer__update" :component="ArrowUpCircleOutline" aria-hidden="true"/>
          <n-icon v-else-if="collapsed" class="sider-footer__info" :component="InformationCircleOutline" aria-hidden="true"/>
        </router-link>
      </div>
    </n-layout-sider>

    <component :is="embedded ? 'section' : NLayout" class="app-main">
      <header class="topbar">
        <div class="topbar__context">
          <template v-if="narrowOverlay">
            <n-button quaternary circle aria-label="打开导航" :aria-expanded="narrowExpanded" @click="narrowExpanded=true">
              <template #icon><n-icon :component="MenuOutline" /></template>
            </n-button>
            <n-drawer v-model:show="narrowExpanded" placement="left" width="min(280px, 85vw)">
              <n-drawer-content title="Fonu" closable :body-content-style="{padding:'0'}"
                :footer-style="{padding:'6px 8px calc(6px + env(safe-area-inset-bottom, 0px))'}">
                <nav class="side-nav phone-nav" aria-label="主导航">
                  <button v-for="item in menuDefs" :key="item.key" type="button" :aria-current="activeKey === item.key ? 'page' : undefined" @click="handleMenu(item.key)">
                    <n-icon :component="item.icon"/>{{ item.label }}
                  </button>
                </nav>
                <template #footer>
                  <router-link class="phone-version" :to="{name:'settings',query:{tab:'version'}}"
                    :aria-label="versionTitle" :title="versionTitle" @click="narrowExpanded=false">
                    <n-icon :component="InformationCircleOutline" :size="20" />
                    <span class="phone-version__number">v{{ appVersion }}</span>
                    <span v-if="hasUpdate" class="phone-version__badge">有新版</span>
                    <n-icon :component="ChevronForwardOutline" :size="16" />
                  </router-link>
                </template>
              </n-drawer-content>
            </n-drawer>
          </template>
          <span class="topbar__page">{{ route.name === 'dashboard' ? '仪表盘' : route.meta.title }}</span></div>
        <div class="topbar__right">
          <n-button v-if="embedded" tag="a" :href="standaloneUrl" target="_blank" rel="noopener noreferrer" quaternary circle title="独立网页打开" aria-label="独立网页打开"><template #icon><n-icon :component="OpenOutline"/></template></n-button>
          <HeaderPanel :mobile="narrowOverlay" v-model:show="appearanceOpen" label="外观设置">
            <template #trigger><n-button quaternary circle aria-label="主题颜色" title="主题颜色" class="theme-trigger"><template #icon><n-icon :component="ColorPaletteOutline" /></template></n-button></template>
            <div class="appearance-panel"><strong>外观设置</strong><p>主题颜色 · 即时预览与自动保存</p>
              <div class="appearance-grid"><button v-for="preset in themePresets" :key="preset.value" type="button" :aria-pressed="themeAccent === preset.value" @click="setThemeAccent(preset.value)" :style="{ '--preview-accent': previewTheme(preset.value, isDark).brandText, '--preview-bg': previewTheme(preset.value, isDark).bg, '--preview-chrome': previewTheme(preset.value, isDark).chrome, '--preview-surface': previewTheme(preset.value, isDark).surface, '--preview-border': previewTheme(preset.value, isDark).border }">
                <span class="appearance-preview"><i/><span><b/><em/><em/></span></span>
                <span class="appearance-label"><i/>{{ preset.label }}<span v-if="themeAccent === preset.value" class="appearance-check">✓</span></span>
              </button></div>
            </div>
          </HeaderPanel>
          <n-dropdown trigger="click" :options="modeOptions" @select="setThemeMode"><n-button quaternary circle aria-label="主题模式" title="主题模式"><template #icon><n-icon :component="isDark ? MoonOutline : SunnyOutline" /></template></n-button></n-dropdown>
          <HeaderPanel :mobile="narrowOverlay" label="消息通知" :show="notificationOpen" @update:show="loadNotifications">
            <template #trigger><n-button quaternary circle aria-label="通知" title="通知"><template #icon><span class="notification-bell"><n-icon :component="NotificationsOutline"/><span v-if="notificationUnread" class="notification-badge" :aria-label="notificationUnread+' 条未读'">{{notificationUnread>99?'99+':notificationUnread}}</span></span></template></n-button></template>
            <div class="notification-pop">
              <div class="notification-head"><strong>消息通知</strong><n-button text size="small" :disabled="!notificationUnread||notificationBusy" @click="readAllNotices">全部已读</n-button></div>

              <p v-if="notificationError" role="alert">读取或更新失败，请重试。</p>
              <div class="notification-list">
                <button v-for="n in notificationRows" :key="n.id" type="button" class="notice-row" :class="{'notice-new':!n.read_at}" :disabled="notificationBusy" @click="openNotice(n)">
                  <span class="notice-icon" :class="noticeTone(n)"><n-icon :component="noticeIcon(n)" size="20"/></span>
                  <span class="notice-body"><span class="notice-title"><strong>{{n.title}}</strong><span v-if="!n.read_at" class="notice-dot" aria-label="未读"/></span><small class="notice-detail">{{n.detail}}</small><small :title="noticeTime(n.at)">{{noticeRelative(n.at)}} · {{noticeCategory(n)}}<template v-if="(n.count||1)>1"> · {{n.count}} 次</template></small></span>
                  <n-icon :component="ChevronForwardOutline" class="notice-arrow"/>
                </button>
                <p v-if="notificationLoading&&!notificationRows.length">正在获取消息…</p>
                <p v-else-if="!notificationRows.length&&!notificationError">暂无消息</p>

              </div>
              <div class="notification-head notice-footer"><n-button text size="small" type="primary" @click="openNoticePage('inbox')">查看全部消息</n-button><n-button text size="small" @click="openNoticePage('push')">推送设置</n-button></div>
            </div>
          </HeaderPanel>
          <n-button tag="a" :href="GITHUB_REPO_URL" target="_blank" rel="noopener noreferrer" quaternary circle title="GitHub 项目" aria-label="GitHub 项目"><template #icon><n-icon :component="LogoGithub"/></template></n-button>
          <n-dropdown :options="userMenuOptions" @select="handleUserMenu">
            <n-button quaternary class="user-btn">
              <span class="user-avatar">{{ displayUsername.charAt(0).toUpperCase() }}</span>
              <span class="user-name">{{ displayUsername }}</span>
              <n-icon
                :component="ChevronDownOutline"
                class="user-btn__chevron"
              />
            </n-button>
          </n-dropdown>
        </div>
      </header>

      <component :is="embedded ? 'main' : NLayoutContent" class="content">
        <div class="page-shell page-body">
          <router-view v-slot="{ Component }">
            <keep-alive include="DashboardView">
              <component :is="Component" />
            </keep-alive>
          </router-view>
        </div>
      </component>
    </component>
  </component>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { useRoute, useRouter, isNavigationFailure, NavigationFailureType } from "vue-router";
import HeaderPanel from "../components/HeaderPanel.vue";
import { noticeTarget } from "../utils/notificationTarget";
import {
  NButton,
  NDropdown,
  NIcon,
  NLayout,
  NLayoutContent,
  NLayoutSider,
  NDrawer,
  NDrawerContent,
  useMessage,
  type DropdownOption,
} from "naive-ui";
import {
  ArrowUpCircleOutline,
  InformationCircleOutline,
  ChevronDownOutline,
  ChevronForwardOutline,
  CloudOutline,
  CogOutline,
  DocumentTextOutline,
  GitNetworkOutline,
  ShieldOutline,
  GridOutline,
  LockClosedOutline,
  LogoGithub,
  MenuOutline,
  MoonOutline,
  OpenOutline,
  ColorPaletteOutline,
  NotificationsOutline,
  SunnyOutline,
  SwapHorizontalOutline,
} from "@vicons/ionicons5";
import { api } from "../api/client";
import type {NotificationNotice} from "../api/types";
import { routeAuthUsername, invalidateRouteAuth } from "../router";
import { GITHUB_REPO_URL } from "../constants/app";
import { useTheme, themePresets, previewTheme } from "../composables/useTheme";
import { useVersionUpdate } from "../composables/useVersionUpdate";
import { formatVersionDisplay } from "../utils/version";
import logoImg from "../assets/brand/logo.png";

const route = useRoute();
const router = useRouter();
const message = useMessage();
const { isDark, themeMode, themeAccent, setThemeMode, setThemeAccent } = useTheme();
const modeOptions = computed<DropdownOption[]>(() => [{key:'system',label:'跟随系统'},{key:'light',label:'浅色'},{key:'dark',label:'深色'}].map(p => ({...p,label:(themeMode.value === p.key ? '✓ ' : '') + p.label})));

function isFpkEmbed(): boolean {
  try {
    return window.self !== window.top;
  } catch {
    return true;
  }
}

const embedded = isFpkEmbed();
const standaloneUrl = computed(() => router.resolve(route.fullPath).href);
const viewportWidth = ref(window.innerWidth);
const compactViewport = computed(() => viewportWidth.value < (embedded ? 800 : 1000));
const navigationStorageKey = embedded ? 'fonu-fpk-nav-collapsed' : 'fonu-nav-collapsed';
function readNavigation(): boolean | null { try { const v = localStorage.getItem(navigationStorageKey); return v === null ? null : v === 'true' } catch { return null } }
const manualCollapsed = ref<boolean | null>(readNavigation());
// A narrow standalone window starts collapsed even if desktop navigation is expanded.
const narrowOverlay = computed(() => viewportWidth.value <= 700);
const appearanceOpen = ref(false);
const narrowExpanded = ref(false);
const collapsed = computed(() => narrowOverlay.value ? true : (manualCollapsed.value ?? compactViewport.value));
function setNavigation(value: boolean) {
  if(narrowOverlay.value)return
  manualCollapsed.value = value; try { localStorage.setItem(navigationStorageKey, String(value)) } catch { /* storage unavailable */ }
}
function updateViewport() {
  const wasNarrow=narrowOverlay.value;
  viewportWidth.value=window.innerWidth;
  if(wasNarrow!==narrowOverlay.value)narrowExpanded.value=false;
}

const {currentVersion:appVersion,latest,hasUpdate,statusLabel,refreshVersion}=useVersionUpdate();
const versionDisplay = computed(() => formatVersionDisplay(appVersion.value));
const versionTitle = computed(() => hasUpdate.value && latest.value
  ? `关于 Fonu · 当前 v${appVersion.value} · 有新版本 v${latest.value.version}`
  : `关于 Fonu · 当前 v${appVersion.value} · ${statusLabel.value}`)
let updateTimer: number | undefined;
let updateInterval: number | undefined;
let layoutActive = true;
function checkVisibleVersion(){if(document.visibilityState==='visible')void refreshVersion()}
const menuDefs = [
  { label: "仪表盘", key: "dashboard", icon: GridOutline },
  { label: "动态域名", key: "ddns", icon: CloudOutline },
  { label: "证书管理", key: "certificates", icon: LockClosedOutline },
  { label: "反向代理", key: "proxies", icon: SwapHorizontalOutline },
  { label: "内网穿透", key: "frp", icon: GitNetworkOutline },
  { label: "WAF 防护", key: "security", icon: ShieldOutline },
  { label: "日志中心", key: "logs", icon: DocumentTextOutline },
  { label: "系统设置", key: "settings", icon: CogOutline },
];


const notificationRows=ref<NotificationNotice[]>([])
const notificationUnread=ref(0),notificationLoading=ref(false),notificationError=ref(false)
const notificationOpen=ref(false),notificationBusy=ref(false)
let notificationTimer:number|undefined
let notificationGeneration=0
function noticeTime(at:string){const d=new Date(at);return Number.isNaN(d.getTime())?at:d.toLocaleString('zh-CN',{hour12:false})}
function noticeRelative(at:string){const minutes=Math.floor((Date.now()-Date.parse(at))/60000);if(!Number.isFinite(minutes)||minutes>=1440||minutes<0)return noticeTime(at);return minutes<1?'刚刚':minutes<60?minutes+' 分钟前':Math.floor(minutes/60)+' 小时前'}
function noticeCategory(n:NotificationNotice){return n.event.startsWith('waf_')?'WAF 防护':n.route==='ddns'?'动态域名':n.route==='certificates'?'证书管理':n.route==='proxies'?'反向代理':n.route==='settings'?'系统设置':'系统与安全'}
function noticeIcon(n:NotificationNotice){return n.event.startsWith('waf_')?ShieldOutline:n.route==='ddns'?CloudOutline:n.route==='certificates'?LockClosedOutline:n.route==='proxies'?SwapHorizontalOutline:n.route==='settings'?CogOutline:InformationCircleOutline}
function noticeTone(n:NotificationNotice){return /failure|ban|credential/.test(n.event)?'notice-danger':/success|ddns_ip_change/.test(n.event)?'notice-success':/expiry|block|scan|cc|frequent/.test(n.event)?'notice-warn':'notice-info'}
async function refreshNotifications(){
 const generation=++notificationGeneration
 notificationLoading.value=true;notificationError.value=false
 try{
  const data=await api.getNotifications(0,'all','',8);if(generation!==notificationGeneration||!layoutActive)return
  notificationRows.value=Array.isArray(data.rows)?data.rows.slice(0,8):[]
  notificationUnread.value=data.unread||0
 }catch{if(generation===notificationGeneration)notificationError.value=true}finally{if(generation===notificationGeneration)notificationLoading.value=false}
}
async function pollNotices(){if(!notificationLoading.value&&!notificationBusy.value)await refreshNotifications()}
function loadNotifications(show:boolean){notificationOpen.value=show;if(show)void refreshNotifications()}
function onInboxChanged(){if(!notificationBusy.value)void refreshNotifications()}
async function openNotice(n:NotificationNotice){
 if(notificationBusy.value)return
 notificationBusy.value=true;notificationGeneration++;notificationLoading.value=false
 try{
  const failure=await router.push(noticeTarget(n))
  if(failure&&!isNavigationFailure(failure,NavigationFailureType.duplicated))return
  notificationOpen.value=false
  if(!n.read_at){const result=await api.readNotifications([n.id]);notificationUnread.value=result.unread;window.dispatchEvent(new Event('fonu-inbox-changed'))}
  await refreshNotifications()
 }catch{notificationError.value=true;message.warning('消息跳转或已读状态更新失败，请重试')}finally{notificationBusy.value=false}
}
async function readAllNotices(){
 if(notificationBusy.value)return
 notificationBusy.value=true;notificationGeneration++;notificationLoading.value=false
 try{const result=await api.readAllNotifications();notificationUnread.value=result.unread;await refreshNotifications();window.dispatchEvent(new Event('fonu-inbox-changed'))}
 catch{notificationError.value=true;message.error('更新通知失败，请重试')}finally{notificationBusy.value=false}
}
async function openNoticePage(section:'inbox'|'push'){const failure=await router.push({name:'settings',query:{tab:'notify',section}});if(!failure||isNavigationFailure(failure,NavigationFailureType.duplicated))notificationOpen.value=false}
const activeKey = computed(() => {
  const name = route.name;
  return typeof name === "string" ? name : "dashboard";
});

const displayUsername = computed(() => routeAuthUsername.value.trim() || "管理员");

const userMenuOptions: DropdownOption[] = [
  { label: "外观设置", key: "appearance" },
  { label: "系统设置", key: "settings" },
  { label: "版本信息", key: "version" },
  { type: "divider", key: "settings-divider" },
  { label: "账户安全", key: "account" },
  { type: "divider", key: "account-divider" },
  { label: "退出登录", key: "logout" },
];

function handleMenu(key: string) {
  narrowExpanded.value=false;
  router.push({ name: key });
}

async function handleUserMenu(key: string) {
  if (['appearance','settings','version'].includes(key)) {
    await router.push({ name: 'settings', query: { tab: key === 'version' ? 'version' : 'general' } });
    return;
  }
  if (key === "account") {
    await router.push({name:'settings',query:{tab:'account'}});
    return;
  }
  if (key === "logout") {
    await api.logout();
    invalidateRouteAuth();
    message.success("已退出登录");
    router.push({ name: "login" });
  }
}

onMounted(() => {
  updateTimer=window.setTimeout(()=>void refreshVersion(),2500);
  updateInterval=window.setInterval(checkVisibleVersion,15*60_000);
  document.addEventListener('visibilitychange',checkVisibleVersion);
  window.addEventListener('focus',checkVisibleVersion);
  void refreshNotifications();notificationTimer=window.setInterval(()=>void pollNotices(),15000);
  window.addEventListener("fonu-inbox-changed",onInboxChanged);
  window.addEventListener("resize", updateViewport, { passive: true });
});

onUnmounted(() => {
  window.removeEventListener("fonu-inbox-changed",onInboxChanged);
  layoutActive = false;notificationGeneration++;if(notificationTimer!==undefined)window.clearInterval(notificationTimer);
  if (updateTimer !== undefined) window.clearTimeout(updateTimer);
  if (updateInterval !== undefined) window.clearInterval(updateInterval);
  document.removeEventListener('visibilitychange',checkVisibleVersion);
  window.removeEventListener('focus',checkVisibleVersion);
  window.removeEventListener("resize", updateViewport);
});
</script>

<style scoped>
.app-layout {
  height: 100%;
  min-height: 0;
  overflow: hidden;
  background: var(--fonu-bg);
}

.app-layout :deep(.n-layout-scroll-container) {
  min-height: 100%;
}

.app-sider {
  background: var(--fonu-bg-muted) !important;
  border-right: 1px solid var(--fonu-border) !important;
  height: 100%;
  min-height: 0;
}

.app-sider :deep(.n-layout-sider-scroll-container) {
  display: flex;
  flex-direction: column;
  overflow-x: hidden;
}

.brand {
  display: flex;
  align-items: center;
  gap: var(--fonu-space-3);
  padding: var(--fonu-space-5) var(--fonu-space-4);
  overflow: hidden;
  border-bottom: 1px solid var(--fonu-border);
  color: inherit;
  text-decoration: none;
  cursor: pointer;
  transition: background 0.15s ease;
}

.brand:hover {
  background: var(--fonu-bg-muted);
}

.brand--collapsed {
  justify-content: flex-start;
  padding: var(--fonu-space-4) 0 var(--fonu-space-4) var(--fonu-space-4);
}

.brand__logo {
  width: 32px;
  height: 32px;
  border-radius: 8px;
  object-fit: cover;
  flex-shrink: 0;
  box-shadow: none;
}

.brand__name {
  font-size: 18px;
  font-weight: 700;
  color: var(--fonu-text);
  line-height: 1.2;
}

.brand__tagline {
  font-size: 11px;
  color: var(--fonu-text-muted);
  margin-top: 2px;
  line-height: 1.3;
}

.app-menu {
  flex: 1;
  padding: var(--fonu-space-3);
}

.app-menu :deep(.n-menu-item) {
  margin-bottom: 2px;
}

.app-menu :deep(.n-menu-item-content) {
  border-radius: var(--fonu-radius-sm) !important;
}

.app-menu :deep(.n-menu-item-content--selected) {
  background: var(--fonu-brand-soft) !important;
  font-weight: 600;
}

.app-menu :deep(.n-menu-item-content--selected .n-menu-item-content-header),
.app-menu :deep(.n-menu-item-content--selected .n-menu-item-content-header *) {
  color: var(--fonu-brand-text) !important;
}

.app-menu :deep(.n-menu-item-content--selected .n-icon),
.app-menu :deep(.n-menu-item-content--selected .n-menu-item-content__icon) {
  color: var(--fonu-brand) !important;
}

.app-menu :deep(.n-menu-item-content--selected::before) {
  display: none !important;
}

.sider-footer{flex-shrink:0;padding:0;border-top:1px solid var(--fonu-border);min-width:0}
.sider-footer__version-chip{display:flex;align-items:center;justify-content:center;gap:6px;min-width:0;height:52px;padding:0 8px;box-sizing:border-box;color:var(--fonu-text-secondary);text-decoration:none;transition:background-color .15s;cursor:pointer}
.sider-footer__version-chip:hover{background:color-mix(in srgb,var(--fonu-text-secondary) 8%,transparent)}
.sider-footer__version-chip:focus-visible{outline:2px solid var(--fonu-brand);outline-offset:-3px}
.sider-footer__version{min-width:0;font-size:12px;line-height:1.4;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;font-variant-numeric:tabular-nums}
.sider-footer__channel{min-width:0;max-width:90px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;padding:2px 6px;border-radius:4px;background:color-mix(in srgb,var(--fonu-brand) 12%,transparent);color:var(--fonu-brand-text);font-size:10px;font-weight:500;line-height:1.5}
.sider-footer__update{flex-shrink:0;font-size:18px;color:#dc2626}
.sider-footer__info{font-size:18px}
.sider-footer--compact .sider-footer__version-chip{padding:0}
.app-main {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  background: var(--fonu-bg);
}

.topbar {
  flex-shrink: 0;
  height: var(--fonu-topbar-height);
  padding: 0 var(--fonu-space-5);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--fonu-space-4);
  background: var(--fonu-surface);
  border-bottom: 1px solid var(--fonu-border);
}

.topbar__datetime {
  font-size: 13px;
  color: var(--fonu-text-secondary);
}

.topbar__right {
  display: flex;
  align-items: center;
  gap: var(--fonu-space-4);
}

.user-btn {
  display: flex;
  align-items: center;
  gap: var(--fonu-space-3);
  padding: 0 var(--fonu-space-2);
}

.user-btn__icon,
.user-btn__chevron {
  font-size: 18px;
  color: var(--fonu-text-secondary);
}

.user-name {
  font-size: 14px;
  color: var(--fonu-text);
  max-width: 120px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.content {
  flex: 1;
  min-height: 0;
  padding: var(--fonu-space-5);
  overflow: auto;
}

.page-body {
  min-height: 100%;
}

@media (max-width: 768px) {
  .topbar,
  .content {
    padding-inline: var(--fonu-space-4);
  }

  .user-name,
  .topbar__workspace,
  .topbar__separator {
    display: none;
  }
}
.topbar__context { display: flex; align-items: center; gap: 8px; min-width: 0; font-size: 13px; }
.topbar__workspace, .topbar__separator { color: var(--fonu-text-muted); }
.topbar__page { color: var(--fonu-text); font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.app-main { min-width: 0; }
.app-layout--compact .app-menu { padding: 8px 0; }
.app-layout--compact .content { padding: 16px; }
.app-layout--compact .topbar { padding-inline: 16px; }
@media (prefers-reduced-motion: reduce) { .app-layout :deep(*) { scroll-behavior: auto; } }
.topbar__right { gap:4px; }
.user-avatar { display:inline-grid; place-items:center; width:26px; height:26px; border-radius:50%; background:var(--fonu-brand-soft); color:var(--fonu-brand); font-weight:600; }
.user-btn { margin-left:8px; }
.app-layout--compact .user-name,.app-layout--compact .user-btn__chevron { display:none; }
.app-main :deep(.n-layout-scroll-container) { min-height:0; }
.app-main > :deep(.n-layout-scroll-container) { display:flex; flex-direction:column; height:100%; overflow:hidden; }
.content > :deep(.n-layout-scroll-container) { min-height:0; }
.app-layout--compact .content { padding:12px; }
.app-sider { background:var(--fonu-chrome)!important; }
.app-layout--compact .app-menu { padding:12px 4px; }
.app-menu :deep(.n-menu-item-content) { border-radius:10px!important; }
.topbar__right { gap:6px; }
.topbar__right > :deep(.n-button) { border-radius:9px; }
.appearance-panel { width:min(310px,calc(100vw - 48px)); padding:4px; }
.appearance-panel p { margin:4px 0 12px; color:var(--fonu-text-muted); font-size:12px; }
.appearance-grid { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:8px; }
.appearance-grid button { min-width:0; padding:7px; border:1px solid var(--fonu-border); border-radius:9px; background:var(--fonu-surface); color:var(--fonu-text); text-align:left; cursor:pointer; }
.appearance-grid button[aria-pressed=true] { border-color:var(--preview-accent); box-shadow:0 0 0 1px var(--preview-accent); }
.appearance-preview { display:flex; gap:5px; height:42px; padding:5px; border-radius:5px; background:var(--fonu-bg); }
.appearance-preview > i { width:20%; background:var(--preview-accent); border-radius:3px; opacity:.85; }
.appearance-preview > span { flex:1; display:grid; gap:4px; grid-template-columns:1fr 1fr; }
.appearance-preview b { grid-column:1/-1; background:var(--preview-accent); border-radius:3px; opacity:.75; }
.appearance-preview em { background:var(--fonu-surface); border:1px solid var(--fonu-border); border-radius:3px; }
.appearance-label { display:flex; align-items:center; gap:5px; margin-top:5px; font-size:12px; }
.appearance-label i { width:9px;height:9px;border-radius:50%;background:var(--preview-accent); }
.appearance-check { margin-left:auto; color:var(--preview-accent);font-weight:bold; }

.rail-toggle { flex-shrink:0; display:grid; place-items:center; width:40px; height:40px; margin:4px auto 0; border:0; border-radius:9px; background:transparent; color:var(--fonu-text-secondary); font-size:20px; cursor:pointer; }
.rail-toggle:hover { background:var(--fonu-brand-soft); color:var(--fonu-brand-text); }
.app-layout--compact .app-menu { padding:4px 0; }
.app-layout--compact .app-menu :deep(.n-menu-item) { margin:4px 0; }
.app-layout--compact .app-menu :deep(.n-menu-item-content) { width:44px; height:42px; box-sizing:border-box; margin-inline:auto; padding:0!important; justify-content:center; }
.app-layout--compact .app-menu :deep(.n-menu-item-content__icon) { margin:0!important; width:20px!important; min-width:20px; flex:0 0 20px; }
.app-layout--compact .app-menu :deep(.n-menu-item-content-header) { display:none; }
.app-layout--compact .app-menu :deep(.n-menu-item-content::before) { inset:0; }
.rail-toggle:focus-visible { outline:2px solid var(--fonu-brand); outline-offset:2px; }
.side-nav{flex:1;display:flex;flex-direction:column;gap:4px;padding:8px;min-height:0;overflow-y:auto;overflow-x:hidden}
.side-nav button,.nav-toggle{display:flex;align-items:center;gap:12px;min-height:40px;padding:0 12px;border:0;border-radius:8px;background:transparent;color:var(--fonu-text-secondary);cursor:pointer;white-space:nowrap;text-align:left}
.side-nav button[aria-current=page]{background:var(--fonu-brand-soft);color:var(--fonu-brand-text);font-weight:600}
.side-nav button:hover,.nav-toggle:hover{background:var(--fonu-brand-soft);color:var(--fonu-brand-text)}
.side-nav button :deep(.n-icon),.nav-toggle :deep(.n-icon){font-size:20px;flex:0 0 20px;display:grid;place-items:center}
.app-layout--compact .side-nav{padding:8px 0;align-items:center}
.app-layout--compact .side-nav button,.app-layout--compact .nav-toggle{width:42px;padding:0;justify-content:center}
.nav-toggle{flex-shrink:0;margin:6px 8px 10px;justify-content:center;border:1px solid var(--fonu-border)}
.app-layout--compact .nav-toggle{margin:6px auto 10px}
.notification-pop{padding:4px;display:flex;flex-direction:column}
.notification-pop small,.notification-pop p{color:var(--fonu-text-secondary);margin:4px 0;font-size:12px}
.topbar { background:var(--fonu-chrome); }
.app-sider :deep(.n-layout-sider-scroll-container) { background:var(--fonu-chrome); }
.appearance-preview { background:var(--preview-bg); border:1px solid var(--preview-border); }
.appearance-preview > i { background:var(--preview-chrome); border:1px solid var(--preview-border); border-left:3px solid var(--preview-accent); opacity:1; }
.appearance-preview b { background:var(--preview-accent); }
.appearance-preview em { background:var(--preview-surface); border-color:var(--preview-border); }
/* Embedded fnOS window: comfortable icon-and-label navigation, no duplicate brand. */
.app-layout--fpk { display:flex; width:100%; height:100%; height:100dvh; min-height:0; overflow:hidden; }
.app-layout--fpk .app-sider { position:relative; z-index:2; box-shadow:none; flex-shrink:0; height:100%; overflow:visible; }
.app-layout--fpk .app-sider :deep(.n-layout-sider-scroll-container) { height:100%; min-height:0; overflow:hidden; }
.app-layout--fpk .app-main { display:flex; flex:1 1 0; flex-direction:column; margin-left:0; min-width:0; min-height:0; height:100%; overflow:hidden; }
.app-layout--fpk .side-nav button { flex-shrink:0; }
.app-layout--fpk .side-nav { padding:20px 12px 12px; gap:7px; }
.app-layout--fpk .side-nav button { justify-content:flex-start; padding:0 14px; min-height:43px; font:inherit; font-size:14px; font-weight:500; gap:11px; color:var(--fonu-text); }
.app-layout--fpk .side-nav button :deep(.n-icon) { font-size:19px; flex-basis:20px; }
.app-layout--fpk .side-nav button[aria-current=page] {color:var(--fonu-brand-text);font-weight:600;}
.app-layout--fpk.app-layout--compact .side-nav { padding:16px 0; gap:7px; }
.app-layout--fpk.app-layout--compact .side-nav button { width:42px; padding:0; justify-content:center; }

.app-layout--fpk .app-sider :deep(.n-layout-toggle-bar) { z-index:3; }
.app-layout--fpk .topbar { justify-content:space-between; padding-inline:16px; height:44px; box-sizing:border-box; gap:8px; }
.app-layout--fpk .topbar__page { font-size:14px; }
.app-layout--fpk .content { flex:1 1 0; width:100%; min-width:0; min-height:0; padding:16px; overflow:auto; overscroll-behavior:contain; scrollbar-gutter:stable; }
.app-layout--fpk .page-body { min-height:0; min-width:0; }
.app-layout--fpk :deep(.page-header) { margin-bottom:14px; padding-bottom:12px; gap:10px; }
.app-layout--fpk :deep(.page-header__title) { font-size:22px; }
.app-layout--fpk :deep(.page-header__desc) { font-size:13px; margin-top:4px; }
.app-layout--fpk :deep(.dashboard-v6 .workspace-grid) { grid-template-columns:minmax(0,1fr) minmax(0,min(34%,380px)); }
@media(max-width:900px){.app-layout--fpk :deep(.dashboard-v6 .workspace-grid){grid-template-columns:minmax(0,1fr);}}
.app-layout--fpk :deep(.settings-navigation) { gap:4px; padding:6px; }
.app-layout--fpk :deep(.settings-nav-item) { flex-direction:column; min-height:50px; font-size:12px; gap:4px; }
.app-layout--fpk :deep(.settings-nav-item .n-icon) { font-size:18px; }
@media(max-width:760px) {
  .app-layout--fpk .content { padding:10px; }
  .app-layout--fpk .topbar { padding-inline:10px; }
  .app-layout--fpk :deep(.settings-nav-item) { font-size:12px; }
  .app-layout--fpk :deep(.settings-nav-item .n-icon) { font-size:16px; }
}
.notification-bell{position:relative;display:inline-flex;align-items:center}.notification-badge{position:absolute;top:-7px;right:-11px;min-width:15px;height:15px;border-radius:10px;background:var(--fonu-error);color:white;font-size:10px;font-weight:600;line-height:15px;text-align:center;padding:0 3px;pointer-events:none}
.notification-pop{width:min(360px,calc(100vw - 48px));gap:10px}.notification-head,.notice-tabs{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:4px 6px}.notice-tabs{justify-content:flex-start;flex-wrap:wrap}.notice-tabs>:last-child{margin-left:auto}.notification-list{max-height:min(420px,55vh);overflow:auto;overscroll-behavior:contain}.notice-row{display:flex;width:100%;align-items:flex-start;gap:10px;text-align:left;padding:12px 6px;border:0;border-top:1px solid var(--fonu-border);background:transparent;color:var(--fonu-text);cursor:pointer;font:inherit;border-radius:6px}.notice-row:hover,.notice-row:focus-visible,.notice-row.notice-new{background:var(--fonu-bg-muted)}.notice-row:disabled{cursor:wait}.notice-icon{flex:0 0 34px;height:34px;display:grid;place-items:center;border-radius:8px;background:var(--fonu-bg-muted);color:var(--fonu-text-secondary)}.notice-icon.notice-danger{color:var(--fonu-error)}.notice-icon.notice-success{color:var(--fonu-brand)}.notice-icon.notice-warn{color:var(--fonu-warning,var(--fonu-text-secondary))}.notice-body{flex:1;min-width:0;display:flex;flex-direction:column}.notice-title{display:flex;align-items:center;gap:6px;justify-content:space-between}.notice-dot{height:7px;width:7px;border-radius:50%;background:var(--fonu-brand);flex-shrink:0}.notice-arrow{align-self:center;color:var(--fonu-text-secondary);flex-shrink:0}.notification-pop .notice-detail{white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.5}.notice-more{display:block;margin:8px auto}.notice-footer{border-top:1px solid var(--fonu-border)}.notification-list>p{padding:16px;text-align:center}

.phone-nav button { min-height:46px; font-size:15px; }
.phone-version {
  display:flex; align-items:center; gap:10px; width:100%; min-width:0;
  min-height:46px; box-sizing:border-box; padding:0 12px; border-radius:8px;
  text-decoration:none; color:var(--fonu-text-secondary); font-size:13px;
}
.phone-version:active,.phone-version:focus-visible { background:var(--fonu-bg-muted); }
.phone-version__number { flex:1; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }
.phone-version__badge {
  flex:none; padding:2px 8px; border-radius:12px; font-size:12px; font-weight:600;
  color:var(--fonu-brand-text); background:var(--fonu-brand-soft);
}
@media(max-width:700px) {
  .app-layout.app-layout--compact .topbar { padding-inline:6px; gap:4px; height:52px; }
  .topbar__context,.topbar__right { gap:2px; }
  .topbar__right { flex-shrink:0; }
  .topbar__right .user-btn { margin:0; padding-inline:6px; }
  .app-layout.app-layout--compact .content { padding:10px 10px max(12px,env(safe-area-inset-bottom)); }
  .notification-pop,.appearance-panel { width:100%; box-sizing:border-box; padding:0; }
  .notice-body { min-width:0; overflow-wrap:anywhere; }
  .app-main,.content,.page-body { min-width:0; max-width:100%; box-sizing:border-box; }
}
@media(max-width:420px) { .topbar__right [title="GitHub 项目"] { display:none; } }

</style>
