<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessageBox } from 'element-plus'
import { api } from '../api/index.js'
import { categories, dateTime, priorities, statuses } from '../utils/labels.js'

const props = defineProps({
  ticket: { type: Object, required: true },
  viewer: { type: Object, required: true },
  busy: Boolean,
})
const emit = defineEmits(['action', 'access-denied'])
const canAssign = computed(() => props.viewer.role === 'admin' && (
  (props.ticket.status === 'open' && !props.ticket.assignee_id)
  || (props.ticket.status === 'in_progress' && !!props.ticket.assignee_id)))
const ownAssignment = computed(() => props.viewer.role === 'agent' && props.viewer.id === props.ticket.assignee_id)
const canPrioritize = computed(() => props.ticket.status === 'in_progress' && (ownAssignment.value || props.viewer.role === 'admin'))
const requester = computed(() => props.viewer.role === 'user' && props.viewer.id === props.ticket.requester_id)
const agents = ref([])
const agentPage = ref(1)
const agentTotal = ref(0)
const agentBusy = ref(false)
const agentFailed = ref(false)
const agentId = ref(null)
const priority = ref('')
const pageSize = 10
let agentRequest = 0
let active = true

async function loadAgents(page) {
  const request = ++agentRequest
  agentPage.value = page
  agentId.value = null
  agents.value = []
  agentBusy.value = true
  agentFailed.value = false
  try {
    const { data } = await api.get('/admin/agents', { params: { page, page_size: pageSize } })
    if (agentRequest !== request) return
    agents.value = data.items || []
    agentTotal.value = data.total
  } catch (error) {
    if (agentRequest !== request) return
    agentFailed.value = true
    if ([401, 403].includes(error.response?.status)) emit('access-denied')
  } finally {
    if (agentRequest === request) agentBusy.value = false
  }
}

watch(canAssign, allowed => {
  if (allowed) loadAgents(1)
}, { immediate: true })
watch(() => props.ticket.priority, value => { priority.value = value }, { immediate: true })
watch(() => props.ticket.assignee_id, () => { agentId.value = null })

async function closeTicket() {
  try {
    await ElMessageBox.confirm('关闭后将无法回复或重新打开此工单。', '关闭工单？', {
      confirmButtonText: '确认关闭', cancelButtonText: '取消', type: 'warning',
    })
    if (active && props.ticket.status === 'resolved') emit('action', 'close')
  } catch { /* Dismissing the dialog keeps the ticket open. */ }
}
onBeforeUnmount(() => { active = false; agentRequest++ })
</script>

<template>
  <section class="panel properties" aria-labelledby="properties-heading">
    <h2 id="properties-heading">工单属性</h2>
    <dl class="props-list">
      <dt>状态</dt><dd>{{ statuses[ticket.status] }}</dd>
      <dt>优先级</dt><dd>{{ priorities[ticket.priority] }}</dd>
      <dt>分类</dt><dd>{{ categories[ticket.category] }}</dd>
      <dt>提单人</dt><dd>用户 #{{ ticket.requester_id }}</dd>
      <dt>负责人</dt><dd>{{ ticket.assignee_id ? '客服 #' + ticket.assignee_id : '待分配' }}</dd>
      <dt>创建于</dt><dd>{{ dateTime(ticket.created_at) }}</dd>
      <dt>更新于</dt><dd>{{ dateTime(ticket.updated_at) }}</dd>
    </dl>
    <div v-if="canAssign" class="action-block">
      <label for="assign-to">{{ ticket.assignee_id ? '转派给其他客服' : '分配负责人' }}</label>
      <div class="action-row">
        <el-select id="assign-to" v-model="agentId" data-testid="assignee-select" placeholder="选择客服"
          :loading="agentBusy" :disabled="busy || agentBusy" no-data-text="暂无客服">
          <el-option v-for="agent in agents" :key="agent.id" :value="agent.id" :disabled="agent.id === ticket.assignee_id"
            :label="agent.display_name + ' #' + agent.id" />
        </el-select>
        <el-button data-testid="assign-ticket" :disabled="busy || !agentId || agentId === ticket.assignee_id"
          @click="emit('action', 'assignee', { assignee_id: agentId })">{{ ticket.assignee_id ? '转派' : '分配' }}</el-button>
      </div>
      <el-button v-if="agentFailed" link @click="loadAgents(agentPage)">重新加载客服</el-button>
      <el-pagination v-if="agentTotal > pageSize" size="small" layout="prev, pager, next" :pager-count="5"
        :current-page="agentPage" :page-size="pageSize" :total="agentTotal" @current-change="loadAgents" />
    </div>
    <div v-if="canPrioritize" class="action-block">
      <label for="choose-priority">调整优先级</label>
      <div class="action-row">
        <el-select id="choose-priority" v-model="priority" data-testid="priority-select" :disabled="busy">
          <el-option v-for="(label, key) in priorities" :key="key" :label="label" :value="key" />
        </el-select>
        <el-button data-testid="save-priority" :disabled="busy || priority === ticket.priority"
          @click="emit('action', 'priority', { priority })">保存</el-button>
      </div>
    </div>
    <div v-if="(ownAssignment && ticket.status === 'in_progress') || (ticket.status === 'resolved' && (requester || viewer.role === 'admin'))" class="lifecycle">
      <el-button v-if="ownAssignment" data-testid="resolve-ticket" :disabled="busy" @click="emit('action', 'resolve')">标记为已解决</el-button>
      <el-button v-if="requester" data-testid="reopen-ticket" :disabled="busy" @click="emit('action', 'reopen')">重新打开</el-button>
      <el-button v-if="ticket.status === 'resolved'" data-testid="close-ticket" :disabled="busy" @click="closeTicket">关闭工单</el-button>
    </div>
  </section>
</template>

<style scoped>
.properties { padding: 20px; }
h2 { font-size: 17px; margin: 0 0 18px; }
.props-list { display: grid; grid-template-columns: auto 1fr; gap: 13px 16px; margin: 0; font-size: 13px; }
dt, label { color: #626f69; }
dd { text-align: right; min-width: 0; margin: 0; overflow-wrap: anywhere; }
.action-block, .lifecycle { margin-top: 17px; padding-top: 15px; border-top: 1px solid #e0e7e2; }
label { display: block; font-size: 12px; margin-bottom: 7px; font-weight: 600; }
.action-row, .lifecycle { display: flex; gap: 8px; flex-wrap: wrap; }
.action-row .el-select { flex: 1; min-width: 100px; }
.lifecycle .el-button { margin: 0; }
.el-pagination { margin-top: 8px; }
</style>
