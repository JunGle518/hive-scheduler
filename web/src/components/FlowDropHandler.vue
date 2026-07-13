<template>
  <!-- 透明覆盖层，捕获 drop 事件。放在 VueFlow 内部能正确 useVueFlow() -->
  <div
    class="flow-drop-overlay"
    @dragover.prevent="$emit('dragover', $event)"
    @drop.stop.prevent="handleDrop"
  ></div>
</template>

<script setup>
import { useVueFlow } from '@vue-flow/core'

const emit = defineEmits(['dropped'])

const { addNodes, screenToFlowCoordinate } = useVueFlow()

const handleDrop = (e) => {
  const taskType = e.dataTransfer.getData('taskType')
  const taskLabel = e.dataTransfer.getData('taskLabel')
  const taskId = e.dataTransfer.getData('taskId')

  if (!taskType && !taskId) return

  const position = screenToFlowCoordinate
    ? screenToFlowCoordinate({ x: e.clientX, y: e.clientY })
    : { x: e.clientX - 60, y: e.clientY - 30 }

  const nodeId = `node_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`

  const newNode = {
    id: nodeId,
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

  // 通过 useVueFlow() 的 addNodes 添加（这是正确的 state）
  if (typeof addNodes === 'function') {
    addNodes([newNode])
  }

  emit('dropped', { taskType, taskLabel, taskId, node: newNode })
}
</script>

<style scoped>
.flow-drop-overlay {
  position: absolute;
  inset: 0;
  pointer-events: auto;
  z-index: 5;
}
</style>
