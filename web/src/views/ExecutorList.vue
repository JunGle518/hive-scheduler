<template>
  <div class="executor-list">
    <!-- 页面标题 + 搜索操作栏 -->
    <div class="page-header">
      <h1 class="page-title">执行器管理</h1>
      <div class="header-actions">
        <a-input-search
          v-model:value="searchText"
          placeholder="搜索执行器名称 / ID..."
          style="width: 240px"
          allow-clear
          @search="handleSearch"
          @change="handleSearch"
        >
          <template #prefix>
            <SearchOutlined style="color: #bfbfbf" />
          </template>
        </a-input-search>
        <a-button type="primary" @click="refresh">
          <template #icon><ReloadOutlined :spin="loading" /></template>
          刷新
        </a-button>
      </div>
    </div>

    <!-- 状态筛选 + 统计 -->
    <div class="filter-bar">
      <a-tabs v-model:activeKey="statusFilter" @change="handleStatusChange" size="small">
        <a-tab-pane key="all">
          <template #tab>
            <span class="tab-label">全部<span class="tab-count">{{ executors.length }}</span></span>
          </template>
        </a-tab-pane>
        <a-tab-pane key="online">
          <template #tab>
            <span class="tab-label status-dot online" />在线<span class="tab-count">{{ onlineCount }}</span>
          </template>
        </a-tab-pane>
        <a-tab-pane key="busy">
          <template #tab>
            <span class="tab-label status-dot busy" />繁忙<span class="tab-count">{{ busyCount }}</span>
          </template>
        </a-tab-pane>
        <a-tab-pane key="offline">
          <template #tab>
            <span class="tab-label status-dot offline" />离线<span class="tab-count">{{ offlineCount }}</span>
          </template>
        </a-tab-pane>
      </a-tabs>
    </div>

    <!-- 执行器列表 -->
    <div class="page-card">
      <a-table
        :columns="columns"
        :data-source="filteredExecutors"
        :loading="loading"
        :pagination="{ pageSize: 10, showSizeChanger: true, showTotal: (total) => `共 ${total} 条` }"
        row-key="id"
        :scroll="{ x: 900 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'status'">
            <a-badge :status="getStatusBadge(record.status)" :text="getStatusText(record.status)" />
          </template>
          <template v-else-if="column.key === 'load'">
            <div class="load-cell">
              <a-progress
                :percent="record.load"
                :status="getLoadStatus(record.load)"
                size="small"
                :stroke-color="getLoadColor(record.load)"
              />
            </div>
          </template>
          <template v-else-if="column.key === 'labels'">
            <div class="labels-cell">
              <a-tag v-for="(v, k) in record.labels" :key="k" color="blue" size="small">
                {{ k }}:{{ v }}
              </a-tag>
              <span v-if="!Object.keys(record.labels || {}).length" class="empty-text">—</span>
            </div>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space>
              <a-button type="link" size="small" @click="showDetail(record)">详情</a-button>
              <a-button type="link" size="small" @click="viewLogs(record)">日志</a-button>
              <a-button
                type="link"
                size="small"
                :danger="record.status !== 'offline'"
                :style="record.status === 'offline' ? { color: '#52c41a' } : {}"
                @click="handleToggle(record)"
              >
                {{ record.status === 'offline' ? '启用' : '禁用' }}
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </div>

    <!-- 详情侧边栏 -->
    <a-drawer
      v-model:open="drawerVisible"
      :title="`执行器详情: ${currentExecutor?.name || ''}`"
      width="480"
      placement="right"
    >
      <template v-if="currentExecutor">
        <a-descriptions :column="2" bordered size="small">
          <a-descriptions-item label="执行器ID" :span="2">{{ currentExecutor.id }}</a-descriptions-item>
          <a-descriptions-item label="名称">{{ currentExecutor.name }}</a-descriptions-item>
          <a-descriptions-item label="类型">
            <a-tag size="small">{{ currentExecutor.type }}</a-tag>
          </a-descriptions-item>
          <a-descriptions-item label="IP / 端口" :span="2">{{ currentExecutor.host }}:{{ currentExecutor.port }}</a-descriptions-item>
          <a-descriptions-item label="状态" :span="2">
            <a-badge :status="getStatusBadge(currentExecutor.status)" :text="getStatusText(currentExecutor.status)" />
          </a-descriptions-item>
          <a-descriptions-item label="运行时长">{{ currentExecutor.uptime }}</a-descriptions-item>
          <a-descriptions-item label="注册时间">{{ currentExecutor.registeredAt }}</a-descriptions-item>
          <a-descriptions-item label="最后心跳" :span="2">{{ currentExecutor.lastHeartbeat }}</a-descriptions-item>
        </a-descriptions>

        <a-divider>实时负载</a-divider>
        <a-row :gutter="12">
          <a-col :span="12">
            <div class="monitor-card">
              <div class="monitor-label">CPU</div>
              <a-progress
                :percent="currentExecutor.cpu || 0"
                :status="currentExecutor.cpu > 80 ? 'exception' : 'active'"
                :stroke-color="currentExecutor.cpu > 80 ? '#ff4d4f' : '#1890ff'"
                size="small"
              />
            </div>
          </a-col>
          <a-col :span="12">
            <div class="monitor-card">
              <div class="monitor-label">内存</div>
              <a-progress
                :percent="currentExecutor.memory || 0"
                :status="currentExecutor.memory > 80 ? 'exception' : 'active'"
                :stroke-color="currentExecutor.memory > 80 ? '#ff4d4f' : '#52c41a'"
                size="small"
              />
            </div>
          </a-col>
        </a-row>

        <a-divider>标签管理</a-divider>
        <div class="labels-editor">
          <div class="labels-list">
            <a-tag
              v-for="(v, k) in currentExecutor.labels"
              :key="k"
              closable
              @close="removeLabel(k)"
              color="blue"
            >
              {{ k }}:{{ v }}
            </a-tag>
            <span v-if="!Object.keys(currentExecutor.labels || {}).length" class="empty-text">暂无标签</span>
          </div>
          <a-button type="dashed" block size="small" @click="addLabel" style="margin-top: 8px">
            + 添加标签
          </a-button>
        </div>
      </template>
    </a-drawer>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { SearchOutlined, ReloadOutlined } from '@ant-design/icons-vue'

const loading = ref(false)
const searchText = ref('')
const statusFilter = ref('all')
const drawerVisible = ref(false)
const currentExecutor = ref(null)

// 模拟数据
const executors = ref([
  { id: 'exec-01', name: '执行器-01', type: 'Shell', host: '10.0.1.101', port: 8081, status: 'online', load: 45, uptime: '15天6小时', registeredAt: '2026-06-24 10:00:00', lastHeartbeat: '2026-07-10 09:00:00', labels: { env: 'prod', team: 'ops', region: 'cn-east' }, cpu: 78, memory: 62 },
  { id: 'exec-02', name: '执行器-02', type: 'Java', host: '10.0.1.102', port: 8081, status: 'online', load: 60, uptime: '15天6小时', registeredAt: '2026-06-24 10:00:00', lastHeartbeat: '2026-07-10 09:00:00', labels: { env: 'prod', gpu: 'true' }, cpu: 45, memory: 85 },
  { id: 'exec-03', name: '执行器-03', type: 'HTTP', host: '10.0.1.103', port: 8081, status: 'busy', load: 85, uptime: '15天6小时', registeredAt: '2026-06-24 10:00:00', lastHeartbeat: '2026-07-10 09:00:00', labels: { env: 'prod' }, cpu: 92, memory: 70 },
  { id: 'exec-04', name: '执行器-04', type: 'Python', host: '10.0.1.104', port: 8081, status: 'online', load: 20, uptime: '15天6小时', registeredAt: '2026-06-24 10:00:00', lastHeartbeat: '2026-07-10 09:00:00', labels: { env: 'staging' }, cpu: 15, memory: 40 },
  { id: 'exec-05', name: '执行器-05', type: 'Shell', host: '10.0.1.105', port: 8081, status: 'offline', load: 0, uptime: '-', registeredAt: '2026-06-24 10:00:00', lastHeartbeat: '2026-07-10 07:00:00', labels: { env: 'dev' }, cpu: 0, memory: 0 },
])

const columns = [
  { title: '执行器ID', dataIndex: 'id', key: 'id', width: 110, fixed: 'left' },
  { title: '名称', dataIndex: 'name', key: 'name', width: 120 },
  { title: '类型', dataIndex: 'type', key: 'type', width: 80, align: 'center' },
  { title: 'IP', dataIndex: 'host', key: 'host', width: 120 },
  { title: '标签', key: 'labels', width: 180 },
  { title: '状态', key: 'status', width: 90, align: 'center' },
  { title: '负载', key: 'load', width: 140 },
  { title: '操作', key: 'action', width: 160, fixed: 'right', align: 'center' },
]

const onlineCount = computed(() => executors.value.filter(e => e.status === 'online').length)
const busyCount = computed(() => executors.value.filter(e => e.status === 'busy').length)
const offlineCount = computed(() => executors.value.filter(e => e.status === 'offline').length)

const filteredExecutors = computed(() => {
  let result = executors.value

  if (statusFilter.value !== 'all') {
    result = result.filter(e => e.status === statusFilter.value)
  }

  if (searchText.value) {
    const search = searchText.value.toLowerCase()
    result = result.filter(e =>
      e.id.toLowerCase().includes(search) ||
      e.name.toLowerCase().includes(search) ||
      (e.host && e.host.includes(search))
    )
  }

  return result
})

const getStatusBadge = (status) => {
  const map = { online: 'success', busy: 'warning', offline: 'error' }
  return map[status] || 'default'
}

const getStatusText = (status) => {
  const map = { online: '在线', busy: '繁忙', offline: '离线' }
  return map[status] || status
}

const getLoadStatus = (load) => {
  if (load >= 90) return 'exception'
  if (load >= 70) return 'active'
  return 'success'
}

const getLoadColor = (load) => {
  if (load >= 80) return '#ff4d4f'
  if (load >= 60) return '#fa8c16'
  return '#52c41a'
}

const showDetail = (record) => {
  currentExecutor.value = { ...record }
  drawerVisible.value = true
}

const viewLogs = (record) => {
  console.log('view logs', record.id)
}

const handleToggle = (record) => {
  record.status = record.status === 'offline' ? 'online' : 'offline'
}

const handleSearch = () => {}
const handleStatusChange = () => {}
const addLabel = () => {}
const removeLabel = (key) => {}
const refresh = () => {
  loading.value = true
  setTimeout(() => { loading.value = false }, 500)
}
</script>

<style scoped>
.executor-list {
  max-width: 1200px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}

.page-title {
  font-size: 20px;
  font-weight: 600;
  margin: 0;
  color: #1a1a1a;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.filter-bar {
  margin-bottom: 16px;
}

.tab-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.tab-count {
  background: #f0f0f0;
  border-radius: 10px;
  padding: 0 6px;
  font-size: 12px;
  margin-left: 4px;
  min-width: 20px;
  text-align: center;
}

.status-dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
}

.status-dot.online { background: #52c41a; }
.status-dot.busy { background: #fa8c16; }
.status-dot.offline { background: #bfbfbf; }

.load-cell {
  min-width: 100px;
}

.labels-cell {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.empty-text {
  color: #bfbfbf;
  font-size: 12px;
}

.monitor-card {
  padding: 8px 0;
}

.monitor-label {
  font-size: 12px;
  color: #8c8c8c;
  margin-bottom: 6px;
}

.labels-editor {
  margin-top: 8px;
}

.labels-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
