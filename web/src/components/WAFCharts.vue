<script setup lang="ts">
import {computed} from 'vue'
import {use} from 'echarts/core'
import {BarChart,PieChart} from 'echarts/charts'
import {GridComponent,LegendComponent,TooltipComponent} from 'echarts/components'
import {CanvasRenderer} from 'echarts/renderers'
import VChart from 'vue-echarts'
import {useTheme} from '../composables/useTheme'
use([CanvasRenderer,BarChart,PieChart,GridComponent,LegendComponent,TooltipComponent])
const props=defineProps<{trend:{from:string;detect:number;block:number}[];categories:{label:string;count:number}[]}>()
const {palette,isDark}=useTheme()
const tooltip=computed(()=>({backgroundColor:palette.value.surface,borderColor:palette.value.border,textStyle:{color:palette.value.text,fontSize:12}}))
const trendOption=computed(()=>({
 grid:{left:8,right:12,top:30,bottom:8,containLabel:true},
 legend:{top:0,right:0,textStyle:{color:palette.value.secondary,fontSize:11}},
 tooltip:{...tooltip.value,trigger:'axis',axisPointer:{type:'shadow'}},
 xAxis:{type:'category',data:props.trend.map(b=>new Date(b.from).toLocaleTimeString([],{hour:'2-digit',minute:'2-digit'})),axisLabel:{color:palette.value.secondary,fontSize:11},axisTick:{show:false}},
 yAxis:{type:'value',min:0,minInterval:1,splitNumber:4,axisLabel:{color:palette.value.secondary,fontSize:11},splitLine:{lineStyle:{color:palette.value.border,type:'dashed'}}},
 series:[{name:'仅检测',type:'bar',stack:'events',barMaxWidth:36,data:props.trend.map(b=>b.detect),itemStyle:{color:palette.value.brand}},{name:'已拦截',type:'bar',stack:'events',barMaxWidth:36,data:props.trend.map(b=>b.block),itemStyle:{color:isDark.value?'#f87171':'#dc2626'}}]
}))
const categoryOption=computed(()=>({
 color:[palette.value.brand,palette.value.chartSecondary,'#d97706','#8b5cf6','#e11d48','#64748b','#0891b2'],
 tooltip:{...tooltip.value,trigger:'item',formatter:'{b}: {c} ({d}%)'},
 legend:{type:'scroll',bottom:0,textStyle:{color:palette.value.secondary,fontSize:11}},
 series:[{type:'pie',radius:['45%','70%'],center:['50%','43%'],avoidLabelOverlap:true,label:{show:false},data:props.categories.map(c=>({name:c.label,value:c.count}))}]
}))
</script>
<template>
 <div class="waf-chart-grid">
  <section><strong>事件趋势（4 小时分段）</strong><VChart v-if="trend.length" class="chart" :option="trendOption" autoresize data-testid="waf-trend-chart"/><p v-else class="empty">暂无趋势数据</p></section>
  <section><strong>命中类型分布</strong><VChart v-if="categories.length" class="chart" :option="categoryOption" autoresize data-testid="waf-category-chart"/><p v-else class="empty">暂无命中数据</p></section>
 </div>
</template>
<style scoped>
.waf-chart-grid{display:grid;grid-template-columns:minmax(0,1.3fr) minmax(0,1fr);gap:20px;margin-top:14px}.waf-chart-grid section{min-width:0}.waf-chart-grid strong{font-size:13px}.chart{height:210px;width:100%}.empty{height:210px;display:grid;place-items:center;color:var(--fonu-text-secondary);font-size:12px;margin:0}@container(max-width:650px){.waf-chart-grid{grid-template-columns:1fr;gap:12px}}
</style>
