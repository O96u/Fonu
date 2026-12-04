<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {NIcon} from 'naive-ui'
import {getNotifyChannel} from '../constants/notifyChannels'
const props=withDefaults(defineProps<{channel:string;size?:number}>(),{size:28})
const item=computed(()=>getNotifyChannel(props.channel))
const failed=ref(false)
watch(()=>props.channel,()=>{failed.value=false})
</script>
<template>
 <span class="notify-brand-icon" :style="{width:size+'px',height:size+'px'}" aria-hidden="true">
  <img v-if="item.image&&!failed" :src="item.image" alt="" @error="failed=true"/>
  <n-icon v-else :component="item.icon" :size="size"/>
 </span>
</template>
<style scoped>
.notify-brand-icon{display:inline-flex;align-items:center;justify-content:center;flex-shrink:0;vertical-align:middle;color:var(--fonu-text-secondary)}
.notify-brand-icon img{display:block;width:100%;height:100%;object-fit:contain;border-radius:4px}
</style>
