<template>
  <div class="dag-editor">
    <!-- 顶部工具栏 -->
    <div class="dag-toolbar">
      <div class="toolbar-left">
        <h2 class="toolbar-title">工作流编排</h2>
        <a-input
          v-model:value="workflowName"
          placeholder="工作流名称"
          class="workflow-name-input"
          :bordered="false"
          style="width: 200px; font-size: 16px; font-weight: 500;"
        />
      </div>
      <div class="toolbar-center">
        <a-space>
          <a-button @click="undo" :disabled="historyIndex <= 0" title="回退 (Ctrl+Z)">
            <template #icon><UndoOutlined /></template>
          </a-button>
          <a-button @click="redo" :disabled="historyIndex >= history.length - 1" title="重做 (Ctrl+Shift+Z)">
            <template #icon><RedoOutlined /></template>
          </a-button>
          <a-divider type="vertical" />
          <a-button @click="validateDAG" :loading="validating">
            <template #icon><CheckCircleOutlined /></template>
            校验
          </a-button>
          <a-divider type="vertical" />
          <a-select
            v-model:value="defaultEdgeType"
            style="width: 110px"
            size="small"
            :options="edgeTypeOptions"
            @change="onDefaultEdgeTypeChange"
          />
          <a-divider type="vertical" />
          <a-button @click="zoomIn">
            <template #icon><PlusOutlined /></template>
          </a-button>
          <a-button @click="zoomOut">
            <template #icon><MinusOutlined /></template>
          </a-button>
          <a-button @click="fitView">
            <template #icon><FullscreenOutlined /></template>
          </a-button>
        </a-space>
      </div>
      <div class="toolbar-right">
        <a-space>
          <a-button @click="handleClear">清空</a-button>
          <a-button @click="loadWorkflow">导入</a-button>
          <a-button type="primary" :loading="saving" @click="saveWorkflow">
            <template #icon><SaveOutlined /></template>
            保存
          </a-button>
          <a-button type="primary" @click="executeWorkflow">
            <template #icon><PlayCircleOutlined /></template>
            执行
          </a-button>
        </a-space>
      </div>
    </div>

    <div class="dag-body">
      <!-- 左侧：节点面板 -->
      <div class="node-palette">
        <div class="palette-title">任务节点</div>
        <div class="palette-section">
          <div class="palette-section-title">基础任务</div>
          <div
            v-for="task in baseTaskTypes"
            :key="task.type"
            class="palette-node"
            :style="{ borderLeftColor: task.color }"
            draggable="true"
            @dragstart="onDragStart($event, task)"
          >
            <span class="node-icon">{{ task.icon }}</span>
            <span class="node-label">{{ task.label }}</span>
          </div>
        </div>
        <div class="palette-section">
          <div class="palette-section-title">已有任务</div>
          <div
            v-for="task in existingTasks"
            :key="task.id"
            class="palette-node existing"
            draggable="true"
            @dragstart="onDragStartExisting($event, task)"
          >
            <span class="node-icon">📋</span>
            <span class="node-label">{{ task.name }}</span>
          </div>
        </div>
      </div>

      <!-- 中间：画布 -->
      <div
        class="dag-canvas"
        ref="canvasContainer"
        @drop.stop="onDrop"
        @dragover.stop.prevent="onDragOver"
      >
        <VueFlow
          ref="vueFlowRef"
          :nodes="nodes"
          :edges="edges"
          :nodes-draggable="true"
          :nodes-connectable="true"
          :elements-selectable="true"
          :zoom-on-scroll="true"
          :pan-on-scroll="false"
          :selection-key-code="'shift'"
          :delete-key-code="'delete'"
          :default-viewport="{ x: 50, y: 50, zoom: 1 }"
          :default-edge-options="defaultEdgeOpts"
          :connection-line-style="{ stroke: '#1890ff', strokeWidth: 3 }"
          :connection-line-marker-end="{ type: 'arrowclosed', color: '#1890ff', width: 16, height: 16 }"
          :connection-line-type="defaultEdgeType"
          @node-click="onNodeClick"
          @edge-click="onEdgeClick"
          @nodes-change="onNodesChange"
          @edges-change="onEdgesChange"
          @connect="onConnect"
          @pane-click="onPaneClick"
          @drop.stop="onDrop"
          @dragover.stop.prevent="onDragOver"
        >
          <Background pattern-color="#aaa" :gap="20" :size="1" />
          <Controls position="bottom-right" />
          <MiniMap
            position="bottom-left"
            :node-color="miniMapNodeColor"
            :mask-color="'rgba(0,0,0,0.1)'"
          />

          <!-- 自定义节点 -->
          <template #node-shell="shellProps">
            <TaskNode v-bind="shellProps" type="shell" color="#1890ff" icon="🐚" />
          </template>
          <template #node-java="javaProps">
            <TaskNode v-bind="javaProps" type="java" color="#722ed1" icon="☕" />
          </template>
          <template #node-python="pythonProps">
            <TaskNode v-bind="pythonProps" type="python" color="#fa8c16" icon="🐍" />
          </template>
          <template #node-http="httpProps">
            <TaskNode v-bind="httpProps" type="http" color="#52c41a" icon="🌐" />
          </template>
          <template #node-sql="sqlProps">
            <TaskNode v-bind="sqlProps" type="sql" color="#eb2f96" icon="🗃️" />
          </template>
        </VueFlow>

        <!-- 拖拽提示 -->
        <div v-if="isDragging" class="drop-hint">
          释放以添加节点
        </div>
      </div>

      <!-- 右侧：属性面板 -->
      <div class="property-panel" :class="{ visible: selectedNode || selectedEdge }">
        <!-- 节点属性 -->
        <div v-if="selectedNode" class="panel-content">
          <div class="panel-header">
            <span>节点配置</span>
            <a-button type="text" danger size="small" @click="deleteNode(selectedNode.id)">
              <template #icon><DeleteOutlined /></template>
              删除
            </a-button>
          </div>
          <a-divider />
          <a-form :label-col="{ span: 8 }" :wrapper-col="{ span: 16 }" size="small">
            <a-form-item label="节点ID">
              <a-input :value="selectedNode.id" disabled size="small" />
            </a-form-item>
            <a-form-item label="任务名称">
              <a-input v-model:value="selectedNode.data.label" size="small" />
            </a-form-item>
            <a-form-item label="任务类型">
              <a-select v-model:value="selectedNode.data.taskType" size="small" disabled>
                <a-select-option value="shell">Shell</a-select-option>
                <a-select-option value="java">Java</a-select-option>
                <a-select-option value="python">Python</a-select-option>
                <a-select-option value="http">HTTP</a-select-option>
                <a-select-option value="sql">SQL</a-select-option>
              </a-select>
            </a-form-item>
            <a-form-item label="超时(秒)">
              <a-input-number v-model:value="selectedNode.data.timeout" :min="1" size="small" style="width: 100%" />
            </a-form-item>
            <a-form-item label="重试次数">
              <a-input-number v-model:value="selectedNode.data.retries" :min="0" :max="10" size="small" style="width: 100%" />
            </a-form-item>
            <a-form-item label="描述">
              <a-textarea v-model:value="selectedNode.data.description" :rows="2" size="small" />
            </a-form-item>
          </a-form>
        </div>

        <!-- 边属性 -->
        <div v-else-if="selectedEdge" class="panel-content">
          <div class="panel-header">
            <span>依赖配置</span>
            <a-button type="text" danger size="small" @click="deleteEdge(selectedEdge.id)">
              <template #icon><DeleteOutlined /></template>
              删除
            </a-button>
          </div>
          <a-divider />
          <a-form :label-col="{ span: 8 }" :wrapper-col="{ span: 16 }" size="small">
            <a-form-item label="从节点">
              <span class="edge-label">{{ selectedEdge.source }}</span>
            </a-form-item>
            <a-form-item label="到节点">
              <span class="edge-label">{{ selectedEdge.target }}</span>
            </a-form-item>
            <a-form-item label="条件">
              <a-select v-model:value="selectedEdge.data.condition" size="small" allow-clear>
                <a-select-option value="">无条件</a-select-option>
                <a-select-option value="success">仅成功后</a-select-option>
                <a-select-option value="always">总是</a-select-option>
              </a-select>
            </a-form-item>
          </a-form>
        </div>

        <!-- 空状态 -->
        <div v-else class="panel-empty">
          <InboxOutlined class="empty-icon" />
          <p>选中节点或连线<br>查看配置</p>
        </div>
      </div>
    </div>

    <!-- 校验结果弹窗 -->
    <a-modal v-model:open="validateModalVisible" title="工作流校验" :footer="null" width="500px">
      <div class="validate-result">
        <div v-if="validateResult.valid" class="validate-success">
          <CheckCircleFilled style="font-size: 48px; color: #52c41a; margin-bottom: 16px;" />
          <p style="font-size: 16px; font-weight: 500;">工作流校验通过</p>
          <p style="color: #8c8c8c; font-size: 13px;">共 {{ nodes.length }} 个节点，{{ edges.length }} 条依赖关系</p>
        </div>
        <div v-else class="validate-errors">
          <ExclamationCircleFilled style="font-size: 48px; color: #ff4d4f; margin-bottom: 16px;" />
          <p style="font-size: 16px; font-weight: 500; margin-bottom: 16px;">发现 {{ validateResult.errors.length }} 个问题</p>
          <a-list size="small" :data-source="validateResult.errors">
            <template #renderItem="{ item }">
              <a-list-item>
                <InfoCircleOutlined :style="{ color: '#ff4d4f', marginRight: 8 }" />
                {{ item }}
              </a-list-item>
            </template>
          </a-list>
        </div>
      </div>
    </a-modal>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, nextTick } from 'vue'
import { taskAPI } from '../api'
import { useRouter } from 'vue-router'
import { VueFlow, useVueFlow } from '@vue-flow/core'
import { Background } from '@vue-flow/background'
import { Controls } from '@vue-flow/controls'
import { MiniMap } from '@vue-flow/minimap'
import '@vue-flow/core/dist/style.css'
import '@vue-flow/core/dist/theme-default.css'
import '@vue-flow/minimap/dist/style.css'
import { message, Modal } from 'ant-design-vue'
import TaskNode from '../components/TaskNode.vue'
import {
  CheckCircleOutlined, AppstoreOutlined, PlusOutlined, MinusOutlined,
  FullscreenOutlined, SaveOutlined, PlayCircleOutlined, DeleteOutlined,
  InboxOutlined, ExclamationCircleFilled, InfoCircleOutlined,
  UndoOutlined, RedoOutlined
} from '@ant-design/icons-vue'

const router = useRouter()
const vueFlowRef = ref(null)
const canvasContainer = ref(null)

// 工作流信息
const workflowName = ref('新工作流')
const saving = ref(false)
const validating = ref(false)
const isDragging = ref(false)

// 节点和边
const nodes = ref([])
const edges = ref([])
const nodeIdCounter = ref(1)

// 选中状态
const selectedNode = ref(null)
const selectedEdge = ref(null)

// 边类型选择（全局默认）
// Vue Flow 内置类型：default（贝塞尔曲线）/ straight / smoothstep / simplebezier
// 'step' 是 Vue Flow 不内置的（需要自定义），为保证可选，这里改为 smoothstep
const defaultEdgeType = ref('straight')
const edgeTypeOptions = [
  { value: 'straight',   label: '直线' },
  { value: 'smoothstep', label: '直角' },  // 圆角直角折线（实际是 smoothstep，名字给用户看）
  { value: 'default',    label: '曲线' }   // 贝塞尔
]
const onDefaultEdgeTypeChange = (val) => {
  message.info(`后续连线将使用「${edgeTypeOptions.find(o => o.value === val)?.label}」`)
}

// 动态边默认配置（根据 defaultEdgeType 重建）
const defaultEdgeOpts = computed(() => {
  const t = defaultEdgeType.value
  const opts = {
    type: t,
    animated: true,
    style: { stroke: '#1890ff', strokeWidth: 3 },
    markerEnd: { type: 'arrowclosed', color: '#1890ff', width: 16, height: 16 }
  }
  if (t === 'smoothstep') {
    opts.pathOptions = { borderRadius: 4, offset: 0 }
  }
  return opts
})

// 历史记录（用于回退/重做）
const history = ref([])
const historyIndex = ref(-1)
const MAX_HISTORY = 30

const pushHistory = () => {
  // 裁剪掉当前位置之后的历史
  history.value = history.value.slice(0, historyIndex.value + 1)
  history.value.push({
    nodes: JSON.parse(JSON.stringify(nodes.value)),
    edges: JSON.parse(JSON.stringify(edges.value))
  })
  if (history.value.length > MAX_HISTORY) history.value.shift()
  else historyIndex.value++
}

const undo = () => {
  if (historyIndex.value <= 0) {
    message.info('没有可回退的历史')
    return
  }
  historyIndex.value--
  const snap = history.value[historyIndex.value]
  nodes.value = JSON.parse(JSON.stringify(snap.nodes))
  edges.value = JSON.parse(JSON.stringify(snap.edges))
  message.success('已回退一步')
}

const redo = () => {
  if (historyIndex.value >= history.value.length - 1) {
    message.info('没有可重做的历史')
    return
  }
  historyIndex.value++
  const snap = history.value[historyIndex.value]
  nodes.value = JSON.parse(JSON.stringify(snap.nodes))
  edges.value = JSON.parse(JSON.stringify(snap.edges))
  message.success('已重做一步')
}

// 校验弹窗
const validateModalVisible = ref(false)
const validateResult = ref({ valid: true, errors: [] })

// 基础任务类型
const baseTaskTypes = [
  { type: 'shell', label: 'Shell', icon: '🐚', color: '#1890ff' },
  { type: 'java', label: 'Java', icon: '☕', color: '#722ed1' },
  { type: 'python', label: 'Python', icon: '🐍', color: '#fa8c16' },
  { type: 'http', label: 'HTTP', icon: '🌐', color: '#52c41a' },
  { type: 'sql', label: 'SQL', icon: '🗃️', color: '#eb2f96' }
]

// 已有任务（从后端加载）
const existingTasks = ref([
  { id: 't_1', name: '数据同步-订单表' },
  { id: 't_2', name: '报表生成-日报' },
  { id: 't_3', name: '库存同步' },
  { id: 't_4', name: '日志采集' }
])

// Vue Flow hooks
const { zoomIn: vueZoomIn, zoomOut: vueZoomOut, fitView: vueFitView, addNodes: vueAddNodes, addEdges, onConnect: onFlowConnect } = useVueFlow()

// 工具栏操作
const zoomIn = () => vueZoomIn()
const zoomOut = () => vueZoomOut()
const fitView = () => vueFitView({ padding: 0.2 })





const onDragStart = (e, task) => {
  e.dataTransfer.setData('taskType', task.type)
  e.dataTransfer.setData('taskLabel', task.label)
  e.dataTransfer.setData('source', 'palette')
  isDragging.value = true
}

const onDragStartExisting = (e, task) => {
  e.dataTransfer.setData('taskId', task.id)
  e.dataTransfer.setData('taskLabel', task.name)
  e.dataTransfer.setData('taskType', task.type || 'shell')
  e.dataTransfer.setData('source', 'existing')
  isDragging.value = true
}

const onDragOver = (e) => {
  e.preventDefault()
  e.stopPropagation()
  e.dataTransfer.dropEffect = 'copy'
}

const onDrop = (e) => {
  e.preventDefault()
  e.stopPropagation()
  isDragging.value = false

  const taskType = e.dataTransfer.getData('taskType')
  const taskLabel = e.dataTransfer.getData('taskLabel')
  const taskId = e.dataTransfer.getData('taskId')

  if (!taskType && !taskId) return

  // 使用相对画布的坐标（不依靠 VueFlow 实例）
  const canvasRect = canvasContainer.value?.getBoundingClientRect()
  const position = {
    x: canvasRect ? e.clientX - canvasRect.left - 60 : e.clientX - 60,
    y: canvasRect ? e.clientY - canvasRect.top - 30 : e.clientY - 30
  }

  const newNode = {
    id: `node_${nodeIdCounter.value++}`,
    type: taskType || 'shell',
    position,
    data: {
      label: taskLabel || '新节点',
      taskType: taskType || 'shell',
      taskId: taskId || null,
      timeout: 3600,
      retries: 3,
      description: '',
      level: 0
    }
  }

  // 只更新本地 nodes（通过 :nodes prop 传到 VueFlow）
  const nextNodes = [...nodes.value, newNode]
  nodes.value = nextNodes
  pushHistory()

  // 下一帧后 fitView，强制把所有节点拉进视口
  nextTick(() => {
    const vfInstance = vueFlowRef.value
    try {
      if (vfInstance && typeof vfInstance.fitView === 'function') {
        vfInstance.fitView({ padding: 0.2, duration: 300 })
      }
    } catch (err) {}
  })
}

const onConnect = (params) => {
  // 尊重用户在工具栏选择的边类型（defaultEdgeType）
  const edgeType = defaultEdgeType.value
  console.log('[DAGEditor] onConnect: type=', edgeType, 'defaultEdgeType=', defaultEdgeType.value)

  const edge = {
    id: `edge_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`,
    source: params.source,
    sourceHandle: params.sourceHandle,
    target: params.target,
    targetHandle: params.targetHandle,
    type: edgeType,
    animated: true,
    style: { stroke: '#1890ff', strokeWidth: 3 },
    markerEnd: { type: 'arrowclosed', color: '#1890ff', width: 16, height: 16 },
    data: { condition: '' }
  }
  edges.value = [...edges.value, edge]
  pushHistory()

  // 更新 target 节点的 level
  const targetNode = nodes.value.find(n => n.id === params.target)
  const sourceNode = nodes.value.find(n => n.id === params.source)
  if (targetNode && sourceNode) {
    const sourceLevel = sourceNode.data?.level || 0
    if ((targetNode.data?.level || 0) <= sourceLevel) {
      targetNode.data.level = sourceLevel + 1
    }
  }
}

const onNodeClick = (event) => {
  selectedNode.value = event.node
  selectedEdge.value = null
}

const onEdgeClick = (event) => {
  selectedEdge.value = event.edge
  selectedNode.value = null
}

const onPaneClick = () => {
  selectedNode.value = null
  selectedEdge.value = null
}

const onNodesChange = (changes) => {
  // 同步 VueFlow 状态变化到本地 nodes（不使用 v-model 时必须手动同步）
  const next = [...nodes.value]
  let mutated = false
  changes.forEach(change => {
    if (change.type === 'position' && change.position && change.dragging === false) {
      const idx = next.findIndex(n => n.id === change.id)
      if (idx !== -1) {
        next[idx] = { ...next[idx], position: change.position }
        mutated = true
      }
    } else if (change.type === 'dimensions') {
      const idx = next.findIndex(n => n.id === change.id)
      if (idx !== -1 && change.dimensions) {
        next[idx] = { ...next[idx], dimensions: change.dimensions }
        mutated = true
      }
    } else if (change.type === 'remove') {
      const idx = next.findIndex(n => n.id === change.id)
      if (idx !== -1) {
        next.splice(idx, 1)
        mutated = true
      }
    }
  })
  if (mutated) {
    nodes.value = next
  }
}

const onEdgesChange = (changes) => {
  // handle edge changes
}

const deleteNode = (nodeId) => {
  nodes.value = nodes.value.filter(n => n.id !== nodeId)
  edges.value = edges.value.filter(e => e.source !== nodeId && e.target !== nodeId)
  selectedNode.value = null
  pushHistory()
  message.success('节点已删除')
}

const deleteEdge = (edgeId) => {
  edges.value = edges.value.filter(e => e.id !== edgeId)
  selectedEdge.value = null
  pushHistory()
  message.success('依赖关系已删除')
}

const validateDAG = async () => {
  validating.value = true
  await new Promise(r => setTimeout(r, 500))

  const errors = []

  if (nodes.value.length === 0) {
    errors.push('工作流为空，请添加节点')
  }

  // 检查孤立节点
  const connectedNodes = new Set()
  edges.value.forEach(e => {
    connectedNodes.add(e.source)
    connectedNodes.add(e.target)
  })
  nodes.value.forEach(n => {
    if (!connectedNodes.has(n.id) && nodes.value.length > 1) {
      errors.push(`节点「${n.data?.label}」没有任何依赖关系`)
    }
  })

  // 检查循环依赖（简单检测）
  const visited = new Set()
  const recursionStack = new Set()
  const hasCycle = (nodeId, graph) => {
    visited.add(nodeId)
    recursionStack.add(nodeId)
    const children = graph.filter(e => e.source === nodeId).map(e => e.target)
    for (const child of children) {
      if (!visited.has(child)) {
        if (hasCycle(child, graph)) return true
      } else if (recursionStack.has(child)) {
        return true
      }
    }
    recursionStack.delete(nodeId)
    return false
  }
  if (hasCycle(nodeId => edges.value.filter(e => e.source === nodeId).map(e => e.target), edges.value)) {
    errors.push('检测到循环依赖，请检查节点连线')
  }

  // 检查没有起始节点（没有 source 的节点）
  const targetNodes = new Set(edges.value.map(e => e.target))
  const startNodes = nodes.value.filter(n => !targetNodes.has(n.id))
  if (nodes.value.length > 1 && startNodes.length === 0) {
    errors.push('工作流没有起始节点（请确保有节点没有前置依赖）')
  }

  validateResult.value = { valid: errors.length === 0, errors }
  validateModalVisible.value = true
  validating.value = false
}

const saveWorkflow = async () => {
  if (!workflowName.value.trim()) {
    message.error('请输入工作流名称')
    return
  }
  if (nodes.value.length === 0) {
    message.error('请至少添加一个节点')
    return
  }

  saving.value = true
  await new Promise(r => setTimeout(r, 800))

  const workflow = {
    name: workflowName.value,
    nodes: nodes.value.map(n => ({
      id: n.id,
      type: n.type,
      label: n.data.label,
      taskType: n.data.taskType,
      taskId: n.data.taskId,
      timeout: n.data.timeout,
      retries: n.data.retries,
      description: n.data.description,
      position: n.position,
      dependsOn: edges.value.filter(e => e.target === n.id).map(e => e.source)
    })),
    edges: edges.value.map(e => ({
      source: e.source,
      target: e.target,
      condition: e.data?.condition
    }))
  }

  console.log('保存工作流:', workflow)
  message.success('工作流已保存')
  saving.value = false
}

const executeWorkflow = () => {
  if (nodes.value.length === 0) {
    message.error('请先添加节点')
    return
  }
  Modal.confirm({
    title: '确认执行',
    content: `确定要执行工作流「${workflowName.value}」吗？这将立即触发所有起始节点。`,
    onOk: () => {
      message.success('工作流已触发执行')
      router.push('/executions')
    }
  })
}

const handleClear = () => {
  Modal.confirm({
    title: '确认清空',
    content: '确定要清空当前工作流吗？此操作不可撤销。',
    onOk: () => {
      nodes.value = []
      edges.value = []
      nodeIdCounter.value = 1
      selectedNode.value = null
      selectedEdge.value = null
      workflowName.value = '新工作流'
      message.success('已清空')
    }
  })
}

const loadWorkflow = () => {
  message.info('请在任务列表页面导入工作流文件')
}

// MiniMap 节点颜色
const miniMapNodeColor = (node) => {
  const colors = { shell: '#1890ff', java: '#722ed1', python: '#fa8c16', http: '#52c41a', sql: '#eb2f96' }
  return colors[node.type] || '#999'
}

// 监听拖拽结束
onMounted(async () => {
  document.addEventListener('dragend', () => { isDragging.value = false })
  // 初始化历史记录（空快照）
  pushHistory()
  // 加载已有任务列表
  try {
    const res = await taskAPI.list({ page: 1, pageSize: 100 })
    const tasks = Array.isArray(res.data) ? res.data : (res.data?.list || [])
    existingTasks.value = tasks.map(t => ({
      id: String(t.id),
      name: t.name,
      type: t.type || t.task_type || 'shell'
    }))
  } catch (e) {
    console.warn('加载已有任务失败:', e)
  }
  // 键盘快捷键
  const onKeyDown = (e) => {
    // 避开输入框中
    const tag = (e.target?.tagName || '').toLowerCase()
    if (tag === 'input' || tag === 'textarea') return
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && e.key.toLowerCase() === 'z') {
      e.preventDefault()
      undo()
    } else if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key.toLowerCase() === 'z') {
      e.preventDefault()
      redo()
    } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'y') {
      e.preventDefault()
      redo()
    }
  }
  document.addEventListener('keydown', onKeyDown)
})
</script>

<style scoped>
.dag-editor {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 56px);
  margin: -24px;
  overflow: hidden;
}

.dag-toolbar {
  height: 56px;
  background: #fff;
  border-bottom: 1px solid #f0f0f0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 20px;
  flex-shrink: 0;
}

.toolbar-left {
  display: flex;
  align-items: center;
  gap: 16px;
}

.toolbar-title {
  font-size: 16px;
  font-weight: 600;
  margin: 0;
  color: #1a1a1a;
}

.workflow-name-input {
  font-weight: 500;
}

.dag-body {
  display: flex;
  flex: 1;
  overflow: hidden;
}

/* 左侧节点面板 */
.node-palette {
  width: 200px;
  background: #fff;
  border-right: 1px solid #f0f0f0;
  overflow-y: auto;
  flex-shrink: 0;
}

.palette-title {
  padding: 16px;
  font-size: 14px;
  font-weight: 600;
  color: #1a1a1a;
  border-bottom: 1px solid #f0f0f0;
}

.palette-section {
  padding: 8px;
}

.palette-section-title {
  font-size: 12px;
  color: #8c8c8c;
  padding: 8px 8px 4px;
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.palette-node {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  margin: 4px 0;
  border-radius: 6px;
  border-left: 3px solid #1890ff;
  background: #fafafa;
  cursor: grab;
  font-size: 13px;
  transition: all 0.2s;
  user-select: none;
}

.palette-node:hover {
  background: #e6f7ff;
  box-shadow: 0 2px 6px rgba(0,0,0,0.1);
}

.palette-node:active {
  cursor: grabbing;
}

.palette-node.existing {
  border-left-color: #52c41a;
}

.node-icon {
  font-size: 16px;
}

.node-label {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 中间画布 */
.dag-canvas {
  flex: 1;
  position: relative;
  background: #fafafa;
  overflow: hidden;
}

.vue-flow {
  width: 100%;
  height: 100%;
}

.drop-hint {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(24, 144, 255, 0.1);
  border: 2px dashed #1890ff;
  font-size: 18px;
  color: #1890ff;
  pointer-events: none;
  z-index: 10;
}

/* 右侧属性面板 */
.property-panel {
  width: 0;
  background: #fff;
  border-left: 1px solid #f0f0f0;
  overflow: hidden;
  transition: width 0.2s;
  flex-shrink: 0;
}

.property-panel.visible {
  width: 280px;
}

.panel-content {
  padding: 16px;
  height: 100%;
  overflow-y: auto;
}

.panel-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 14px;
  font-weight: 600;
  color: #1a1a1a;
}

.panel-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 100%;
  color: #8c8c8c;
  text-align: center;
}

.empty-icon {
  font-size: 48px;
  margin-bottom: 16px;
  opacity: 0.3;
}

.panel-empty p {
  font-size: 13px;
  line-height: 1.6;
}

.edge-label {
  font-family: 'Monaco', monospace;
  font-size: 12px;
  background: #f5f5f5;
  padding: 2px 6px;
  border-radius: 4px;
}

/* 校验结果 */
.validate-result {
  text-align: center;
  padding: 24px;
}

.validate-success p,
.validate-errors p {
  margin: 0 0 8px;
}

.validate-errors {
  text-align: left;
}
</style>
