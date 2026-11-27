<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  CheckNow, DismissAlert, GetConfig, GetRecords, GetStatus,
  OpenDataDir, PickProjectDir, SaveConfig, Start, Stop, TestAPI,
} from '../wailsjs/go/main/App'
import { EventsOn } from '../wailsjs/runtime/runtime'

interface Verdict {
  status: string
  confidence: number
  headline: string
  issue: string
  hint: string
  interrupt: boolean
}

interface Record {
  at: string
  winTitle: string
  editFile: string
  skipped: boolean
  error: string
  verdict: Verdict
}

interface Status {
  running: boolean
  startAt: string
  lastRun: string
  nextRun: string
  checks: number
  alerts: number
  idleStreak: number
}

const cfg = ref<any>({
  goal: '', plan: '', projectDir: '', apiKey: '',
  model: 'deepseek-chat', intervalMin: 5, minConfidence: 0.75, maxDiffChars: 6000,
})

const status = ref<Status>({
  running: false, startAt: '', lastRun: '', nextRun: '',
  checks: 0, alerts: 0, idleStreak: 0,
})

const records = ref<Record[]>([])
const alertRec = ref<Record | null>(null)
const toast = ref('')
const now = ref(Date.now())
const showPlan = ref(false)
const testing = ref(false)
const busy = ref(false)

let timer: number | undefined
let offs: Array<() => void> = []

const countdown = computed(() => {
  if (!status.value.running || !status.value.nextRun) return '—'
  const left = new Date(status.value.nextRun).getTime() - now.value
  if (left <= 0) return '即将检查'
  const m = Math.floor(left / 60000)
  const s = Math.floor((left % 60000) / 1000)
  return m > 0 ? `${m} 分 ${s} 秒后` : `${s} 秒后`
})

const lastCheck = computed(() => {
  if (!status.value.lastRun) return '还没有检查过'
  return '上次检查 ' + fmtTime(status.value.lastRun)
})

const sessionMin = computed(() => {
  if (!status.value.running || !status.value.startAt) return 0
  return Math.max(1, Math.round((now.value - new Date(status.value.startAt).getTime()) / 60000))
})

function fmtTime(iso: string) {
  if (!iso) return ''
  const d = new Date(iso)
  if (isNaN(d.getTime())) return ''
  return d.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

function flash(msg: string) {
  toast.value = msg
  window.setTimeout(() => { if (toast.value === msg) toast.value = '' }, 2600)
}

async function loadAll() {
  try {
    const c = await GetConfig()
    if (c) cfg.value = { ...cfg.value, ...(c as any) }
    const st = await GetStatus()
    if (st) status.value = st as any
    const rs = await GetRecords(80)
    records.value = (rs as any) || []
  } catch (e: any) {
    flash('加载失败：' + (e?.message ?? e))
  }
}

async function persist() {
  try {
    await SaveConfig(cfg.value)
  } catch (e: any) {
    flash('保存失败：' + (e?.message ?? e))
  }
}

async function pickDir() {
  try {
    const dir = await PickProjectDir()
    if (dir) { cfg.value.projectDir = dir; await persist() }
  } catch (e: any) {
    flash('选择目录失败：' + (e?.message ?? e))
  }
}

async function onStart() {
  if (busy.value) return
  busy.value = true
  try {
    await persist()
    await Start()
    status.value = (await GetStatus()) as any
    flash('开始监督，每 ' + cfg.value.intervalMin + ' 分钟检查一次')
  } catch (e: any) {
    flash(String(e?.message ?? e))
  } finally {
    busy.value = false
  }
}

async function onStop() {
  busy.value = true
  try {
    await Stop()
    status.value = (await GetStatus()) as any
    alertRec.value = null
    await DismissAlert()
    flash('已暂停监督')
  } finally {
    busy.value = false
  }
}

async function onCheckNow() {
  try {
    await persist()
    await CheckNow()
    flash('已请求一次即时检查')
  } catch (e: any) {
    flash(String(e?.message ?? e))
  }
}

async function onTest() {
  testing.value = true
  try {
    const msg = await TestAPI(cfg.value.apiKey, cfg.value.model)
    flash(String(msg))
  } catch (e: any) {
    flash(String(e?.message ?? e))
  } finally {
    testing.value = false
  }
}

async function dismiss() {
  alertRec.value = null
  await DismissAlert()
}

function statusLabel(s: string) {
  switch (s) {
    case 'on_track': return '方向正常'
    case 'off_track': return '偏离目标'
    case 'stuck': return '可能卡住'
    case 'error': return '代码有错'
    default: return '正常'
  }
}

onMounted(async () => {
  await loadAll()
  timer = window.setInterval(() => { now.value = Date.now() }, 1000)

  offs.push(EventsOn('status', (st: any) => { status.value = st }))
  offs.push(EventsOn('record', (rec: any) => {
    records.value = [rec, ...records.value].slice(0, 80)
  }))
  offs.push(EventsOn('alert', (rec: any) => { alertRec.value = rec }))
})

onUnmounted(() => {
  if (timer) window.clearInterval(timer)
  offs.forEach(f => f())
})
</script>

<template>
  <div class="shell">
    <header class="bar">
      <div class="brand">
        <span class="dot" :class="{ live: status.running }"></span>
        <div>
          <h1>学习监督</h1>
          <p v-if="status.running">已监督 {{ sessionMin }} 分钟 · {{ lastCheck }}</p>
          <p v-else>未在监督</p>
        </div>
      </div>

      <div class="metrics">
        <div class="metric">
          <span class="k">检查</span>
          <span class="v">{{ status.checks }}</span>
        </div>
        <div class="metric">
          <span class="k">提醒</span>
          <span class="v" :class="{ warn: status.alerts > 0 }">{{ status.alerts }}</span>
        </div>
        <div class="metric wide">
          <span class="k">下次</span>
          <span class="v sm">{{ countdown }}</span>
        </div>
      </div>

      <div class="actions">
        <button v-if="!status.running" class="btn primary" :disabled="busy" @click="onStart">开始监督</button>
        <template v-else>
          <button class="btn ghost" @click="onCheckNow">立即检查</button>
          <button class="btn danger" :disabled="busy" @click="onStop">停止</button>
        </template>
      </div>
    </header>

    <main class="grid">
      <section class="panel">
        <div class="panel-head">
          <h2>监督设置</h2>
          <span class="hint">保存在本机，不上传</span>
        </div>

        <label class="field">
          <span class="label">学习目标 <i>必填</i></span>
          <textarea v-model="cfg.goal" rows="3"
            placeholder="例：三天内掌握 Vue3 组合式 API，能独立写出带副作用清理的 composable"></textarea>
        </label>

        <button class="link" @click="showPlan = !showPlan">
          {{ showPlan ? '收起' : '展开' }} 目标拆解（选填，越具体判断越准）
        </button>
        <textarea v-if="showPlan" v-model="cfg.plan" rows="4" class="mt8"
          placeholder="例：&#10;1. ref 与 reactive 的区别&#10;2. computed 与 watch 的使用边界&#10;3. 生命周期与 onUnmounted 清理"></textarea>

        <label class="field mt12">
          <span class="label">监督的项目目录</span>
          <div class="row">
            <input v-model="cfg.projectDir" placeholder="选一个代码目录，只读其中的 git 改动" />
            <button class="btn small" @click="pickDir">选择</button>
          </div>
        </label>

        <label class="field mt12">
          <span class="label">DeepSeek API Key <i>必填</i></span>
          <div class="row">
            <input v-model="cfg.apiKey" type="password" placeholder="sk-..." />
            <button class="btn small" :disabled="testing" @click="onTest">
              {{ testing ? '测试中' : '测试' }}
            </button>
          </div>
        </label>

        <div class="row mt12 gap">
          <label class="field flex1">
            <span class="label">检查间隔</span>
            <select v-model.number="cfg.intervalMin">
              <option :value="3">3 分钟</option>
              <option :value="5">5 分钟</option>
              <option :value="10">10 分钟</option>
              <option :value="15">15 分钟</option>
            </select>
          </label>
          <label class="field flex1">
            <span class="label">打断阈值</span>
            <select v-model.number="cfg.minConfidence">
              <option :value="0.6">宽松（更爱提醒）</option>
              <option :value="0.75">标准</option>
              <option :value="0.9">严格（几乎不打扰）</option>
            </select>
          </label>
        </div>

        <div class="foot">
          <button class="link" @click="OpenDataDir">打开日志目录</button>
        </div>
      </section>

      <section class="panel stream">
        <div class="panel-head">
          <h2>监督记录</h2>
          <span class="hint">今天 · {{ records.length }} 条</span>
        </div>

        <div v-if="records.length === 0" class="empty">
          <p>还没有记录。</p>
          <p class="muted">填好目标和 Key，点「开始监督」后，它会按间隔检查你在写什么。</p>
        </div>

        <ul v-else class="list">
          <li v-for="(r, i) in records" :key="i" class="item" :class="{ skipped: r.skipped, bad: r.verdict?.interrupt }">
            <div class="item-head">
              <span class="time">{{ fmtTime(r.at) }}</span>
              <span class="tag" :class="r.verdict?.status">{{ r.skipped ? '无变化' : statusLabel(r.verdict?.status) }}</span>
              <span v-if="r.editFile" class="file">{{ r.editFile }}</span>
            </div>
            <p v-if="r.error" class="err">{{ r.error }}</p>
            <template v-else-if="!r.skipped">
              <p class="headline">{{ r.verdict?.headline }}</p>
              <p v-if="r.verdict?.issue" class="issue">关键点：{{ r.verdict.issue }}</p>
              <p v-if="r.verdict?.hint" class="hintline">怎么改：{{ r.verdict.hint }}</p>
            </template>
            <p v-else class="muted small">代码与窗口都没有变化，已跳过本次模型调用</p>
          </li>
        </ul>
      </section>
    </main>

    <div v-if="alertRec" class="alert">
      <div class="alert-head">
        <span class="alert-dot"></span>
        <strong>停一下</strong>
        <span class="alert-tag">{{ statusLabel(alertRec.verdict?.status) }}</span>
      </div>
      <p class="alert-headline">{{ alertRec.verdict?.headline }}</p>
      <p v-if="alertRec.verdict?.issue" class="alert-issue">{{ alertRec.verdict.issue }}</p>
      <p v-if="alertRec.verdict?.hint" class="alert-hint">{{ alertRec.verdict.hint }}</p>
      <button class="btn small" @click="dismiss">知道了</button>
    </div>

    <div v-if="toast" class="toast">{{ toast }}</div>
  </div>
</template>
