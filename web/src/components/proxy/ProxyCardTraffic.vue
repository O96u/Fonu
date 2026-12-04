<template>
  <div class="proxy-card-traffic">
    <div class="proxy-card-traffic__cell">
      <small>实时流量</small>
      <span class="traffic-upload">↑ {{uploadRate==null?'—':formatRate(uploadRate)}}</span>
      <span class="traffic-download">↓ {{downloadRate==null?'—':formatRate(downloadRate)}}</span>
    </div>
    <div class="proxy-card-traffic__cell">
      <small>累计流量</small>
      <span :title="formatExactBytes(uploadTotal)">↑ {{uploadTotal==null?'—':formatTrafficTotal(uploadTotal)}}</span>
      <span :title="formatExactBytes(downloadTotal)">↓ {{downloadTotal==null?'—':formatTrafficTotal(downloadTotal)}}</span>
    </div>
  </div>
</template>
<script setup lang="ts">
import {formatRate,formatTrafficTotal,formatExactBytes} from '../../utils/format'
defineProps<{uploadRate?:number;downloadRate?:number;uploadTotal?:number;downloadTotal?:number}>()
</script>
<style scoped>
.proxy-card-traffic{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));min-width:0;background:var(--fonu-bg-muted);border-radius:7px;padding:7px 10px;gap:10px;align-self:end}
.proxy-card-traffic__cell{display:grid;gap:3px;min-width:0;font-size:12px;line-height:1.4;font-variant-numeric:tabular-nums;color:var(--fonu-text-secondary);overflow-wrap:anywhere}
.proxy-card-traffic__cell+ .proxy-card-traffic__cell{border-left:1px solid var(--fonu-border);padding-left:10px}
.proxy-card-traffic__cell small{font-size:11px;font-weight:400;color:var(--fonu-text-secondary)}
.traffic-upload{color:var(--fonu-brand-text)}.traffic-download{color:var(--fonu-chart-secondary)}
</style>
