<template>
  <div class="task-list">
    <div class="page-header">
      <h1 class="page-title">任务列表</h1>
      <a-space>
        <a-button @click="handleExport">
          <template #icon><ExportOutlined /></template>
          导出
        </a-button>
        <a-button type="primary" @click="$router.push('/tasks/create')">
          <template #icon><PlusOutlined /></template>
          创建任务
        </a-button>
      </a-space>
    </div>

    <!-- 筛选条件 -->
    <div class="filter-bar">
      <div class="filter-item">
        <span class="filter-label">任务名称</span>
        <a-input v-model:value="filters.name" placeholder="搜索任务名称" style="width: 180px" allowClear />
      </div>
      <div class="filter-item">
        <span class="filter-label">任务类型</span>
        <a-select v-model:value="filters.type" placeholder="全部类型" style="width: 120px" allowClear>
          <a-select-option value="">全部类型</a-select-option>
          <a-select-option value="shell">Shell</a-select-option>
          <a-select-option value="java">Java</a-select-option>
          <a-select-option value="http">HTTP</a-select-option>
          <a-select-option value="python">Python</a-select-option>
          <a-select-option value="sql">SQL</a-select-option>
        </a-select>
      </div>
      <div class="filter-item">
        <span class="filter-label">任务状态</span>
        <a-select v-model:value="filters.status" placeholder="全部状态" style="width: 120px" allowClear>
          <a-select-option value="">全部状态</a-select-option>
          <a-select-option value="NORMAL">正常</a-select-option>
          <a-select-option value="PAUSED">暂停</a-select-option>
          <a-select-option value="STOPPED">停止</a-select-option>
        </a-select>
      </div>
      <a-space>
        <a-button type="primary" @click="handleSearch">
          <template #icon><SearchOutlined /></template>
          搜索
        </a-button>
        <a-button @click="handleReset">重置</a-button>
      </a-space>
    </div>

    <!-- 任务表格 -->
    <div class="page-card">
      <a-table
        :columns="columns"
        :data-source="taskList"
        :loading="loading"
        :pagination="pagination"
        @change="handleTableChange"
        row-key="id"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <div class="task-name-cell">
              <a @click="handleView(record)" class="task-link">{{ record.name }}</a>
              <div class="task-desc">{{ record.description }}</div>
            </div>
          </template>
          <template v-if="column.key === 'type'">
            <a-tag :color="getTypeColor(record.type)">{{ record.type.toUpperCase() }}</a-tag>
          </template>
          <template v-if="column.key === 'cron'">
            <code class="cron-expr">{{ record.cronExpression }}</code>
          </template>
          <template v-if="column.key === 'status'">
            <TaskStatusBadge :status="record.status" />
          </template>
          <template v-if="column.key === 'nextRun'">
            <span :class="{ 'text-muted': !record.nextRunTime }">
              {{ record.nextRunTime || '-' }}
            </span>
          </template>
          <template v-if="column.key === 'action'">
            <a-space>
              <a-button type="link" size="small" @click="handleExecute(record)" :disabled="record.status !== 'NORMAL'">执行</a-button>
              <a-button type="link" size="small" @click="handleEdit(record)">编辑</a-button>
              <a-dropdown>
                <a-button type="link" size="small">更多</a-button>
                <template #overlay>
                  <a-menu>
                    <a-menu-item key="pause" v-if="record.status === 'NORMAL' || record.status === 'RUNNING'" @click="handlePause(record)">暂停</a-menu-item>
                    <a-menu-item key="resume" v-if="record.status === 'PAUSED'" @click="handleResume(record)">恢复</a-menu-item>
                    <a-menu-item key="log">执行日志</a-menu-item>
                    <a-menu-divider />
                    <a-menu-item key="delete" @click="handleDelete(record)" class="danger-item">删除</a-menu-item>
                  </a-menu>
                </template>
              </a-dropdown>
            </a-space>
          </template>
        </template>
      </a-table>
    </div>
  </div>
</template>

<script setup>
import { ref, reactive } from 'vue'
import { message } from 'ant-design-vue'
import {
  PlusOutlined,
  SearchOutlined,
  ExportOutlined
} from '@ant-design/icons-vue'
import TaskStatusBadge from '../components/TaskStatusBadge.vue'
import { taskAPI } from '../api'

const loading = ref(false)

const filters = reactive({
  name: '',
  type: '',
  status: ''
})

const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 50
})

const columns = [
  { title: '任务ID', key: 'id', dataIndex: 'id', width: 80 },
  { title: '任务名称', key: 'name', dataIndex: 'name', minWidth: 200 },
  { title: '类型', key: 'type', dataIndex: 'type', width: 100 },
  { title: 'Cron表达式', key: 'cron', dataIndex: 'cronExpression', width: 140 },
  { title: '状态', key: 'status', dataIndex: 'status', width: 100 },
  { title: '下次执行', key: 'nextRun', dataIndex: 'nextRunTime', width: 160 },
  { title: '优先级', key: 'priority', dataIndex: 'priority', width: 80 },
  { title: '操作', key: 'action', width: 180, fixed: 'right' }
]

const taskList = ref([
  {
    id: 1,
    name: '数据同步-订单表',
    description: '定时同步订单数据到数据仓库',
    type: 'shell',
    cronExpression: '0 30 2 * * *',
    status: 'NORMAL',
    nextRunTime: '2026-07-10 02:30:00',
    priority: 'P1'
  },
  {
    id: 2,
    name: '报表生成-日报',
    description: '生成每日销售报表',
    type: 'python',
    cronExpression: '0 0 9 * * *',
    status: 'NORMAL',
    nextRunTime: '2026-07-10 09:00:00',
    priority: 'P1'
  },
  {
    id: 3,
    name: '库存同步-商品',
    description: '同步商品库存信息',
    type: 'http',
    cronExpression: '0 */15 * * * *',
    status: 'PAUSED',
    nextRunTime: '-',
    priority: 'P2'
  },
  {
    id: 4,
    name: '日志采集-错误日志',
    description: '采集应用错误日志',
    type: 'java',
    cronExpression: '0 0 * * * *',
    status: 'NORMAL',
    nextRunTime: '2026-07-09 11:00:00',
    priority: 'P2'
  },
  {
    id: 5,
    name: '数据库备份',
    description: '每日数据库全量备份',
    type: 'sql',
    cronExpression: '0 0 3 * * *',
    status: 'NORMAL',
    nextRunTime: '2026-07-10 03:00:00',
    priority: 'P0'
  },
  {
    id: 6,
    name: 'API健康检查',
    description: '定时检测API服务可用性',
    type: 'http',
    cronExpression: '0 */5 * * * *',
    status: 'NORMAL',
    nextRunTime: '2026-07-09 10:50:00',
    priority: 'P2'
  }
])

const getTypeColor = (type) => {
  const colors = { shell: 'blue', java: 'purple', http: 'green', python: 'orange', sql: 'magenta' }
  return colors[type] || 'default'
}

const handleSearch = () => {
  pagination.current = 1
  fetchData()
}

const handleReset = () => {
  filters.name = ''
  filters.type = ''
  filters.status = ''
  handleSearch()
}

const handleTableChange = (pag) => {
  pagination.current = pag.current
  pagination.pageSize = pag.pageSize
  fetchData()
}

const fetchData = async () => {
  loading.value = true
  try {
    const params = { page: pagination.current, pageSize: pagination.pageSize }
    if (filters.name) params.search = filters.name
    if (filters.type) params.type = filters.type
    if (filters.status) params.status = filters.status
    const res = await taskAPI.list(params)
    taskList.value = res.data.map(t => ({
      id: t.id,
      name: t.name,
      description: t.description,
      type: t.task_type,
      cron: t.cron_expression,
      scheduleType: t.schedule_type,
      status: t.enabled ? 'NORMAL' : 'PAUSED',
      nextRunTime: t.next_run_time,
      priority: t.priority,
      timeout: t.timeout,
      enabled: t.enabled,
      createdAt: t.created_at
    }))
    pagination.total = res.total
  } catch (e) {
    message.error('加载任务列表失败')
  } finally {
    loading.value = false
  }
}

const handleView = (record) => {
  console.log('View task:', record)
}

const handleEdit = (record) => {
  console.log('Edit task:', record)
}

const handleExecute = async (record) => {
  message.loading({ content: '正在执行任务...', key: 'execute' })
  try {
    await taskAPI.execute(record.id)
    // 乐观更新: 触发成功后更新状态
    const idx = taskList.value.findIndex(t => t.id === record.id)
    if (idx !== -1) {
      taskList.value[idx] = { ...taskList.value[idx], status: 'RUNNING', lastRunTime: new Date().toISOString() }
    }
    message.success({ content: '任务已触发执行', key: 'execute' })
  } catch (e) {
    message.error({ content: '执行失败: ' + (e.message || e), key: 'execute' })
  }
}

const handlePause = async (record) => {
  try {
    await taskAPI.pause(record.id)
    const idx = taskList.value.findIndex(t => t.id === record.id)
    if (idx !== -1) {
      taskList.value[idx] = { ...taskList.value[idx], status: 'PAUSED', enabled: false }
    }
    message.success('任务已暂停')
  } catch (e) {
    message.error('暂停失败: ' + (e.message || e))
  }
}

const handleResume = async (record) => {
  try {
    await taskAPI.resume(record.id)
    const idx = taskList.value.findIndex(t => t.id === record.id)
    if (idx !== -1) {
      taskList.value[idx] = { ...taskList.value[idx], status: 'NORMAL', enabled: true }
    }
    message.success('任务已恢复')
  } catch (e) {
    message.error('恢复失败: ' + (e.message || e))
  }
}

const handleDelete = (record) => {
  console.log('Delete task:', record)
}

const handleExport = () => {
  message.success('导出成功')
}
</script>

<style scoped>
.task-list {
  max-width: 1400px;
}

.task-name-cell {
  display: flex;
  flex-direction: column;
}

.task-link {
  color: #1890ff;
  cursor: pointer;
}

.task-link:hover {
  text-decoration: underline;
}

.task-desc {
  font-size: 12px;
  color: #8c8c8c;
  margin-top: 2px;
}

.cron-expr {
  font-family: 'Monaco', 'Menlo', monospace;
  font-size: 12px;
  background: #f5f5f5;
  padding: 2px 6px;
  border-radius: 4px;
}

.text-muted {
  color: #8c8c8c;
}

.danger-item {
  color: #ff4d4f;
}
</style>
