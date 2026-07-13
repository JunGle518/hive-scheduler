<template>
  <div class="audit-page">
    <div class="page-header">
      <h1 class="page-title">审计日志</h1>
      <a-space>
        <a-select v-model:value="filterType" style="width: 120px" placeholder="操作类型">
          <a-select-option value="">全部</a-select-option>
          <a-select-option value="create">创建</a-select-option>
          <a-select-option value="update">更新</a-select-option>
          <a-select-option value="delete">删除</a-select-option>
          <a-select-option value="execute">执行</a-select-option>
          <a-select-option value="login">登录</a-select-option>
        </a-select>
        <a-button @click="fetchData">
          <template #icon><ReloadOutlined /></template>
          刷新
        </a-button>
      </a-space>
    </div>

    <div class="page-card">
      <a-table
        :columns="columns"
        :data-source="list"
        :loading="loading"
        :pagination="{ current, total, pageSize, onChange: handlePageChange }"
        row-key="id"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'action'">
            <span class="action-tag" :class="record.action_type">{{ record.action_text }}</span>
          </template>
          <template v-else-if="column.key === 'status'">
            <a-tag :color="record.status === 'success' ? 'green' : 'red'">{{ record.status_text }}</a-tag>
          </template>
          <template v-else-if="column.key === 'detail'">
            <a-tooltip :title="record.detail">
              <span class="detail-text">{{ record.detail }}</span>
            </a-tooltip>
          </template>
        </template>
      </a-table>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { ReloadOutlined } from '@ant-design/icons-vue'

const loading = ref(false)
const filterType = ref('')
const current = ref(1)
const total = ref(0)
const pageSize = ref(20)

const columns = [
  { title: '时间', dataIndex: 'created_at', key: 'time', width: 180 },
  { title: '用户', dataIndex: 'username', key: 'username', width: 120 },
  { title: '操作类型', key: 'action', width: 120 },
  { title: '资源类型', dataIndex: 'resource_type', key: 'resourceType', width: 100 },
  { title: '资源ID', dataIndex: 'resource_id', key: 'resourceId', width: 100 },
  { title: '详情', key: 'detail' },
  { title: '状态', key: 'status', width: 100 },
  { title: 'IP地址', dataIndex: 'ip', key: 'ip', width: 140 }
]

const list = ref([])

const mockData = [
  { id: 1, created_at: '2026-07-10 11:20:15', username: 'admin', action_type: 'execute', action_text: '执行任务', resource_type: 'task', resource_id: 't_001', detail: '执行任务: 数据同步-订单表', status: 'success', status_text: '成功', ip: '10.0.1.100' },
  { id: 2, created_at: '2026-07-10 11:15:03', username: 'admin', action_type: 'update', action_text: '更新任务', resource_type: 'task', resource_id: 't_002', detail: '更新任务配置', status: 'success', status_text: '成功', ip: '10.0.1.100' },
  { id: 3, created_at: '2026-07-10 11:00:00', username: 'admin', action_type: 'login', action_text: '用户登录', resource_type: 'auth', resource_id: '-', detail: '登录成功', status: 'success', status_text: '成功', ip: '10.0.1.100' },
  { id: 4, created_at: '2026-07-10 10:45:22', username: 'operator', action_type: 'create', action_text: '创建任务', resource_type: 'task', resource_id: 't_005', detail: '创建新任务: 日志采集', status: 'success', status_text: '成功', ip: '10.0.1.101' },
  { id: 5, created_at: '2026-07-10 10:30:11', username: 'operator', action_type: 'execute', action_text: '执行任务', resource_type: 'task', resource_id: 't_003', detail: '执行任务: 报表生成-日报', status: 'failed', status_text: '失败', ip: '10.0.1.101' },
  { id: 6, created_at: '2026-07-10 10:00:00', username: 'admin', action_type: 'delete', action_text: '删除任务', resource_type: 'task', resource_id: 't_008', detail: '删除任务: 测试任务', status: 'success', status_text: '成功', ip: '10.0.1.100' }
]

const fetchData = async () => {
  loading.value = true
  try {
    await new Promise(r => setTimeout(r, 300))
    let data = mockData
    if (filterType.value) {
      data = data.filter(d => d.action_type === filterType.value)
    }
    list.value = data
    total.value = data.length
  } finally {
    loading.value = false
  }
}

const handlePageChange = (page) => { current.value = page; fetchData() }

onMounted(() => fetchData())
</script>

<style scoped>
.audit-page { max-width: 1400px; }
.page-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 24px; }
.page-title { font-size: 20px; font-weight: 600; margin: 0; }
.action-tag {
  display: inline-block;
  padding: 2px 8px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
}
.action-tag.execute { background: #e6f7ff; color: #1890ff; }
.action-tag.create { background: #f6ffed; color: #52c41a; }
.action-tag.update { background: #fff7e6; color: #fa8c16; }
.action-tag.delete { background: #fff1f0; color: #ff4d4f; }
.action-tag.login { background: #f9f0ff; color: #722ed1; }
.detail-text {
  display: inline-block;
  max-width: 300px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: bottom;
}
</style>
