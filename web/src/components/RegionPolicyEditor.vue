<script setup lang="ts">
import {ref,computed} from 'vue'
import {NSelect,NButton} from 'naive-ui'
import FieldHelp from './FieldHelp.vue'
import type {RegionPolicy} from '../api/types'
import {mainlandCities} from '../constants/mainlandCities'
const props=defineProps<{value:RegionPolicy;allowInherit?:boolean}>()
const emit=defineEmits<{'update:value':[value:RegionPolicy]}>()
const provinces=Object.keys(mainlandCities).map(value=>({label:value,value}))
const modes=computed(()=>[...(props.allowInherit?[{label:'继承全局',value:'inherit'}]:[]),{label:props.allowInherit?'不继承地域策略':'关闭',value:'off'},{label:'仅中国大陆访问',value:'china'},{label:'仅允许指定省市',value:'allow'},{label:'仅大陆 · 排除指定省市',value:'deny'}])
const province=ref(''),city=ref('')
const cities=computed(()=>[{label:'全省 / 直辖市',value:''},...(mainlandCities[province.value]||[]).map(value=>({label:value,value}))])
const fine=computed(()=>props.value.mode==='allow'||props.value.mode==='deny')
const rows=computed(()=>props.value.regions||[])
function changeMode(mode:RegionPolicy['mode']){emit('update:value',{mode,regions:mode==='allow'||mode==='deny'?[...rows.value]:[]})}
function changeProvince(value:string){province.value=value;city.value=''}
function add(){if(!province.value||rows.value.length>=64||rows.value.some(r=>r.province===province.value&&(r.city||'')===city.value))return;emit('update:value',{mode:props.value.mode,regions:[...rows.value,{province:province.value,city:city.value}]});city.value=''}
function remove(i:number){emit('update:value',{mode:props.value.mode,regions:rows.value.filter((_,j)=>i!==j)})}
</script>
<template>
 <div class="region-policy-editor" data-testid="region-policy-editor">
  <div class="region-heading"><strong>地域策略 <FieldHelp title="地域策略" description="仅按本地 IP 归属地估计省市，不代表真实物理位置。省市限制只适用于中国大陆公网 IP；未知归属按拒绝处理，黑名单优先。内网及 IP 白名单只豁免地域判断。"/></strong><n-select :value="value.mode|| (allowInherit?'inherit':'off')" :options="modes" @update:value="changeMode"/></div>
  <p v-if="allowInherit" class="region-hint">此设置覆盖全局地域策略；上方原有仅中国大陆 IP 开关仍独立生效。</p>
  <template v-if="fine">
   <p class="region-hint">选择全省或指定城市（直辖市按全市）。区县暂不支持。请先确认数据库可用及真实 IP 识别正确。</p>
   <div class="region-add"><n-select :value="province||null" filterable :options="provinces" placeholder="选择省份" @update:value="changeProvince"/><n-select v-model:value="city" filterable :options="cities" :disabled="!province" placeholder="选择城市"/><n-button size="small" :disabled="!province||rows.length>=64" @click="add">添加地区</n-button></div>
   <div v-for="(r,i) in rows" :key="i" class="region-item"><span>{{r.province}} · {{r.city||'全省 / 直辖市'}}</span><n-button text type="error" size="small" @click="remove(i)">移除</n-button></div>
   <p v-if="!rows.length" class="region-hint">请至少添加一个地区后保存。</p>
   <p class="region-hint">定位可能有误，不建议替代身份认证。数据库无法确认时公网请求将被拒绝。</p>
  </template>
 </div>
</template>
<style scoped>
.region-policy-editor{display:grid;gap:8px;min-width:0}.region-heading{display:grid;grid-template-columns:minmax(0,1fr) minmax(170px,240px);align-items:center;gap:10px}.region-heading strong{font-size:13px}.region-hint{font-size:12px;color:var(--fonu-text-secondary);margin:0;line-height:1.6}.region-add{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr) auto;align-items:center;gap:8px}.region-item{display:flex;align-items:center;justify-content:space-between;border-bottom:1px solid var(--fonu-border);padding:6px 0;font-size:13px}@media(max-width:640px){.region-heading,.region-add{grid-template-columns:1fr}}
</style>
