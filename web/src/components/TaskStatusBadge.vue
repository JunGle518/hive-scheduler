<template>
  <span class="task-status-badge" :class="statusClass">
    <span class="status-dot"></span>
    {{ statusText }}
  </span>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  status: {
    type: String,
    default: 'pending'
  }
})

const statusMap = {
  // 任务状态
  enabled: { text: '启用', class: 'status-success' },
  disabled: { text: '暂停', class: 'status-pending' },
  paused: { text: '暂停', class: 'status-pending' },
  // 执行状态
  success: { text: '成功', class: 'status-success' },
  completed: { text: '成功', class: 'status-success' },
  failed: { text: '失败', class: 'status-failed' },
  error: { text: '错误', class: 'status-failed' },
  running: { text: '运行中', class: 'status-running' },
  pending: { text: '待执行', class: 'status-pending' },
  queued: { text: '排队中', class: 'status-pending' },
  timeout: { text: '超时', class: 'status-failed' },
  cancelled: { text: '已取消', class: 'status-pending' },
  // 通用
  online: { text: '在线', class: 'status-success' },
  offline: { text: '离线', class: 'status-pending' },
  busy: { text: '繁忙', class: 'status-warning' }
}

const statusText = computed(() => statusMap[props.status]?.text || props.status)
const statusClass = computed(() => statusMap[props.status]?.class || 'status-pending')
</script>

<style scoped>
.task-status-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 8px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
}

.status-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
}

.status-success {
  background: #f6ffed;
  color: #52c41a;
}
.status-success .status-dot {
  background: #52c41a;
}

.status-running {
  background: #e6f7ff;
  color: #1890ff;
}
.status-running .status-dot {
  background: #1890ff;
  animation: pulse 1.2s ease-in-out infinite;
}

.status-failed {
  background: #fff1f0;
  color: #ff4d4f;
}
.status-failed .status-dot {
  background: #ff4d4f;
}

.status-pending {
  background: #fafafa;
  color: #8c8c8c;
}
.status-pending .status-dot {
  background: #8c8c8c;
}

.status-warning {
  background: #fff7e6;
  color: #fa8c16;
}
.status-warning .status-dot {
  background: #fa8c16;
}

@keyframes pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.4; }
}
</style>
