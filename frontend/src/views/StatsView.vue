<script setup lang="ts">
import { onMounted } from 'vue'
import { loadChapters, loadStats, openCachedQuestion } from '../actions'
import { store } from '../store'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'

onMounted(async () => {
  if (store.chapters.length === 0) {
    await loadChapters()
  }
  if (!store.statsPage && store.statsChapterID > 0) {
    await loadStats(store.statsChapterID)
  }
})

function onChapterChange(event: Event) {
  const value = Number((event.target as HTMLSelectElement).value)
  void loadStats(value)
}

function percent(value: number): string {
  return `${(value * 100).toFixed(1)}%`
}

function completionPercent(done: number, total: number): number {
  if (total <= 0) return 0
  return Math.min(100, Math.round((done / total) * 1000) / 10)
}
</script>

<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1>章节统计</h1>
        <p class="muted">统计指标来自平台每日更新，非实时</p>
      </div>
      <div class="page-header__actions">
        <select class="select" :value="store.statsChapterID" @change="onChapterChange">
          <option v-for="chapter in store.chapters" :key="chapter.id" :value="chapter.id">{{ chapter.name }}</option>
        </select>
        <button class="btn btn--ghost" type="button" :disabled="store.loading" @click="loadStats(store.statsChapterID)">刷新</button>
      </div>
    </header>

    <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>

    <div v-if="store.statsPage" class="stats-banner">
      <strong>平台统计更新时间：{{ store.statsPage.updateTime || '未知' }}</strong>
      <span>平台统计数据每日更新，非实时；刚提交的答案可能尚未计入。</span>
    </div>

    <div v-if="store.statsPage" class="card table-card">
      <table class="table">
        <thead>
          <tr>
            <th>章节</th>
            <th>总题数</th>
            <th>已做</th>
            <th>完成率</th>
            <th>正确率</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in store.statsPage.rows" :key="row.CCHAPTERNAME + row.CQUESTIONSUM">
            <td>{{ row.CCHAPTERNAME }}</td>
            <td>{{ row.CQUESTIONSUM }}</td>
            <td>{{ row.THE_NUMBER_OF }}</td>
            <td class="table__progress">
              <span class="progress progress--small">
                <span class="progress__bar" :style="{ width: `${completionPercent(row.THE_NUMBER_OF, row.CQUESTIONSUM)}%` }"></span>
              </span>
              <span class="muted">{{ completionPercent(row.THE_NUMBER_OF, row.CQUESTIONSUM) }}%</span>
            </td>
            <td>{{ percent(row.THE_CORRECTED_RATE) }}</td>
          </tr>
          <tr v-if="store.statsPage.rows.length === 0">
            <td colspan="5" class="muted">暂无统计数据。</td>
          </tr>
        </tbody>
      </table>
    </div>

    <section v-if="store.statsPage" class="card">
      <header class="card__header">
        <div>
          <h2>未做清单</h2>
          <p class="muted">
            已加载 {{ store.statsPage.unpracticed.length }} / {{ store.statsPage.chapTotal }} 题
            <span v-if="store.statsPage.warning"> · {{ store.statsPage.warning }}</span>
          </p>
        </div>
        <button class="btn btn--ghost" type="button" :disabled="store.loading" @click="loadStats(store.statsChapterID)">重新加载</button>
      </header>

      <div v-if="store.statsPage.unpracticed.length === 0" class="empty-inline">
        当前章节没有未做题目。
      </div>
      <ul v-else class="unpracticed-list">
        <li v-for="item in store.statsPage.unpracticed" :key="item.qid" class="unpracticed-item">
          <div class="unpracticed-item__main">
            <span class="badge badge--neutral">{{ item.progId }}</span>
            <span class="muted">qid {{ item.qid }}</span>
            <p>{{ item.excerpt }}</p>
          </div>
          <button class="btn btn--ghost btn--small" type="button" @click="openCachedQuestion(item.qid)">去练习</button>
        </li>
      </ul>
    </section>

    <div v-if="!store.statsPage && !store.loading" class="card">
      <EmptyState title="暂无统计" description="请选择章节后加载统计。">
        <button class="btn btn--primary" type="button" @click="loadStats(store.statsChapterID)">加载</button>
      </EmptyState>
    </div>

    <LoadingOverlay :visible="store.loading" message="正在加载统计…" />
  </section>
</template>
