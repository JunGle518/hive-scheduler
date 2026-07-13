<template>
  <div class="monitor-page">
    <div class="page-header">
      <h1 class="page-title">监控中心</h1>
      <a-space>
        <a-select v-model:value="timeRange" style="width: 140px">
          <a-select-option value="1h">最近1小时</a-select-option>
          <a-select-option value="6h">最近6小时</a-select-option>
          <a-select-option value="24h">最近24小时</a-select-option>
        </a-select>
        <a-button type="primary" @click="refreshData">
          <template #icon><ReloadOutlined /></template>
          刷新
        </a-button>
      </a-space>
    </div>

    <!-- 统计卡片 -->
    <a-row :gutter="[16, 16]" class="stat-row">
      <a-col :xs="24" :sm="12" :lg="6">
        <div class="stat-card">
          <div class="stat-icon blue"><SafetyCertificateOutlined /></div>
          <div class="stat-content">
            <div class="stat-value">{{ stats.uptime }}</div>
            <div class="stat-label">运行时长</div>
          </div>
        </div>
      </a-col>
      <a-col :xs="24" :sm="12" :lg="6">
        <div class="stat-card">
          <div class="stat-icon green"><ThunderboltOutlined /></div>
          <div class="stat-content">
            <div class="stat-value">{{ stats.avgDelay }}<span class="stat-unit">ms</span></div>
            <div class="stat-label">平均调度延迟</div>
          </div>
        </div>
      </a-col>
      <a-col :xs="24" :sm="12" :lg="6">
        <div class="stat-card">
          <div class="stat-icon orange"><HistoryOutlined /></div>
          <div class="stat-content">
            <div class="stat-value">{{ stats.todayExecutions.toLocaleString() }}</div>
            <div class="stat-label">今日执行量</div>
          </div>
        </div>
      </a-col>
      <a-col :xs="24" :sm="12" :lg="6">
        <div class="stat-card">
          <div class="stat-icon purple"><DashboardOutlined /></div>
          <div class="stat-content">
            <div class="stat-value">{{ stats.cpuUsage }}<span class="stat-unit">%</span></div>
            <div class="stat-label">Scheduler CPU</div>
          </div>
        </div>
      </a-col>
    </a-row>

    <!-- 服务状态 -->
    <div class="page-card" style="margin-bottom: 16px;">
      <div class="card-header">
        <span class="card-title">服务健康状态</span>
        <a-tag :color="clusterHealth === 'healthy' ? 'green' : 'red'">
          {{ clusterHealth === 'healthy' ? '集群正常' : '存在异常' }}
        </a-tag>
      </div>
      <a-table
        :columns="serviceColumns"
        :data-source="services"
        :pagination="false"
        row-key="name"
        size="small"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'status'">
            <a-badge :status="statusBadge(record.status)" :text="statusText(record.status)" />
          </template>
          <template v-else-if="column.key === 'load'">
            <div class="load-bar-wrapper">
              <div class="load-bar"><div class="load-fill" :style="{ width: record.load + '%', background: loadColor(record.load) }"></div></div>
              <span class="load-value">{{ record.load }}%</span>
            </div>
          </template>
        </template>
      </a-table>
    </div>

    <!-- 执行器负载排行 -->
    <div class="page-card" style="margin-bottom: 16px;">
      <div class="card-header">
        <span class="card-title">执行器负载排行</span>
        <a-button type="link" size="small" @click="router.push('/executors')">查看全部</a-button>
      </div>
      <a-table
        :columns="executorColumns"
        :data-source="executorRanking"
        :pagination="false"
        row-key="id"
        size="small"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'rank'">
            <span :style="{ color: record.load > 80 ? '#ff4d4f' : '#1a1a1a', fontWeight: 600 }">{{ executorRanking.indexOf(record) + 1 }}</span>
          </template>
          <template v-else-if="column.key === 'load'">
            <div class="load-bar-wrapper">
              <div class="load-bar"><div class="load-fill" :style="{ width: record.load + '%', background: loadColor(record.load) }"></div></div>
              <span class="load-value">{{ record.load }}%</span>
            </div>
          </template>
        </template>
      </a-table>
    </div>

    <!-- 告警事件 -->
    <div class="page-card">
      <div class="card-header">
        <span class="card-title">最近告警</span>
        <a-button type="link" size="small" @click="router.push('/alerts')">全部告警</a-button>
      </div>
      <a-timeline v-if="alertEvents.length">
        <a-timeline-item v-for="ev in alertEvents" :key="ev.id" :color="ev.level === 'critical' ? 'red' : 'orange'">
          <div class="alert-event">
            <div class="alert-header">
              <strong>{{ ev.name }}</strong>
              <span class="alert-time">{{ ev.time }}</span>
            </div>
            <div class="alert-msg">{{ ev.message }}</div>
            <div>
              <a-tag :color="ev.acknowledged ? 'blue' : 'red'" size="small">{{ ev.acknowledged ? '已确认' : '未确认' }}</a-tag>
            </div>
          </div>
        </a-timeline-item>
      </a-timeline>
      <div v-else class="empty-state">
        <CheckCircleOutlined style="font-size: 32px; color: #52c41a;" />
        <p>暂无告警事件</p>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ReloadOutlined, SafetyCertificateOutlined, ThunderboltOutlined, HistoryOutlined, DashboardOutlined, CheckCircleOutlined } from '@ant-design/icons-vue'
import { message } from 'ant-design-vue'

const router = useRouter()
const timeRange = ref('1h')

const stats = ref({ uptime: '15天 6小时', avgDelay: 12, todayExecutions: 123456, cpuUsage: 35 })

const services = ref([
  { name: 'Scheduler', nodes: 3, status: 'online', load: 35, version: 'v1.0.0' },
  { name: 'Executor', nodes: 20, status: 'online', load: 58, version: 'v1.0.0' },
  { name: 'Gateway', nodes: 2, status: 'online', load: 22, version: 'v1.0.0' }
])

const serviceColumns = [
  { title: '服务', dataIndex: 'name', key: 'name', width: 160 },
  { title: '节点数', dataIndex: 'nodes', key: 'nodes', width: 80 },
  { title: '状态', key: 'status', width: 100 },
  { title: '负载', key: 'load', width: 180 },
  { title: '版本', dataIndex: 'version', key: 'version', width: 100 }
]

const executorRanking = ref([
  { id: 'exec-01', name: 'exec-01 (10.0.1.101)', type: 'Shell', load: 92, todayCount: 2345 },
  { id: 'exec-02', name: 'exec-02 (10.0.1.102)', type: 'Java', load: 85, todayCount: 1890 },
  { id: 'exec-03', name: 'exec-03 (10.0.1.103)', type: 'HTTP', load: 71, todayCount: 1234 },
  { id: 'exec-04', name: 'exec-04 (10.0.1.104)', type: 'Python', load: 60, todayCount: 980 },
  { id: 'exec-05', name: 'exec-05 (10.0.1.105)', type: 'Shell', load: 45, todayCount: 756 }
])

const executorColumns = [
  { title: '排名', key: 'rank', width: 60 },
  { title: '执行器', key: 'name', width: 200 },
  { title: '类型', dataIndex: 'type', key: 'type', width: 80 },
  { title: '负载', key: 'load', width: 180 },
  { title: '今日执行', dataIndex: 'todayCount', key: 'todayCount', width: 100 }
]

const alertEvents = ref([
  { id: 1, name: '执行器负载过高', level: 'warning', message: 'exec-01 负载持续超过 90% 超过5分钟', time: '10:32:15', acknowledged: false },
  { id: 2, name: '任务失败率告警', level: 'warning', message: '近5分钟失败率 8.5%，超过阈值', time: '10:28:00', acknowledged: true }
])

const clusterHealth = computed(() => services.value.every(s => s.status === 'online') ? 'healthy' : 'unhealthy')
const statusBadge = (s) => ({ online: 'success', warning: 'warning', offline: 'error' }[s] || 'default')
const statusText = (s) => ({ online: '在线', warning: '警告', offline: '离线' }[s] || s)
const loadColor = (load) => load > 80 ? '#ff4d4f' : load > 60 ? '#fa8c16' : '#52c41a'

const refreshData = () => {
  message.loading({ content: '刷新中...', key: 'r' })
  setTimeout(() => message.success({ content: '数据已更新', key: 'r' }), 800)
}

onMounted(() => refreshData())
</script>

<style scoped>
.monitor-page { max-width: 1400px; }
.page-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 24px; }
.page-title { font-size: 20px; font-weight: 600; margin: 0; }
.stat-row { margin-bottom: 16px; }
.stat-card { background: #fff; border-radius: 10px; padding: 20px 24px; display: flex; align-items: center; gap: 16px; box-shadow: 0 1px 3px rgba(0,0,0,0.06); }
.stat-icon { width: 48px; height: 48px; border-radius: 10px; display: flex; align-items: center; justify-content: center; font-size: 22px; }
.stat-icon.blue { background: #e6f7ff; color: #1890ff; }
.stat-icon.green { background: #f6ffed; color: #52c41a; }
.stat-icon.orange { background: #fff7e6; color: #fa8c16; }
.stat-icon.purple { background: #f9f0ff; color: #722ed1; }
.stat-value { font-size: 28px; font-weight: 700; color: #1a1a1a; line-height: 1.2; }
.stat-unit { font-size: 14px; font-weight: 400; color: #8c8c8c; }
.stat-label { font-size: 13px; color: #8c8c8c; margin-top: 4px; }
.load-bar-wrapper { display: flex; align-items: center; gap: 8px; }
.load-bar { flex: 1; height: 6px; background: #f0f0f0; border-radius: 3px; overflow: hidden; }
.load-fill { height: 100%; border-radius: 3px; transition: width 0.3s; }
.load-value { font-size: 12px; color: #595959; width: 36px; text-align: right; }
.alert-event { padding-bottom: 4px; }
.alert-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 4px; }
.alert-name { font-size: 13px; font-weight: 500; }
.alert-time { font-size: 12px; color: #8c8c8c; }
.alert-msg { font-size: 12px; color: #595959; margin-bottom: 6px; }
.empty-state { text-align: center; padding: 40px; color: #8c8c8c; }
.empty-state p { margin: 8px 0 0; font-size: 13px; }
</style>
