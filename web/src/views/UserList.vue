<template>
  <div class="user-page">
    <div class="page-header">
      <h1 class="page-title">用户管理</h1>
      <a-space>
        <a-button type="primary" @click="showCreate = true">
          <template #icon><PlusOutlined /></template>
          新建用户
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
          <template v-if="column.key === 'role'">
            <a-tag :color="record.role === 'admin' ? 'purple' : 'blue'">
              {{ record.role === 'admin' ? '管理员' : '普通用户' }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'status'">
            <a-badge :status="record.enabled ? 'success' : 'default'" :text="record.enabled ? '启用' : '禁用'" />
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

    <a-modal v-model:open="showCreate" :title="editingId ? '编辑用户' : '新建用户'" @ok="handleSave" :confirm-loading="saving">
      <a-form :label-col="{ span: 6 }" :wrapper-col="{ span: 16 }">
        <a-form-item label="用户名" required>
          <a-input v-model:value="form.username" placeholder="用户名" :disabled="!!editingId" />
        </a-form-item>
        <a-form-item label="密码" :required="!editingId">
          <a-input-password v-model:value="form.password" :placeholder="editingId ? '不修改请留空' : '密码'" />
        </a-form-item>
        <a-form-item label="姓名">
          <a-input v-model:value="form.name" placeholder="姓名" />
        </a-form-item>
        <a-form-item label="角色">
          <a-select v-model:value="form.role">
            <a-select-option value="admin">管理员</a-select-option>
            <a-select-option value="user">普通用户</a-select-option>
          </a-select>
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
import dayjs from 'dayjs'

const formatTime = (t) => t ? dayjs(t).format('YYYY-MM-DD HH:mm:ss') : '-'

const loading = ref(false)
const saving = ref(false)
const showCreate = ref(false)
const editingId = ref(null)
const current = ref(1)
const total = ref(0)
const pageSize = ref(20)

const form = reactive({ username: '', password: '', name: '', role: 'user', enabled: true })

const columns = [
  { title: 'ID', dataIndex: 'id', key: 'id', width: 80 },
  { title: '用户名', dataIndex: 'username', key: 'username', width: 160 },
  { title: '姓名', dataIndex: 'name', key: 'name' },
  { title: '角色', key: 'role', width: 120 },
  { title: '状态', key: 'status', width: 100 },
  { title: '创建时间', dataIndex: 'created_at', width: 180, customRender: ({ text }) => formatTime(text) },
  { title: '操作', key: 'action', width: 140 }
]

const list = ref([])

const mockData = [
  { id: 1, username: 'admin', name: '管理员', role: 'admin', enabled: true, created_at: '2026-06-01 10:00:00' },
  { id: 2, username: 'operator', name: '运维人员', role: 'user', enabled: true, created_at: '2026-06-05 10:00:00' },
  { id: 3, username: 'dev', name: '开发人员', role: 'user', enabled: true, created_at: '2026-06-08 10:00:00' }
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
  Object.assign(form, { username: record.username, password: '', name: record.name, role: record.role, enabled: record.enabled })
  showCreate.value = true
}

const handleDelete = (record) => {
  list.value = list.value.filter(n => n.id !== record.id)
  message.success('删除成功')
}

const handleSave = async () => {
  if (!form.username || (!editingId.value && !form.password)) { message.error('请填写必填项'); return }
  saving.value = true
  await new Promise(r => setTimeout(r, 500))
  if (editingId.value) {
    const idx = list.value.findIndex(n => n.id === editingId.value)
    if (idx !== -1) {
      list.value[idx] = { ...list.value[idx], name: form.name, role: form.role, enabled: form.enabled }
    }
    message.success('更新成功')
  } else {
    list.value.unshift({ id: Date.now(), ...form, created_at: new Date().toISOString() })
    message.success('创建成功')
  }
  saving.value = false
  showCreate.value = false
  editingId.value = null
  Object.assign(form, { username: '', password: '', name: '', role: 'user', enabled: true })
}

onMounted(() => fetchData())
</script>

<style scoped>
.user-page { max-width: 1200px; }
.page-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 24px; }
.page-title { font-size: 20px; font-weight: 600; margin: 0; }
</style>
