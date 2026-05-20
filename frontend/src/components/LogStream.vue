<template>
  <div class="panel">
    <div class="panel-header">
      <div class="panel-title">实时 SQL 审计日志</div>
      <div class="filters">
        <input
          v-model="searchQuery"
          class="input"
          placeholder="搜索 SQL 语句..."
          style="width: 300px"
        />
        <select v-model="filterDb" class="select">
          <option value="">全部数据库</option>
          <option value="mysql">MySQL</option>
          <option value="postgresql">PostgreSQL</option>
        </select>
        <select v-model="filterType" class="select">
          <option value="">全部类型</option>
          <option value="SELECT">SELECT</option>
          <option value="INSERT">INSERT</option>
          <option value="UPDATE">UPDATE</option>
          <option value="DELETE">DELETE</option>
        </select>
        <select v-model="filterStatus" class="select">
          <option value="">全部状态</option>
          <option value="success">成功</option>
          <option value="blocked">已阻断</option>
          <option value="error">错误</option>
        </select>
        <button class="btn" @click="clearLogs">清空</button>
      </div>
    </div>
    <div class="log-stream" ref="logContainer">
      <div
        v-for="event in filteredEvents"
        :key="event.id"
        class="log-entry"
        :class="{ new: event.isNew, blocked: event.status === 'blocked', error: event.status === 'error' }"
      >
        <span class="log-time">{{ formatTime(event.timestamp) }}</span>
        <span class="log-db" :class="event.database_type">{{ event.database_type }}</span>
        <span class="log-type" :class="event.query_type">{{ event.query_type }}</span>
        <span class="log-status">
          <span v-if="event.status === 'blocked'" class="status-badge status-blocked">🚫 已阻断</span>
          <span v-else-if="event.status === 'error'" class="status-badge status-error">❌ 错误</span>
          <span v-else class="status-badge status-success">✓ 成功</span>
        </span>
        <span class="log-sql">
          {{ event.sql }}
          <span v-if="event.error_message" class="error-msg">{{ event.error_message }}</span>
        </span>
        <span class="log-duration" :class="getDurationClass(event.duration_ns)">
          {{ formatDuration(event.duration_ns) }}
        </span>
      </div>
      <div v-if="filteredEvents.length === 0" style="padding: 40px; text-align: center; color: var(--text-muted)">
        暂无日志数据
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, nextTick } from 'vue'

const props = defineProps({
  ws: Object
})

const events = ref([])
const searchQuery = ref('')
const filterDb = ref('')
const filterType = ref('')
const filterStatus = ref('')
const logContainer = ref(null)

const filteredEvents = computed(() => {
  return events.value.filter(e => {
    const matchSearch = !searchQuery.value || 
      e.sql.toLowerCase().includes(searchQuery.value.toLowerCase())
    const matchDb = !filterDb.value || e.database_type === filterDb.value
    const matchType = !filterType.value || e.query_type === filterType.value
    const matchStatus = !filterStatus.value || e.status === filterStatus.value
    return matchSearch && matchDb && matchType && matchStatus
  })
})

const formatTime = (ts) => {
  if (!ts) return ''
  const d = new Date(ts)
  return d.toLocaleTimeString('zh-CN', { hour12: false }) + '.' + 
    String(d.getMilliseconds()).padStart(3, '0')
}

const formatDuration = (ns) => {
  if (!ns) return '0'
  if (ns < 1000) return ns + 'ns'
  if (ns < 1000000) return (ns / 1000).toFixed(2) + 'μs'
  if (ns < 1000000000) return (ns / 1000000).toFixed(2) + 'ms'
  return (ns / 1000000000).toFixed(2) + 's'
}

const getDurationClass = (ns) => {
  if (ns >= 1000000000) return 'very-slow'
  if (ns >= 100000000) return 'slow'
  return ''
}

const clearLogs = () => {
  events.value = []
}

const handleMessage = (e) => {
  try {
    const data = JSON.parse(e.data)
    if (data.type === 'event') {
      const event = data.data
      event.isNew = true
      if (!event.status) event.status = 'success'
      events.value.unshift(event)
      
      if (events.value.length > 500) {
        events.value = events.value.slice(0, 500)
      }
      
      setTimeout(() => {
        event.isNew = false
      }, 1000)
      
      nextTick(() => {
        if (logContainer.value) {
          logContainer.value.scrollTop = 0
        }
      })
    }
  } catch (err) {
    console.error('Failed to parse message:', err)
  }
}

const fetchInitialEvents = async () => {
  try {
    const res = await fetch('/api/events?limit=100')
    const data = await res.json()
    events.value = (data.data || []).map(e => ({ ...e, status: e.status || 'success' }))
  } catch (e) {
    console.error('Failed to fetch events:', e)
  }
}

onMounted(() => {
  fetchInitialEvents()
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
.panel {
  background: var(--bg-secondary);
  border-radius: 12px;
  border: 1px solid var(--border-color);
  height: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.panel-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 16px 20px;
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.panel-title {
  font-size: 16px;
  font-weight: 600;
  color: var(--text-primary);
}

.filters {
  display: flex;
  gap: 8px;
  align-items: center;
}

.input,
.select {
  padding: 8px 12px;
  background: var(--bg-tertiary);
  border: 1px solid var(--border-color);
  border-radius: 8px;
  color: var(--text-primary);
  font-size: 13px;
  outline: none;
  transition: border-color 0.2s;
}

.input:focus,
.select:focus {
  border-color: var(--primary);
}

.btn {
  padding: 8px 16px;
  background: var(--bg-tertiary);
  border: 1px solid var(--border-color);
  border-radius: 8px;
  color: var(--text-primary);
  cursor: pointer;
  font-size: 13px;
  transition: all 0.2s;
}

.btn:hover {
  background: var(--bg-hover);
}

.log-stream {
  flex: 1;
  overflow: auto;
  padding: 8px 0;
}

.log-entry {
  display: grid;
  grid-template-columns: 100px 80px 70px 80px 1fr 100px;
  gap: 12px;
  padding: 10px 20px;
  font-size: 13px;
  border-bottom: 1px solid var(--border-color);
  align-items: center;
  transition: background 0.2s;
}

.log-entry:hover {
  background: var(--bg-hover);
}

.log-entry.new {
  background: rgba(99, 102, 241, 0.1);
  animation: slideIn 0.3s ease;
}

.log-entry.blocked {
  background: rgba(239, 68, 68, 0.08);
  border-left: 3px solid #ef4444;
}

.log-entry.error {
  background: rgba(239, 68, 68, 0.05);
}

@keyframes slideIn {
  from {
    opacity: 0;
    transform: translateY(-10px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.log-time {
  font-family: 'Consolas', 'Monaco', monospace;
  color: var(--text-muted);
  font-size: 12px;
}

.log-db {
  padding: 2px 8px;
  border-radius: 12px;
  font-size: 11px;
  font-weight: 500;
  text-align: center;
}

.log-db.mysql {
  background: rgba(249, 115, 22, 0.2);
  color: #f97316;
}

.log-db.postgresql {
  background: rgba(59, 130, 246, 0.2);
  color: #3b82f6;
}

.log-type {
  padding: 2px 8px;
  border-radius: 4px;
  font-size: 11px;
  font-weight: 600;
  text-align: center;
  text-transform: uppercase;
}

.log-type.SELECT {
  background: rgba(34, 197, 94, 0.2);
  color: #22c55e;
}

.log-type.INSERT {
  background: rgba(59, 130, 246, 0.2);
  color: #3b82f6;
}

.log-type.UPDATE {
  background: rgba(234, 179, 8, 0.2);
  color: #eab308;
}

.log-type.DELETE {
  background: rgba(239, 68, 68, 0.2);
  color: #ef4444;
}

.status-badge {
  display: inline-block;
  padding: 2px 8px;
  border-radius: 12px;
  font-size: 11px;
  font-weight: 500;
  white-space: nowrap;
}

.status-success {
  background: rgba(34, 197, 94, 0.15);
  color: #22c55e;
}

.status-blocked {
  background: rgba(239, 68, 68, 0.2);
  color: #ef4444;
}

.status-error {
  background: rgba(239, 68, 68, 0.15);
  color: #ef4444;
}

.log-sql {
  font-family: 'Consolas', 'Monaco', monospace;
  color: var(--text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 12px;
}

.error-msg {
  color: #ef4444;
  font-size: 11px;
  margin-left: 8px;
}

.log-duration {
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 12px;
  color: var(--text-muted);
  text-align: right;
}

.log-duration.slow {
  color: #f97316;
}

.log-duration.very-slow {
  color: #ef4444;
  font-weight: 600;
}
</style>
