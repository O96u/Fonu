<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {NButton,NIcon,NInputNumber,NPagination,NSelect} from 'naive-ui'
import {ChevronBackOutline,ChevronForwardOutline} from '@vicons/ionicons5'
const props=withDefaults(defineProps<{page:number;pageSize:number;total?:number;hasMore?:boolean;disabled?:boolean;pageSizes?:number[];maxPage?:number;summary?:string;allowJump?:boolean;knownThrough?:number}>(),{pageSizes:()=>[],hasMore:false,disabled:false,allowJump:false,knownThrough:1})
const emit=defineEmits<{'update:page':[value:number];'update:pageSize':[value:number]}>()
const count=computed(()=>props.total===undefined?undefined:Math.min(props.total,(props.maxPage??Infinity)*props.pageSize))
const pages=computed(()=>Math.max(1,Math.ceil((count.value??0)/props.pageSize)))
const sizes=computed(()=>props.pageSizes.map(value=>({label:value+' 条/页',value})))
const jump=ref<number|null>(props.page)
watch(()=>props.page,p=>{jump.value=p})
const reachable=computed(()=>Math.max(props.page,props.knownThrough,props.page+(props.hasMore?1:0)))
const nearby=computed(()=>Array.from({length:Math.min(5,reachable.value)},(_,i)=>Math.max(1,Math.min(props.page-2,reachable.value-4))+i).filter(n=>n<=reachable.value))
const upper=computed(()=>props.total!==undefined?pages.value:props.allowJump?(props.maxPage??reachable.value):reachable.value)
function changePage(value:number){if(!props.disabled&&Number.isSafeInteger(value)&&value>0&&value<=upper.value&&value!==props.page)emit('update:page',value)}
function jumpTo(){if(jump.value!==null)changePage(jump.value)}
function changeSize(value:number){if(!props.disabled&&props.pageSizes.includes(value))emit('update:pageSize',value)}
</script>
<template>
 <div class="fonu-pagination">
  <span class="fonu-page-summary">{{summary??(total===undefined?'':('共 '+total.toLocaleString()+' 条'))}}</span>
  <div class="fonu-page-controls">
   <n-select v-if="pageSizes.length" :value="pageSize" :options="sizes" :disabled="disabled" size="small" aria-label="每页条数" class="fonu-page-size" @update:value="changeSize"/>
   <template v-if="total===undefined">
    <n-button size="small" quaternary :disabled="disabled||page===1" aria-label="上一页" title="上一页" @click="changePage(page-1)"><template #icon><n-icon :component="ChevronBackOutline"/></template></n-button>
    <template v-for="n in nearby" :key="n"><span v-if="n===page" class="fonu-page-current" aria-current="page">第 {{page}} 页</span><n-button v-else size="small" quaternary :disabled="disabled||n>upper" :aria-label="'第 '+n+' 页'" @click="changePage(n)">{{n}}</n-button></template>
    <n-button size="small" quaternary :disabled="disabled||!hasMore||page>=upper" aria-label="下一页" title="下一页" @click="changePage(page+1)"><template #icon><n-icon :component="ChevronForwardOutline"/></template></n-button>
    <form v-if="allowJump&&(hasMore||page>1)" class="fonu-page-jump" @submit.prevent="jumpTo"><span>跳至</span><n-input-number v-model:value="jump" :min="1" :max="upper" :precision="0" :show-button="false" size="small" :disabled="disabled" aria-label="跳转页码"/><n-button size="small" attr-type="submit" :disabled="disabled||jump===null||jump===page">确定</n-button></form>
   </template>
   <n-pagination v-else :page="page" :page-size="pageSize" :item-count="count" :page-slot="5" :show-quick-jumper="pages>5" :disabled="disabled" size="small" @update:page="changePage">
    <template #goto>跳至</template>
   </n-pagination>
  </div>
 </div>
</template>
<style scoped>
.fonu-pagination{display:flex;justify-content:space-between;align-items:center;gap:10px 16px;flex-wrap:wrap;width:100%;min-width:0;padding:10px 0;color:var(--fonu-text-secondary);font-size:12px}
.fonu-page-summary{white-space:normal}.fonu-page-controls{display:flex;align-items:center;justify-content:flex-end;gap:8px;flex-wrap:wrap;margin-left:auto;min-width:0;max-width:100%}.fonu-page-size{width:108px}.fonu-page-jump{display:flex;align-items:center;gap:6px}.fonu-page-jump .n-input-number{width:72px}.fonu-page-current{min-width:50px;text-align:center;color:var(--fonu-brand-text);font-weight:500}.fonu-page-controls :deep(.n-pagination){flex-wrap:wrap;max-width:100%}
@media(max-width:520px){.fonu-page-controls{justify-content:flex-start;margin-left:0;gap:4px}.fonu-pagination{gap:6px}}
</style>
