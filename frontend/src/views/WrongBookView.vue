<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { loadWrongBook, openCachedQuestion, syncWrongBook } from '../actions'
import { store } from '../store'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'
import StatusBadge from '../components/StatusBadge.vue'

onMounted(() => {
  void loadWrongBook()
})

const syncedAt = computed(() => {
  const value = store.wrongbook?.lastSyncedAt
  if (!value) return '尚未同步'
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getFullYear() < 2000) return '尚未同步'
  return date.toLocaleString()
})

const progressPercent = computed(() => {
  if (store.syncTotal <= 0) return 0
  return Math.min(100, Math.round((store.syncCurrent / store.syncTotal) * 100))
})

function formatTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getFullYear() < 2000) return '—'
  return date.toLocaleString()
}
</script>

<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1>错题本</h1>
        <p class="muted">按平台最终判定聚合未通过与待定题目</p>
      </div>
      <div class="page-header__actions">
        <button class="btn btn--ghost" type="button" :disabled="store.loading || store.syncRunning" @click="loadWrongBook">刷新列表</button>
        <button
          v-if="store.wrongbook?.partial"
          class="btn btn--primary"
          type="button"
          :disabled="store.syncRunning"
          @click="syncWrongBook(true)"
        >
          继续同步失败页
        </button>
        <button class="btn btn--primary" type="button" :disabled="store.syncRunning" @click="syncWrongBook(false)">
          {{ store.syncRunning ? '同步中…' : '全量同步' }}
        </button>
      </div>
    </header>

    <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>

    <div v-if="store.syncRunning || store.syncMessage" class="sync-panel">
      <div class="sync-panel__row">
        <span>{{ store.syncMessage || '正在同步…' }}</span>
        <span v-if="store.syncTotal > 0" class="muted">{{ store.syncCurrent }} / {{ store.syncTotal }}</span>
      </div>
      <div class="progress">
        <div class="progress__bar" :style="{ width: `${progressPercent}%` }"></div>
      </div>
    </div>

    <div class="card sync-meta">
      <span><strong>上次同步：</strong>{{ syncedAt }}</span>
      <span v-if="store.wrongbook?.partial" class="badge badge--warning">
        部分完成，失败页：{{ store.wrongbook.failedPages.join(', ') || '无' }}
      </span>
    </div>

    <div v-if="!store.wrongbook || store.wrongbook.items.length === 0" class="card">
      <EmptyState title="错题本为空" description="点击“全量同步”拉取全部提交历史并聚合错题。">
        <button class="btn btn--primary" type="button" :disabled="store.syncRunning" @click="syncWrongBook(false)">开始同步</button>
      </EmptyState>
    </div>

    <div v-else class="list">
      <button
        v-for="item in store.wrongbook.items"
        :key="item.qid"
        class="list-row list-row--wrong"
        type="button"
        @click="openCachedQuestion(item.qid)"
      >
        <span class="list-row__main">
          <span class="list-row__title">
            {{ item.progId }} <StatusBadge :verdict="item.verdict" :hint="item.hint" />
          </span>
          <span class="muted">qid {{ item.qid }} · 错误 {{ item.wrongCount }} 次 · 最近提交 {{ formatTime(item.lastSubmitAt) }}</span>
          <span v-if="item.excerpt" class="wrong-excerpt">{{ item.excerpt }}</span>
        </span>
        <span class="list-row__arrow" aria-hidden="true">→</span>
      </button>
    </div>

    <LoadingOverlay :visible="store.loading" message="正在加载错题本…" />
  </section>
</template>
