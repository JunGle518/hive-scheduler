<template>
  <div class="namespace-page">
    <div class="page-header">
      <h1 class="page-title">命名空间</h1>
      <a-space>
        <a-button type="primary" @click="showCreate = true">
          <template #icon><PlusOutlined /></template>
          新建命名空间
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
            <a-tag :color="record.enabled ? 'green' : 'red'">
              {{ record.enabled ? '启用' : '禁用' }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space>
              <a-button type="link" size="small" @click="handleEdit(record)">编辑</a-button>
              <a-button type="link" size="small" danger @click="handleDelete(record)">删除</a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </div>

    <!-- 创建/编辑弹窗 -->
    <a-modal
      v-model:open="showCreate"
      :title="editingId ? '编辑命名空间' : '新建命名空间'"
      @ok="handleSave"
      :confirm-loading="saving"
    >
      <a-form :label-col="{ span: 6 }" :wrapper-col="{ span: 16 }">
        <a-form-item label="命名空间代码" required>
          <a-input v-model:value="form.code" placeholder="如: production" :disabled="!!editingId" />
        </a-form-item>
        <a-form-item label="名称" required>
          <a-input v-model:value="form.name" placeholder="如: 生产环境" />
        </a-form-item>
        <a-form-item label="描述">
          <a-textarea v-model:value="form.description" :rows="2" placeholder="描述信息" />
        </a-form-item>
        <a-form-item label="状态">
          <a-switch v-model:checked="form.enabled" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { message } from 'ant-design-vue'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'

const loading = ref(false)
const saving = ref(false)
const showCreate = ref(false)
const editingId = ref(null)
const current = ref(1)
const total = ref(0)
const pageSize = ref(20)

const form = reactive({ code: '', name: '', description: '', enabled: true })

const columns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 80 },
  { title: '代码', dataIndex: 'code', key: 'code', width: 160 },
  { title: '名称', dataIndex: 'name', key: 'name' },
  { title: '描述', dataIndex: 'description', key: 'description' },
  { title: '状态', key: 'status', width: 100 },
  { title: '创建时间', dataIndex: 'created_at', key: 'createdAt', width: 180 },
  { title: '操作', key: 'action', width: 140 }
]

const list = ref([])

const mockData = [
  { id: 1, code: 'default', name: '默认命名空间', description: '系统默认命名空间', enabled: true, created_at: '2026-06-01 10:00:00' },
  { id: 2, code: 'production', name: '生产环境', description: '生产环境任务', enabled: true, created_at: '2026-06-01 10:00:00' },
  { id: 3, code: 'staging', name: '测试环境', description: '测试环境任务', enabled: true, created_at: '2026-06-02 10:00:00' }
]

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

const handleEdit = (record) => {
  editingId.value = record.id
  Object.assign(form, { code: record.code, name: record.name, description: record.description, enabled: record.enabled })
  showCreate.value = true
}

const handleDelete = (record) => {
  list.value = list.value.filter(n => n.id !== record.id)
  message.success('删除成功')
}

const handleSave = async () => {
  if (!form.code || !form.name) { message.error('请填写必填项'); return }
  saving.value = true
  await new Promise(r => setTimeout(r, 500))
  if (editingId.value) {
    const idx = list.value.findIndex(n => n.id === editingId.value)
    if (idx !== -1) list.value[idx] = { ...list.value[idx], ...form }
    message.success('更新成功')
  } else {
    list.value.unshift({ id: Date.now(), ...form, created_at: new Date().toISOString() })
    message.success('创建成功')
  }
  saving.value = false
  showCreate.value = false
  editingId.value = null
  Object.assign(form, { code: '', name: '', description: '', enabled: true })
}

onMounted(() => fetchData())
</script>

<style scoped>
.namespace-page { max-width: 1200px; }
.page-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 24px; }
.page-title { font-size: 20px; font-weight: 600; margin: 0; }
</style>
