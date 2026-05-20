<template>
  <div class="alerts-container">
    <div class="page-header">
      <h2>安全告警</h2>
      <div class="header-actions">
        <div class="severity-filter">
          <button
            v-for="sev in severities"
            :key="sev.value"
            class="filter-btn"
            :class="{ active: severityFilter === sev.value }"
            @click="severityFilter = sev.value"
          >
            {{ sev.label }}
          </button>
        </div>
      </div>
    </div>

    <div class="alerts-stats">
      <div v-for="stat in alertStats" :key="stat.label" class="alert-stat-card" :class="stat.class">
        <div class="stat-icon">{{ stat.icon }}</div>
        <div class="stat-info">
          <div class="stat-count">{{ stat.count }}</div>
          <div class="stat-label">{{ stat.label }}</div>
        </div>
      </div>
    </div>

    <div class="alerts-table-container">
      <div class="table-header">
        <span class="col-time">时间</span>
        <span class="col-severity">级别</span>
        <span class="col-action">动作</span>
        <span class="col-rule">规则</span>
        <span class="col-sql">SQL 语句</span>
        <span class="col-source">来源</span>
      </div>
      <div class="table-body">
        <div
          v-for="alert in filteredAlerts"
          :key="alert.id"
          class="table-row"
          :class="[`severity-${alert.severity}`, { blocked: alert.blocked }]"
        >
          <span class="col-time">{{ formatTime(alert.timestamp) }}</span>
          <span class="col-severity">
            <span class="severity-badge" :class="`badge-${alert.severity}`">
              {{ getSeverityLabel(alert.severity) }}
            </span>
          </span>
          <span class="col-action">
            <span class="action-badge" :class="alert.blocked ? 'badge-block' : 'badge-alert'">
              {{ alert.blocked ? '已阻断' : '告警' }}
            </span>
          </span>
          <span class="col-rule">{{ alert.rule_name }}</span>
          <span class="col-sql">
            <code class="sql-code">{{ alert.sql }}</code>
            <div class="matched-text">匹配: <code>{{ alert.matched_text }}</code></div>
          </span>
          <span class="col-source">
            <div>{{ alert.user || '-' }}@{{ alert.client_ip }}</div>
            <div class="source-detail">{{ alert.database_type }} / {{ alert.comm }}</div>
          </span>
        </div>
        <div v-if="filteredAlerts.length === 0" class="empty-state">
          <div class="empty-icon">✅</div>
          <div class="empty-text">暂无安全告警</div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'

const props = defineProps({
  ws: Object
})

const alerts = ref([])
const severityFilter = ref('all')

const severities = [
  { value: 'all', label: '全部' },
  { value: 'critical', label: '严重' },
  { value: 'high', label: '高危' },
  { value: 'medium', label: '中危' },
  { value: 'low', label: '低危' }
]

const filteredAlerts = computed(() => {
  if (severityFilter.value === 'all') {
    return alerts.value
  }
  return alerts.value.filter(a => a.severity === severityFilter.value)
})

const alertStats = computed(() => {
  const counts = { critical: 0, high: 0, medium: 0, low: 0, blocked: 0 }
  alerts.value.forEach(a => {
    counts[a.severity]++
    if (a.blocked) counts.blocked++
  })
  return [
    { label: '严重', count: counts.critical, icon: '🔴', class: 'critical' },
    { label: '高危', count: counts.high, icon: '🟠', class: 'high' },
    { label: '中危', count: counts.medium, icon: '🟡', class: 'medium' },
    { label: '低危', count: counts.low, icon: '🔵', class: 'low' },
    { label: '已阻断', count: counts.blocked, icon: '🚫', class: 'blocked' }
  ]
})

const getSeverityLabel = (sev) => {
  const map = { critical: '严重', high: '高危', medium: '中危', low: '低危' }
  return map[sev] || sev
}

const formatTime = (ts) => {
  if (!ts) return ''
  const d = new Date(ts)
  return d.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  })
}

const handleMessage = (event) => {
  try {
    const data = JSON.parse(event.data)
    if (data.type === 'alert') {
      alerts.value.unshift(data.data)
      if (alerts.value.length > 500) {
        alerts.value = alerts.value.slice(0, 500)
      }
    }
  } catch (e) {
    console.error('Failed to parse message:', e)
  }
}

const fetchAlerts = async () => {
  try {
    const res = await fetch('/api/alerts?limit=200')
    const data = await res.json()
    alerts.value = (data.data || []).reverse()
  } catch (e) {
    console.error('Failed to fetch alerts:', e)
  }
}

onMounted(() => {
  fetchAlerts()
  if (props.ws) {
    props.ws.addEventListener('message', handleMessage)
  }
})

onUnmounted(() => {
  if (props.ws) {
    props.ws.removeEventListener('message', handleMessage)
  }
})
</script>

<style scoped>
.alerts-container {
  display: flex;
  flex-direction: column;
  gap: 20px;
  height: 100%;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.page-header h2 {
  margin: 0;
  font-size: 20px;
  color: var(--text-primary);
}

.severity-filter {
  display: flex;
  gap: 8px;
}

.filter-btn {
  padding: 6px 16px;
  border: 1px solid var(--border-color);
  background: var(--bg-secondary);
  color: var(--text-secondary);
  border-radius: 20px;
  cursor: pointer;
  font-size: 13px;
  transition: all 0.2s;
}

.filter-btn:hover {
  border-color: var(--primary);
  color: var(--primary);
}

.filter-btn.active {
  background: var(--primary);
  border-color: var(--primary);
  color: white;
}

.alerts-stats {
  display: grid;
  grid-template-columns: repeat(5, 1fr);
  gap: 16px;
}

.alert-stat-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 16px;
  background: var(--bg-secondary);
  border-radius: 12px;
  border: 1px solid var(--border-color);
}

.alert-stat-card.critical { border-left: 4px solid #ef4444; }
.alert-stat-card.high { border-left: 4px solid #f97316; }
.alert-stat-card.medium { border-left: 4px solid #eab308; }
.alert-stat-card.low { border-left: 4px solid #3b82f6; }
.alert-stat-card.blocked { border-left: 4px solid #8b5cf6; }

.stat-icon {
  font-size: 28px;
}

.stat-info {
  display: flex;
  flex-direction: column;
}

.stat-count {
  font-size: 24px;
  font-weight: 700;
  color: var(--text-primary);
}

.stat-label {
  font-size: 12px;
  color: var(--text-secondary);
}

.alerts-table-container {
  flex: 1;
  background: var(--bg-secondary);
  border-radius: 12px;
  border: 1px solid var(--border-color);
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.table-header {
  display: grid;
  grid-template-columns: 160px 80px 80px 140px 1fr 180px;
  padding: 12px 16px;
  background: var(--bg-tertiary);
  border-bottom: 1px solid var(--border-color);
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary);
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.table-body {
  flex: 1;
  overflow: auto;
}

.table-row {
  display: grid;
  grid-template-columns: 160px 80px 80px 140px 1fr 180px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--border-color);
  font-size: 13px;
  transition: background 0.2s;
  align-items: start;
  gap: 8px;
}

.table-row:hover {
  background: var(--bg-hover);
}

.table-row.blocked {
  background: rgba(239, 68, 68, 0.05);
}

.severity-badge,
.action-badge {
  display: inline-block;
  padding: 2px 8px;
  border-radius: 12px;
  font-size: 11px;
  font-weight: 500;
}

.badge-critical { background: rgba(239, 68, 68, 0.2); color: #ef4444; }
.badge-high { background: rgba(249, 115, 22, 0.2); color: #f97316; }
.badge-medium { background: rgba(234, 179, 8, 0.2); color: #eab308; }
.badge-low { background: rgba(59, 130, 246, 0.2); color: #3b82f6; }

.badge-block { background: rgba(239, 68, 68, 0.2); color: #ef4444; }
.badge-alert { background: rgba(234, 179, 8, 0.2); color: #eab308; }

.sql-code {
  display: block;
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 12px;
  color: var(--text-primary);
  background: var(--bg-tertiary);
  padding: 6px 8px;
  border-radius: 6px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 100%;
}

.matched-text {
  margin-top: 4px;
  font-size: 11px;
  color: var(--text-secondary);
}

.matched-text code {
  background: rgba(239, 68, 68, 0.1);
  color: #ef4444;
  padding: 1px 4px;
  border-radius: 4px;
  font-size: 10px;
}

.source-detail {
  font-size: 11px;
  color: var(--text-secondary);
  margin-top: 2px;
}

.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 60px 20px;
  color: var(--text-secondary);
}

.empty-icon {
  font-size: 48px;
  margin-bottom: 12px;
}

.empty-text {
  font-size: 14px;
}
</style>
