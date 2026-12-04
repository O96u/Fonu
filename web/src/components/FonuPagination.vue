<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {NButton,NIcon,NInput,NSelect} from 'naive-ui'
import {ChevronBackOutline,ChevronForwardOutline} from '@vicons/ionicons5'
const props=withDefaults(defineProps<{page:number;pageSize:number;total?:number;disabled?:boolean;pageSizes?:number[]}>(),{pageSizes:()=>[10,20,50,100],disabled:false})
const emit=defineEmits<{'update:page':[value:number];'update:pageSize':[value:number]}>()
const pages=computed(()=>Math.max(1,Math.ceil((props.total??0)/props.pageSize)))
const sizes=computed(()=>props.pageSizes.map(value=>({label:value+' 条/页',value})))
const jump=ref(String(props.page))
// A background total refresh must not erase a page number being typed.
watch([()=>props.page,()=>props.pageSize],()=>{jump.value=String(props.page)})
const jumpPage=computed(()=>/^\d+$/.test(jump.value.trim())?Number(jump.value.trim()):NaN)
const numbers=computed<(number|string)[]>(()=>{
 const last=pages.value,cur=props.page
 if(last<=8)return Array.from({length:last},(_,i)=>i+1)
 if(cur<=5)return [1,2,3,4,5,6,'right',last]
 if(cur>=last-4)return [1,'left',...Array.from({length:6},(_,i)=>last-5+i)]
 return [1,'left',cur-2,cur-1,cur,cur+1,cur+2,'right',last]
})
const validJump=computed(()=>Number.isSafeInteger(jumpPage.value)&&jumpPage.value>=1&&jumpPage.value<=pages.value&&jumpPage.value!==props.page)
function changePage(value:number){if(!props.disabled&&props.total!==undefined&&Number.isSafeInteger(value)&&value>0&&value<=pages.value&&value!==props.page)emit('update:page',value)}
function jumpTo(){if(validJump.value)changePage(jumpPage.value)}
function changeSize(value:number){if(!props.disabled&&props.pageSizes.includes(value)&&value!==props.pageSize)emit('update:pageSize',value)}
</script>
<template>
 <div class="fonu-pagination" aria-label="分页">
  <span class="fonu-page-summary">{{total===undefined?(disabled?'等待统计总数…':'总数暂不可用'):'共 '+total.toLocaleString()+' 条'}}</span>
  <n-select :value="pageSize" :options="sizes" :disabled="disabled" size="small" aria-label="每页条数" class="fonu-page-size" @update:value="changeSize"/>
  <nav class="fonu-page-numbers" aria-label="页码">
   <n-button size="small" quaternary :disabled="disabled||total===undefined||page<=1" aria-label="上一页" title="上一页" @click="changePage(page-1)"><template #icon><n-icon :component="ChevronBackOutline"/></template></n-button>
   <template v-for="n in numbers" :key="n">
    <span v-if="typeof n==='string'" class="fonu-page-ellipsis" aria-hidden="true">…</span>
    <n-button v-else size="small" quaternary :type="page===n?'primary':'default'" class="fonu-page-number" :class="{'is-current':page===n}" :aria-current="page===n?'page':undefined" :aria-label="'第 '+n+' 页'" :disabled="disabled||total===undefined" @click="changePage(n)">{{n}}</n-button>
   </template>
   <n-button size="small" quaternary :disabled="disabled||total===undefined||page>=pages" aria-label="下一页" title="下一页" @click="changePage(page+1)"><template #icon><n-icon :component="ChevronForwardOutline"/></template></n-button>
  </nav>
  <form class="fonu-page-jump" @submit.prevent="jumpTo"><span>跳至</span><n-input v-model:value="jump" :input-props="{inputmode:'numeric',autocomplete:'off','aria-label':'跳转页码'}" :status="jump.trim()&&!Number.isSafeInteger(jumpPage)||jumpPage<1||jumpPage>pages?'error':undefined" size="small" :disabled="disabled||total===undefined||pages===1"/><n-button size="small" attr-type="submit" :disabled="disabled||total===undefined||!validJump">确定</n-button></form>
 </div>
</template>
<style scoped>
.fonu-pagination{display:flex;justify-content:flex-end;align-items:center;gap:8px 12px;flex-wrap:wrap;width:100%;min-width:0;padding:10px 0;color:var(--fonu-text-secondary);font-size:12px}
.fonu-page-summary{white-space:nowrap}.fonu-page-size{width:108px;flex:0 0 108px}.fonu-page-numbers,.fonu-page-jump{display:flex;align-items:center;gap:4px;flex-wrap:wrap}.fonu-page-numbers{max-width:100%;min-width:0}.fonu-page-jump{gap:6px}.fonu-page-jump .n-input{width:72px}.fonu-page-number{min-width:28px}.fonu-page-number.is-current{color:var(--fonu-brand-text);background:var(--fonu-brand-soft);font-weight:600}.fonu-page-ellipsis{padding:0 4px}
@media(max-width:520px){.fonu-pagination{justify-content:flex-start;gap:6px 8px}.fonu-page-numbers{gap:2px}}
</style>
