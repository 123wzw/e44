<template>
  <div class="rules-container">
    <div class="page-header">
      <h2>告警规则配置</h2>
      <button class="btn-primary" @click="showCreateModal = true">
        <span>+ 新增规则</span>
      </button>
    </div>

    <div class="rules-list">
      <div
        v-for="rule in rules"
        :key="rule.id"
        class="rule-card"
        :class="{ disabled: !rule.enabled }"
      >
        <div class="rule-header">
          <div class="rule-title">
            <span class="rule-name">{{ rule.name }}</span>
            <span class="severity-badge" :class="`badge-${rule.severity}`">
              {{ getSeverityLabel(rule.severity) }}
            </span>
            <span class="action-badge" :class="rule.action === 'block' ? 'badge-block' : 'badge-alert'">
              {{ rule.action === 'block' ? '阻断' : '告警' }}
            </span>
          </div>
          <div class="rule-actions">
            <button class="btn-icon" @click="toggleRule(rule)" :title="rule.enabled ? '禁用' : '启用'">
              {{ rule.enabled ? '⏸️' : '▶️' }}
            </button>
            <button class="btn-icon" @click="editRule(rule)" title="编辑">
              ✏️
            </button>
            <button class="btn-icon danger" @click="deleteRule(rule)" title="删除">
              🗑️
            </button>
          </div>
        </div>
        <div class="rule-description">{{ rule.description }}</div>
        <div class="rule-pattern">
          <span class="pattern-label">匹配模式:</span>
          <code>{{ rule.pattern }}</code>
        </div>
        <div class="rule-meta">
          <span>创建时间: {{ formatTime(rule.created_at) }}</span>
          <span v-if="rule.updated_at">更新时间: {{ formatTime(rule.updated_at) }}</span>
        </div>
      </div>
    </div>

    <div v-if="showCreateModal || showEditModal" class="modal-overlay" @click.self="closeModal">
      <div class="modal">
        <div class="modal-header">
          <h3>{{ showEditModal ? '编辑规则' : '新增规则' }}</h3>
          <button class="btn-close" @click="closeModal">×</button>
        </div>
        <div class="modal-body">
          <div class="form-group">
            <label>规则名称</label>
            <input
              v-model="formData.name"
              type="text"
              class="form-input"
              placeholder="请输入规则名称"
            />
          </div>
          <div class="form-group">
            <label>规则描述</label>
            <textarea
              v-model="formData.description"
              class="form-input"
              rows="2"
              placeholder="请输入规则描述"
            ></textarea>
          </div>
          <div class="form-group">
            <label>匹配模式 (正则表达式)</label>
            <input
              v-model="formData.pattern"
              type="text"
              class="form-input"
              placeholder="例如: (?i)password\s*="
            />
            <div class="form-hint">
              使用正则表达式匹配 SQL 语句，(?i) 表示不区分大小写
            </div>
          </div>
          <div class="form-row">
            <div class="form-group">
              <label>严重程度</label>
              <select v-model="formData.severity" class="form-input">
                <option value="low">低危</option>
                <option value="medium">中危</option>
                <option value="high">高危</option>
                <option value="critical">严重</option>
              </select>
            </div>
            <div class="form-group">
              <label>执行动作</label>
              <select v-model="formData.action" class="form-input">
                <option value="alert">仅告警</option>
                <option value="block">阻断并告警</option>
              </select>
            </div>
          </div>
          <div class="form-group">
            <label class="checkbox-label">
              <input v-model="formData.enabled" type="checkbox" />
              <span>启用规则</span>
            </label>
          </div>
        </div>
        <div class="modal-footer">
          <button class="btn-secondary" @click="closeModal">取消</button>
          <button class="btn-primary" @click="saveRule" :disabled="!canSave">
            {{ showEditModal ? '保存修改' : '创建规则' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'

const rules = ref([])
const showCreateModal = ref(false)
const showEditModal = ref(false)
const editingRule = ref(null)

const formData = ref({
  name: '',
  description: '',
  pattern: '',
  severity: 'medium',
  action: 'alert',
  enabled: true
})

const canSave = computed(() => {
  return formData.value.name && formData.value.pattern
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
    hour12: false
  })
}

const fetchRules = async () => {
  try {
    const res = await fetch('/api/rules')
    const data = await res.json()
    rules.value = data.data || []
  } catch (e) {
    console.error('Failed to fetch rules:', e)
  }
}

const toggleRule = async (rule) => {
  const updated = { ...rule, enabled: !rule.enabled }
  try {
    const res = await fetch(`/api/rules/${rule.id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(updated)
    })
    if (res.ok) {
      rule.enabled = !rule.enabled
    }
  } catch (e) {
    console.error('Failed to toggle rule:', e)
  }
}

const editRule = (rule) => {
  editingRule.value = rule
  formData.value = {
    name: rule.name,
    description: rule.description,
    pattern: rule.pattern,
    severity: rule.severity,
    action: rule.action,
    enabled: rule.enabled
  }
  showEditModal.value = true
}

const deleteRule = async (rule) => {
  if (!confirm(`确定要删除规则 "${rule.name}" 吗？`)) return
  try {
    const res = await fetch(`/api/rules/${rule.id}`, {
      method: 'DELETE'
    })
    if (res.ok) {
      rules.value = rules.value.filter(r => r.id !== rule.id)
    }
  } catch (e) {
    console.error('Failed to delete rule:', e)
  }
}

const closeModal = () => {
  showCreateModal.value = false
  showEditModal.value = false
  editingRule.value = null
  formData.value = {
    name: '',
    description: '',
    pattern: '',
    severity: 'medium',
    action: 'alert',
    enabled: true
  }
}

const saveRule = async () => {
  if (!canSave.value) return

  try {
    if (showEditModal.value && editingRule.value) {
      const res = await fetch(`/api/rules/${editingRule.value.id}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(formData.value)
      })
      if (res.ok) {
        const idx = rules.value.findIndex(r => r.id === editingRule.value.id)
        if (idx !== -1) {
          rules.value[idx] = { ...rules.value[idx], ...formData.value }
        }
      }
    } else {
      const res = await fetch('/api/rules', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(formData.value)
      })
      if (res.ok) {
        const newRule = await res.json()
        rules.value.unshift(newRule)
      }
    }
    closeModal()
  } catch (e) {
    console.error('Failed to save rule:', e)
  }
}

onMounted(() => {
  fetchRules()
})
</script>

<style scoped>
.rules-container {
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

.btn-primary {
  padding: 10px 20px;
  background: var(--primary);
  color: white;
  border: none;
  border-radius: 8px;
  cursor: pointer;
  font-size: 14px;
  font-weight: 500;
  transition: opacity 0.2s;
}

.btn-primary:hover:not(:disabled) {
  opacity: 0.9;
}

.btn-primary:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.btn-secondary {
  padding: 10px 20px;
  background: var(--bg-tertiary);
  color: var(--text-primary);
  border: 1px solid var(--border-color);
  border-radius: 8px;
  cursor: pointer;
  font-size: 14px;
  transition: background 0.2s;
}

.btn-secondary:hover {
  background: var(--bg-hover);
}

.btn-icon {
  width: 32px;
  height: 32px;
  border: none;
  background: transparent;
  cursor: pointer;
  border-radius: 6px;
  font-size: 16px;
  transition: background 0.2s;
}

.btn-icon:hover {
  background: var(--bg-hover);
}

.btn-icon.danger:hover {
  background: rgba(239, 68, 68, 0.1);
}

.rules-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.rule-card {
  background: var(--bg-secondary);
  border: 1px solid var(--border-color);
  border-radius: 12px;
  padding: 16px;
  transition: all 0.2s;
}

.rule-card.disabled {
  opacity: 0.5;
}

.rule-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.rule-title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.rule-name {
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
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

.rule-actions {
  display: flex;
  gap: 4px;
}

.rule-description {
  font-size: 13px;
  color: var(--text-secondary);
  margin-bottom: 8px;
}

.rule-pattern {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-bottom: 8px;
}

.pattern-label {
  font-size: 12px;
  color: var(--text-secondary);
  flex-shrink: 0;
  padding-top: 4px;
}

.rule-pattern code {
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 12px;
  background: var(--bg-tertiary);
  padding: 4px 8px;
  border-radius: 6px;
  color: var(--text-primary);
  word-break: break-all;
}

.rule-meta {
  display: flex;
  gap: 16px;
  font-size: 11px;
  color: var(--text-muted);
}

.modal-overlay {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}

.modal {
  background: var(--bg-secondary);
  border-radius: 16px;
  width: 90%;
  max-width: 500px;
  max-height: 90vh;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.modal-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 20px 24px;
  border-bottom: 1px solid var(--border-color);
}

.modal-header h3 {
  margin: 0;
  font-size: 18px;
  color: var(--text-primary);
}

.btn-close {
  width: 32px;
  height: 32px;
  border: none;
  background: transparent;
  font-size: 24px;
  cursor: pointer;
  color: var(--text-secondary);
  border-radius: 6px;
  transition: all 0.2s;
}

.btn-close:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.modal-body {
  padding: 20px 24px;
  overflow: auto;
  flex: 1;
}

.modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  padding: 16px 24px;
  border-top: 1px solid var(--border-color);
}

.form-group {
  margin-bottom: 16px;
}

.form-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
}

.form-group label {
  display: block;
  font-size: 13px;
  font-weight: 500;
  color: var(--text-primary);
  margin-bottom: 6px;
}

.form-input {
  width: 100%;
  padding: 10px 12px;
  background: var(--bg-tertiary);
  border: 1px solid var(--border-color);
  border-radius: 8px;
  color: var(--text-primary);
  font-size: 14px;
  box-sizing: border-box;
  transition: border-color 0.2s;
}

.form-input:focus {
  outline: none;
  border-color: var(--primary);
}

.form-input textarea {
  resize: vertical;
  min-height: 60px;
}

.form-hint {
  margin-top: 4px;
  font-size: 11px;
  color: var(--text-muted);
}

.checkbox-label {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  font-weight: 400;
}

.checkbox-label input {
  width: 16px;
  height: 16px;
  cursor: pointer;
}
</style>
