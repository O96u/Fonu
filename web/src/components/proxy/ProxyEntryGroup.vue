<template>
<section
              class="proxy-entry-card"
              :data-entry-id="group.entryId"
              :class="{ 'proxy-entry-card--collapsed': collapsed, 'proxy-entry-card--tile': card }"
            >
              <header class="proxy-entry-card__head">
                <span
                  v-if="sortable"
                  class="proxy-entry-drag-handle"
                  title="拖动排序"
                  @click.stop
                >
                  <n-icon :component="ReorderThreeOutline" />
                </span>
                <button
                  type="button"
                  class="proxy-entry-card__toggle"
                  :aria-expanded="!collapsed"
                  :aria-label="collapsed?'展开入口':'收起入口'"
                  @click="emit('toggle')"
                >
                  <n-icon :component="collapsed ? ChevronForwardOutline : ChevronDownOutline" />
                </button>
                <div
                  class="proxy-entry-card__intro"
                  role="button"
                  tabindex="0"
                  @click="emit('toggle')"
                  @keydown.enter.prevent="emit('toggle')"
                  @keydown.space.prevent="emit('toggle')"
                >
                  <div class="proxy-entry-card__title-row">
                    <span class="proxy-entry-card__name" :title="entryGroupDisplayName(group)">{{ card ? group.listen.listen_port : (group.name.trim() || String(group.listen.listen_port)) }}</span>
                    <n-tag v-if="!card && group.name.trim()" size="small" round :bordered="false">{{ group.listen.listen_port }}</n-tag>
                    <n-tag size="small" round :bordered="false" :type="group.listen.https_enabled ? 'success' : 'default'">
                      {{ group.listen.https_enabled ? 'HTTPS' : 'HTTP' }}
                    </n-tag>
                    <n-tag v-if="group.listen.listen_ipv4" size="small" round :bordered="false">IPv4</n-tag>
                    <n-tag v-if="group.listen.listen_ipv6" size="small" round :bordered="false">IPv6</n-tag>
                    <span class="proxy-entry-card__count">{{ group.rules.length }} 条规则</span>
                    <span class="proxy-entry-card__running" :class="{'is-idle':group.enabledCount===0}">{{ group.enabledCount }}/{{group.rules.length}} 启用</span>
                  </div>
                  <div v-if="card && group.name.trim()" class="proxy-entry-card__custom-name" :title="group.name">{{group.name}}</div>
                  <div v-if="group.portHasMixedEntries" class="proxy-entry-card__warn">
                    同端口存在不同监听配置，建议统一
                  </div>
                  <div v-if="collapsed && group.rules.length > 0" class="proxy-entry-card__preview" :title="preview">
                    {{ preview }}
                  </div>
                  <div v-else-if="card && collapsed" class="proxy-entry-card__preview">暂无规则</div>
                </div>
                <div class="proxy-entry-card__stats">
                  <small v-if="card" class="proxy-entry-card__metric-label">实时流量</small>
                  <span class="proxy-entry-card__stat" :title="'近期访问 IP 数（各规则相加） ' + traffic.connections">
                    <n-icon :component="PeopleOutline" />
                    <template v-if="card">近期 IP </template>{{ traffic.connections }}
                  </span>
                  <span class="proxy-entry-card__stat" title="当前上传">
                    <n-icon :component="ArrowUpOutline" />
                    {{ formatRateIdle(traffic.uploadRate) }}
                  </span>
                  <span class="proxy-entry-card__stat" title="当前下载">
                    <n-icon :component="ArrowDownOutline" />
                    {{ formatRateIdle(traffic.downloadRate) }}
                  </span>
                  <div v-if="card" class="proxy-entry-card__totals"><small>累计流量</small><span>↑ {{formatBytes(traffic.upload)}} · ↓ {{formatBytes(traffic.download)}}</span></div>
                </div>
                <div class="proxy-entry-card__actions" @click.stop>
                  <n-space :size="4" align="center">
                    <n-tooltip trigger="hover">
                      <template #trigger>
                        <n-button
                          size="small"
                          quaternary
                          circle
                          class="proxy-entry-card__action-btn proxy-entry-card__action-btn--accent"
                          aria-label="新增规则" @click="emit('create')"
                        >
                          <template #icon><n-icon :component="AddOutline" :size="16" /></template>
                        </n-button>
                      </template>
                      新增规则
                    </n-tooltip>
                    <n-tooltip trigger="hover">
                      <template #trigger>
                        <n-button
                          size="small"
                          quaternary
                          circle
                          class="proxy-entry-card__action-btn"
                          aria-label="发现内网服务" @click="emit('discover')"
                        >
                          <template #icon><n-icon :component="GlobeOutline" :size="16" /></template>
                        </n-button>
                      </template>
                      发现内网服务
                    </n-tooltip>
                    <n-tooltip trigger="hover">
                      <template #trigger>
                        <n-button
                          size="small"
                          quaternary
                          circle
                          class="proxy-entry-card__action-btn"
                          :disabled="!group.entryId"
                          aria-label="编辑入口" @click="emit('edit')"
                        >
                          <template #icon><n-icon :component="CreateOutline" :size="16" /></template>
                        </n-button>
                      </template>
                      编辑
                    </n-tooltip>
                    <n-tooltip trigger="hover">
                      <template #trigger>
                        <n-button
                          size="small"
                          quaternary
                          circle
                          class="proxy-entry-card__action-btn"
                          :disabled="!group.entryId"
                          aria-label="复制入口" @click="emit('duplicate')"
                        >
                          <template #icon><n-icon :component="CopyOutline" :size="16" /></template>
                        </n-button>
                      </template>
                      复制
                    </n-tooltip>
                    <n-tooltip trigger="hover">
                      <template #trigger>
                        <n-button
                          size="small"
                          quaternary
                          circle
                          type="error"
                          class="proxy-entry-card__action-btn proxy-entry-card__action-btn--danger"
                          :disabled="!group.entryId"
                          aria-label="删除入口" @click="emit('delete')"
                        >
                          <template #icon><n-icon :component="TrashOutline" :size="16" /></template>
                        </n-button>
                      </template>
                      删除
                    </n-tooltip>
                  </n-space>
                </div>
              </header>
  <slot />
</section>
</template>
<script setup lang="ts">
import {NButton,NIcon,NTag,NSpace,NTooltip} from 'naive-ui'
import {AddOutline,ArrowDownOutline,ArrowUpOutline,ChevronDownOutline,ChevronForwardOutline,ReorderThreeOutline,PeopleOutline,GlobeOutline,CreateOutline,CopyOutline,TrashOutline} from '@vicons/ionicons5'
import {entryGroupDisplayName,type ProxyEntryGroup} from '../../utils/proxyEntries'
import {formatRateIdle,formatBytes} from '../../utils/format'
defineProps<{group:ProxyEntryGroup;collapsed:boolean;card?:boolean;sortable:boolean;preview:string;traffic:{connections:number;uploadRate:number;downloadRate:number;upload:number;download:number}}>()
const emit=defineEmits<{toggle:[];create:[];discover:[];edit:[];duplicate:[];delete:[]}>()
</script>
<style scoped>
.proxy-entry-stack--sortable .proxy-entry-drag-handle {
  cursor: grab;
}

.proxy-entry-stack--sortable .proxy-entry-drag-handle:active {
  cursor: grabbing;
}

.proxy-entry-drag-handle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  color: var(--fonu-text-secondary);
  flex-shrink: 0;
}

.proxy-entry-card__toggle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--fonu-text-secondary);
  cursor: pointer;
  flex-shrink: 0;
}

.proxy-entry-card__head {
  display: flex;
  align-items: center;
  gap: var(--fonu-space-2);
  padding: 12px 14px;
  background: var(--fonu-bg-subtle, rgba(0, 0, 0, 0.02));
  border-bottom: 1px solid transparent;
}

.proxy-entry-card__intro {
  flex: 1;
  min-width: 0;
  cursor: pointer;
}

.proxy-entry-card__head:focus-within .proxy-entry-card__intro:focus-visible {
  outline: 2px solid rgba(16, 185, 129, 0.45);
  outline-offset: 2px;
  border-radius: 6px;
}

.proxy-entry-card {
  border: 1px solid var(--fonu-border);
  border-radius: var(--fonu-radius-lg, 12px);
  background: var(--fonu-surface, #fff);
  overflow: hidden;
}

.proxy-entry-card--collapsed .proxy-entry-card__head {
  border-bottom-color: transparent;
}

.proxy-entry-card:not(.proxy-entry-card--collapsed) .proxy-entry-card__head {
  border-bottom-color: var(--fonu-border);
}

.proxy-entry-card__title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.proxy-entry-card__name {
  font-size: 15px;
  font-weight: 700;
  color: var(--fonu-text);
  line-height: 1.3;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.proxy-entry-card__preview {
  margin-top: 4px;
  font-size: 12px;
  color: var(--fonu-text-secondary);
  line-height: 1.4;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.proxy-entry-card__count,
.proxy-entry-card__running {
  font-size: 12px;
  color: var(--fonu-text-secondary);
}

.proxy-entry-card__running {
  color: #059669;
}

.proxy-entry-card__warn {
  margin-top: 4px;
  font-size: 11px;
  color: #d97706;
  line-height: 1.3;
}

.proxy-entry-card__stats {
  display: none;
  align-items: center;
  gap: 12px;
  flex-shrink: 0;
}

.proxy-entry-card__stat {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  font-family: var(--fonu-mono);
  color: var(--fonu-text-secondary);
  white-space: nowrap;
}

.proxy-entry-card__actions {
  flex-shrink: 0;
}

.proxy-entry-card__actions :deep(.n-space) {
  flex-wrap: nowrap;
}

.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn) {
  width: 32px;
  height: 32px;
  color: var(--fonu-text-secondary);
  transition: color 0.15s, background 0.15s;
}

.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn:hover) {
  color: var(--fonu-text);
  background: rgba(15, 23, 42, 0.06);
}

.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn--accent) {
  color: #059669;
}

.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn--accent:hover) {
  color: #047857;
  background: rgba(16, 185, 129, 0.12);
}

.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn--danger) {
  color: var(--fonu-error);
}

.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn--danger:hover) {
  color: var(--fonu-error);
  background: rgba(239, 68, 68, 0.1);
}

.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn.n-button--disabled) {
  opacity: 0.35;
}

.proxy-entry-card__body {
  padding: 0;
}

.proxy-entry-card__empty {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--fonu-space-3);
  padding: var(--fonu-space-5) var(--fonu-space-4);
}

.proxy-entry-card { border-radius:var(--fonu-radius); }

.proxy-entry-card__head { background:var(--fonu-bg-muted); padding:10px 12px; }

.proxy-entry-card__running { color:var(--fonu-success); }

.proxy-entry-card__warn { color:var(--fonu-warning); }

.proxy-entry-card__head:focus-within .proxy-entry-card__intro:focus-visible { outline-color:var(--fonu-brand); }

.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn--accent) { color:var(--fonu-brand); }

.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn--accent:hover) { color:var(--fonu-brand-hover); background:var(--fonu-brand-soft); }
@media(min-width:960px){.proxy-entry-card__stats{display:flex}}
@media(max-width:760px){.proxy-entry-card__head{flex-wrap:wrap}.proxy-entry-card__intro{flex:1 1 150px}.proxy-entry-card__actions{max-width:100%}}

.proxy-entry-card__head{background:var(--fonu-surface);gap:8px}
.proxy-entry-card:not(.proxy-entry-card--collapsed) .proxy-entry-card__head{background:var(--fonu-bg-muted)}
.proxy-entry-card__name{font-size:14px;font-weight:600}
.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn--danger){color:var(--fonu-error)}
.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn--danger:hover){color:var(--fonu-error)}
.proxy-entry-card__actions :deep(.proxy-entry-card__action-btn){width:28px;height:28px}
.proxy-entry-card__stats{font-variant-numeric:tabular-nums}
.proxy-entry-card__toggle:focus-visible{outline:2px solid var(--fonu-brand)}
@media(max-width:760px){.proxy-entry-card__head{padding:9px 8px;gap:5px}.proxy-entry-card__intro{flex:1 1 140px}.proxy-entry-card__actions{flex:1 1 100%;display:flex;justify-content:flex-end}.proxy-entry-card__title-row{gap:4px}}
/* The tile layout keeps the port as the primary identity. Expanded
   tiles span a full row so the existing rule table stays readable. */
.proxy-entry-card__running.is-idle{color:var(--fonu-text-secondary)}
.proxy-entry-card--tile.proxy-entry-card--collapsed .proxy-entry-card__head{display:grid;grid-template-columns:auto minmax(0,1fr);grid-template-rows:auto auto auto;gap:9px;padding:12px;height:100%;box-sizing:border-box;align-content:start}
.proxy-entry-card--tile.proxy-entry-card--collapsed .proxy-entry-card__toggle{grid-column:1;grid-row:1;align-self:start;margin-top:2px}
.proxy-entry-card--tile.proxy-entry-card--collapsed .proxy-entry-drag-handle{grid-column:1;grid-row:2;align-self:center}
.proxy-entry-card--tile.proxy-entry-card--collapsed .proxy-entry-card__intro{grid-column:2;grid-row:1;min-width:0}
.proxy-entry-card--tile .proxy-entry-card__name{font-size:20px;line-height:26px;font-variant-numeric:tabular-nums}
.proxy-entry-card--tile .proxy-entry-card__custom-name{font-weight:600;font-size:12px;margin-top:3px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.proxy-entry-card--tile .proxy-entry-card__preview{white-space:normal;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;min-height:32px;overflow-wrap:anywhere}
.proxy-entry-card--tile .proxy-entry-card__stats{display:flex;flex-wrap:wrap;gap:6px 10px}
.proxy-entry-card--tile.proxy-entry-card--collapsed .proxy-entry-card__stats{grid-column:2;grid-row:2}
.proxy-entry-card__metric-label,.proxy-entry-card__totals{width:100%;font-size:11px;color:var(--fonu-text-secondary)}
.proxy-entry-card__totals{display:grid;gap:3px}.proxy-entry-card__totals span{font-size:12px;overflow-wrap:anywhere}
.proxy-entry-card--tile.proxy-entry-card--collapsed .proxy-entry-card__actions{grid-column:1/-1;grid-row:3;border-top:1px solid var(--fonu-border);padding-top:6px;justify-self:stretch;display:flex;justify-content:flex-end}
.proxy-entry-card--tile:not(.proxy-entry-card--collapsed) .proxy-entry-card__stats{flex:0 1 280px}
</style>
