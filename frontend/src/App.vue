<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { cancelAutoChapterSelection, initialize, logout } from './actions'
import { auto } from './auto'
import { registerEvents } from './events'
import { setView, store, toggleSidebar } from './store'
import ToastHost from './components/ToastHost.vue'
import AutoPracticeView from './views/AutoPracticeView.vue'
import ChaptersView from './views/ChaptersView.vue'
import HistoryView from './views/HistoryView.vue'
import LoginView from './views/LoginView.vue'
import ProgramsView from './views/ProgramsView.vue'
import QuizView from './views/QuizView.vue'
import SettingsView from './views/SettingsView.vue'
import SetupView from './views/SetupView.vue'
import StatsView from './views/StatsView.vue'
import WrongBookView from './views/WrongBookView.vue'

const navItems = [
  { view: 'chapters' as const, label: '章节', icon: '▤', badge: '' },
  { view: 'history' as const, label: '历史', icon: '☷', badge: '' },
  { view: 'stats' as const, label: '统计', icon: '▥', badge: '' },
  { view: 'wrongbook' as const, label: '错题本', icon: '✕', badge: '' },
  { view: 'auto' as const, label: '自动刷题', icon: '⟳', badge: '新' },
  { view: 'settings' as const, label: '设置', icon: '⚙', badge: '' },
]

const AUTO_SEEN_KEY = 'cqupt-qb:auto-seen'
const autoSeen = ref(readAutoSeen())

function readAutoSeen(): boolean {
  try {
    return window.localStorage.getItem(AUTO_SEEN_KEY) === '1'
  } catch {
    return false
  }
}

function markAutoSeen() {
  if (autoSeen.value) return
  autoSeen.value = true
  try {
    window.localStorage.setItem(AUTO_SEEN_KEY, '1')
  } catch {
    // 本地存储不可用时仅影响下次启动的“新”标记
  }
}

function showNewBadge(item: (typeof navItems)[number]): boolean {
  return item.view === 'auto' ? !autoSeen.value : Boolean(item.badge)
}

onMounted(async () => {
  registerEvents()
  await initialize()
})

function navigate(view: (typeof navItems)[number]['view']) {
  cancelAutoChapterSelection()
  if (view === 'auto') {
    markAutoSeen()
  }
  setView(view)
}
</script>

<template>
  <div v-if="!store.ready" class="boot-screen">
    <div class="spinner"></div>
    <span>正在启动…</span>
  </div>

  <SetupView v-else-if="store.view === 'setup'" />
  <LoginView v-else-if="store.view === 'login'" />

  <div v-else class="shell">
    <aside class="sidebar" :class="{ 'sidebar--collapsed': store.sidebarCollapsed }">
      <div class="sidebar__brand">
        <span class="brand-mark brand-mark--small">C++</span>
        <div class="sidebar__brand-text">
          <strong>CQUPT 题库</strong>
          <span class="muted">v{{ store.settings?.appVersion || '1.1.0' }}</span>
        </div>
        <button class="sidebar__collapse" type="button" title="收起菜单" aria-label="收起菜单" @click="toggleSidebar">‹</button>
      </div>

      <div v-if="store.auth.user" class="sidebar__user">
        <strong>{{ store.auth.user.uname }}</strong>
        <span>{{ store.auth.user.uid }}</span>
        <span class="muted">{{ store.auth.user.organ }}</span>
      </div>

      <nav class="sidebar__nav" aria-label="主导航">
        <button
          v-for="item in navItems"
          :key="item.view"
          type="button"
          class="nav-item"
          :class="{ 'nav-item--active': store.view === item.view }"
          @click="navigate(item.view)"
        >
          <span class="nav-item__icon" aria-hidden="true">{{ item.icon }}</span>
          <span>{{ item.label }}</span>
          <span
            v-if="item.view === 'auto' && (auto.phase === 'running' || auto.phase === 'paused')"
            class="nav-item__badge nav-item__badge--live"
          >
            {{ auto.phase === 'paused' ? '已暂停' : '运行中' }}
          </span>
          <span v-else-if="showNewBadge(item)" class="nav-item__badge">{{ item.badge }}</span>
        </button>
      </nav>

      <div class="sidebar__footer">
        <span class="muted">{{ store.auth.ocrAvailable ? 'OCR 可用' : 'OCR 手动模式' }}</span>
        <button class="btn btn--ghost btn--small" type="button" @click="logout">退出登录</button>
      </div>
    </aside>

    <button
      v-if="store.sidebarCollapsed"
      class="sidebar__expand"
      type="button"
      title="展开菜单"
      aria-label="展开菜单"
      @click="toggleSidebar"
    >
      ☰
    </button>

    <main
      class="content"
      :class="{ 'content--quiz': store.view === 'quiz', 'content--sidebar-collapsed': store.sidebarCollapsed }"
    >
      <ChaptersView v-if="store.view === 'chapters'" />
      <ProgramsView v-else-if="store.view === 'programs'" />
      <QuizView v-else-if="store.view === 'quiz'" />
      <HistoryView v-else-if="store.view === 'history'" />
      <StatsView v-else-if="store.view === 'stats'" />
      <WrongBookView v-else-if="store.view === 'wrongbook'" />
      <AutoPracticeView v-else-if="store.view === 'auto'" />
      <SettingsView v-else-if="store.view === 'settings'" />
    </main>
  </div>

  <ToastHost />
</template>
