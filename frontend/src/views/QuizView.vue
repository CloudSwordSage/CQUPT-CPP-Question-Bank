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
const hasPrevious = computed(() => store.questionIndex > 0)
const hasNext = computed(() => store.questionIndex < total.value - 1)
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
    <header class="quiz-header">
      <div class="quiz-header__left">
        <button class="btn btn--ghost btn--small" type="button" @click="goBack">← 返回</button>
        <div class="quiz-header__title">
          <h1>{{ store.questions?.progId || store.currentProgram?.progId || '答题' }}</h1>
          <p class="muted">
            第 {{ question ? question.no : 0 }} / {{ total }} 题
            <span v-if="store.questions"> · 程序 ID {{ store.questions.programId }}</span>
          </p>
        </div>
      </div>
      <div class="quiz-header__right">
        <SourceBadge :source="store.questionSource" />
        <button class="btn btn--ghost btn--small" type="button" :disabled="store.loading" @click="reloadQuestions">刷新题目</button>
      </div>
    </header>

    <section class="verdict-bar" :class="state ? `verdict-bar--${state.verdict}` : 'verdict-bar--pending'">
      <div class="verdict-bar__main">
        <StatusBadge v-if="state" :verdict="state.verdict" :hint="state.hint" />
        <span v-else class="badge badge--neutral">待定</span>
        <strong v-if="state && state.hint !== '已通过'" class="verdict-bar__hint">{{ state.hint }}</strong>
        <span v-if="state" class="muted">
          来源 {{ state.sourceTime }} · 共 {{ state.submissionCount }} 次提交
        </span>
      </div>
      <div class="verdict-bar__actions">
        <span v-if="state && state.lastTwo.length > 0" class="muted">
          最近 {{ state.lastTwo.map((item) => (item ? '对' : '错')).join(' → ') }}
        </span>
        <button class="btn btn--ghost btn--small" type="button" :disabled="store.loading" @click="refreshCurrentState">刷新判定</button>
      </div>
    </section>

    <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>

    <div v-if="!store.questions" class="card">
      <EmptyState title="题目尚未加载" description="请返回程序列表重新选择。" />
    </div>

    <div v-else class="quiz-body">
      <section class="quiz-pane quiz-pane--code" aria-label="程序代码">
        <CodeBlock :code="store.questions.code" :title="`程序代码 · ${store.questions.progId}`" />
      </section>

      <section class="quiz-pane quiz-pane--question" aria-label="题目与作答">
        <div class="question-toolbar">
          <div class="question-toolbar__nav">
            <button class="btn btn--ghost btn--small" type="button" :disabled="!hasPrevious" @click="goToQuestion(store.questionIndex - 1)">
              ‹ 上一题
            </button>
            <span class="question-toolbar__counter">第 {{ question?.no }} / {{ total }} 题</span>
            <button class="btn btn--ghost btn--small" type="button" :disabled="!hasNext" @click="goToQuestion(store.questionIndex + 1)">
              下一题 ›
            </button>
          </div>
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
        </div>

        <article v-if="question" class="question-card">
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
            <span class="muted">快捷键：A-D 选择 · Enter 提交 · ← → 切换题目</span>
          </div>
        </article>

        <section class="result-card result-card--inline">
          <header class="result-card__header">
            <h2>本次结果</h2>
            <span v-if="feedback" class="badge" :class="feedback.right ? 'badge--success' : 'badge--danger'">
              {{ feedback.right ? '本次答对' : '本次答错' }}
            </span>
          </header>
          <template v-if="feedback">
            <p><strong>正确答案：</strong>{{ feedback.correctAnswer }}</p>
            <p><strong>解析：</strong>{{ feedback.summary || '平台未返回解析' }}</p>
            <p class="muted">本次结果只代表这一次提交，不等于最终判定。</p>
          </template>
          <p v-else class="muted">尚未提交本题。提交后显示本次对错、正确答案与解析。</p>
        </section>
      </section>
    </div>

    <LoadingOverlay :visible="store.loading" message="正在加载题目…" />
  </section>
</template>
