<template>
  <div class="execution-detail">
    <div class="page-header">
      <h1 class="page-title">执行详情 - {{ instanceId }}</h1>
      <a-space>
        <a-button @click="handleBack">返回</a-button>
        <a-button type="primary" @click="handleRerun" v-if="execution?.status !== 'RUNNING'">
          重新执行
        </a-button>
        <a-button danger @click="handleKill" v-if="execution?.status === 'RUNNING'">
          终止执行
        </a-button>
      </a-space>
    </div>

    <!-- 执行状态概览 -->
    <a-row :gutter="16" class="status-cards">
      <a-col :span="6">
        <a-card>
          <a-statistic title="任务名称" :value="execution?.taskName || '-'" />
        </a-card>
      </a-col>
      <a-col :span="6">
        <a-card>
          <a-statistic title="执行器" :value="execution?.executorId || '-'" />
        </a-card>
      </a-col>
      <a-col :span="6">
        <a-card>
          <a-statistic title="触发方式" :value="execution?.triggerType || '-'" />
        </a-card>
      </a-col>
      <a-col :span="6">
        <a-card>
          <a-statistic title="执行耗时">
            <template #suffix>
              <span>/ {{ execution?.timeout || 0 }}s</span>
            </template>
            <template #value>
              {{ formatDuration(execution?.duration) }}
            </template>
          </a-statistic>
        </a-card>
      </a-col>
    </a-row>

    <a-row :gutter="16" class="status-cards">
      <a-col :span="8">
        <a-card>
          <a-statistic title="状态">
            <template #value>
              <a-tag :color="getStatusColor(execution?.status)" style="font-size: 18px">
                {{ getStatusText(execution?.status) }}
              </a-tag>
            </template>
          </a-statistic>
        </a-card>
      </a-col>
      <a-col :span="8">
        <a-card>
          <a-statistic title="开始时间" :value="execution?.startTime || '-'" />
        </a-card>
      </a-col>
      <a-col :span="8">
        <a-card>
          <a-statistic title="结束时间" :value="execution?.endTime || '-'" />
        </a-card>
      </a-col>
    </a-row>

    <!-- 实时日志 -->
    <a-card title="实时日志" class="log-card">
      <template #extra>
        <a-space>
          <a-button size="small" @click="refreshLogs">
            <template #icon><ReloadOutlined /></template>
            刷新
          </a-button>
          <a-button size="small" @click="downloadLogs">
            <template #icon><DownloadOutlined /></template>
            导出
          </a-button>
          <a-switch v-model:checked="autoRefresh" checked-children="自动" un-checked-children="停止" />
        </a-space>
      </template>
      
      <pre class="log-content" ref="logContentRef">{{ logContent }}</pre>
    </a-card>

    <!-- 执行历史 -->
    <a-card title="执行历史" class="history-card">
      <a-table
        :columns="historyColumns"
        :data-source="executionHistory"
        :loading="historyLoading"
        row-key="id"
        :pagination="{ pageSize: 5 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'status'">
            <a-tag :color="getStatusColor(record.status)">
              {{ getStatusText(record.status) }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button type="link" size="small" @click="viewDetail(record)">详情</a-button>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted, nextTick } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { message } from 'ant-design-vue'

const router = useRouter()
const route = useRoute()

const instanceId = route.params.id
const autoRefresh = ref(false)
const logContentRef = ref(null)
const historyLoading = ref(false)

const execution = ref({
  id: instanceId,
  taskName: '数据同步-订单表',
  executorId: 'exec-05',
  triggerType: 'Cron',
  status: 'RUNNING',
  startTime: '2026-07-09 14:45:00',
  endTime: '-',
  duration: 45,
  timeout: 60,
})

const logContent = ref(`14:45:00 [INFO] 任务开始执行
14:45:01 [INFO] 加载配置: /etc/task/config.yaml
14:45:02 [INFO] 连接数据库: mysql://db.internal:3306
14:45:05 [INFO] 查询数据: SELECT * FROM orders WHERE date='20260709'
14:45:10 [INFO] 处理数据: 共 1234 条记录
14:45:15 [INFO] 生成文件: /data/orders_20260709.csv
14:45:20 [INFO] 上传OSS: bucket/orders/20260709/orders_20260709.csv
14:45:25 [INFO] 发送通知: dingtalk webhook
14:45:28 [INFO] 任务执行中...`)

const historyColumns = [
  { title: '时间', dataIndex: 'time', key: 'time', width: 180 },
  { title: '状态', key: 'status', width: 100 },
  { title: '耗时', dataIndex: 'duration', key: 'duration', width: 100 },
  { title: '错误信息', dataIndex: 'error', key: 'error' },
  { title: '操作', key: 'action', width: 80 },
]

const executionHistory = ref([
  { id: 1, time: '2026-07-09 14:45:00', status: 'RUNNING', duration: '45s', error: '-' },
  { id: 2, time: '2026-07-08 14:30:00', status: 'SUCCESS', duration: '42s', error: '-' },
  { id: 3, time: '2026-07-07 14:29:00', status: 'SUCCESS', duration: '51s', error: '-' },
  { id: 4, time: '2026-07-06 14:30:00', status: 'FAILED', duration: '35s', error: 'Database connection timeout' },
  { id: 5, time: '2026-07-05 14:28:00', status: 'SUCCESS', duration: '48s', error: '-' },
])

let refreshTimer = null

const getStatusColor = (status) => {
  const colors = { PENDING: 'default', RUNNING: 'processing', SUCCESS: 'success', FAILED: 'error', TIMEOUT: 'warning', KILLED: 'default' }
  return colors[status] || 'default'
}

const getStatusText = (status) => {
  const texts = { PENDING: '待执行', RUNNING: '运行中', SUCCESS: '成功', FAILED: '失败', TIMEOUT: '超时', KILLED: '已终止' }
  return texts[status] || status || '-'
}

const formatDuration = (seconds) => {
  if (!seconds) return '0s'
  if (seconds < 60) return `${seconds}s`
  const min = Math.floor(seconds / 60)
  const sec = seconds % 60
  return `${min}m ${sec}s`
}

const handleBack = () => router.back()

const handleRerun = () => {
  message.success('任务已重新触发')
}

const handleKill = () => {
  message.warning('任务已终止')
  execution.value.status = 'KILLED'
  execution.value.endTime = new Date().toLocaleString()
}

const refreshLogs = () => {
  if (autoRefresh.value) {
    logContent.value += `\n${new Date().toLocaleTimeString()} [INFO] 刷新日志...`
  }
}

const downloadLogs = () => {
  const blob = new Blob([logContent.value], { type: 'text/plain' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `log_${instanceId}.txt`
  a.click()
  URL.revokeObjectURL(url)
}

const viewDetail = (record) => {
  router.push(`/executions/${record.id}`)
}

// 自动刷新日志
watch(autoRefresh, (val) => {
  if (val) {
    refreshTimer = setInterval(() => {
      logContent.value += `\n${new Date().toLocaleTimeString()} [INFO] 任务执行中...`
      nextTick(() => {
        if (logContentRef.value) {
          logContentRef.value.scrollTop = logContentRef.value.scrollHeight
        }
      })
    }, 3000)
  } else {
    clearInterval(refreshTimer)
  }
})

onMounted(() => {
  // 初始滚动到底部
  nextTick(() => {
    if (logContentRef.value) {
      logContentRef.value.scrollTop = logContentRef.value.scrollHeight
    }
  })
})

onUnmounted(() => {
  if (refreshTimer) clearInterval(refreshTimer)
})
</script>

<script>
import { watch } from 'vue'
export default { name: 'ExecutionDetail' }
</script>

<style scoped>
.execution-detail {
  padding: 24px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 24px;
}

.page-title {
  font-size: 24px;
  font-weight: 600;
  margin: 0;
}

.status-cards {
  margin-bottom: 16px;
}

.log-card {
  margin-bottom: 16px;
}

.log-card :deep(.ant-card-body) {
  max-height: 480px;
  overflow: hidden;
}

.log-content {
  background: #1e1e1e;
  color: #d4d4d4;
  padding: 16px;
  border-radius: 4px;
  height: 440px;
  max-height: 440px;
  min-height: 200px;
  overflow-y: scroll;
  overflow-x: auto;
  font-family: 'Monaco', 'Menlo', monospace;
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
}

.log-content::-webkit-scrollbar {
  width: 8px;
  height: 8px;
}

.log-content::-webkit-scrollbar-track {
  background: #2d2d2d;
  border-radius: 4px;
}

.log-content::-webkit-scrollbar-thumb {
  background: #555;
  border-radius: 4px;
}

.log-content::-webkit-scrollbar-thumb:hover {
  background: #777;
}

.history-card {
  margin-bottom: 16px;
}
</style>
