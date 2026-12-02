<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { api } from '../api/index.js'
import { categories, dateTime } from '../utils/labels.js'

const props = defineProps({
  ticketId: { type: Number, required: true },
  canGenerate: Boolean,
  sending: Boolean,
})
const emit = defineEmits(['copy', 'check-access', 'access-denied', 'invalid-run'])
const runId = ref('')
const run = ref(null)
const busy = ref('')
const notice = ref('')
const endpoint = computed(() => '/tickets/' + props.ticketId + '/ai-runs')
const validId = computed(() => /^[1-9]\d{0,19}$/.test(runId.value))
const stateNames = { running: '分析中', succeeded: '已完成', failed: '分析失败' }
const canCopy = computed(() => props.canGenerate && run.value?.status === 'succeeded'
  && run.value.is_stale === false && !!run.value.result?.reply_suggestion)
let sequence = 0

function display(record) {
  run.value = record
  runId.value = String(record.id)
  notice.value = ''
  if (record.is_stale || record.status !== 'succeeded') emit('invalid-run', record.id)
}

async function lookup(id = runId.value) {
  const request = ++sequence
  const previousId = run.value?.id
  busy.value = 'lookup'
  run.value = null
  notice.value = ''
  try {
    const { data } = await api.get(endpoint.value + '/' + id)
    if (request === sequence) display(data)
  } catch (error) {
    if (request !== sequence) return
    notice.value = '未能读取这次分析记录。'
    const status = error.response?.status
    if ([401, 403].includes(status)) emit('access-denied')
    if (status === 404) {
      emit('invalid-run', id)
      // A missing run and a lost assignment have the same response.
      emit('check-access')
    } else if (String(previousId) === String(id)) {
      emit('invalid-run', id)
    }
  } finally {
    if (request === sequence) busy.value = ''
  }
}

async function generate() {
  if (!props.canGenerate || busy.value) return
  const request = ++sequence
  busy.value = 'generate'
  run.value = null
  notice.value = ''
  try {
    const { data } = await api.post(endpoint.value, {}, { timeout: 60000 })
    if (request === sequence) display(data)
  } catch (error) {
    if (request !== sequence) return
    const status = error.response?.status
    if ([401, 403, 404].includes(status)) {
      emit('access-denied')
      return
    }
    notice.value = '本次分析未完成，仍可手动回复。'
    if (status === 409) emit('check-access')
    // Failed provider attempts may still have a stored run.
    const location = error.response?.headers?.location
    const match = typeof location === 'string' && /^\/api\/v1\/tickets\/(\d+)\/ai-runs\/(\d+)$/.exec(location)
    if (match && match[1] === String(props.ticketId)) await lookup(match[2])
  } finally {
    if (request === sequence) busy.value = ''
  }
}

function refreshKnown() {
  if (run.value && !busy.value) return lookup(String(run.value.id))
}

onBeforeUnmount(() => { sequence++ })
defineExpose({ refreshKnown })
</script>

<template>
  <section class="panel ai-panel" data-testid="ai-panel" aria-labelledby="ai-heading">
    <header><span class="ai-symbol" aria-hidden="true">✦</span><h2 id="ai-heading">AI 工作台</h2></header>
    <el-button v-if="canGenerate" class="generate" data-testid="generate-ai" :loading="busy === 'generate'"
      :disabled="!!busy || sending" @click="generate">生成 AI 建议</el-button>
    <form class="lookup" @submit.prevent="validId && !busy && lookup()">
      <label for="lookup-run">查询分析记录</label>
      <div class="lookup-row">
        <el-input id="lookup-run" v-model.trim="runId" placeholder="输入运行 ID" inputmode="numeric"
          data-testid="run-id-input" :disabled="!!busy" />
        <el-button native-type="submit" data-testid="lookup-ai" :loading="busy === 'lookup'" :disabled="!validId || !!busy || sending">查询</el-button>
      </div>
    </form>
    <div v-if="notice" role="status" class="note">{{ notice }}</div>
    <article v-if="run" class="ai-output">
      <div class="run-heading"><strong>运行 #{{ run.id }}</strong><span>{{ stateNames[run.status] || run.status }}</span></div>
      <div class="flags" role="status">
        <span :class="{ warning: run.is_stale }">{{ run.is_stale ? '已过期 · 对话已更新' : '当前快照' }}</span>
        <span :class="{ warning: run.input_truncated }">{{ run.input_truncated ? '输入已截断' : '输入完整' }}</span>
      </div>
      <template v-if="run.status === 'succeeded' && run.result">
        <h3>建议分类</h3><p>{{ categories[run.result.category] || run.result.category }}</p>
        <h3>内容摘要</h3><p>{{ run.result.summary }}</p>
        <h3>回复建议</h3><p class="suggestion">{{ run.result.reply_suggestion }}</p>
        <el-button v-if="canGenerate" class="copy" data-testid="copy-ai" :disabled="!canCopy || sending || !!busy"
          @click="emit('copy', run)">复制到回复框</el-button>
      </template>
      <p v-if="run.error_category" class="note">分析失败（{{ run.error_category }}）。可继续手动回复。</p>
      <details>
        <summary>运行信息</summary>
        <dl>
          <dt>提供方</dt><dd>{{ run.provider }}</dd><dt>模型</dt><dd>{{ run.model }}</dd>
          <dt>发起人</dt><dd>#{{ run.requested_by }}</dd><dt>开始时间</dt><dd>{{ dateTime(run.created_at) }}</dd>
          <template v-if="run.finished_at"><dt>结束时间</dt><dd>{{ dateTime(run.finished_at) }}</dd></template>
          <dt>输入快照</dt><dd class="snapshot">{{ run.input_snapshot_id }}</dd>
        </dl>
      </details>
    </article>
  </section>
</template>

<style scoped>
.ai-panel { padding: 20px; min-width: 0; border-top: 3px solid #297b68; }
header, .lookup-row, .run-heading, .flags { display: flex; align-items: center; gap: 8px; }
h2 { font-size: 17px; margin: 0; }
.ai-symbol { display: grid; place-items: center; height: 28px; width: 28px; border-radius: 7px; color: #206652; background: #e4f2eb; font-size: 20px; }
.generate, .copy { width: 100%; margin-top: 16px; }
.generate { background: #e7f3ee; color: #1c6553; border-color: #b6d7ca; font-weight: 600; }
.lookup { margin-top: 16px; }
label, h3, dt { font-size: 12px; font-weight: 600; color: #56675f; }
label { display: block; margin-bottom: 7px; }
.ai-output { border-top: 1px solid #dce5df; margin-top: 18px; padding-top: 15px; overflow-wrap: anywhere; }
.run-heading { justify-content: space-between; font-size: 13px; }
.run-heading span { color: #46725f; }
.flags { flex-wrap: wrap; margin-top: 10px; }
.flags span { font-size: 11px; color: #36634d; border-radius: 4px; padding: 3px 6px; background: #edf4ef; }
.flags .warning, .note { color: #88561a; background: #fff3dc; }
.note { margin: 12px 0 0; padding: 8px 10px; border-radius: 4px; font-size: 13px; }
h3 { margin: 15px 0 4px; }
.ai-output p { font-size: 13px; line-height: 1.7; white-space: pre-wrap; margin: 0; }
.suggestion { padding: 10px; background: #f1f7f3; border-left: 2px solid #87b5a2; }
details { margin-top: 16px; font-size: 12px; color: #56675f; }
summary { cursor: pointer; }
dl { margin: 10px 0 0; display: grid; grid-template-columns: auto 1fr; gap: 5px 12px; }
dd { margin: 0; }
.snapshot { font-family: monospace; }
</style>
