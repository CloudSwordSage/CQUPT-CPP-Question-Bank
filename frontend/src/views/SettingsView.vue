<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { clearAllData, exportData, loadChapters, saveSettings } from '../actions'
import { api, errorMessage } from '../api'
import { store } from '../store'
import { pushToast } from '../toast'
import type { ConnectionResult, SettingsView } from '../types'

const form = reactive({
  baseUrl: '',
  uid: '',
  password: '',
  ocrEnabled: true,
  highAccuracyModel: false,
  cacheTtlHours: 24,
})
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

watch(() => store.settings, fill, { immediate: true })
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
        <span class="badge badge--neutral">v{{ store.settings?.appVersion || '0.1.0' }}</span>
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
