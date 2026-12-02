<script setup>
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { ArrowRight, CircleCheck, CircleClose, Clock, Document, Filter, Loading, Plus, Refresh, Tickets } from '@element-plus/icons-vue'
import { api } from '../api/index.js'
import { useSession } from '../stores/session.js'
import { categories, dateTime, priorities, statuses } from '../utils/labels.js'

const route = useRoute()
const router = useRouter()
const session = useSession()
const isQueue = computed(() => route.path === '/queue')
const role = computed(() => session.user?.role)
const title = computed(() => isQueue.value ? '待认领队列' : role.value === 'admin' ? '全部工单' : '我的工单')
const description = computed(() => {
  if (isQueue.value) return '查看等待接入的工单，认领后即可查看详情并回复。'
  if (role.value === 'admin') return '查看团队工单，跟进处理进度与客服分配。'
  if (role.value === 'agent') return '查看分配给你的工单，及时跟进用户的问题。'
  return '提交服务请求，查看回复并跟进处理进度。'
})
const cardIcons = { open: Clock, in_progress: Loading, resolved: CircleCheck, closed: CircleClose }
const status = ref('')
const category = ref('')
const assignee = ref('')
const page = ref(1)
const pageSize = 10
const refreshKey = ref(0)
const loading = ref(true)
const failed = ref(false)
const items = ref([])
const total = ref(0)
const counts = ref({})
const agents = ref([])
const agentPage = ref(0)
const agentTotal = ref(0)
const agentsLoading = ref(false)
const agentsFailed = ref(false)
const hasFilters = computed(() => Boolean(status.value || category.value || assignee.value))
const createOpen = ref(false)
const creating = ref(false)
const formError = ref('')
const form = reactive({ title: '', category: 'general', description: '' })
const claiming = ref(null)
let request = 0
let countRequest = 0
let countScope = ''
let agentRequest = 0

watch([isQueue, role], () => {
  resetFilters()
  page.value = 1
  agentRequest++
  agentsLoading.value = false
  agentsFailed.value = false
  agents.value = []
  agentPage.value = 0
  agentTotal.value = 0
  if (!isQueue.value && role.value === 'admin') loadMoreAgents()
}, { immediate: true, flush: 'sync' })
watch([status, category, assignee], () => { page.value = 1 }, { flush: 'sync' })
watch([isQueue, role, page, status, category, assignee, refreshKey], loadTickets, { immediate: true })
onBeforeUnmount(() => { request++; countRequest++; agentRequest++ })

function resetFilters() {
  status.value = ''
  category.value = ''
  assignee.value = ''
}

function scopeParams() {
  const params = {}
  if (category.value) params.category = category.value
  if (!isQueue.value && role.value === 'admin' && assignee.value) {
    if (assignee.value === 'unassigned') params.unassigned = true
    else params.assignee_id = assignee.value
  }
  return params
}

async function loadCounts(params, scope) {
  const id = ++countRequest
  counts.value = {}
  countScope = scope
  if (role.value === 'admin') {
    try {
      const { data } = await api.get('/admin/ticket-stats', { params })
      if (id === countRequest) counts.value = data
    } catch {
      if (id === countRequest) countScope = ''
    }
    return
  }
  await Promise.all(Object.keys(statuses).map(async (key) => {
    try {
      const { data } = await api.get('/tickets', { params: { ...params, status: key, page_size: 1 } })
      if (id === countRequest) counts.value[key] = data.total
    } catch {
      if (id === countRequest) countScope = ''
    }
  }))
}

async function loadTickets() {
  const id = ++request
  const params = scopeParams()
  const scope = JSON.stringify([role.value, isQueue.value, params, refreshKey.value])
  if (scope !== countScope) {
    countRequest++
    counts.value = {}
    countScope = ''
  }
  const query = { ...params, page: page.value, page_size: pageSize }
  if (!isQueue.value && status.value) query.status = status.value
  loading.value = true
  failed.value = false
  try {
    const { data } = await api.get(isQueue.value ? '/tickets/queue' : '/tickets', { params: query })
    if (id !== request) return
    const lastPage = Math.max(1, Math.ceil(data.total / pageSize))
    if (page.value > lastPage) {
      page.value = lastPage
      return
    }
    items.value = data.items ?? []
    total.value = data.total
    if (!isQueue.value && scope !== countScope) loadCounts(params, scope)
  } catch {
    if (id === request) {
      failed.value = true
      total.value = 0
      items.value = []
    }
  } finally {
    if (id === request) loading.value = false
  }
}

async function loadMoreAgents() {
  if (agentsLoading.value) return
  const id = ++agentRequest
  agentsLoading.value = true
  agentsFailed.value = false
  try {
    const { data } = await api.get('/admin/agents', { params: { page: agentPage.value + 1, page_size: 100 } })
    if (id !== agentRequest) return
    agents.value.push(...(data.items ?? []))
    agentPage.value = data.page
    agentTotal.value = data.total
  } catch {
    if (id === agentRequest) agentsFailed.value = true
  } finally {
    if (id === agentRequest) agentsLoading.value = false
  }
}

function openCreate() {
  Object.assign(form, { title: '', category: 'general', description: '' })
  formError.value = ''
  createOpen.value = true
}

async function createTicket() {
  if (creating.value) return
  if (!form.title.trim() || !form.description.trim() || [...form.title].length > 120 || [...form.description].length > 10000) {
    formError.value = '请填写工单标题（最多 120 字）和问题描述（最多 10000 字）。'
    return
  }
  creating.value = true
  formError.value = ''
  try {
    const { data } = await api.post('/tickets', { ...form })
    createOpen.value = false
    ElMessage.success('工单已提交')
    await router.push('/tickets/' + data.id)
  } catch {
    // The API interceptor reports the request error and the dialog retains the draft.
  } finally {
    creating.value = false
  }
}

async function claimTicket(ticket) {
  if (claiming.value !== null) return
  claiming.value = ticket.id
  try {
    await api.post('/tickets/' + ticket.id + '/claim', {})
    ElMessage.success('已认领工单')
    await router.push('/tickets/' + ticket.id)
  } catch {
    refreshKey.value++
  } finally {
    claiming.value = null
  }
}
</script>

<template>
  <div class="list-view">
    <header class="page-heading list-heading">
      <div>
        <h1>{{ title }}</h1>
        <p>{{ description }}</p>
      </div>
      <el-button v-if="!isQueue && role === 'user'" type="primary" :icon="Plus" @click="openCreate">新建工单</el-button>
      <el-button v-else-if="!isQueue && role === 'agent'" type="primary" :icon="Tickets" @click="router.push('/queue')">查看待认领队列</el-button>
    </header>

    <div v-if="!isQueue" class="status-grid" aria-label="按状态筛选工单">
      <button v-for="(label, key) in statuses" :key="key" type="button" class="status-card"
        :class="[key, { selected: status === key }]" :aria-pressed="status === key"
        :aria-label="'筛选' + label + '工单'" @click="status = status === key ? '' : key">
        <span class="card-label">{{ label }}</span>
        <span class="card-icon"><el-icon><component :is="cardIcons[key]" /></el-icon></span>
        <strong>{{ counts[key] ?? '—' }}</strong>
      </button>
    </div>

    <section class="panel list-panel" aria-labelledby="ticket-list-title">
      <div class="panel-heading">
        <h2 id="ticket-list-title"><el-icon><Tickets /></el-icon>{{ isQueue ? '待认领工单' : '工单列表' }}</h2>
        <el-button plain :icon="Refresh" :disabled="loading" @click="refreshKey++">刷新</el-button>
      </div>
      <div class="filter-bar">
        <span class="filter-label"><el-icon><Filter /></el-icon>筛选</span>
        <select v-if="!isQueue" v-model="status" aria-label="工单状态">
          <option value="">全部状态</option><option v-for="(label, key) in statuses" :key="key" :value="key">{{ label }}</option>
        </select>
        <select v-model="category" aria-label="工单分类">
          <option value="">全部分类</option><option v-for="(label, key) in categories" :key="key" :value="key">{{ label }}</option>
        </select>
        <template v-if="!isQueue && role === 'admin'">
          <select v-model="assignee" aria-label="负责客服">
            <option value="">全部负责人</option><option value="unassigned">未分配</option>
            <option v-for="agent in agents" :key="agent.id" :value="agent.id">{{ agent.display_name }} · #{{ agent.id }}</option>
          </select>
          <el-button v-if="agentsFailed || agents.length < agentTotal" text :loading="agentsLoading" @click="loadMoreAgents">
            {{ agentsFailed ? '重试加载客服' : '加载更多客服' }}
          </el-button>
        </template>
        <el-button v-if="hasFilters" text @click="resetFilters">重置筛选</el-button>
      </div>
      <div class="table-scroll" :aria-busy="loading">
        <table class="records">
          <thead><tr>
            <th>工单</th><th>分类</th><th v-if="!isQueue">状态</th><th>优先级</th>
            <th v-if="role === 'admin'">负责人</th><th>{{ isQueue ? '创建时间' : '更新时间' }}</th><th><span class="sr-only">操作</span></th>
          </tr></thead>
          <tbody v-if="!loading && !failed">
            <tr v-for="ticket in items" :key="ticket.id">
              <td class="ticket-cell">
                <span class="record-id">#{{ ticket.id }}</span>
                <span v-if="isQueue" class="ticket-title">{{ ticket.title }}</span>
                <router-link v-else class="ticket-title" :to="'/tickets/' + ticket.id">{{ ticket.title }}</router-link>
              </td>
              <td>{{ categories[ticket.category] ?? ticket.category }}</td>
              <td v-if="!isQueue"><span class="chip" :class="ticket.status">{{ statuses[ticket.status] ?? ticket.status }}</span></td>
              <td><span class="priority" :class="ticket.priority">{{ priorities[ticket.priority] ?? ticket.priority }}</span></td>
              <td v-if="role === 'admin'">{{ ticket.assignee_id ? (agents.find(agent => agent.id === ticket.assignee_id)?.display_name ?? '客服 #' + ticket.assignee_id) : '未分配' }}</td>
              <td class="when">{{ dateTime(isQueue ? ticket.created_at : ticket.updated_at) }}</td>
              <td class="row-action">
                <el-button v-if="isQueue" plain size="small" :disabled="claiming !== null" :loading="claiming === ticket.id" @click="claimTicket(ticket)">认领</el-button>
                <router-link v-else :to="'/tickets/' + ticket.id" :aria-label="'查看工单 #' + ticket.id">查看 <el-icon><ArrowRight /></el-icon></router-link>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="loading || failed || !items.length" class="empty-state" role="status">
        <div class="empty-icon"><el-icon><Document /></el-icon></div>
        <strong>{{ loading ? '正在加载工单…' : failed ? '工单加载失败' : hasFilters ? '没有符合条件的工单' : isQueue ? '暂无待认领工单' : '暂无工单' }}</strong>
        <p v-if="!loading">{{ failed ? '请检查网络连接后重试。' : hasFilters ? '调整筛选条件，查看其他工单。' : isQueue ? '新的待处理工单会显示在这里。' : role === 'user' ? '遇到问题时，可以新建工单联系支持团队。' : role === 'agent' ? '你负责的工单会显示在这里。' : '用户提交的工单会显示在这里。' }}</p>
        <el-button v-if="failed" plain @click="refreshKey++">重新加载</el-button>
        <el-button v-else-if="!loading && hasFilters" plain @click="resetFilters">清除筛选</el-button>
      </div>
      <footer v-if="!failed && !loading" class="list-footer">
        <span>共 {{ total }} 条工单</span>
        <el-pagination v-model:current-page="page" :page-size="pageSize" :total="total" layout="prev, pager, next" :pager-count="5" small background />
      </footer>
    </section>
    <el-dialog v-model="createOpen" title="新建工单" width="min(500px, calc(100% - 32px))" destroy-on-close
      :show-close="!creating" :close-on-click-modal="!creating" :close-on-press-escape="!creating">
      <form class="entry-form" @submit.prevent="createTicket">
        <label>工单标题<input v-model="form.title" required placeholder="简要概括你遇到的问题"></label>
        <label>工单分类<select v-model="form.category"><option v-for="(label, key) in categories" :key="key" :value="key">{{ label }}</option></select></label>
        <label>问题描述<textarea v-model="form.description" required rows="5" placeholder="描述问题和出现的情况，帮助客服了解详情"></textarea></label>
        <p v-if="formError" role="alert" class="form-error">{{ formError }}</p>
        <div class="form-actions"><el-button :disabled="creating" @click="createOpen = false">取消</el-button><el-button native-type="submit" type="primary" :loading="creating">提交工单</el-button></div>
      </form>
    </el-dialog>
  </div>
</template>

<style scoped src="../components/list.css"></style>
<style scoped>
.status-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 14px; margin-bottom: 22px; }
.status-card { display: grid; grid-template-columns: 1fr auto; align-items: center; gap: 4px 8px; padding: 16px 18px; border-radius: 12px; border: 1px solid #dbe5e1; background: white; text-align: left; color: #183e34; font: inherit; cursor: pointer; }
.status-card:hover, .status-card.selected { background: #f3faf7; border-color: #79a998; }
.status-card.selected { box-shadow: inset 0 0 0 1px #79a998; }
.card-icon { display: grid; place-items: center; width: 28px; height: 28px; border-radius: 8px; font-size: 16px; }
.card-label { color: #51645d; font-size: 13px; font-weight: 600; }
.status-card strong { display: block; font-size: 28px; font-weight: 650; line-height: 1.2; font-variant-numeric: tabular-nums; }
.open .card-icon, .chip.open { background: #fff1d8; color: #875211; }
.in_progress .card-icon, .chip.in_progress { background: #e7f1fa; color: #32648b; }
.resolved .card-icon, .chip.resolved { background: #dcf3e9; color: #21674e; }
.closed .card-icon, .chip.closed { background: #edf0ef; color: #56655e; }
.filter-bar { display: flex; align-items: center; flex-wrap: wrap; gap: 9px; border-top: 1px solid #eef1ef; padding: 13px 20px; }
.filter-label { display: inline-flex; align-items: center; gap: 6px; color: #64766d; font-size: 13px; margin-right: 3px; }
.filter-bar select { max-width: 190px; font-size: 13px; height: 33px; }
.records .ticket-cell { min-width: 140px; max-width: 400px; white-space: normal; }
.ticket-title { display: block; color: #243d33; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; text-decoration: none; }
a.ticket-title:hover, .row-action a:hover { text-decoration: underline; }
.record-id { color: #76867f; font-size: 11px; font-variant-numeric: tabular-nums; }
.priority { display: inline-flex; align-items: center; gap: 6px; }
.priority::before, .chip::before { content: ''; display: inline-block; width: 6px; height: 6px; border-radius: 100%; background: currentColor; }
.priority.normal::before { background: #77a894; }
.priority.high::before { background: #d39344; }
.row-action { text-align: right; }
.row-action a { display: inline-flex; gap: 2px; align-items: center; font-weight: 600; font-size: 12px; color: #26765a; text-decoration: none; }
@media (max-width: 720px) {
  .status-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 9px; margin-bottom: 16px; }
  .status-card { padding: 12px 14px; }
  .status-card strong { font-size: 23px; }
  .filter-bar { padding: 12px; }
}
</style>
