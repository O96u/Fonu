<script setup lang="ts">
import {ref,computed,onMounted} from 'vue'
import {NSelect,NButton} from 'naive-ui'
import FieldHelp from './FieldHelp.vue'
import type {RegionPolicy} from '../api/types'
import {mainlandCities} from '../constants/mainlandCities'
import {mainlandDistricts} from '../constants/mainlandDistricts'
import {api,type GeoDatabaseStatus} from '../api/client'
const props=defineProps<{value:RegionPolicy;allowInherit?:boolean}>()
const emit=defineEmits<{'update:value':[value:RegionPolicy]}>()
const provinces=Object.keys(mainlandCities).map(value=>({label:value,value}))
const modes=computed(()=>[...(props.allowInherit?[{label:'继承全局',value:'inherit'}]:[]),{label:props.allowInherit?'不继承地域策略':'关闭',value:'off'},{label:'仅中国大陆访问',value:'china'},{label:'仅允许指定地区',value:'allow',disabled:!provinceReady.value&&props.value.mode!=='allow'},{label:'仅大陆 · 排除指定地区',value:'deny',disabled:!provinceReady.value&&props.value.mode!=='deny'}])
const province=ref(''),city=ref(''),district=ref(''),isp=ref('')
const operators=[{label:'全部运营商',value:''},...['电信','联通','移动'].map(value=>({label:value,value}))]
const db=ref<GeoDatabaseStatus|null>(null)
const provinceReady=computed(()=>!db.value||[db.value?.ipv4,db.value?.ipv6].some(x=>x?.ready===true&&x.province!==false))
const cityReady=computed(()=>!db.value||[db.value?.ipv4,db.value?.ipv6].some(x=>x?.ready===true&&x.city!==false))
const ipv4District=computed(()=>!!db.value?.ipv4?.ready&&db.value?.ipv4?.district===true)
const ipv6District=computed(()=>!!db.value?.ipv6?.ready&&db.value?.ipv6?.district===true)
const ispReady=computed(()=>[db.value?.ipv4,db.value?.ipv6].some(x=>x?.ready&&x.isp!==false))
const districtReady=computed(()=>ipv4District.value||ipv6District.value)
const bothDistrict=computed(()=>ipv4District.value&&ipv6District.value)
const districts=computed(()=>[{label:city.value?'全市':'全省 / 直辖市',value:''},...(mainlandDistricts[province.value]?.[city.value]||[]).map(value=>({label:value,value}))])
onMounted(async()=>{try{db.value=await api.getGeoDatabase()}catch{db.value=null}})
const cities=computed(()=>[{label:'全省 / 直辖市',value:''},...(mainlandCities[province.value]||[]).map(value=>({label:value,value}))])
const fine=computed(()=>props.value.mode==='allow'||props.value.mode==='deny')
const rows=computed(()=>props.value.regions||[])
function changeMode(mode:RegionPolicy['mode']){emit('update:value',{mode,regions:mode==='allow'||mode==='deny'?[...rows.value]:[]})}
function changeProvince(value:string){province.value=value;city.value='';district.value=''}
function changeCity(value:string){city.value=value;district.value=''}
function add(){if(!province.value||!provinceReady.value||(city.value&&!cityReady.value)||(district.value&&!districtReady.value)||(isp.value&&!ispReady.value)||rows.value.length>=64||rows.value.some(r=>r.province===province.value&&(r.city||'')===city.value&&(r.district||'')===district.value&&(r.isp||'')===isp.value))return;emit('update:value',{mode:props.value.mode,regions:[...rows.value,{province:province.value,city:city.value,...(districtReady.value&&district.value?{district:district.value}:{}),...(isp.value?{isp:isp.value}:{})}]});city.value='';district.value='';isp.value=''}
function remove(i:number){emit('update:value',{mode:props.value.mode,regions:rows.value.filter((_,j)=>i!==j)})}
</script>
<template>
 <div class="region-policy-editor" data-testid="region-policy-editor">
  <div class="region-heading"><strong>地域策略 <FieldHelp title="地域策略" description="地域限制独立于 WAF，黑名单优先；内置私网仅豁免地域判断；主动配置的 IP 白名单同时豁免 WAF 拦截及自动封禁。仅限制中国大陆公网 IP，未知或缺少所需地域字段时拒绝。归属地是估计，不能替代身份认证。保存时预生成内存网段，数据更新失败保留原规则。"/></strong><n-select :value="value.mode|| (allowInherit?'inherit':'off')" :options="modes" @update:value="changeMode"/><router-link class="region-data-link" :to="{name:'settings',query:{tab:'logs'}}">管理 IP 数据</router-link></div>
  <p v-if="!provinceReady" class="region-hint">当前数据尚未确认省级能力；请检查数据状态或切换具备省级数据的来源。</p>
  <template v-if="fine">
   <p v-if="!districtReady" class="region-hint">区县数据不可用，已禁用区县选择。</p>
   <p v-else-if="!bothDistrict" class="region-hint">仅 {{ipv4District?'IPv4':'IPv6'}} 支持区县；区县策略拒绝另一地址族。</p>
   <div class="region-add region-add--district"><n-select data-testid="region-province" :virtual-scroll="false" :value="province||null" filterable :options="provinces" placeholder="选择省份" @update:value="changeProvince"/><n-select data-testid="region-city" :virtual-scroll="false" :value="city" filterable :options="cities" :disabled="!province||!cityReady" placeholder="选择城市" @update:value="changeCity"/><n-select data-testid="region-district" :virtual-scroll="false" v-model:value="district" filterable :options="districts" :disabled="!districtReady||districts.length<=1" :placeholder="districtReady?'选择区县':'区县不可用'"/><n-select v-model:value="isp" :options="operators" :disabled="!province||!ispReady" :placeholder="ispReady?'运营商':'运营商不可用'"/><n-button size="small" :disabled="!province||!provinceReady||rows.length>=64" @click="add">添加地区</n-button></div>
   <div v-for="(r,i) in rows" :key="i" class="region-item"><span>{{r.province}} · {{r.city||(r.district?'直辖市':'全省 / 直辖市')}}{{r.district?' · '+r.district:''}}{{r.isp?' · '+r.isp:''}}</span><n-button text type="error" size="small" @click="remove(i)">移除</n-button></div>
   <p v-if="!districtReady&&rows.some(r=>r.district)" class="region-hint">已有区县策略仍生效，无法确认区县的请求将被拒绝。</p>
   <p v-if="!rows.length" class="region-hint">请至少添加一个地区。</p>
  </template>
 </div>
</template>
<style scoped>
.region-policy-editor{display:grid;gap:8px;min-width:0}.region-heading{display:flex;align-items:center;gap:12px;flex-wrap:wrap}.region-heading strong{flex:1;min-width:84px}.region-heading :deep(.n-select){flex:0 1 260px;min-width:180px}.region-data-link{font-size:12px;color:var(--fonu-brand-text);text-decoration:none;white-space:nowrap}.region-data-link:hover{text-decoration:underline}.region-heading strong{font-size:13px}.region-hint{font-size:12px;color:var(--fonu-text-secondary);margin:0;line-height:1.6}.region-add{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr) auto;align-items:center;gap:8px}.region-item{display:flex;align-items:center;justify-content:space-between;border-bottom:1px solid var(--fonu-border);padding:6px 0;font-size:13px}.region-add--district{display:flex;flex-wrap:wrap;gap:8px}.region-add--district :deep(.n-select){flex:1 1 128px;min-width:0}.region-add--district :deep(.n-button){flex-shrink:0}@media(max-width:480px){.region-heading :deep(.n-select){flex:1 1 180px}.region-add--district :deep(.n-select){flex:1 1 40%}}
</style>
