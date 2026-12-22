<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { NButton } from 'naive-ui'
import { GITHUB_RELEASES_URL, GITHUB_REPO_URL } from '../constants/app'
import logoImg from '../assets/brand/logo.png'
import pichostImg from '../assets/brand/pichost.png'
import { normalizeVersion, renderReleaseMarkdown } from '../utils/version'
import { useVersionUpdate } from '../composables/useVersionUpdate'
import FonuCard from './FonuCard.vue'

const SHOW_COUNT = 5
const {currentVersion,notes,fromGitHub,checking,checkFailed,latest,hasUpdate,statusLabel,refreshVersion}=useVersionUpdate()
function sameVersion(a:string,b:string){return normalizeVersion(a)===normalizeVersion(b)}
const renderedNotes=computed(()=>notes.value.map(item=>({...item,html:renderReleaseMarkdown(item.markdown)})))
const currentIsOlder=computed(()=>notes.value.length>SHOW_COUNT&&sameVersion(notes.value[notes.value.length-1]?.version??'',currentVersion.value))
onMounted(()=>void refreshVersion())
</script>

<template>
  <div class="about-workspace">
  <FonuCard class="about-card" data-testid="fonu-about">
    <div class="about-brand">
      <img :src="logoImg" alt="" width="64" height="64" class="about-logo"/>
      <div><h2>Fonu</h2><p>让 NAS 访问更简单</p></div>
    </div>
    <div class="about-intro">
      <p>Fonu 是一款专为飞牛 fnOS 打造的轻量级开源反向代理管理工具。集成动态域名解析（DDNS）、HTTPS 证书管理、WAF 安全防护及 FRP 内网穿透，帮助用户轻松实现内网服务的域名访问与统一管理。</p>
      <p>采用 Go 原生反向代理架构，提供简洁直观的可视化管理界面，让服务配置、证书续签、安全防护与日常运维更加便捷。</p>
      <p>Fonu 致力于让家庭 NAS 与个人服务器的管理更简单，让每一项服务都能便捷地访问与管理。</p>
    </div>
    <div class="about-links">
      <a :href="GITHUB_REPO_URL" target="_blank" rel="noopener noreferrer">GitHub 项目</a>
      <a :href="GITHUB_REPO_URL+'/issues'" target="_blank" rel="noopener noreferrer">问题反馈</a>
      <a :href="GITHUB_REPO_URL+'/blob/v3/LICENSE'" target="_blank" rel="noopener noreferrer">开源协议 · GPL-3.0</a>
    </div>
  </FonuCard>
  <section class="other-apps" data-testid="developer-apps">
    <div class="other-apps__head">
      <h3>开发者的其他应用</h3>
      <p>同一位开发者为 fnOS 打造的小工具</p>
    </div>
    <div class="other-apps__grid">
      <article class="other-app">
        <img :src="pichostImg" alt="" width="52" height="52" class="other-app__icon"/>
        <div class="other-app__title">
          <strong>PicHost</strong>
          <span>已上架应用市场</span>
        </div>
        <p>轻量自托管图床，支持拖拽上传、图库管理、本地 / S3 / Telegram 存储和 API 接入。</p>
        <a href="https://muxui.com/projects/pichost/" target="_blank" rel="noopener noreferrer">查看详情 →</a>
      </article>
    </div>
  </section>
  <FonuCard title="版本信息" class="version-card">
    <div class="version-card__bar">
      <div class="version-card__current">
        <span class="version-card__current-label">当前版本</span>
        <span class="version-card__current-value">v{{ currentVersion }}</span>
        <span v-if="hasUpdate && latest" class="version-card__badge version-card__badge--update">有新版本 v{{ latest.version }}</span>
        <span v-else class="version-card__badge">{{ statusLabel }}</span>
      </div>
      <div class="version-card__actions">
        <n-button size="small" :loading="checking" @click="refreshVersion(true)">检查更新</n-button>
        <a v-if="hasUpdate && latest" class="version-card__update-link" :href="latest.url" target="_blank" rel="noreferrer">前往 GitHub 查看</a>
      </div>
    </div>

    <p class="version-card__hint">{{ fromGitHub ? '仅检查当前版本所属发布线。' : checkFailed ? '暂未确认最新版本，请稍后重新检查。' : '正在获取版本信息。' }}</p>
  </FonuCard>
  <FonuCard title="更新日志" subtitle="最近五个版本的发布说明，点击版本展开查看。" class="version-card version-card--history">
    <template #header><a class="version-card__update-link" :href="GITHUB_RELEASES_URL" target="_blank" rel="noopener noreferrer">全部版本 →</a></template>
    <p v-if="!notes.length" class="version-card__hint">{{ checking ? '正在读取 GitHub 更新说明…' : '暂无可用的更新说明，请重新检查或前往 GitHub 查看。' }}</p>
    <ol v-else class="version-card__list">
      <li v-for="item in renderedNotes" :key="item.version" class="version-card__item">
        <details class="version-card__release" data-testid="release-entry">
          <summary class="version-card__item-head">
            <span class="version-card__tag">v{{ item.version }}</span>
            <span v-if="item.date" class="version-card__date">{{ item.date }}</span>
            <span v-if="sameVersion(item.version, currentVersion)" class="version-card__badge">当前版本</span>
            <span class="version-card__chevron" aria-hidden="true"></span>
          </summary>
          <div class="version-card__md" v-html="item.html" />
          <a class="version-card__more" :href="item.url" target="_blank" rel="noopener noreferrer">在 GitHub 查看此版本 →</a>
        </details>
      </li>
    </ol>

    <p v-if="currentIsOlder" class="version-card__hint">当前版本早于最近五次，已附在列表末尾。</p>
    <p class="version-card__hint">{{ fromGitHub ? '更新说明来自 GitHub Releases；仅检查当前版本所属发布线。' : checkFailed ? '暂未确认当前发布线最新版本；如有上次成功获取的说明则继续展示，可手动重新检查。' : '正在获取更新说明，暂不代表最新版本。' }}</p>
  </FonuCard>
  </div>
</template>

<style scoped>
.version-card__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 0;
  min-width: 0;
  flex-wrap:wrap;
}

.version-card__actions { display:flex; align-items:center; gap:12px; margin-left:auto; flex-wrap:wrap; }

.version-card__current {
  display: flex;
  flex-wrap:wrap;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.version-card__update-link {
  flex-shrink: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--fonu-brand);
  text-decoration: none;
  white-space: nowrap;
}

.version-card__update-link:hover {
  text-decoration: underline;
}

.version-card__current-label {
  font-size: 13px;
  color: var(--fonu-text-muted);
}

.version-card__current-value {
  font-size: 20px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  color: var(--fonu-text);
}

.version-card__list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0;
}

.version-card__item + .version-card__item {
  border-top: 1px solid var(--fonu-border);
}

.version-card__item-head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  cursor: pointer;
  list-style: none;
  padding: 12px 0;
}
.version-card__item-head::-webkit-details-marker{display:none}
.version-card__item-head:focus-visible{outline:2px solid var(--fonu-brand);outline-offset:2px;border-radius:4px}
.version-card__chevron{width:7px;height:7px;margin-left:auto;border-right:1.5px solid var(--fonu-text-secondary);border-bottom:1.5px solid var(--fonu-text-secondary);transform:rotate(45deg);margin-right:4px}
.version-card__release[open] .version-card__chevron{transform:rotate(225deg)}
.version-card__release[open]{padding-bottom:12px}

.version-card__tag {
  font-weight: 650;
  color: var(--fonu-text);
  text-decoration: none;
}

.version-card__tag:hover {
  color: var(--fonu-brand);
}

.version-card__date {
  font-size: 12px;
  color: var(--fonu-text-muted);
}

.version-card__badge {
  font-size: 11px;
  line-height: 1;
  padding: 3px 8px;
  border-radius: 999px;
  color: var(--fonu-brand);
  background: var(--fonu-brand-soft, rgba(16, 185, 129, 0.12));
  white-space: nowrap;
}

.version-card__badge--update {
  color: #e11d48;
  background: color-mix(in srgb, #ef4444 12%, transparent);
}

.version-card__md {
  min-width: 0;
  overflow-wrap: anywhere;
  margin-top: 8px;
  color: var(--fonu-text-secondary);
  font-size: 13px;
  line-height: 1.65;
}

.version-card__md :deep(h1),
.version-card__md :deep(h2),
.version-card__md :deep(h3),
.version-card__md :deep(h4) {
  margin: 10px 0 4px;
  font-size: 13px;
  font-weight: 650;
  color: var(--fonu-text);
}

.version-card__md :deep(p) {
  margin: 6px 0;
}

.version-card__md :deep(ul),
.version-card__md :deep(ol) {
  margin: 6px 0;
  padding-left: 18px;
}

.version-card__md :deep(li + li) {
  margin-top: 4px;
}

.version-card__md :deep(code) {
  padding: 0 4px;
  border-radius: 4px;
  background: color-mix(in srgb, var(--fonu-text) 6%, transparent);
  font-family: var(--fonu-mono, ui-monospace, monospace);
  font-size: 12px;
}

.version-card__md :deep(pre) {
  margin: 8px 0;
  padding: 10px 12px;
  overflow: auto;
  border-radius: 8px;
  background: color-mix(in srgb, var(--fonu-text) 6%, transparent);
}

.version-card__md :deep(pre code) {
  padding: 0;
  background: transparent;
}

.version-card__md :deep(a) {
  color: var(--fonu-brand);
  text-decoration: none;
}

.version-card__md :deep(table) {
  display: block;
  width: max-content;
  max-width: 100%;
  overflow-x: auto;
  border-collapse: collapse;
  margin: 12px 0;
  font-size: 13px;
}
.version-card__md :deep(th),
.version-card__md :deep(td) {
  border: 1px solid var(--fonu-border);
  padding: 8px 12px;
  vertical-align: top;
  text-align: left;
  min-width: 80px;
}
.version-card__md :deep(th) {
  color: var(--fonu-text);
  font-weight: 600;
  background: var(--fonu-bg-muted);
}
.version-card__md :deep(blockquote) {
  border-left: 3px solid var(--fonu-brand);
  padding: 4px 12px;
  margin: 10px 0;
  background: var(--fonu-bg-muted);
  border-radius: 0 4px 4px 0;
}
.version-card__md :deep(hr) {
  border: 0;
  border-top: 1px solid var(--fonu-border);
  margin: 14px 0;
}
.version-card__md :deep(pre) { overflow-wrap: normal; }
.version-card__md :deep(a:hover) {
  text-decoration: underline;
}

.version-card__hint {
  margin: 14px 0 0;
  font-size: 12px;
  color: var(--fonu-text-muted);
}

.version-card__more {
  display: inline-block;
  margin-top: 16px;
  font-size: 13px;
  color: var(--fonu-brand);
  text-decoration: none;
}

.version-card__more:hover {
  text-decoration: underline;
}
.about-workspace{display:grid;gap:12px;min-width:0}
.about-brand{display:flex;align-items:center;gap:16px;margin-bottom:16px}
.about-logo{object-fit:contain;flex-shrink:0}
.about-brand h2{font-size:26px;font-weight:700;line-height:1.2;margin:0;color:var(--fonu-text)}
.about-brand p{font-size:14px;color:var(--fonu-text-secondary);margin:5px 0 0}
.about-intro{max-width:920px;color:var(--fonu-text-secondary);font-size:14px;line-height:1.85}
.about-intro p{margin:0 0 10px}
.about-intro p:last-child{margin-bottom:0}
.about-links{display:flex;flex-wrap:wrap;gap:10px 20px;border-top:1px solid var(--fonu-border);margin-top:16px;padding-top:14px;font-size:13px}
.about-links a{color:var(--fonu-brand-text);text-decoration:none}
.about-links a:hover{text-decoration:underline}
.other-apps{display:grid;gap:12px;min-width:0}
.other-apps__head h3{margin:0;font-size:18px;font-weight:700;color:var(--fonu-text)}
.other-apps__head p{margin:4px 0 0;font-size:13px;color:var(--fonu-text-muted)}
.other-apps__grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(280px,360px));gap:14px}
.other-app{display:flex;flex-direction:column;align-items:flex-start;gap:10px;min-width:0;padding:18px;border:1px solid var(--fonu-border);border-radius:var(--fonu-radius);background:var(--fonu-surface);box-shadow:var(--fonu-shadow)}
.other-app__icon{width:52px;height:52px;object-fit:contain;border-radius:12px}
.other-app__title{display:flex;align-items:center;flex-wrap:wrap;gap:8px}
.other-app__title strong{font-size:16px;color:var(--fonu-text)}
.other-app__title span{font-size:12px;line-height:1;padding:3px 8px;border-radius:999px;color:var(--fonu-brand-text);background:var(--fonu-brand-soft)}
.other-app p{margin:0;color:var(--fonu-text-secondary);font-size:13px;line-height:1.7}
.other-app a{margin-top:2px;color:var(--fonu-brand-text);font-size:13px;font-weight:600;text-decoration:none}
.other-app a:hover{text-decoration:underline}
@media(max-width:520px){.about-brand{gap:12px}.about-logo{width:52px;height:52px}.about-brand h2{font-size:22px}.about-intro{font-size:13px}.other-apps__grid{grid-template-columns:minmax(0,1fr)}}
</style>
