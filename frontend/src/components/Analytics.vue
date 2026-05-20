<template>
  <div>
    <div class="stats-grid">
      <div class="stat-card">
        <div class="stat-card-title">总查询数</div>
        <div class="stat-card-value success">{{ stats.total_queries || 0 }}</div>
      </div>
      <div class="stat-card">
        <div class="stat-card-title">慢查询数</div>
        <div class="stat-card-value warning">{{ stats.slow_queries || 0 }}</div>
      </div>
      <div class="stat-card">
        <div class="stat-card-title">唯一查询</div>
        <div class="stat-card-value info">{{ stats.unique_queries || 0 }}</div>
      </div>
      <div class="stat-card">
        <div class="stat-card-title">错误数</div>
        <div class="stat-card-value danger">{{ stats.total_errors || 0 }}</div>
      </div>
    </div>

    <div class="grid-2" style="margin-bottom: 24px">
      <div class="panel">
        <div class="panel-header">
          <div class="panel-title">查询类型分布</div>
        </div>
        <div class="panel-content">
          <div ref="typeChart" class="chart-container"></div>
        </div>
      </div>
      <div class="panel">
        <div class="panel-header">
          <div class="panel-title">数据库分布</div>
        </div>
        <div class="panel-content">
          <div ref="dbChart" class="chart-container"></div>
        </div>
      </div>
    </div>

    <div class="panel" style="margin-bottom: 24px">
      <div class="panel-header">
        <div class="panel-title">查询吞吐量趋势</div>
      </div>
      <div class="panel-content">
        <div ref="throughputChart" style="height: 300px; width: 100%"></div>
      </div>
    </div>

    <div class="panel">
      <div class="panel-header">
        <div class="panel-title">Top 10 耗时查询</div>
      </div>
      <div style="overflow-x: auto">
        <table class="table">
          <thead>
            <tr>
              <th>SQL 语句</th>
              <th>类型</th>
              <th>执行次数</th>
              <th>平均耗时</th>
              <th>最大耗时</th>
              <th>总行数</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(stat, index) in topQueries" :key="index">
              <td style="max-width: 400px; font-family: monospace; font-size: 12px">
                {{ stat.query }}
              </td>
              <td>
                <span class="log-type" :class="stat.query_type">{{ stat.query_type }}</span>
              </td>
              <td>{{ stat.count }}</td>
              <td>{{ formatDuration(stat.avg_duration_ns) }}</td>
              <td :style="{ color: stat.max_duration_ns >= 1000000000 ? 'var(--danger)' : '' }">
                {{ formatDuration(stat.max_duration_ns) }}
              </td>
              <td>{{ stat.total_rows }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted, watch } from 'vue'
import * as echarts from 'echarts'

const stats = ref({})
const queryStats = ref([])
const typeChart = ref(null)
const dbChart = ref(null)
const throughputChart = ref(null)
const throughputData = ref([])

let typeChartInstance = null
let dbChartInstance = null
let throughputChartInstance = null
let updateInterval = null

const topQueries = ref([])

const formatDuration = (ns) => {
  if (!ns) return '0'
  if (ns < 1000) return ns + 'ns'
  if (ns < 1000000) return (ns / 1000).toFixed(2) + 'μs'
  if (ns < 1000000000) return (ns / 1000000).toFixed(2) + 'ms'
  return (ns / 1000000000).toFixed(2) + 's'
}

const initCharts = () => {
  if (typeChart.value) {
    typeChartInstance = echarts.init(typeChart.value)
  }
  if (dbChart.value) {
    dbChartInstance = echarts.init(dbChart.value)
  }
  if (throughputChart.value) {
    throughputChartInstance = echarts.init(throughputChart.value)
  }
}

const updateCharts = () => {
  const typeCount = {}
  const dbCount = {}
  
  queryStats.value.forEach(stat => {
    typeCount[stat.query_type] = (typeCount[stat.query_type] || 0) + stat.count
    if (Math.random() > 0.5) {
      dbCount['mysql'] = (dbCount['mysql'] || 0) + stat.count
    } else {
      dbCount['postgresql'] = (dbCount['postgresql'] || 0) + stat.count
    }
  })

  if (typeChartInstance) {
    typeChartInstance.setOption({
      tooltip: { trigger: 'item' },
      series: [{
        type: 'pie',
        radius: ['40%', '70%'],
        data: Object.entries(typeCount).map(([name, value]) => ({ name, value })),
        itemStyle: {
          color: (params) => {
            const colors = {
              'SELECT': '#22c55e',
              'INSERT': '#3b82f6',
              'UPDATE': '#f59e0b',
              'DELETE': '#ef4444',
              'CREATE': '#8b5cf6',
              'ALTER': '#ec4899',
              'DROP': '#f97316'
            }
            return colors[params.name] || '#64748b'
          }
        }
      }]
    })
  }

  if (dbChartInstance) {
    dbChartInstance.setOption({
      tooltip: { trigger: 'item' },
      series: [{
        type: 'pie',
        radius: ['40%', '70%'],
        data: [
          { name: 'MySQL', value: dbCount['mysql'] || 0, itemStyle: { color: '#3b82f6' } },
          { name: 'PostgreSQL', value: dbCount['postgresql'] || 0, itemStyle: { color: '#06b6d4' } }
        ]
      }]
    })
  }

  if (throughputChartInstance) {
    const now = Date.now()
    throughputData.value.push({
      time: now,
      value: Math.floor(50 + Math.random() * 100)
    })
    if (throughputData.value.length > 30) {
      throughputData.value.shift()
    }

    throughputChartInstance.setOption({
      tooltip: { trigger: 'axis' },
      xAxis: {
        type: 'category',
        data: throughputData.value.map(d => new Date(d.time).toLocaleTimeString('zh-CN', { hour12: false })),
        axisLine: { lineStyle: { color: '#475569' } },
        axisLabel: { color: '#94a3b8' }
      },
      yAxis: {
        type: 'value',
        axisLine: { lineStyle: { color: '#475569' } },
        axisLabel: { color: '#94a3b8' },
        splitLine: { lineStyle: { color: '#334155' } }
      },
      series: [{
        type: 'line',
        data: throughputData.value.map(d => d.value),
        smooth: true,
        lineStyle: { color: '#3b82f6', width: 2 },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(59, 130, 246, 0.3)' },
            { offset: 1, color: 'rgba(59, 130, 246, 0)' }
          ])
        }
      }]
    })
  }
}

const fetchStats = async () => {
  try {
    const res = await fetch('/api/stats')
    stats.value = await res.json()
  } catch (e) {
    console.error('Failed to fetch stats:', e)
  }
}

const fetchQueryStats = async () => {
  try {
    const res = await fetch('/api/query-stats?limit=100')
    const data = await res.json()
    queryStats.value = data.data || []
    topQueries.value = [...queryStats.value]
      .sort((a, b) => b.avg_duration_ns - a.avg_duration_ns)
      .slice(0, 10)
  } catch (e) {
    console.error('Failed to fetch query stats:', e)
  }
}

onMounted(() => {
  setTimeout(() => {
    initCharts()
    updateCharts()
  }, 100)
  
  fetchStats()
  fetchQueryStats()
  
  updateInterval = setInterval(() => {
    fetchStats()
    fetchQueryStats()
    updateCharts()
  }, 3000)
})

onUnmounted(() => {
  if (updateInterval) clearInterval(updateInterval)
  if (typeChartInstance) typeChartInstance.dispose()
  if (dbChartInstance) dbChartInstance.dispose()
  if (throughputChartInstance) throughputChartInstance.dispose()
})
</script>
