<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { loginWithCaptcha, performLogin, refreshCaptcha } from '../actions'
import { store, setView } from '../store'
import { pushToast } from '../toast'

const captcha = ref('')

function maybeLoadCaptcha() {
  if (store.auth.state === 'need_captcha' && !store.challenge) {
    void refreshCaptcha()
  }
}

onMounted(maybeLoadCaptcha)
watch(() => store.auth.state, maybeLoadCaptcha)

async function submitCaptcha() {
  if (!captcha.value.trim()) {
    pushToast('请输入验证码', 'error')
    return
  }
  await loginWithCaptcha(captcha.value.trim())
  captcha.value = ''
}
</script>

<template>
  <main class="auth-page">
    <section class="auth-card">
      <header class="auth-card__header">
        <div class="brand-mark">C++</div>
        <div>
          <h1>登录题库</h1>
          <p class="muted">{{ store.settings?.baseUrl }}</p>
        </div>
      </header>

      <div v-if="store.loading" class="progress-panel">
        <div class="spinner"></div>
        <span>{{ store.progress || '正在登录…' }}</span>
      </div>

      <p v-if="store.auth.message && !store.loading" class="notice" :class="{ 'notice--error': store.auth.state === 'auth_failed' }">
        {{ store.auth.message }}
      </p>
      <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>

      <div v-if="store.auth.state === 'need_captcha' && store.challenge" class="captcha-panel">
        <img class="captcha-image" :src="store.challenge.imageBase64" alt="验证码图片" />
        <div class="captcha-input">
          <input
            v-model="captcha"
            class="input"
            type="text"
            maxlength="8"
            placeholder="请输入图中验证码"
            aria-label="验证码"
            @keyup.enter="submitCaptcha"
          />
          <button class="btn btn--ghost" type="button" @click="refreshCaptcha">刷新</button>
          <button class="btn btn--primary" type="button" :disabled="store.loading" @click="submitCaptcha">登录</button>
        </div>
      </div>

      <div class="auth-actions">
        <button class="btn btn--primary" type="button" :disabled="store.loading" @click="performLogin">
          {{ store.auth.state === 'need_captcha' ? '重新自动登录' : '自动登录' }}
        </button>
        <button class="btn btn--ghost" type="button" @click="setView('setup')">打开设置</button>
      </div>

      <p class="muted auth-card__footer">
        {{ store.auth.ocrStatus || '自动识别状态未知' }}
      </p>
    </section>
  </main>
</template>
