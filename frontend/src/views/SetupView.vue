<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { saveSettings } from '../actions'
import { errorMessage } from '../api'
import { store } from '../store'
import { pushToast } from '../toast'
import type { SettingsView } from '../types'

const form = reactive({
  baseUrl: 'http://10.16.49.144:8082',
  uid: '',
  password: '',
  ocrEnabled: true,
  highAccuracyModel: false,
  cacheTtlHours: 24,
})
const saving = ref(false)
const hasPassword = ref(false)

function fill(settings: SettingsView | null) {
  if (!settings) return
  form.baseUrl = settings.baseUrl
  form.uid = settings.uid
  form.ocrEnabled = settings.ocrEnabled
  form.highAccuracyModel = settings.highAccuracyModel
  form.cacheTtlHours = settings.cacheTtlHours || 24
  hasPassword.value = settings.hasPassword
}

watch(() => store.settings, fill, { immediate: true })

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
    await saveSettings({ ...form }, true)
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <main class="auth-page">
    <section class="auth-card">
      <header class="auth-card__header">
        <div class="brand-mark">C++</div>
        <div>
          <h1>CQUPT C++ 题库</h1>
          <p class="muted">首次使用需要配置内网账号与服务器地址</p>
        </div>
      </header>

      <form class="form" @submit.prevent="submit">
        <label class="field">
          <span class="field__label">服务器地址</span>
          <input v-model.trim="form.baseUrl" class="input" type="url" placeholder="http://10.16.49.144:8082" required />
          <span class="field__hint">平台使用 HTTP 明文传输，仅建议在校园内网使用。</span>
        </label>

        <label class="field">
          <span class="field__label">学号</span>
          <input v-model.trim="form.uid" class="input" type="text" autocomplete="username" placeholder="请输入学号" required />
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
          <span class="field__hint">密码使用 Windows DPAPI 加密，仅当前用户可解密。</span>
        </label>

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

        <button class="btn btn--primary btn--block" type="submit" :disabled="saving">
          {{ saving ? '正在保存并登录…' : '保存并登录' }}
        </button>
      </form>

      <p class="muted auth-card__footer">
        {{ store.settings?.ocrStatus || '自动识别状态检测中…' }}。OCR 不可用时会自动切换为手动验证码，不影响登录与刷题。
      </p>
    </section>
  </main>
</template>
