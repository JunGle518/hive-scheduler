<template>
  <div class="alert-config">
    <div class="page-header">
      <h1 class="page-title">告警管理</h1>
      <a-button type="primary" @click="showCreateModal">
        <template #icon><PlusOutlined /></template>
        创建告警规则
      </a-button>
    </div>

    <!-- 状态筛选 -->
    <a-tabs v-model:activeKey="statusFilter">
      <a-tab-pane key="all" :tab="`全部(${rules.length})`" />
      <a-tab-pane key="enabled" :tab="`启用(${enabledCount})`" />
      <a-tab-pane key="disabled" :tab="`禁用(${disabledCount})`" />
    </a-tabs>

    <!-- 告警规则列表 -->
    <a-table
      :columns="columns"
      :data-source="filteredRules"
      :loading="loading"
      row-key="id"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'severity'">
          <a-tag :color="getSeverityColor(record.severity)">
            {{ getSeverityText(record.severity) }}
          </a-tag>
        </template>
        <template v-else-if="column.key === 'condition'">
          {{ record.metric }} {{ record.operator }} {{ record.threshold }}
        </template>
        <template v-else-if="column.key === 'channels'">
          <a-tag v-for="ch in record.channels" :key="ch" color="blue">
            {{ getChannelText(ch) }}
          </a-tag>
        </template>
        <template v-else-if="column.key === 'status'">
          <a-switch
            :checked="record.enabled"
            @change="(checked) => toggleRule(record.id, checked)"
          />
        </template>
        <template v-else-if="column.key === 'action'">
          <a-space>
            <a-button type="link" size="small" @click="editRule(record)">编辑</a-button>
            <a-button type="link" size="small" danger @click="deleteRule(record.id)">删除</a-button>
          </a-space>
        </template>
      </template>
    </a-table>

    <!-- 创建/编辑弹窗 -->
    <a-modal
      v-model:open="modalVisible"
      :title="isEdit ? '编辑告警规则' : '创建告警规则'"
      width="600"
      @ok="handleSubmit"
      @cancel="modalVisible = false"
    >
      <a-form :model="form" :label-col="{ span: 6 }" ref="formRef">
        <a-form-item label="规则名称" name="name" :rules="[{ required: true }]">
          <a-input v-model:value="form.name" placeholder="输入规则名称" />
        </a-form-item>

        <a-form-item label="告警级别" name="severity">
          <a-radio-group v-model:value="form.severity">
            <a-radio value="critical">严重</a-radio>
            <a-radio value="warning">警告</a-radio>
            <a-radio value="info">提示</a-radio>
          </a-radio-group>
        </a-form-item>

        <a-form-item label="描述" name="description">
          <a-textarea v-model:value="form.description" :rows="2" />
        </a-form-item>

        <a-divider>触发条件</a-divider>

        <a-form-item label="指标" name="metric">
          <a-select v-model:value="form.metric" placeholder="选择监控指标">
            <a-select-option value="task_failure_rate">任务执行失败率</a-select-option>
            <a-select-option value="executor_load">执行器负载</a-select-option>
            <a-select-option value="schedule_delay">调度延迟</a-select-option>
            <a-select-option value="task_timeout">任务超时次数</a-select-option>
          </a-select>
        </a-form-item>

        <a-form-item label="条件" name="operator">
          <a-select v-model:value="form.operator" placeholder="选择条件">
            <a-select-option value=">">&gt;</a-select-option>
            <a-select-option value=">=">&gt;=</a-select-option>
            <a-select-option value="<">&lt;</a-select-option>
            <a-select-option value="<=">&lt;=</a-select-option>
            <a-select-option value="==">==</a-select-option>
          </a-select>
        </a-form-item>

        <a-form-item label="阈值" name="threshold">
          <a-input-number v-model:value="form.threshold" style="width: 100%" />
        </a-form-item>

        <a-form-item label="持续时间" name="duration">
          <a-input-number v-model:value="form.duration" :min="1" style="width: 70%" />
          <span style="margin-left: 8px">分钟</span>
        </a-form-item>

        <a-divider>通知渠道</a-divider>

        <a-form-item label="通知渠道" name="channels">
          <a-checkbox-group v-model:value="form.channels">
            <a-checkbox value="dingtalk">钉钉机器人</a-checkbox>
            <a-checkbox value="wechat">企业微信</a-checkbox>
            <a-checkbox value="email">邮件</a-checkbox>
            <a-checkbox value="sms">短信</a-checkbox>
          </a-checkbox-group>
        </a-form-item>

        <a-form-item label="Webhook" name="webhook" v-if="form.channels.includes('dingtalk') || form.channels.includes('wechat')">
          <a-input v-model:value="form.webhook" placeholder="输入webhook地址" />
        </a-form-item>

        <a-form-item label="收件人" name="recipients" v-if="form.channels.includes('email')">
          <a-input v-model:value="form.recipients" placeholder="多个用逗号分隔" />
        </a-form-item>

        <a-divider>高级配置</a-divider>

        <a-form-item label="告警冷却" name="cooldown">
          <a-input-number v-model:value="form.cooldown" :min="1" style="width: 70%" />
          <span style="margin-left: 8px">分钟</span>
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import { message } from 'ant-design-vue'

const loading = ref(false)
const statusFilter = ref('all')
const modalVisible = ref(false)
const isEdit = ref(false)
const formRef = ref(null)

const form = reactive({
  name: '',
  severity: 'critical',
  description: '',
  metric: 'task_failure_rate',
  operator: '>',
  threshold: 10,
  duration: 5,
  channels: ['dingtalk'],
  webhook: '',
  recipients: '',
  cooldown: 30,
})

// 模拟数据
const rules = ref([
  { id: 1, name: '任务执行失败告警', severity: 'critical', metric: 'task_failure_rate', operator: '>', threshold: 10, duration: 5, channels: ['dingtalk', 'email'], enabled: true, description: '监控任务执行失败率' },
  { id: 2, name: '执行器负载过高', severity: 'warning', metric: 'executor_load', operator: '>', threshold: 90, duration: 2, channels: ['wechat'], enabled: true, description: '执行器负载超过90%' },
  { id: 3, name: '调度延迟告警', severity: 'warning', metric: 'schedule_delay', operator: '>', threshold: 1000, duration: 1, channels: ['dingtalk'], enabled: true, description: '任务调度延迟超过1秒' },
  { id: 4, name: '执行超时告警', severity: 'critical', metric: 'task_timeout', operator: '>', threshold: 5, duration: 5, channels: ['dingtalk', 'sms'], enabled: true, description: '任务执行超时' },
  { id: 5, name: '执行器离线', severity: 'critical', metric: 'executor_offline', operator: '>', threshold: 1, duration: 2, channels: ['sms'], enabled: false, description: '执行器离线超过2分钟' },
])

const columns = [
  { title: '规则名称', dataIndex: 'name', key: 'name' },
  { title: '级别', key: 'severity', width: 100 },
  { title: '条件', key: 'condition', width: 200 },
  { title: '渠道', key: 'channels', width: 180 },
  { title: '状态', key: 'status', width: 80 },
  { title: '操作', key: 'action', width: 120, fixed: 'right' },
]

const enabledCount = computed(() => rules.value.filter(r => r.enabled).length)
const disabledCount = computed(() => rules.value.filter(r => !r.enabled).length)

const filteredRules = computed(() => {
  if (statusFilter.value === 'all') return rules.value
  if (statusFilter.value === 'enabled') return rules.value.filter(r => r.enabled)
  return rules.value.filter(r => !r.enabled)
})

const getSeverityColor = (severity) => {
  const colors = { critical: 'red', warning: 'orange', info: 'blue' }
  return colors[severity] || 'default'
}

const getSeverityText = (severity) => {
  const texts = { critical: '严重', warning: '警告', info: '提示' }
  return texts[severity] || severity
}

const getChannelText = (channel) => {
  const texts = { dingtalk: '钉钉', wechat: '企微', email: '邮件', sms: '短信' }
  return texts[channel] || channel
}

const showCreateModal = () => {
  isEdit.value = false
  Object.assign(form, { name: '', severity: 'critical', description: '', metric: 'task_failure_rate', operator: '>', threshold: 10, duration: 5, channels: ['dingtalk'], webhook: '', recipients: '', cooldown: 30 })
  modalVisible.value = true
}

const editRule = (record) => {
  isEdit.value = true
  Object.assign(form, record)
  modalVisible.value = true
}

const handleSubmit = async () => {
  try {
    await formRef.value.validate()
    // 模拟提交
    await new Promise(resolve => setTimeout(resolve, 500))
    message.success(isEdit.value ? '规则已更新' : '规则已创建')
    modalVisible.value = false
  } catch (error) {
    console.error('表单验证失败:', error)
  }
}

const toggleRule = (id, checked) => {
  const rule = rules.value.find(r => r.id === id)
  if (rule) rule.enabled = checked
  message.success(`规则已${checked ? '启用' : '禁用'}`)
}

const deleteRule = (id) => {
  rules.value = rules.value.filter(r => r.id !== id)
  message.success('规则已删除')
}
</script>

<style scoped>
.alert-config {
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
</style>
