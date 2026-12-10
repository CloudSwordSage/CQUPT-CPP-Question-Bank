<script setup lang="ts">
import { onMounted } from 'vue'
import { loadHistory, openCachedQuestion } from '../actions'
import { store } from '../store'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'
import Pagination from '../components/Pagination.vue'

onMounted(() => {
  if (!store.logPage) {
    void loadHistory(1)
  }
})

function formatTime(value: string | null): string {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getFullYear() < 2000) return '—'
  return date.toLocaleString()
}
</script>

<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1>提交历史</h1>
        <p class="muted">按页查看平台提交记录，点击“查看”可跳转到已缓存的题目</p>
      </div>
      <div class="page-header__actions">
        <button class="btn btn--ghost" type="button" :disabled="store.loading" @click="loadHistory(store.logPage?.pn || 1)">刷新</button>
      </div>
    </header>

    <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>

    <div v-if="!store.logPage && !store.loading" class="card">
      <EmptyState title="暂无历史数据" description="登录后可查看提交记录。">
        <button class="btn btn--primary" type="button" @click="loadHistory(1)">重试</button>
      </EmptyState>
    </div>

    <template v-if="store.logPage">
      <div class="card table-card">
        <table class="table">
          <thead>
            <tr>
              <th>时间</th>
              <th>程序</th>
              <th>qid</th>
              <th>我的答案</th>
              <th>结果</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, index) in store.logPage.rows" :key="`${row.qid}-${row.time}-${index}`">
              <td>{{ formatTime(row.time) }}</td>
              <td>{{ row.progId }}</td>
              <td>{{ row.qid }}</td>
              <td>{{ row.myAnswer }}</td>
              <td>
                <span class="badge" :class="row.correct ? 'badge--success' : 'badge--danger'">
                  {{ row.correct ? '正确' : '错误' }}
                </span>
              </td>
              <td class="table__actions">
                <button class="btn btn--ghost btn--small" type="button" @click="openCachedQuestion(row.qid)">查看</button>
              </td>
            </tr>
            <tr v-if="store.logPage.rows.length === 0">
              <td colspan="6" class="muted">本页没有记录。</td>
            </tr>
          </tbody>
        </table>
        <p class="muted table-card__meta">
          共 {{ store.logPage.total }} 条提交 · 平台更新时间 {{ store.logPage.range?.updateTime || '未知' }}
        </p>
      </div>

      <Pagination :page="store.logPage.pn" :total-page="store.logPage.totalPage" @change="loadHistory" />
    </template>

    <LoadingOverlay :visible="store.loading" message="正在加载历史…" />
  </section>
</template>
