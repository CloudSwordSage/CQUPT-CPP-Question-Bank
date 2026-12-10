<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { clearAllData, exportData, loadChapters, saveSettings } from '../actions'
import { api, errorMessage } from '../api'
import { store } from '../store'
import { pushToast } from '../toast'
import type { ConnectionResult, LLMConnectionResult, SettingsView } from '../types'

const form = reactive({
  baseUrl: '',
  uid: '',
  password: '',
  ocrEnabled: true,
  highAccuracyModel: false,
  cacheTtlHours: 24,
})
const llmForm = reactive({
  baseUrl: '',
  model: '',
  apiKey: '',
  temperature: 0.2,
  timeoutSeconds: 30,
})
const llmLoaded = ref(false)
const llmSaving = ref(false)
const llmTesting = ref(false)
const llmClearKey = ref(false)
const llmTestResult = ref<LLMConnectionResult | null>(null)
const hasPassword = ref(false)
const saving = ref(false)
const testResult = ref<ConnectionResult | null>(null)
const exporting = ref(false)
const exportScope = ref<'chapter' | 'wrongbook' | 'all'>('chapter')
const exportFormat = ref<'markdown' | 'json'>('markdown')
const exportChapter = ref(0)

function fill(settings: SettingsView | null) {
  if (!settings) return
  form.baseUrl = settings.baseUrl
  form.uid = settings.uid
  form.ocrEnabled = settings.ocrEnabled
  form.highAccuracyModel = settings.highAccuracyModel
  form.cacheTtlHours = settings.cacheTtlHours || 24
  hasPassword.value = settings.hasPassword
  if (exportChapter.value === 0) {
    exportChapter.value = store.currentChapter?.id || store.chapters[0]?.id || 0
  }
}

function fillLLM(settings: SettingsView | null) {
  if (!settings) return
  llmForm.baseUrl = settings.llmBaseUrl
  llmForm.model = settings.llmModel
  llmForm.apiKey = ''
  llmForm.temperature = Number.isFinite(settings.llmTemperature) ? settings.llmTemperature : 0.2
  llmForm.timeoutSeconds = settings.llmTimeoutSeconds > 0 ? settings.llmTimeoutSeconds : 30
  llmClearKey.value = false
  llmLoaded.value = true
}

watch(
  () => store.settings,
  (settings) => {
    fill(settings)
    if (!llmLoaded.value) {
      fillLLM(settings)
    }
  },
  { immediate: true },
)
watch(
  () => store.chapters.length,
  () => {
    if (exportChapter.value === 0 && store.chapters.length > 0) {
      exportChapter.value = store.currentChapter?.id || store.chapters[0].id
    }
  },
)

onMounted(() => {
  if (store.chapters.length === 0) {
    void loadChapters()
  }
})

async function submit() {
  if (!form.uid.trim()) {
    pushToast('请填写学号', 'error')
    return
  }
  if (!hasPassword.value && !form.password) {
    pushToast('请填写密码', 'error')
    return
  }
  saving.value = true
  try {
    await saveSettings({ ...form }, false)
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  } finally {
    saving.value = false
  }
}

async function testConnection() {
  testResult.value = null
  try {
    testResult.value = await api.testConnection()
  } catch (error) {
    testResult.value = { ok: false, message: errorMessage(error), latencyMs: 0 }
  }
}

async function saveLLM() {
  const baseUrl = llmForm.baseUrl.trim()
  const model = llmForm.model.trim()
  if ((baseUrl === '') !== (model === '')) {
    pushToast('LLM API 地址与模型必须同时填写或同时留空', 'error')
    return
  }
  llmSaving.value = true
  try {
    store.settings = await api.saveLLMSettings({
      baseUrl,
      model,
      apiKey: llmClearKey.value ? '' : llmForm.apiKey.trim(),
      temperature: Number(llmForm.temperature),
      timeoutSeconds: Number(llmForm.timeoutSeconds),
      clearKey: llmClearKey.value,
    })
    llmLoaded.value = true
    fillLLM(store.settings)
    pushToast('LLM 配置已保存', 'success')
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  } finally {
    llmSaving.value = false
  }
}

async function testLLMConnection() {
  llmTesting.value = true
  llmTestResult.value = null
  try {
    llmTestResult.value = await api.testLLMConnection({
      baseUrl: llmForm.baseUrl.trim(),
      model: llmForm.model.trim(),
      apiKey: llmClearKey.value ? '' : llmForm.apiKey.trim(),
      temperature: Number(llmForm.temperature),
      timeoutSeconds: Number(llmForm.timeoutSeconds),
      clearKey: llmClearKey.value,
    })
  } catch (error) {
    llmTestResult.value = { ok: false, message: errorMessage(error), latencyMs: 0, model: llmForm.model }
  } finally {
    llmTesting.value = false
  }
}

async function openDataDir() {
  try {
    await api.openDataDir()
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  }
}

async function openLogDir() {
  try {
    await api.openLogDir()
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  }
}

async function clearCache() {
  if (!window.confirm('确定清除缓存？题目与答案缓存会被删除，设置与导出文件保留。')) return
  try {
    await api.clearCache()
    pushToast('缓存已清除', 'success')
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  }
}

async function clearEverything() {
  if (!window.confirm('确定清除全部本地数据？')) return
  if (!window.confirm('再次确认：配置、缓存、提交索引、错题本与日志都会被清除，且不可恢复。')) return
  try {
    await clearAllData()
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  }
}

async function runExport() {
  const chapterID = exportScope.value === 'chapter' ? exportChapter.value || store.currentChapter?.id || 0 : 0
  if (exportScope.value === 'chapter' && chapterID <= 0) {
    pushToast('请选择要导出的章节', 'error')
    return
  }
  exporting.value = true
  try {
    await exportData(exportScope.value, exportFormat.value, chapterID)
  } finally {
    exporting.value = false
  }
}
</script>

<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1>设置</h1>
        <p class="muted">账号、缓存、本地数据与导出</p>
      </div>
      <div class="page-header__actions">
        <span class="badge badge--neutral">v{{ store.settings?.appVersion || '1.1.0' }}</span>
      </div>
    </header>

    <section class="card">
      <h2>账号与服务器</h2>
      <form class="form" @submit.prevent="submit">
        <label class="field">
          <span class="field__label">服务器地址</span>
          <input v-model.trim="form.baseUrl" class="input" type="url" placeholder="http://10.16.49.144:8082" required />
          <span class="field__hint">修改服务器地址会清空会话、题库缓存、答案与错题本。</span>
        </label>
        <div class="field-row">
          <label class="field">
            <span class="field__label">学号</span>
            <input v-model.trim="form.uid" class="input" type="text" autocomplete="username" />
          </label>
          <label class="field">
            <span class="field__label">密码</span>
            <input
              v-model="form.password"
              class="input"
              type="password"
              autocomplete="current-password"
              :placeholder="hasPassword ? '已保存，留空表示不修改' : '请输入密码'"
            />
          </label>
        </div>
        <div class="field-row">
          <label class="field field--inline">
            <span class="field__label">自动识别验证码</span>
            <input v-model="form.ocrEnabled" type="checkbox" class="checkbox" />
          </label>
          <label class="field field--inline">
            <span class="field__label">高精度模型</span>
            <input v-model="form.highAccuracyModel" type="checkbox" class="checkbox" />
          </label>
          <label class="field field--inline">
            <span class="field__label">缓存有效期（小时）</span>
            <input v-model.number="form.cacheTtlHours" class="input input--tiny" type="number" min="1" max="720" />
          </label>
        </div>
        <div class="button-row">
          <button class="btn btn--primary" type="submit" :disabled="saving">{{ saving ? '保存中…' : '保存设置' }}</button>
          <button class="btn btn--ghost" type="button" :disabled="saving" @click="testConnection">测试连接</button>
        </div>
      </form>

      <p v-if="testResult" class="notice" :class="{ 'notice--error': !testResult.ok, 'notice--success': testResult.ok }">
        {{ testResult.ok ? '✓' : '✗' }} {{ testResult.message }}
        <span class="muted">（{{ testResult.latencyMs }} ms）</span>
      </p>
      <p class="muted">自动识别状态：{{ store.settings?.ocrStatus || '未知' }}</p>
    </section>

    <section class="card">
      <div class="card__header">
        <div>
          <h2>LLM 答题</h2>
          <p class="muted">供自动刷题生成答案；题干与选项会发送到该服务。</p>
        </div>
        <span class="badge" :class="store.settings?.llmConfigured ? 'badge--success' : 'badge--neutral'">
          {{ store.settings?.llmConfigured ? '已配置' : '未配置' }}
        </span>
      </div>
      <form class="form" @submit.prevent="saveLLM">
        <div class="field-row">
          <label class="field field--grow">
            <span class="field__label">API 地址</span>
            <input v-model.trim="llmForm.baseUrl" class="input" type="url" placeholder="https://api.deepseek.com/v1" />
            <span class="field__hint">兼容 OpenAI Chat Completions 接口。</span>
          </label>
          <label class="field">
            <span class="field__label">模型</span>
            <input v-model.trim="llmForm.model" class="input" type="text" placeholder="deepseek-chat" />
          </label>
        </div>
        <div class="field-row">
          <label class="field field--grow">
            <span class="field__label">API Key</span>
            <input
              v-model="llmForm.apiKey"
              class="input"
              type="password"
              autocomplete="off"
              :disabled="llmClearKey"
              :placeholder="store.settings?.hasLlmKey ? '已保存，留空表示不修改' : '可选，留空表示无密钥'"
            />
            <span class="field__hint">仅以 DPAPI 密文保存在本机；本地模型可留空。</span>
          </label>
          <label class="field field--tiny">
            <span class="field__label">温度</span>
            <input v-model.number="llmForm.temperature" class="input" type="number" min="0" max="2" step="0.1" />
          </label>
          <label class="field field--tiny">
            <span class="field__label">超时（秒）</span>
            <input v-model.number="llmForm.timeoutSeconds" class="input" type="number" min="5" max="120" />
          </label>
        </div>
        <label v-if="store.settings?.hasLlmKey" class="field field--inline">
          <input v-model="llmClearKey" type="checkbox" class="checkbox" />
          <span class="field__label">清除已保存的 API Key</span>
          <span class="field__hint">更换 API 地址或服务商时勾选，避免旧密钥被发送到新地址。</span>
        </label>
        <div class="button-row">
          <button class="btn btn--primary" type="submit" :disabled="llmSaving">
            {{ llmSaving ? '保存中…' : '保存 LLM 配置' }}
          </button>
          <button class="btn btn--ghost" type="button" :disabled="llmTesting" @click="testLLMConnection">
            {{ llmTesting ? '测试中…' : '测试连接' }}
          </button>
        </div>
        <p v-if="llmTestResult" class="notice" :class="llmTestResult.ok ? 'notice--success' : 'notice--error'">
          {{ llmTestResult.ok ? `✓ 连接成功（${llmTestResult.model}，${llmTestResult.latencyMs} ms）` : `✗ ${llmTestResult.message}` }}
        </p>
        <p class="muted">未配置时，自动刷题中的「LLM 答题」不可选。</p>
      </form>
    </section>

    <section class="card">
      <h2>本地数据</h2>
      <p><strong>数据目录：</strong><code>{{ store.settings?.dataDir }}</code></p>
      <p><strong>日志目录：</strong><code>{{ store.settings?.logDir }}</code></p>
      <div class="button-row">
        <button class="btn btn--ghost" type="button" @click="openDataDir">打开数据目录</button>
        <button class="btn btn--ghost" type="button" @click="openLogDir">打开日志目录</button>
        <button class="btn btn--ghost" type="button" @click="clearCache">清除缓存</button>
        <button class="btn btn--danger" type="button" @click="clearEverything">清除全部数据</button>
      </div>
      <p class="muted">日志中不会记录密码、Cookie 与完整学号。</p>
    </section>

    <section class="card">
      <h2>导出</h2>
      <div class="field-row">
        <label class="field">
          <span class="field__label">范围</span>
          <select v-model="exportScope" class="select">
            <option value="chapter">当前章节</option>
            <option value="wrongbook">错题本</option>
            <option value="all">全部已缓存</option>
          </select>
        </label>
        <label v-if="exportScope === 'chapter'" class="field">
          <span class="field__label">章节</span>
          <select v-model.number="exportChapter" class="select">
            <option v-for="chapter in store.chapters" :key="chapter.id" :value="chapter.id">{{ chapter.name }}</option>
          </select>
        </label>
        <label class="field">
          <span class="field__label">格式</span>
          <select v-model="exportFormat" class="select">
            <option value="markdown">Markdown</option>
            <option value="json">JSON</option>
          </select>
        </label>
      </div>
      <div class="button-row">
        <button class="btn btn--primary" type="button" :disabled="exporting" @click="runExport">
          {{ exporting ? '导出中…' : '选择路径并导出' }}
        </button>
      </div>
      <p class="muted">未捕获的正确答案会标注“未获取”（JSON 中为 null），不会自动提交答案。</p>
    </section>
  </section>
</template>
