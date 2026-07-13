<template>
  <div class="task-node" :style="{ borderColor: color, background: bgColor }">
    <div class="node-header" :style="{ background: color }">
      <span class="node-type-icon">{{ icon }}</span>
      <span class="node-type-name">{{ typeLabel }}</span>
    </div>
    <div class="node-body">
      <div class="node-label">{{ data.label }}</div>
      <div class="node-meta" v-if="data.timeout">
        <ClockCircleOutlined /> {{ formatTimeout(data.timeout) }}
      </div>
      <div class="node-status" v-if="status">
        <span class="status-dot" :class="'status-' + status"></span>
        {{ statusText }}
      </div>
    </div>
    <!-- 连接手柄：每个点双向（既是 source 也是 target），鼠标拖动可以连任意点 -->
    <Handle id="top" type="source" :position="Position.Top" :is-valid-connection="() => true" style="top: -8px;" />
    <Handle id="top-t" type="target" :position="Position.Top" :is-valid-connection="() => true" style="top: -8px;" />
    <Handle id="bottom" type="source" :position="Position.Bottom" :is-valid-connection="() => true" style="bottom: -8px;" />
    <Handle id="bottom-t" type="target" :position="Position.Bottom" :is-valid-connection="() => true" style="bottom: -8px;" />
    <Handle id="left" type="source" :position="Position.Left" :is-valid-connection="() => true" style="left: -8px;" />
    <Handle id="left-t" type="target" :position="Position.Left" :is-valid-connection="() => true" style="left: -8px;" />
    <Handle id="right" type="source" :position="Position.Right" :is-valid-connection="() => true" style="right: -8px;" />
    <Handle id="right-t" type="target" :position="Position.Right" :is-valid-connection="() => true" style="right: -8px;" />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { Handle, Position } from '@vue-flow/core'
import { ClockCircleOutlined } from '@ant-design/icons-vue'

const props = defineProps({
  type: { type: String, default: 'shell' },
  color: { type: String, default: '#1890ff' },
  icon: { type: String, default: '🐚' },
  data: { type: Object, default: () => ({}) },
  selected: { type: Boolean, default: false }
})

const typeLabels = { shell: 'Shell', java: 'Java', python: 'Python', http: 'HTTP', sql: 'SQL' }
const typeLabel = computed(() => typeLabels[props.type] || props.type)
const bgColor = computed(() => props.selected ? '#e6f7ff' : '#fff')
const status = computed(() => props.data?.status)
const statusText = computed(() => ({ success: '成功', running: '运行中', failed: '失败', pending: '待执行' }[status.value] || ''))

const formatTimeout = (s) => {
  if (s >= 3600) return `${(s/3600).toFixed(1)}h`
  if (s >= 60) return `${(s/60).toFixed(0)}m`
  return `${s}s`
}
</script>

<style scoped>
.task-node {
  min-width: 140px;
  border-radius: 8px;
  border: 2px solid;
  box-shadow: 0 2px 8px rgba(0,0,0,0.1);
  overflow: hidden;
  transition: box-shadow 0.2s;
}

.task-node:hover {
  box-shadow: 0 4px 16px rgba(0,0,0,0.15);
}

.node-header {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
  color: #fff;
  font-size: 12px;
  font-weight: 500;
}

.node-type-icon {
  font-size: 14px;
}

.node-body {
  padding: 10px 12px;
}

.node-label {
  font-size: 13px;
  font-weight: 500;
  color: #1a1a1a;
  margin-bottom: 6px;
  max-width: 120px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.node-meta {
  font-size: 11px;
  color: #8c8c8c;
  display: flex;
  align-items: center;
  gap: 4px;
}

.node-status {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  margin-top: 4px;
}

.status-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
}
.status-dot.status-success { background: #52c41a; }
.status-dot.status-running { background: #1890ff; animation: pulse 1.2s infinite; }
.status-dot.status-failed { background: #ff4d4f; }
.status-dot.status-pending { background: #8c8c8c; }

@keyframes pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.4; }
}
</style>
