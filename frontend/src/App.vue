<template>
  <div class="app-container">
    <header class="app-header">
      <div class="app-title">
        <div class="app-logo">DB</div>
        <span>数据库审计系统</span>
        <span class="status-dot" title="实时监控中"></span>
      </div>
      <div class="stats-bar">
        <div class="stat-item">
          <span class="stat-label">总查询数</span>
          <span class="stat-value">{{ stats.total_queries || 0 }}</span>
        </div>
        <div class="stat-item">
          <span class="stat-label">安全告警</span>
          <span class="stat-value" style="color: var(--danger)">{{ securityStats.total_alerts || 0 }}</span>
        </div>
        <div class="stat-item">
          <span class="stat-label">已阻断</span>
          <span class="stat-value" style="color: var(--warning)">{{ securityStats.blocked_count || 0 }}</span>
        </div>
        <div class="stat-item">
          <span class="stat-label">慢查询</span>
          <span class="stat-value" style="color: var(--warning)">{{ stats.slow_queries || 0 }}</span>
        </div>
        <div class="stat-item">
          <span class="stat-label">错误数</span>
          <span class="stat-value" style="color: var(--danger)">{{ stats.total_errors || 0 }}</span>
        </div>
      </div>
    </header>

    <div class="app-main">
      <nav class="nav-sidebar">
        <div
          v-for="item in navItems"
          :key="item.id"
          class="nav-item"
          :class="{ active: currentView === item.id }"
          @click="currentView = item.id"
        >
          <span class="nav-icon">{{ item.icon }}</span>
          <span>{{ item.label }}</span>
          <span v-if="item.badge && securityStats[item.badge] > 0" class="nav-badge">
            {{ securityStats[item.badge] > 99 ? '99+' : securityStats[item.badge] }}
          </span>
        </div>
      </nav>

      <main class="content-area">
        <LogStream v-if="currentView === 'logs'" :ws="ws" />
        <SecurityAlerts v-else-if="currentView === 'alerts'" :ws="ws" />
        <AlertRules v-else-if="currentView === 'rules'" />
        <SlowQueries v-else-if="currentView === 'slow'" />
        <Analytics v-else-if="currentView === 'analytics'" />
      </main>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted, provide } from 'vue'
import LogStream from './components/LogStream.vue'
import SlowQueries from './components/SlowQueries.vue'
import Analytics from './components/Analytics.vue'
import SecurityAlerts from './components/SecurityAlerts.vue'
import AlertRules from './components/AlertRules.vue'

const currentView = ref('logs')
const stats = ref({})
const securityStats = ref({})

const navItems = [
  { id: 'logs', label: '实时日志', icon: '📋', badge: null },
  { id: 'alerts', label: '安全告警', icon: '🚨', badge: 'total_alerts' },
  { id: 'rules', label: '告警规则', icon: '⚙️', badge: null },
  { id: 'slow', label: '慢查询分析', icon: '🐢', badge: null },
  { id: 'analytics', label: '统计分析', icon: '📊', badge: null }
]

let ws = null
let statsInterval = null

const connectWebSocket = () => {
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  ws = new WebSocket(`${protocol}//${window.location.host}/api/ws`)
  
  ws.onopen = () => console.log('WebSocket connected')
  ws.onclose = () => setTimeout(connectWebSocket, 3000)
  ws.onerror = (e) => console.error('WebSocket error:', e)
}

const fetchStats = async () => {
  try {
    const res = await fetch('/api/stats')
    stats.value = await res.json()
  } catch (e) {
    console.error('Failed to fetch stats:', e)
  }
}

const fetchSecurityStats = async () => {
  try {
    const res = await fetch('/api/alerts/stats')
    securityStats.value = await res.json()
  } catch (e) {
    console.error('Failed to fetch security stats:', e)
  }
}

onMounted(() => {
  connectWebSocket()
  fetchStats()
  fetchSecurityStats()
  statsInterval = setInterval(() => {
    fetchStats()
    fetchSecurityStats()
  }, 2000)
})

onUnmounted(() => {
  if (ws) ws.close()
  if (statsInterval) clearInterval(statsInterval)
})
</script>

<style scoped>
.app-container {
  display: flex;
  flex-direction: column;
  height: 100vh;
  background: var(--bg-primary);
}

.app-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 0 24px;
  height: 64px;
  background: var(--bg-secondary);
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.app-title {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 18px;
  font-weight: 600;
  color: var(--text-primary);
}

.app-logo {
  width: 36px;
  height: 36px;
  border-radius: 8px;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 14px;
  font-weight: bold;
  color: white;
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--success);
  animation: pulse 2s infinite;
}

@keyframes pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.5; }
}

.stats-bar {
  display: flex;
  gap: 32px;
}

.stat-item {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
}

.stat-label {
  font-size: 12px;
  color: var(--text-secondary);
}

.stat-value {
  font-size: 18px;
  font-weight: 600;
  color: var(--text-primary);
}

.app-main {
  display: flex;
  flex: 1;
  overflow: hidden;
}

.nav-sidebar {
  width: 220px;
  background: var(--bg-secondary);
  border-right: 1px solid var(--border-color);
  padding: 16px 0;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.nav-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 20px;
  cursor: pointer;
  transition: all 0.2s;
  color: var(--text-secondary);
  border-left: 3px solid transparent;
  position: relative;
}

.nav-item:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.nav-item.active {
  background: var(--bg-active);
  color: var(--primary);
  border-left-color: var(--primary);
}

.nav-icon {
  font-size: 18px;
}

.nav-badge {
  position: absolute;
  right: 16px;
  background: var(--danger);
  color: white;
  font-size: 11px;
  padding: 2px 6px;
  border-radius: 10px;
  min-width: 18px;
  text-align: center;
}

.content-area {
  flex: 1;
  overflow: auto;
  padding: 24px;
}
</style>
