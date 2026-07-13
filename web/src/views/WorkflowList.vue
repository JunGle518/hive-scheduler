<template>
  <div class="workflow-list-page">
    <div class="page-header">
      <h1 class="page-title">工作流编排</h1>
      <a-space>
        <a-button type="primary" @click="handleCreate">
          <template #icon><PlusOutlined /></template>
          新建工作流
        </a-button>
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
          <template v-if="column.key === 'status'">
            <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
          </template>
          <template v-else-if="column.key === 'nodeCount'">
            <a-badge :count="record.nodeCount" :number-style="{ backgroundColor: '#1890ff' }" :show-zero="true" />
          </template>
          <template v-else-if="column.key === 'triggerMode'">
            <span>{{ triggerText(record.triggerMode) }}</span>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space>
              <a-button type="link" size="small" @click="handleEdit(record)">
                <template #icon><EditOutlined /></template>
                编辑
              </a-button>
              <a-button type="link" size="small" @click="handleExecute(record)">执行</a-button>
              <a-dropdown>
                <a-button type="link" size="small">更多</a-button>
                <template #overlay>
                  <a-menu>
                    <a-menu-item key="duplicate" @click="handleDuplicate(record)">复制</a-menu-item>
                    <a-menu-item key="export">导出</a-menu-item>
                    <a-menu-divider />
                    <a-menu-item key="delete" class="danger-item" @click="handleDelete(record)">删除</a-menu-item>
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
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { message, Modal } from 'ant-design-vue'
import { PlusOutlined, ReloadOutlined, EditOutlined } from '@ant-design/icons-vue'

const router = useRouter()
const loading = ref(false)
const current = ref(1)
const total = ref(0)
const pageSize = ref(20)

const columns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 80 },
  { title: '工作流名称', dataIndex: 'name', key: 'name' },
  { title: '描述', dataIndex: 'description', key: 'description', ellipsis: true },
  { title: '节点数', key: 'nodeCount', width: 100, align: 'center' },
  { title: '触发方式', key: 'triggerMode', width: 120 },
  { title: '状态', key: 'status', width: 100 },
  { title: '创建时间', dataIndex: 'createdAt', key: 'createdAt', width: 180 },
  { title: '操作', key: 'action', width: 200, fixed: 'right' }
]

const list = ref([])

const mockData = [
  { id: 1, name: '数据同步工作流', description: '每日订单数据同步到数据仓库，包含3个任务节点', nodeCount: 3, triggerMode: 'cron', status: 'active', createdAt: '2026-07-01 10:00:00' },
  { id: 2, name: '报表生成工作流', description: '日报/周报/月报自动生成流水线', nodeCount: 5, triggerMode: 'cron', status: 'active', createdAt: '2026-07-02 09:30:00' },
  { id: 3, name: 'ETL清洗工作流', description: '原始数据清洗转换入库流程', nodeCount: 8, triggerMode: 'manual', status: 'paused', createdAt: '2026-07-03 14:20:00' },
  { id: 4, name: '对账工作流', description: '日终对账校验并发送报告', nodeCount: 4, triggerMode: 'cron', status: 'active', createdAt: '2026-07-05 08:00:00' },
  { id: 5, name: '数据质量检查', description: '数据质量规则校验', nodeCount: 6, triggerMode: 'interval', status: 'draft', createdAt: '2026-07-08 11:00:00' }
]

const statusColor = (s) => ({ active: 'green', paused: 'orange', draft: 'default', inactive: 'red' }[s] || 'default')
const statusText = (s) => ({ active: '运行中', paused: '已暂停', draft: '草稿', inactive: '已停用' }[s] || s)
const triggerText = (t) => ({ cron: 'Cron', interval: '固定间隔', manual: '手动', once: '一次性' }[t] || t)

const fetchData = async () => {
  loading.value = true
  try {
    await new Promise(r => setTimeout(r, 300))
    list.value = mockData
    total.value = mockData.length
  } finally {
    loading.value = false
  }
}

const handlePageChange = (page) => { current.value = page; fetchData() }

const handleCreate = () => {
  router.push('/dag')
}

const handleEdit = (record) => {
  router.push({ path: '/dag', query: { id: record.id } })
}

const handleExecute = (record) => {
  Modal.confirm({
    title: '执行工作流',
    content: `确定要立即执行工作流「${record.name}」吗？`,
    onOk: () => {
      message.success(`工作流「${record.name}」已触发执行`)
    }
  })
}

const handleDuplicate = (record) => {
  const newRecord = { ...record, id: Date.now(), name: record.name + ' (副本)' }
  list.value.unshift(newRecord)
  message.success('复制成功')
}

const handleDelete = (record) => {
  Modal.confirm({
    title: '删除工作流',
    content: `确定要删除工作流「${record.name}」吗？此操作不可恢复。`,
    okText: '删除',
    okType: 'danger',
    onOk: () => {
      list.value = list.value.filter(w => w.id !== record.id)
      message.success('删除成功')
    }
  })
}

onMounted(() => fetchData())
</script>

<style scoped>
.workflow-list-page { max-width: 1400px; }
.page-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 24px; }
.page-title { font-size: 20px; font-weight: 600; margin: 0; }
</style>
