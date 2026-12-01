<script setup lang="ts">
import {computed} from 'vue'
import {use} from 'echarts/core'
import {BarChart,PieChart} from 'echarts/charts'
import {GridComponent,LegendComponent,TooltipComponent,TitleComponent} from 'echarts/components'
import {CanvasRenderer} from 'echarts/renderers'
import VChart from 'vue-echarts'
import {useTheme} from '../composables/useTheme'
use([CanvasRenderer,BarChart,PieChart,GridComponent,LegendComponent,TooltipComponent,TitleComponent])
const props=defineProps<{trend:{from:string;detect:number;block:number;whitelist?:number}[];categories:{label:string;count:number}[];timeZone?:string}>()
const {palette,isDark}=useTheme()
const tooltip=computed(()=>({backgroundColor:palette.value.surface,borderColor:palette.value.border,textStyle:{color:palette.value.text,fontSize:12}}))
const total=computed(()=>props.categories.reduce((n,c)=>n+c.count,0))
const colors=computed(()=>[palette.value.brand,palette.value.chartSecondary,'#d97706','#8b5cf6','#e11d48','#64748b','#0891b2'])
function bucketLabel(value:string){
 const date=new Date(value)
 if(Number.isNaN(date.getTime()))return value
 const options:Intl.DateTimeFormatOptions={month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',hourCycle:'h23'}
 try{return new Intl.DateTimeFormat('zh-CN',{...options,timeZone:props.timeZone||'Asia/Shanghai'}).format(date)}catch{return new Intl.DateTimeFormat('zh-CN',{...options,timeZone:'UTC'}).format(date)+' UTC'}
}
const trendOption=computed(()=>({
 grid:{left:12,right:16,top:40,bottom:12,containLabel:true},
 legend:{top:0,right:0,textStyle:{color:palette.value.secondary,fontSize:12}},
 tooltip:{...tooltip.value,trigger:'axis',axisPointer:{type:'shadow'}},
 xAxis:{type:'category',data:props.trend.map(b=>bucketLabel(b.from)),axisLabel:{color:palette.value.secondary,fontSize:11},axisTick:{show:false},axisLine:{lineStyle:{color:palette.value.border}}},
 yAxis:{type:'value',min:0,minInterval:1,splitNumber:4,axisLabel:{color:palette.value.secondary,fontSize:11},splitLine:{lineStyle:{color:palette.value.border,type:'dashed'}}},
 series:[{name:'仅检测',type:'bar',stack:'events',barMaxWidth:48,data:props.trend.map(b=>b.detect),itemStyle:{color:palette.value.brand}},{name:'已拦截',type:'bar',stack:'events',barMaxWidth:48,data:props.trend.map(b=>b.block),itemStyle:{color:isDark.value?'#f87171':'#dc2626'}},{name:'白名单放行',type:'bar',stack:'events',barMaxWidth:48,data:props.trend.map(b=>b.whitelist||0),itemStyle:{color:isDark.value?'#94a3b8':'#64748b'}}]
}))
const categoryOption=computed(()=>({
 color:colors.value,
 title:{text:total.value.toLocaleString('zh-CN'),subtext:'命中请求',left:'center',top:'center',textStyle:{color:palette.value.text,fontSize:23,fontWeight:600},subtextStyle:{color:palette.value.secondary,fontSize:11}},
 tooltip:{...tooltip.value,trigger:'item',formatter:'{b}: {c} ({d}%)'},
 series:[{type:'pie',radius:['58%','82%'],center:['50%','50%'],avoidLabelOverlap:true,label:{show:false},data:props.categories.map(c=>({name:c.label,value:c.count}))}]
}))
</script>
<template>
 <div class="waf-chart-grid">
  <section class="trend-section"><div class="chart-heading"><strong>事件趋势</strong><small>按时间观察检测与拦截</small></div><VChart v-if="trend.length" class="trend-chart" :option="trendOption" autoresize data-testid="waf-trend-chart"/><p v-else class="empty">暂无趋势数据</p></section>
  <section class="category-section"><div class="chart-heading"><strong>命中类型分布</strong><small>按普通事件分类 · 不含白名单</small></div>
   <div v-if="total>0" class="category-content"><VChart class="category-chart" :option="categoryOption" autoresize data-testid="waf-category-chart"/><div class="category-list"><div v-for="(category,i) in categories" :key="category.label" class="category-row"><span><i :style="{background:colors[i%colors.length]}"/>{{category.label}}</span><strong>{{category.count}}</strong><small>{{(category.count/total*100).toFixed(1)}}%</small></div></div></div>
   <div v-else class="empty"><span>暂无实际命中事件</span></div>
  </section>
 </div>
</template>
<style scoped>
.waf-chart-grid{display:grid;min-width:0;grid-template-columns:minmax(0,1.6fr) minmax(0,1fr);gap:22px}.waf-chart-grid section{min-width:0}.chart-heading{display:grid;gap:3px}.chart-heading strong{font-size:14px}.chart-heading small{font-size:12px;color:var(--fonu-text-secondary)}.trend-chart{height:265px;width:100%}.category-section{border-left:1px solid var(--fonu-border);padding-left:20px}.category-content{display:grid;grid-template-columns:minmax(110px,1fr) minmax(125px,1fr);gap:8px;align-items:center;min-height:265px}.category-chart{height:220px;min-width:0;width:100%}.category-list{display:grid;gap:9px;min-width:0}.category-row{display:grid;grid-template-columns:minmax(0,1fr) auto auto;gap:8px;align-items:center;font-size:12px;font-variant-numeric:tabular-nums}.category-row>span{display:flex;align-items:center;gap:6px;min-width:0;overflow-wrap:anywhere}.category-row i{width:8px;height:8px;flex-shrink:0;border-radius:50%}.category-row small{color:var(--fonu-text-secondary);text-align:right;min-width:4ch}.empty{height:265px;display:grid;place-items:center;color:var(--fonu-text-secondary);font-size:12px;margin:0}
@container(max-width:1120px){.category-content{grid-template-columns:minmax(0,1fr);gap:0}.category-chart{height:170px}.category-list{padding-bottom:10px}}
@container(max-width:760px){.waf-chart-grid{grid-template-columns:minmax(0,1fr);gap:16px}.category-section{border-left:0;border-top:1px solid var(--fonu-border);padding-left:0;padding-top:14px}.category-content{grid-template-columns:minmax(110px,1fr) minmax(125px,1fr);min-height:185px}.trend-chart{height:240px}.category-chart{height:185px}}
@container(max-width:400px){.category-content{grid-template-columns:minmax(0,1fr)}}
</style>
