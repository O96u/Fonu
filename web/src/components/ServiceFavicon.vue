<script lang="ts">
const failedIcons = new Map<string, number>()
</script>
<script setup lang="ts">
import { adminPrefix } from '../utils/adminBase'

import { computed, ref, watch } from 'vue'
const props = defineProps<{ ruleId?: number; revision?: string }>()
// A new request URL avoids reuse of the former disabled-service 404.
const src = computed(() => adminPrefix + '/api/proxies/'+props.ruleId+'/favicon?source=auto&policy=all'+(props.revision?'&v='+encodeURIComponent(props.revision):''))
const failed = ref(false)
const loaded = ref(false)
watch(src, value => {
  loaded.value=false
  failed.value=(failedIcons.get(value)||0)>Date.now()
}, { immediate:true })
function isCurrent(event: Event) {
  return (event.currentTarget as HTMLImageElement | null)?.getAttribute('src') === src.value
}
function onError(event: Event){
  if(!isCurrent(event))return
  failed.value=true
  loaded.value=false
  if(failedIcons.size>=256)failedIcons.delete(failedIcons.keys().next().value!)
  failedIcons.set(src.value,Date.now()+5*60*1000)
}
function onLoad(event: Event){
  if(!isCurrent(event))return
  failedIcons.delete(src.value)
  loaded.value=true
}
</script>
<template>
  <span class="service-favicon" :data-icon-state="loaded?'ready':failed||!ruleId?'fallback':'loading'" aria-hidden="true">
    <img v-if="!loaded" class="service-favicon__fallback" :src="adminPrefix + '/favicon.png'" alt="" decoding="async"/>
    <img v-if="ruleId && !failed" :key="src" :src="src" class="service-favicon__image" :class="{'service-favicon__image--ready':loaded}" alt="" loading="lazy" decoding="async" @error="onError" @load="onLoad"/>
  </span>
</template>
<style scoped>
.service-favicon{display:grid;place-items:center;flex-shrink:0;width:25px;height:25px;border-radius:7px;background:var(--fonu-brand-soft);color:var(--fonu-brand-text);overflow:hidden}
.service-favicon img{grid-area:1/1;width:20px;height:20px;object-fit:contain}
.service-favicon__image{opacity:0}
.service-favicon__image.service-favicon__image--ready{opacity:1}
</style>
