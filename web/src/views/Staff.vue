<script setup>
import { onBeforeUnmount, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Plus, Refresh, User, UserFilled } from '@element-plus/icons-vue'
import { api } from '../api/index.js'
import { dateTime, roles } from '../utils/labels.js'

const page = ref(1)
const pageSize = 10
const total = ref(0)
const agents = ref([])
const loading = ref(true)
const failed = ref(false)
const open = ref(false)
const saving = ref(false)
const formError = ref('')
const form = reactive({ display_name: '', email: '', password: '', role: 'agent' })
let request = 0

watch(page, loadAgents, { immediate: true })
onBeforeUnmount(() => { request++ })

async function loadAgents() {
  const id = ++request
  failed.value = false
  loading.value = true
  try {
    const { data } = await api.get('/admin/agents', { params: { page: page.value, page_size: pageSize } })
    if (id !== request) return
    total.value = data.total
    const lastPage = Math.max(1, Math.ceil(data.total / pageSize))
    if (page.value > lastPage) page.value = lastPage
    else agents.value = data.items ?? []
  } catch {
    if (id === request) failed.value = true
  } finally {
    if (id === request) loading.value = false
  }
}

function showCreate() {
  Object.assign(form, { display_name: '', email: '', password: '', role: 'agent' })
  formError.value = ''
  open.value = true
}

async function createStaff() {
  if (saving.value) return
  const name = form.display_name.trim()
  const passwordSize = new TextEncoder().encode(form.password).length
  if (!name || [...name].length > 64) {
    formError.value = '显示名称需要填写 1 至 64 个字符。'
    return
  }
  if (passwordSize < 8 || passwordSize > 72) {
    formError.value = '密码长度需为 8 至 72 字节。'
    return
  }
  saving.value = true
  formError.value = ''
  try {
    const { data } = await api.post('/admin/staff', { ...form, display_name: name, email: form.email.trim() })
    open.value = false
    form.password = ''
    ElMessage.success('已创建' + roles[data.role] + '账号')
    if (data.role === 'agent') {
      // The directory sorts by ascending ID, so the new agent appears on its last page.
      const { data: first } = await api.get('/admin/agents', { params: { page: 1, page_size: 1 } })
      const last = Math.max(1, Math.ceil(first.total / pageSize))
      if (page.value === last) await loadAgents()
      else page.value = last
    }
  } catch {
    // HTTP errors are displayed by the shared API interceptor.
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="list-view">
    <header class="page-heading list-heading">
      <div><h1>工作人员</h1><p>创建客服和管理员账号，查看可分配工单的客服。</p></div>
      <el-button type="primary" :icon="Plus" @click="showCreate">创建工作人员</el-button>
    </header>
    <section class="panel list-panel" aria-labelledby="agent-title">
      <div class="panel-heading">
        <h2 id="agent-title"><el-icon><UserFilled /></el-icon>客服名录</h2>
        <el-button plain :icon="Refresh" :disabled="loading" @click="loadAgents">刷新</el-button>
      </div>
      <div class="table-scroll" :aria-busy="loading">
        <table class="records">
          <thead><tr><th>姓名</th><th>登录邮箱</th><th>角色</th><th>创建时间</th></tr></thead>
          <tbody v-if="!loading && !failed"><tr v-for="agent in agents" :key="agent.id">
            <td>
              <div class="person">
                <span class="initial" aria-hidden="true">{{ [...agent.display_name][0] }}</span>
                <div><strong>{{ agent.display_name }}</strong><small>编号 #{{ agent.id }}</small></div>
              </div>
            </td>
            <td>{{ agent.email }}</td>
            <td><span class="chip staff-role">{{ roles[agent.role] }}</span></td>
            <td class="when">{{ dateTime(agent.created_at) }}</td>
          </tr></tbody>
        </table>
      </div>
      <div v-if="loading || failed || !agents.length" class="empty-state" role="status">
        <div class="empty-icon"><el-icon><User /></el-icon></div>
        <strong>{{ loading ? '正在加载客服…' : failed ? '客服名录加载失败' : '暂无客服账号' }}</strong>
        <p v-if="!loading">{{ failed ? '请检查网络连接后重试。' : '创建客服账号后，即可将工单分配给该客服。' }}</p>
        <el-button v-if="failed" plain @click="loadAgents">重新加载</el-button>
      </div>
      <footer v-if="!loading && !failed" class="list-footer">
        <span>共 {{ total }} 名客服</span>
        <el-pagination v-model:current-page="page" :page-size="pageSize" :total="total" layout="prev, pager, next" :pager-count="5" small background />
      </footer>
    </section>

    <el-dialog v-model="open" title="创建工作人员" width="min(480px, calc(100% - 32px))" destroy-on-close
      :show-close="!saving" :close-on-click-modal="!saving" :close-on-press-escape="!saving" @closed="form.password = ''">
      <form class="entry-form" @submit.prevent="createStaff">
        <label>显示名称<input v-model="form.display_name" required placeholder="填写工作人员姓名"></label>
        <label>邮箱<input v-model="form.email" type="email" autocomplete="off" required placeholder="用于登录的邮箱地址"></label>
        <label>密码<input v-model="form.password" type="password" autocomplete="new-password" required placeholder="8 至 72 字节"></label>
        <label>账号角色<select v-model="form.role"><option value="agent">{{ roles.agent }}</option><option value="admin">{{ roles.admin }}</option></select></label>
        <p v-if="formError" role="alert" class="form-error">{{ formError }}</p>
        <div class="form-actions"><el-button :disabled="saving" @click="open = false">取消</el-button><el-button native-type="submit" type="primary" :loading="saving">创建账号</el-button></div>
      </form>
    </el-dialog>
  </div>
</template>

<style scoped src="../components/list.css"></style>
<style scoped>
.person { display: flex; align-items: center; gap: 10px; min-width: 115px; }
.person strong, .person small { display: block; }
.person strong { font-size: 13px; }
.person small { color: #718078; font-size: 11px; }
.initial { display: grid; place-items: center; width: 32px; height: 32px; flex: 0 0 32px; border-radius: 9px; color: #317057; background: #e4f1e9; font-weight: 650; }
.staff-role { background: #e9f3ed; color: #2f6a4d; }
</style>
