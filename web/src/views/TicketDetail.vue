<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage } from 'element-plus'
import { ArrowLeft, ChatLineRound, Clock, Refresh, Promotion } from '@element-plus/icons-vue'
import { api } from '../api/index.js'
import { useSession } from '../stores/session.js'
import { categories, dateTime, priorities, statuses } from '../utils/labels.js'
import TicketAiPanel from '../components/TicketAiPanel.vue'
import TicketProperties from '../components/TicketProperties.vue'

const session = useSession()
const endpoint = '/tickets/' + useRoute().params.id
const ticket = ref(null)
const refreshing = ref(false)
const unavailable = ref('')
const busy = ref(false)
const draft = ref('')
const copied = ref(null)
const draftNotice = ref('')
const editor = ref(null)
const aiPanel = ref(null)
const pageSize = 10
function emptyPage() { return { items: [], page: 1, total: 0, loading: false, error: false, sequence: 0 } }
const history = reactive({ messages: emptyPage(), events: emptyPage() })
const role = computed(() => session.user?.role)
const assigned = computed(() => role.value === 'agent' && !!ticket.value && ticket.value.assignee_id === session.user?.id)
const canReply = computed(() => ['open', 'in_progress'].includes(ticket.value?.status)
  && (assigned.value || (role.value === 'user' && session.user.id === ticket.value.requester_id)))
const draftLength = computed(() => [...draft.value].length)
const replyReady = computed(() => canReply.value && !!draft.value.trim() && draftLength.value <= 5000 && !busy.value)
const eventNames = { created: '提交工单', assigned: '分配负责人', claimed: '认领工单', reassigned: '转派工单',
  message_added: '添加回复', priority_changed: '调整优先级', resolved: '标记为已解决', reopened: '重新打开工单', closed: '关闭工单' }
let generation = 0
let detailRequest = 0

function eventDetail(event) {
  const meta = event.metadata || {}
  if (meta.to_assignee_id) return (meta.from_assignee_id ? '客服 #' + meta.from_assignee_id + ' → ' : '') + '客服 #' + meta.to_assignee_id
  if (meta.to_priority) return priorities[meta.from_priority] + ' → ' + priorities[meta.to_priority]
  if (meta.to_status) return statuses[meta.from_status] + ' → ' + statuses[meta.to_status]
  if (meta.message_id) return '消息 #' + meta.message_id
  return statuses[meta.status] || ''
}

function resetDraft() {
  copied.value = null
  draft.value = ''
  draftNotice.value = ''
}

// Invalidate pending reads and writes before removing data from this view.
function clearDetail(reason = '工单不存在或当前账号已无访问权限。') {
  generation++
  detailRequest++
  ticket.value = null
  history.messages = emptyPage()
  history.events = emptyPage()
  resetDraft()
  busy.value = false
  refreshing.value = false
  unavailable.value = reason
}

function accessError(error) {
  if (![401, 403, 404].includes(error.response?.status)) return false
  clearDetail()
  return true
}

async function loadPage(kind, page = history[kind].page) {
  const epoch = generation
  const state = history[kind]
  const request = ++state.sequence
  state.loading = true
  state.error = false
  state.page = page
  try {
    const { data } = await api.get(endpoint + '/' + kind, { params: { page, page_size: pageSize } })
    if (epoch !== generation || request !== state.sequence) return
    state.items = data.items || []
    state.total = data.total
  } catch (error) {
    if (epoch !== generation || accessError(error) || request !== state.sequence) return
    state.items = []
    state.error = true
  } finally {
    if (epoch === generation && request === state.sequence) state.loading = false
  }
}

async function refresh() {
  const request = ++detailRequest
  refreshing.value = true
  try {
    const { data } = await api.get(endpoint)
    if (request !== detailRequest) return
    ticket.value = data
    unavailable.value = ''
    if (!canReply.value) resetDraft()
    await Promise.all([loadPage('messages'), loadPage('events'), aiPanel.value?.refreshKnown()])
  } catch (error) {
    if (request !== detailRequest || accessError(error)) return
    clearDetail('暂时无法读取工单，请重新加载。')
  } finally {
    if (request === detailRequest) refreshing.value = false
  }
}

async function recheckAccess() {
  clearDetail('')
  await nextTick()
  await refresh()
}

async function mutate(action, payload = {}) {
  if (!ticket.value || busy.value) return
  const epoch = generation
  busy.value = true
  try {
    const method = { assignee: 'put', priority: 'patch' }[action] || 'post'
    await api.request({ method, url: endpoint + '/' + action, data: payload })
    if (epoch !== generation) return
    ElMessage.success('工单已更新。')
    await refresh()
  } catch (error) {
    if (epoch === generation && !accessError(error) && error.response?.status === 409) await refresh()
  } finally {
    if (epoch === generation) busy.value = false
  }
}

function copyToDraft(record) {
  if (!canReply.value || !assigned.value || busy.value || record.is_stale || record.status !== 'succeeded') return
  copied.value = { id: record.id, snapshot: record.input_snapshot_id }
  draft.value = record.result.reply_suggestion
  draftNotice.value = ''
  editor.value?.focus()
}

function invalidateCopy(id) {
  if (!copied.value || String(copied.value.id) !== String(id)) return
  resetDraft()
  draftNotice.value = '这条 AI 建议已失效，请重新生成或手动撰写回复。'
}

async function sendReply() {
  if (!replyReady.value) return
  const epoch = generation
  const source = copied.value
  const content = draft.value
  busy.value = true
  try {
    if (source) {
      const { data } = await api.get(endpoint + '/ai-runs/' + source.id)
      if (epoch !== generation || copied.value !== source || !canReply.value) return
      if (data.status !== 'succeeded' || data.is_stale !== false || !data.result?.reply_suggestion
          || data.input_snapshot_id !== source.snapshot || data.id !== source.id || data.ticket_id !== ticket.value.id) {
        invalidateCopy(source.id)
        await aiPanel.value?.refreshKnown()
        return
      }
    }
    await api.post(endpoint + '/messages', { content })
    if (epoch !== generation) return
    resetDraft()
    history.messages.page = Math.ceil((history.messages.total + 1) / pageSize)
    ElMessage.success('回复已发送。')
    await refresh()
  } catch (error) {
    if (epoch === generation && !accessError(error) && error.response?.status === 409) await refresh()
  } finally {
    if (epoch === generation) busy.value = false
  }
}

function visibleAgain() {
  if (!document.hidden) refresh()
}
onMounted(() => {
  refresh()
  window.addEventListener('focus', visibleAgain)
  document.addEventListener('visibilitychange', visibleAgain)
})
onBeforeUnmount(() => {
  generation++
  detailRequest++
  window.removeEventListener('focus', visibleAgain)
  document.removeEventListener('visibilitychange', visibleAgain)
})
</script>

<template>
  <div class="ticket-detail">
    <div class="detail-nav">
      <router-link to="/tickets"><el-icon><ArrowLeft /></el-icon> 返回工单列表</router-link>
      <el-button data-testid="refresh-ticket" :icon="Refresh" :loading="refreshing" @click="refresh">刷新</el-button>
    </div>
    <template v-if="ticket && session.user">
      <header class="ticket-heading">
        <div class="ticket-labels"><span class="ticket-number">工单 #{{ ticket.id }}</span>
          <span class="status" :class="'status-' + ticket.status">{{ statuses[ticket.status] }}</span>
          <span v-if="ticket.priority === 'high'" class="high">{{ priorities.high }}</span>
        </div>
        <h1 data-testid="ticket-title">{{ ticket.title }}</h1>
        <p>{{ categories[ticket.category] }}<span>·</span>{{ dateTime(ticket.created_at) }} 提交</p>
      </header>
      <div class="detail-grid">
        <div class="conversation-column">
          <section class="panel detail-card" aria-labelledby="conversation-heading">
            <header class="card-heading"><el-icon><ChatLineRound /></el-icon><h2 id="conversation-heading">工单对话</h2></header>
            <div class="thread">
              <div v-if="history.messages.page === 1" class="message-item">
                <span class="avatar-mark">用</span>
                <article><div class="message-meta"><strong>用户 #{{ ticket.requester_id }}</strong><span>问题描述</span></div>
                  <p class="message-text" data-testid="ticket-description">{{ ticket.description }}</p></article>
              </div>
              <p v-if="history.messages.loading" class="quiet" role="status">正在读取消息…</p>
              <p v-else-if="history.messages.error" class="quiet">消息读取失败。<el-button link @click="loadPage('messages')">重试</el-button></p>
              <template v-else>
                <div v-for="message in history.messages.items" :key="message.id" class="message-item">
                  <span class="avatar-mark" :class="{ agent: message.author_id !== ticket.requester_id }">{{ message.author_id === ticket.requester_id ? '用' : '客' }}</span>
                  <article><div class="message-meta"><strong>{{ message.author_id === ticket.requester_id ? '用户' : '客服' }} #{{ message.author_id }}</strong>
                    <time>{{ dateTime(message.created_at) }}</time></div><p class="message-text">{{ message.content }}</p></article>
                </div>
              </template>
              <el-pagination v-if="history.messages.total > pageSize" size="small" layout="prev, pager, next" :pager-count="5"
                :current-page="history.messages.page" :page-size="pageSize" :total="history.messages.total"
                @current-change="loadPage('messages', $event)" />
            </div>
            <form v-if="canReply" class="editor" @submit.prevent="sendReply">
              <label for="ticket-reply">撰写回复</label>
              <p v-if="copied" class="draft-info">已引用 AI 运行 #{{ copied.id }}。请核对内容后发送。
                <el-button link :disabled="busy" @click="resetDraft">清空草稿</el-button></p>
              <p v-if="draftNotice" class="draft-info" role="status">{{ draftNotice }}</p>
              <el-input id="ticket-reply" ref="editor" v-model="draft" data-testid="reply-input" type="textarea" :rows="4"
                placeholder="输入要发送给对方的回复…" :disabled="busy" @input="value => { if (!value) resetDraft() }" />
              <div class="editor-footer"><span :class="{ invalid: draftLength > 5000 }">{{ draftLength }} / 5000</span>
                <el-button type="primary" native-type="submit" data-testid="send-reply" :icon="Promotion" :disabled="!replyReady">发送回复</el-button>
              </div>
            </form>
          </section>
          <section class="panel detail-card" aria-labelledby="events-heading">
            <header class="card-heading"><el-icon><Clock /></el-icon><h2 id="events-heading">工单动态</h2><span class="event-count">{{ history.events.total }}</span></header>
            <div class="activity">
              <p v-if="history.events.loading" class="quiet" role="status">正在读取动态…</p>
              <p v-else-if="history.events.error" class="quiet">动态读取失败。<el-button link @click="loadPage('events')">重试</el-button></p>
              <ol v-else-if="history.events.items.length" class="timeline">
                <li v-for="event in history.events.items" :key="event.id"><strong>{{ eventNames[event.event_type] || event.event_type }}</strong>
                  <span class="change">{{ eventDetail(event) }}</span><p>操作人 #{{ event.actor_id }}<span>·</span>{{ dateTime(event.created_at) }}</p>
                </li>
              </ol>
              <p v-else class="quiet">暂无工单动态。</p>
              <el-pagination v-if="history.events.total > pageSize" size="small" layout="prev, pager, next" :pager-count="5"
                :current-page="history.events.page" :page-size="pageSize" :total="history.events.total"
                @current-change="loadPage('events', $event)" />
            </div>
          </section>
        </div>
        <aside class="tools-column" aria-label="工单处理">
          <TicketProperties :ticket="ticket" :viewer="session.user" :busy="busy" @action="mutate" @access-denied="clearDetail()" />
          <TicketAiPanel v-if="assigned || role === 'admin'" ref="aiPanel" :ticket-id="ticket.id"
            :can-generate="assigned && ticket.status === 'in_progress'" :sending="busy" @copy="copyToDraft"
            @invalid-run="invalidateCopy" @check-access="recheckAccess" @access-denied="clearDetail()" />
        </aside>
      </div>
    </template>
    <section v-else class="panel unavailable" role="status">{{ unavailable || '正在读取工单…' }}</section>
  </div>
</template>

<style scoped>
.ticket-detail { color: #223d34; }
.detail-nav, .ticket-labels, .card-heading, .message-meta, .editor-footer { display: flex; align-items: center; gap: 10px; }
.detail-nav, .editor-footer { justify-content: space-between; }
.detail-nav a { display: inline-flex; align-items: center; gap: 6px; color: #536a5f; font-size: 13px; text-decoration: none; }
.detail-nav a:hover { color: #207b63; }
.ticket-heading { margin: 20px 0 24px; }
.ticket-number { color: #5a7568; font-size: 12px; font-weight: 700; letter-spacing: .04em; }
.status, .high, .event-count { border-radius: 5px; padding: 3px 8px; font-size: 11px; font-weight: 600; }
.status { color: #3f6c5b; background: #e2f1e8; }
.status-in_progress { background: #e4eff9; color: #346387; }
.status-closed { color: #646e67; background: #e8ece9; }
.status-open, .high { color: #856021; background: #fbefcf; }
h1 { margin: 9px 0 7px; font-size: clamp(25px, 3vw, 34px); line-height: 1.35; overflow-wrap: anywhere; }
.ticket-heading p, .quiet { margin: 0; color: #63756b; font-size: 13px; }
.ticket-heading p span, .timeline p span { padding: 0 8px; }
.detail-grid { display: grid; grid-template-columns: minmax(0, 1fr) minmax(265px, 32%); gap: 18px; align-items: start; }
.conversation-column, .tools-column { display: grid; gap: 16px; min-width: 0; }
.detail-card { overflow: hidden; }
.card-heading { padding: 17px 20px; border-bottom: 1px solid #e3eae5; }
.card-heading .el-icon { font-size: 19px; color: #58806b; }
h2 { margin: 0; font-size: 17px; }
.thread, .activity, .editor { padding: 18px 20px; }
.message-item { display: flex; gap: 10px; align-items: start; }
.message-item + .message-item { margin-top: 18px; }
.avatar-mark { display: grid; place-items: center; width: 32px; height: 32px; border-radius: 8px; background: #edf0e8; color: #5a6954; font-size: 12px; font-weight: 700; flex: none; }
.avatar-mark.agent { color: #2a725a; background: #ddede4; }
.message-item article { min-width: 0; flex: 1; }
.message-meta { flex-wrap: wrap; gap: 6px 10px; font-size: 13px; min-height: 25px; }
.message-meta time, .message-meta span { font-size: 11px; color: #718075; }
.message-text { white-space: pre-wrap; overflow-wrap: anywhere; margin: 5px 0 0; font-size: 14px; line-height: 1.75; }
.editor { border-top: 1px solid #e2e9e4; }
.editor label { font-size: 13px; display: block; font-weight: 600; margin-bottom: 8px; }
.editor-footer { margin-top: 9px; font-size: 12px; color: #697d70; }
.invalid { color: #a73d36; }
.draft-info { color: #836026; font-size: 12px; margin: 4px 0 8px; }
.event-count { margin-left: auto; background: #f1f4ef; color: #677b6a; }
.timeline { margin: 0; padding: 0; list-style: none; }
.timeline li { position: relative; margin-left: 4px; padding: 0 0 17px 17px; font-size: 13px; border-left: 1px solid #d2ded5; }
.timeline li:last-child { border-color: transparent; padding-bottom: 0; }
.timeline li::before { content: ''; position: absolute; width: 7px; height: 7px; border-radius: 50%; background: #739784; top: 5px; left: -4px; }
.change { margin-left: 8px; color: #546e5e; font-size: 12px; }
.timeline p { margin: 4px 0 0; color: #768578; font-size: 11px; }
.el-pagination { margin-top: 15px; }
.unavailable { padding: 30px; text-align: center; margin-top: 18px; }
@media (max-width: 950px) { .detail-grid { grid-template-columns: 1fr; } }
@media (max-width: 550px) { .card-heading, .thread, .activity, .editor { padding: 14px; } }
</style>
