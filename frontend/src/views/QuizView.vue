<script setup lang="ts">
import { computed, onMounted, onUnmounted } from 'vue'
import {
  currentQuestion,
  goToQuestion,
  loadQuestions,
  refreshCurrentState,
  selectAnswer,
  submitCurrent,
} from '../actions'
import { setView, store } from '../store'
import { pushToast } from '../toast'
import CodeBlock from '../components/CodeBlock.vue'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'
import OptionList from '../components/OptionList.vue'
import SourceBadge from '../components/SourceBadge.vue'
import StatusBadge from '../components/StatusBadge.vue'

const question = computed(() => currentQuestion())
const feedback = computed(() => (question.value ? store.feedback[question.value.qid] : undefined))
const state = computed(() => (question.value ? store.questionStates[question.value.qid] : undefined))
const selected = computed(() => (question.value ? store.selected[question.value.qid] : undefined))
const total = computed(() => store.questions?.questions.length || 0)
const submitting = computed(() => store.submittingQID !== 0)
const options = computed(() => {
  if (!question.value) return []
  if (question.value.options.length > 0) return question.value.options
  return ['A', 'B', 'C', 'D'].map((key) => ({ key, text: `选项 ${key}（题干未结构化，请按原文作答）` }))
})

function onKeydown(event: KeyboardEvent) {
  const target = event.target as HTMLElement | null
  if (target && ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)) {
    return
  }
  const key = event.key.toUpperCase()
  if (['A', 'B', 'C', 'D'].includes(key) && question.value) {
    selectAnswer(question.value.qid, key)
    return
  }
  if (event.key === 'Enter') {
    void submitCurrent()
    return
  }
  if (event.key === 'ArrowRight') {
    void goToQuestion(store.questionIndex + 1)
    return
  }
  if (event.key === 'ArrowLeft') {
    void goToQuestion(store.questionIndex - 1)
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))

function reloadQuestions() {
  if (!store.questions) return
  void loadQuestions(store.questions.programId, true)
}

function goBack() {
  setView(store.currentChapter ? 'programs' : 'chapters')
}

function choose(key: string) {
  if (!question.value) return
  if (feedback.value) {
    pushToast('本题已提交，可再次提交以刷新判定', 'info')
  }
  selectAnswer(question.value.qid, key)
}
</script>

<template>
  <section class="page page--quiz">
    <header class="page-header">
      <div>
        <button class="btn btn--ghost btn--small" type="button" @click="goBack">← 返回</button>
        <h1>{{ store.questions?.progId || store.currentProgram?.progId || '答题' }}</h1>
        <p class="muted">
          第 {{ question ? question.no : 0 }} / {{ total }} 题
          <span v-if="store.questions"> · 程序 ID {{ store.questions.programId }}</span>
        </p>
      </div>
      <div class="page-header__actions">
        <SourceBadge :source="store.questionSource" />
        <button class="btn btn--ghost" type="button" :disabled="store.loading" @click="reloadQuestions">刷新题目</button>
      </div>
    </header>

    <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>

    <div v-if="!store.questions" class="card">
      <EmptyState title="题目尚未加载" description="请返回程序列表重新选择。" />
    </div>

    <template v-else>
      <CodeBlock :code="store.questions.code" :title="`程序代码 · ${store.questions.progId}`" />

      <div class="question-nav" role="tablist" aria-label="题目导航">
        <button
          v-for="(item, index) in store.questions.questions"
          :key="item.qid"
          type="button"
          class="question-nav__item"
          :class="{ 'question-nav__item--active': index === store.questionIndex }"
          role="tab"
          :aria-selected="index === store.questionIndex"
          @click="goToQuestion(index)"
        >
          {{ item.no }}
        </button>
      </div>

      <article v-if="question" class="card question-card">
        <header class="question-card__header">
          <span class="question-card__no">第 {{ question.no }} 题</span>
          <span class="muted">qid {{ question.qid }}</span>
        </header>
        <p class="question-stem">{{ question.stem }}</p>

        <OptionList :options="options" :selected="selected" :disabled="submitting" @select="choose" />

        <div class="question-actions">
          <button class="btn btn--primary" type="button" :disabled="!selected || submitting" @click="submitCurrent">
            {{ submitting ? '提交中…' : '提交答案' }}
          </button>
          <button class="btn btn--ghost" type="button" :disabled="store.loading" @click="refreshCurrentState">刷新最终判定</button>
          <span class="muted">快捷键：A-D 选择，Enter 提交，← → 切换题目</span>
        </div>
      </article>

      <div class="result-grid">
        <section class="card result-card">
          <h2>本次结果</h2>
          <template v-if="feedback">
            <span class="badge" :class="feedback.right ? 'badge--success' : 'badge--danger'">
              {{ feedback.right ? '本次答对' : '本次答错' }}
            </span>
            <p><strong>正确答案：</strong>{{ feedback.correctAnswer }}</p>
            <p><strong>解析：</strong>{{ feedback.summary || '平台未返回解析' }}</p>
            <p class="muted">本次结果只代表这一次提交，不等于最终判定。</p>
          </template>
          <p v-else class="muted">尚未提交本题。提交后显示本次对错、正确答案与解析。</p>
        </section>

        <section class="card result-card">
          <h2>最终判定</h2>
          <template v-if="state">
            <StatusBadge :verdict="state.verdict" :hint="state.hint" />
            <p class="result-card__hint">{{ state.hint }}</p>
            <p class="muted">数据来源：{{ state.sourceTime }} · 共 {{ state.submissionCount }} 次提交</p>
            <p class="muted" v-if="state.lastTwo.length > 0">
              最近记录：{{ state.lastTwo.map((item) => (item ? '对' : '错')).join(' → ') }}
            </p>
          </template>
          <p v-else class="muted">正在获取最终判定，或记录尚未同步。</p>
        </section>
      </div>
    </template>

    <LoadingOverlay :visible="store.loading" message="正在加载题目…" />
  </section>
</template>
