<script lang="ts">
const failedIcons = new Map<string, number>()
</script>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NIcon } from 'naive-ui'
import { GitNetworkOutline } from '@vicons/ionicons5'
const props = defineProps<{ ruleId?: number; revision?: string }>()
const src = computed(() => '/api/proxies/'+props.ruleId+'/favicon?source=auto'+(props.revision?'&v='+encodeURIComponent(props.revision):''))
const failed = ref(false)
watch(src, value => { failed.value=(failedIcons.get(value)||0)>Date.now() }, { immediate:true })
function onError(){failed.value=true;if(failedIcons.size>=256)failedIcons.delete(failedIcons.keys().next().value!);failedIcons.set(src.value,Date.now()+5*60*1000)}
function onLoad(){failedIcons.delete(src.value)}
</script>
<template><span class="service-favicon"><img v-if="ruleId && !failed" :key="src" :src="src" alt="" loading="lazy" decoding="async" @error="onError" @load="onLoad"/><n-icon v-else :component="GitNetworkOutline"/></span></template>
<style scoped>
.service-favicon{display:grid;place-items:center;flex-shrink:0;width:25px;height:25px;border-radius:7px;background:var(--fonu-brand-soft);color:var(--fonu-brand-text);overflow:hidden}
.service-favicon img{width:20px;height:20px;object-fit:contain}
</style>
