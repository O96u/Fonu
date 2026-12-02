<template>
  <component :is="embedded ? 'div' : NLayout" v-bind="embedded ? {} : { hasSider: true }" class="app-layout" :class="{ 'app-layout--compact': collapsed, 'app-layout--fpk': embedded }">
    <n-layout-sider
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
          :class="{'sider-footer__version-chip--update':hasUpdate}"
          :to="{name:'settings',query:{tab:'version'}}"
          :title="versionTitle" :aria-label="versionTitle" data-testid="sidebar-version">
          <span class="sider-footer__icon"><n-icon :component="hasUpdate?CloudDownloadOutline:InformationCircleOutline"/><span v-if="hasUpdate&&collapsed" class="sider-footer__update-dot"/></span>
          <span v-if="!collapsed" class="sider-footer__body">
            <span class="sider-footer__top"><strong class="sider-footer__version">v{{appVersion}}</strong><span v-if="hasUpdate" class="sider-footer__update-dot" aria-label="有新版本"/></span>
            <span class="sider-footer__channel">{{channelLabel}}</span>
            <span v-if="hasUpdate&&latest" class="sider-footer__status sider-footer__status--update">v{{latest.version}} 可更新</span>
            <span v-else class="sider-footer__status">{{statusLabel}}</span>
          </span>
          <n-icon v-if="!collapsed" class="sider-footer__chevron" :component="ChevronForwardOutline"/>
        </router-link>
      </div>
    </n-layout-sider>

    <component :is="embedded ? 'section' : NLayout" class="app-main">
      <header class="topbar">
        <div class="topbar__context"><span class="topbar__page">{{ route.name === 'dashboard' ? '仪表盘' : route.meta.title }}</span></div>
        <div class="topbar__right">
          <n-button v-if="embedded" tag="a" :href="standaloneUrl" target="_blank" rel="noopener noreferrer" quaternary circle title="独立网页打开" aria-label="独立网页打开"><template #icon><n-icon :component="OpenOutline"/></template></n-button>
          <n-popover trigger="click" placement="bottom-end" :show-arrow="false">
            <template #trigger><n-button quaternary circle aria-label="主题颜色" title="主题颜色" class="theme-trigger"><template #icon><n-icon :component="ColorPaletteOutline" /></template></n-button></template>
            <div class="appearance-panel"><strong>外观设置</strong><p>主题颜色 · 即时预览与自动保存</p>
              <div class="appearance-grid"><button v-for="preset in themePresets" :key="preset.value" type="button" :aria-pressed="themeAccent === preset.value" @click="setThemeAccent(preset.value)" :style="{ '--preview-accent': previewTheme(preset.value, isDark).brandText, '--preview-bg': previewTheme(preset.value, isDark).bg, '--preview-chrome': previewTheme(preset.value, isDark).chrome, '--preview-surface': previewTheme(preset.value, isDark).surface, '--preview-border': previewTheme(preset.value, isDark).border }">
                <span class="appearance-preview"><i/><span><b/><em/><em/></span></span>
                <span class="appearance-label"><i/>{{ preset.label }}<span v-if="themeAccent === preset.value" class="appearance-check">✓</span></span>
              </button></div>
            </div>
          </n-popover>
          <n-dropdown trigger="click" :options="modeOptions" @select="setThemeMode"><n-button quaternary circle aria-label="主题模式" title="主题模式"><template #icon><n-icon :component="isDark ? MoonOutline : SunnyOutline" /></template></n-button></n-dropdown>
          <n-popover trigger="click" placement="bottom-end" @update:show="loadNotifications"><template #trigger><n-button quaternary circle aria-label="通知" title="通知"><template #icon><span class="notification-bell"><n-icon :component="NotificationsOutline"/><span v-if="notificationUnread" class="notification-badge" :aria-label="notificationUnread+' 条未读'">{{notificationUnread>99?'99+':notificationUnread}}</span></span></template></n-button></template><div class="notification-pop"><div class="notification-head"><strong>消息通知</strong><n-button text size="tiny" @click="refreshNotifications(true)">刷新</n-button></div><p v-if="notificationLoading&&!notificationRows.length">正在获取消息…</p><p v-if="notificationError">读取或更新失败，请重试。</p><div class="notification-list"><router-link v-for="n in notificationRows" :key="n.id" :to="noticeTarget(n)" :class="{'notice-new':openedUnread.has(n.id)}"><div class="notice-title"><strong>{{n.title}}</strong><span v-if="openedUnread.has(n.id)" class="notice-dot"/></div><small class="notice-detail">{{n.detail}}</small><small>{{noticeTime(n.at)}}</small></router-link><p v-if="!notificationLoading&&!notificationRows.length">暂无消息</p></div><router-link class="notification-settings" :to="{name:'settings',query:{tab:'notify'}}">通知事件与推送设置</router-link></div></n-popover>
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

      <n-modal
        v-model:show="usernameModalOpen"
        preset="card"
        title="修改用户名"
        class="user-account-modal"
        :style="{ width: 'min(420px, calc(100vw - 32px))' }"
        :mask-closable="!changingUsername"
      >
        <n-form
          label-placement="top"
          :show-feedback="false"
          class="user-account-form"
        >
          <n-form-item label="新用户名">
            <n-input
              v-model:value="usernameForm.new_username"
              autocomplete="username"
            />
          </n-form-item>
          <n-form-item label="当前密码">
            <n-input
              v-model:value="usernameForm.password"
              type="password"
              show-password-on="click"
              autocomplete="current-password"
              placeholder="验证身份"
            />
          </n-form-item>
        </n-form>
        <template #footer>
          <n-space justify="end">
            <n-button
              :disabled="changingUsername"
              @click="usernameModalOpen = false"
              >取消</n-button
            >
            <n-button
              type="primary"
              :loading="changingUsername"
              :disabled="!usernameChanged"
              @click="submitUsername"
            >
              保存
            </n-button>
          </n-space>
        </template>
      </n-modal>

      <n-modal
        v-model:show="passwordModalOpen"
        preset="card"
        title="修改密码"
        class="user-account-modal"
        :style="{ width: 'min(420px, calc(100vw - 32px))' }"
        :mask-closable="!changingPassword"
      >
        <n-form
          label-placement="top"
          :show-feedback="false"
          class="user-account-form"
        >
          <n-form-item label="当前密码">
            <n-input
              v-model:value="passwordForm.old_password"
              type="password"
              show-password-on="click"
              autocomplete="current-password"
            />
          </n-form-item>
          <n-form-item label="新密码">
            <n-input
              v-model:value="passwordForm.new_password"
              type="password"
              show-password-on="click"
              autocomplete="new-password"
            />
          </n-form-item>
          <n-form-item label="确认新密码">
            <n-input
              v-model:value="passwordForm.confirm_password"
              type="password"
              show-password-on="click"
              autocomplete="new-password"
            />
          </n-form-item>
        </n-form>
        <template #footer>
          <n-space justify="end">
            <n-button
              :disabled="changingPassword"
              @click="passwordModalOpen = false"
              >取消</n-button
            >
            <n-button
              type="primary"
              :loading="changingPassword"
              @click="submitPassword"
              >保存</n-button
            >
          </n-space>
        </template>
      </n-modal>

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
import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import {
  NButton,
  NDropdown,
  NForm,
  NFormItem,
  NIcon,
  NInput,
  NLayout,
  NLayoutContent,
  NLayoutSider,
  NModal,
  NPopover,
  NSpace,
  useMessage,
  type DropdownOption,
} from "naive-ui";
import {
  ChevronDownOutline,
  ChevronForwardOutline,
  CloudDownloadOutline,
  InformationCircleOutline,
  CloudOutline,
  CogOutline,
  DocumentTextOutline,
  GitNetworkOutline,
  ShieldOutline,
  GridOutline,
  LockClosedOutline,
  LogoGithub,
  MoonOutline,
  OpenOutline,
  ColorPaletteOutline,
  NotificationsOutline,
  SunnyOutline,
  SwapHorizontalOutline,
} from "@vicons/ionicons5";
import { api } from "../api/client";
import type {NotificationNotice} from "../api/types";
import { routeAuthStatus, invalidateRouteAuth } from "../router";
import { GITHUB_REPO_URL } from "../constants/app";
import { useTheme, themePresets, previewTheme } from "../composables/useTheme";
import { useVersionUpdate } from "../composables/useVersionUpdate";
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
const standaloneUrl = window.location.href;
const viewportWidth = ref(window.innerWidth);
const compactViewport = computed(() => viewportWidth.value < (embedded ? 800 : 1000));
const navigationStorageKey = embedded ? 'fonu-fpk-nav-collapsed' : 'fonu-nav-collapsed';
function readNavigation(): boolean | null { try { const v = localStorage.getItem(navigationStorageKey); return v === null ? null : v === 'true' } catch { return null } }
const manualCollapsed = ref<boolean | null>(readNavigation());
const collapsed = computed(() => manualCollapsed.value ?? compactViewport.value);
function setNavigation(value: boolean) { manualCollapsed.value = value; try { localStorage.setItem(navigationStorageKey, String(value)) } catch { /* storage unavailable */ } }
function updateViewport() { viewportWidth.value = window.innerWidth; }

const {currentVersion:appVersion,latest,hasUpdate,channelLabel,statusLabel,refreshVersion}=useVersionUpdate();
const versionTitle=computed(()=>hasUpdate.value&&latest.value?`当前 v${appVersion.value}，有新版本 v${latest.value.version}，查看更新日志`:`当前 v${appVersion.value} · ${channelLabel.value} · ${statusLabel.value}`);
const adminUsername = ref("");
const usernameModalOpen = ref(false);
const passwordModalOpen = ref(false);
const changingUsername = ref(false);
const changingPassword = ref(false);
const usernameForm = reactive({ new_username: "", password: "" });
const passwordForm = reactive({
  old_password: "",
  new_password: "",
  confirm_password: "",
});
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
const openedUnread=ref(new Set<number>()),notificationOpen=ref(false)
let notificationTimer:number|undefined
let notificationGeneration=0
function noticeTime(at:string){const d=new Date(at);return Number.isNaN(d.getTime())?at:d.toLocaleString('zh-CN',{hour12:false})}
function noticeTarget(n:NotificationNotice){
 if(n.event==='waf_block')return {name:'logs',query:{tab:'waf'}}
 if(n.event==='waf_ban')return {name:'security',query:{tab:'events'}}
 return {name:['ddns','certificates','proxies','logs','security'].includes(n.route)?n.route:'logs'}
}
async function refreshNotifications(mark=false){
 const generation=++notificationGeneration
 notificationLoading.value=true;notificationError.value=false
 try{
  const data=await api.getNotifications();if(generation!==notificationGeneration||!layoutActive)return
  notificationRows.value=Array.isArray(data.rows)?data.rows:[];notificationUnread.value=data.unread||0
  if(mark&&notificationOpen.value&&notificationRows.value.length){
   openedUnread.value=new Set(notificationRows.value.filter(n=>!n.read_at).map(n=>n.id))
   if(notificationUnread.value){await api.readNotifications(notificationRows.value[0].id);if(generation===notificationGeneration){notificationUnread.value=0;const readAt=new Date().toISOString();notificationRows.value=notificationRows.value.map(n=>({...n,read_at:n.read_at||readAt}))}}
  }
 }catch{if(generation===notificationGeneration)notificationError.value=true}finally{if(generation===notificationGeneration)notificationLoading.value=false}
}
function loadNotifications(show:boolean){notificationOpen.value=show;if(show){openedUnread.value=new Set();void refreshNotifications(true)}else{openedUnread.value=new Set()}}
const activeKey = computed(() => {
  const name = route.name;
  return typeof name === "string" ? name : "dashboard";
});

const displayUsername = computed(() => adminUsername.value.trim() || "管理员");

const usernameChanged = computed(
  () =>
    usernameForm.new_username.trim() !== "" &&
    usernameForm.new_username.trim() !== adminUsername.value,
);

const userMenuOptions: DropdownOption[] = [
  { label: "外观设置", key: "appearance" },
  { label: "系统设置", key: "settings" },
  { label: "版本信息", key: "version" },
  { type: "divider", key: "settings-divider" },
  { label: "修改用户名", key: "username" },
  { label: "修改密码", key: "password" },
  { type: "divider", key: "account-divider" },
  { label: "退出登录", key: "logout" },
];

function handleMenu(key: string) {
  router.push({ name: key });
}

async function loadAuthProfile() {
  try {
    const status = await routeAuthStatus();
    if (status.username) {
      adminUsername.value = status.username;
      usernameForm.new_username = status.username;
    }
  } catch {
    // ignore
  }
}

function openUsernameModal() {
  usernameForm.new_username = adminUsername.value;
  usernameForm.password = "";
  usernameModalOpen.value = true;
}

function openPasswordModal() {
  passwordForm.old_password = "";
  passwordForm.new_password = "";
  passwordForm.confirm_password = "";
  passwordModalOpen.value = true;
}

async function submitUsername() {
  const newUsername = usernameForm.new_username.trim();
  if (!newUsername) {
    message.warning("请填写登录用户名");
    return;
  }
  if (!usernameForm.password) {
    message.warning("修改用户名需填写当前密码");
    return;
  }
  changingUsername.value = true;
  try {
    await api.changeUsername(usernameForm.password, newUsername);
    adminUsername.value = newUsername;
    usernameForm.new_username = newUsername;
    usernameForm.password = "";
    usernameModalOpen.value = false;
    message.success("用户名已更新");
  } catch (error) {
    message.error(error instanceof Error ? error.message : "更新用户名失败");
  } finally {
    changingUsername.value = false;
  }
}

async function submitPassword() {
  if (!passwordForm.old_password || !passwordForm.new_password) {
    message.warning("请填写当前密码和新密码");
    return;
  }
  if (passwordForm.new_password !== passwordForm.confirm_password) {
    message.warning("两次输入的新密码不一致");
    return;
  }
  changingPassword.value = true;
  try {
    await api.changePassword(
      passwordForm.old_password,
      passwordForm.new_password,
    );
    passwordForm.old_password = "";
    passwordForm.new_password = "";
    passwordForm.confirm_password = "";
    passwordModalOpen.value = false;
    invalidateRouteAuth();
    message.success("密码已更新");
  } catch (error) {
    message.error(error instanceof Error ? error.message : "更新密码失败");
  } finally {
    changingPassword.value = false;
  }
}

async function handleUserMenu(key: string) {
  if (['appearance','settings','version'].includes(key)) {
    await router.push({ name: 'settings', query: { tab: key === 'version' ? 'version' : 'general' } });
    return;
  }
  if (key === "username") {
    openUsernameModal();
    return;
  }
  if (key === "password") {
    openPasswordModal();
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
  loadAuthProfile();
  void refreshNotifications();notificationTimer=window.setInterval(()=>{if(!notificationOpen.value&&!notificationLoading.value)void refreshNotifications()},15000);
  window.addEventListener("resize", updateViewport, { passive: true });
});

onUnmounted(() => {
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

.sider-footer{flex-shrink:0;padding:10px 12px;border-top:1px solid var(--fonu-border);min-width:0}
.sider-footer__version-chip{display:flex;align-items:center;gap:8px;min-width:0;padding:8px;border:1px solid var(--fonu-border);border-radius:9px;background:var(--fonu-surface);color:var(--fonu-text-secondary);text-decoration:none;transition:background .15s,border-color .15s}
.sider-footer__version-chip:hover{background:var(--fonu-brand-soft);border-color:var(--fonu-brand)}
.sider-footer__version-chip:focus-visible{outline:2px solid var(--fonu-brand);outline-offset:2px}
.sider-footer__icon{position:relative;display:grid;place-items:center;flex:0 0 27px;height:27px;border-radius:7px;background:var(--fonu-bg-muted);font-size:17px;color:var(--fonu-text-secondary)}
.sider-footer__body{display:grid;gap:3px;flex:1;min-width:0}
.sider-footer__top{display:flex;align-items:center;gap:5px;min-width:0}
.sider-footer__version{font-size:12px;font-weight:600;line-height:1.35;color:var(--fonu-text);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-variant-numeric:tabular-nums}
.sider-footer__channel,.sider-footer__status{font-size:10px;line-height:1.4;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
.sider-footer__status{color:var(--fonu-text-secondary)}
.sider-footer__chevron{font-size:12px;flex-shrink:0;color:var(--fonu-text-muted)}
.sider-footer__version-chip--update{border-color:color-mix(in srgb,var(--fonu-brand) 45%,var(--fonu-border));background:var(--fonu-brand-soft)}
.sider-footer__version-chip--update .sider-footer__icon,.sider-footer__status--update{color:var(--fonu-brand-text);font-weight:600}
.sider-footer__update-dot{width:7px;height:7px;flex:0 0 7px;border-radius:50%;background:var(--fonu-brand);box-shadow:0 0 0 2px var(--fonu-brand-soft)}
.sider-footer--compact{padding:8px 6px}
.sider-footer--compact .sider-footer__version-chip{justify-content:center;padding:6px 0}
.sider-footer--compact .sider-footer__update-dot{position:absolute;right:-2px;top:-2px}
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

.user-account-form :deep(.n-form-item) {
  margin-bottom: var(--fonu-space-4);
}

.user-account-form :deep(.n-form-item:last-child) {
  margin-bottom: 0;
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
@media(max-width:600px) { .app-layout:not(.app-layout--compact) .app-sider { position:absolute; z-index:20; box-shadow:var(--fonu-shadow-md); } .app-layout:not(.app-layout--compact) .app-main { margin-left:56px; } }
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
.notification-pop{width:min(300px,calc(100vw - 48px));padding:4px;display:flex;flex-direction:column;gap:10px}
.notification-pop a{display:flex;flex-direction:column;color:var(--fonu-brand-text);text-decoration:none;padding:8px;border-top:1px solid var(--fonu-border)}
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
.app-layout--fpk .sider-footer { padding:12px; }
.app-layout--fpk .sider-footer--compact { padding:8px 6px; }
.app-layout--fpk .sider-footer:not(.sider-footer--compact){padding:10px 8px;}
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
.notification-bell{position:relative;display:inline-flex;align-items:center}.notification-badge{position:absolute;top:-7px;right:-11px;min-width:15px;height:15px;border-radius:10px;background:var(--fonu-error);color:white;font-size:10px;font-weight:600;line-height:15px;text-align:center;padding:0 3px;pointer-events:none}.notification-pop{width:min(360px,calc(100vw - 48px));gap:8px}.notification-head{display:flex;align-items:center;justify-content:space-between;padding:4px 6px}.notification-list{max-height:min(400px,60vh);overflow:auto}.notification-list a{color:var(--fonu-text);padding:10px 8px;border-top:1px solid var(--fonu-border);border-radius:6px}.notification-list a:hover,.notification-list a.notice-new{background:var(--fonu-bg-muted)}.notice-title{display:flex;align-items:center;gap:6px;justify-content:space-between}.notice-dot{height:7px;width:7px;border-radius:50%;background:var(--fonu-brand);flex-shrink:0}.notification-pop .notice-detail{white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.5}.notification-settings{font-size:12px}
</style>
