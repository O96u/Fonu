<script setup lang="ts">
import {ref,computed,onMounted} from 'vue'
import {NSelect,NButton} from 'naive-ui'
import FieldHelp from './FieldHelp.vue'
import type {RegionPolicy} from '../api/types'
import {mainlandCities} from '../constants/mainlandCities'
import {mainlandDistricts} from '../constants/mainlandDistricts'
import {api,type GeoDatabaseStatus} from '../api/client'
const props=defineProps<{value:RegionPolicy;allowInherit?:boolean;legacyChinaOnly?:boolean}>()
const emit=defineEmits<{'update:value':[value:RegionPolicy];'clear-legacy':[]}>()
const provinces=Object.keys(mainlandCities).map(value=>({label:value,value}))
const modes=computed(()=>[...(props.allowInherit?[{label:'继承全局',value:'inherit'}]:[]),{label:props.allowInherit?'不继承地域策略':'关闭',value:'off'},{label:'仅中国大陆访问',value:'china'},{label:'仅中国大陆访问（旧 CIDR 库）',value:'china_legacy'},{label:'仅允许指定地区',value:'allow'},{label:'仅大陆 · 排除指定地区',value:'deny'}])
const province=ref(''),city=ref(''),district=ref(''),isp=ref('')
const operators=[{label:'全部运营商',value:''},...['电信','联通','移动'].map(value=>({label:value,value}))]
const db=ref<GeoDatabaseStatus|null>(null)
const ipv4District=computed(()=>!!db.value?.ipv4?.ready&&db.value?.ipv4?.district===true)
const ipv6District=computed(()=>!!db.value?.ipv6?.ready&&db.value?.ipv6?.district===true)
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
function add(){if(!province.value||(district.value&&!districtReady.value)||rows.value.length>=64||rows.value.some(r=>r.province===province.value&&(r.city||'')===city.value&&(r.district||'')===district.value&&(r.isp||'')===isp.value))return;emit('update:value',{mode:props.value.mode,regions:[...rows.value,{province:province.value,city:city.value,...(districtReady.value&&district.value?{district:district.value}:{}),...(isp.value?{isp:isp.value}:{})}]});city.value='';district.value='';isp.value=''}
function remove(i:number){emit('update:value',{mode:props.value.mode,regions:rows.value.filter((_,j)=>i!==j)})}
</script>
<template>
 <div class="region-policy-editor" data-testid="region-policy-editor">
  <div class="region-heading"><strong>地域策略 <FieldHelp title="地域策略" description="仅按本地 IP 归属地估计省市区县，不代表真实物理位置。地域细分限制只适用于中国大陆公网 IP；未知归属按拒绝处理，黑名单优先。内网及 IP 白名单只豁免地域判断。"/></strong><n-select :value="value.mode|| (allowInherit?'inherit':'off')" :options="modes" @update:value="changeMode"/></div>
  <p v-if="allowInherit" class="region-hint">此设置覆盖全局地域策略。选择旧 CIDR 库可兼容原有仅大陆访问功能。</p>
  <div v-if="legacyChinaOnly" class="region-hint">此服务仍启用了旧版独立大陆限制，现有行为已保留。<n-button text size="tiny" @click="emit('clear-legacy')">移除旧限制</n-button></div>
  <p v-if="value.mode==='china_legacy'" class="region-hint">使用旧中国 CIDR 数据，不需要 XDB 区县数据。</p>
  <p v-else-if="value.mode==='china'||fine" class="region-hint">保存时生成内存网段；数据库更新后重新生成，失败保留原规则。<router-link :to="{name:'settings',query:{tab:'logs'}}">管理 IP 数据</router-link></p>
  <template v-if="fine">
   <p class="region-hint">选择全省、城市、区县及运营商，可组合限制。请先确认本地数据库可用及真实 IP 识别正确。</p>
   <div v-if="!districtReady" class="region-hint">当前数据库未提供可用区县字段，区县选择已禁用。<router-link :to="{name:'settings',query:{tab:'logs'}}">前往 IP 数据导入区县库</router-link></div><p v-else-if="!bothDistrict" class="region-hint">仅 {{ipv4District?'IPv4':'IPv6'}} 库具备区县字段；未提供区县库的地址类型将拒绝公网请求。</p>
   <div class="region-add region-add--district"><n-select data-testid="region-province" :virtual-scroll="false" :value="province||null" filterable :options="provinces" placeholder="选择省份" @update:value="changeProvince"/><n-select data-testid="region-city" :virtual-scroll="false" :value="city" filterable :options="cities" :disabled="!province" placeholder="选择城市" @update:value="changeCity"/><n-select data-testid="region-district" :virtual-scroll="false" v-model:value="district" filterable :options="districts" :disabled="!districtReady||districts.length<=1" :placeholder="districtReady?'选择区县':'区县库未就绪'"/><n-select v-model:value="isp" :options="operators" :disabled="!province" placeholder="运营商"/><n-button size="small" :disabled="!province||rows.length>=64" @click="add">添加地区</n-button></div>
   <div v-for="(r,i) in rows" :key="i" class="region-item"><span>{{r.province}} · {{r.city||(r.district?'直辖市':'全省 / 直辖市')}}{{r.district?' · '+r.district:''}}{{r.isp?' · '+r.isp:''}}</span><n-button text type="error" size="small" @click="remove(i)">移除</n-button></div>
   <p v-if="!districtReady&&rows.some(r=>r.district)" class="region-hint">已有区县策略仍会生效；当前数据库无法确认区县，请重新导入区县数据库或手动调整策略。</p>
   <p v-if="!rows.length" class="region-hint">请至少添加一个地区后保存。</p>
   <p class="region-hint">定位可能有误，不建议替代身份认证。数据库无法确认时公网请求将被拒绝。</p>
  </template>
 </div>
</template>
<style scoped>
.region-policy-editor{display:grid;gap:8px;min-width:0}.region-heading{display:grid;grid-template-columns:minmax(0,1fr) minmax(170px,240px);align-items:center;gap:10px}.region-heading strong{font-size:13px}.region-hint{font-size:12px;color:var(--fonu-text-secondary);margin:0;line-height:1.6}.region-add{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr) auto;align-items:center;gap:8px}.region-item{display:flex;align-items:center;justify-content:space-between;border-bottom:1px solid var(--fonu-border);padding:6px 0;font-size:13px}.region-add--district{grid-template-columns:repeat(4,minmax(0,1fr)) auto}@media(max-width:640px){.region-heading,.region-add,.region-add--district{grid-template-columns:1fr}}
</style>
