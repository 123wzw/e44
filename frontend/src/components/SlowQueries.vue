<template>
  <div>
    <div class="panel" style="margin-bottom: 24px">
      <div class="panel-header">
        <div class="panel-title">慢查询列表</div>
        <select v-model="sortBy" class="select">
          <option value="duration">按执行时间</option>
          <option value="count">按出现次数</option>
        </select>
      </div>
      <div style="overflow-x: auto">
        <table class="table">
          <thead>
            <tr>
              <th>SQL 语句</th>
              <th>数据库</th>
              <th>类型</th>
              <th>执行时间</th>
              <th>返回行数</th>
              <th>时间</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="query in sortedQueries" :key="query.id">
              <td style="max-width: 400px; font-family: monospace; font-size: 12px">
                {{ query.sql }}
              </td>
              <td>
                <span class="log-db" :class="query.database_type">{{ query.database_type }}</span>
              </td>
              <td>
                <span class="log-type" :class="query.query_type">{{ query.query_type }}</span>
              </td>
              <td :style="{ color: query.duration_ns >= 1000000000 ? 'var(--danger)' : 'var(--warning)' }">
                {{ formatDuration(query.duration_ns) }}
              </td>
              <td>{{ query.rows_returned || query.rows_affected || 0 }}</td>
              <td style="color: var(--text-muted); font-size: 12px">
                {{ formatTime(query.timestamp) }}
              </td>
            </tr>
          </tbody>
        </table>
        <div v-if="slowQueries.length === 0" style="padding: 40px; text-align: center; color: var(--text-muted)">
          暂无慢查询数据
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'

const slowQueries = ref([])
const sortBy = ref('duration')

const sortedQueries = computed(() => {
  const sorted = [...slowQueries.value]
  if (sortBy.value === 'duration') {
    sorted.sort((a, b) => b.duration_ns - a.duration_ns)
  }
  return sorted.slice(0, 50)
})

const formatTime = (ts) => {
  if (!ts) return ''
  const d = new Date(ts)
  return d.toLocaleString('zh-CN', { hour12: false })
}

const formatDuration = (ns) => {
  if (!ns) return '0'
  if (ns < 1000) return ns + 'ns'
  if (ns < 1000000) return (ns / 1000).toFixed(2) + 'μs'
  if (ns < 1000000000) return (ns / 1000000).toFixed(2) + 'ms'
  return (ns / 1000000000).toFixed(2) + 's'
}

const fetchSlowQueries = async () => {
  try {
    const res = await fetch('/api/slow-queries?limit=100')
    const data = await res.json()
    slowQueries.value = data.data || []
  } catch (e) {
    console.error('Failed to fetch slow queries:', e)
  }
}

onMounted(() => {
  fetchSlowQueries()
  setInterval(fetchSlowQueries, 5000)
})
</script>
