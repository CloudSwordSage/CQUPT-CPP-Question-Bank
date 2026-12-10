<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  auto,
  autoConfig,
  pauseAuto,
  refreshDailyState,
  resumeAuto,
  startAutoPractice,
  stopAuto,
} from '../auto'
import type { AutoPhase, AutoStrategy } from '../auto'
import { beginAutoChapterSelection, cancelAutoChapterSelection } from '../actions'
import { api, errorMessage } from '../api'
import { setView, store } from '../store'
import { pushToast } from '../toast'
import EmptyState from '../components/EmptyState.vue'

const phaseLabels: Record<AutoPhase, string> = {
  idle: '待机',
  running: '运行中',
  paused: '已暂停',
  done: '已完成',
  stopped: '已停止',
  error: '异常停止',
}
const phaseBadges: Record<AutoPhase, string> = {
  idle: 'badge--neutral',
  running: 'badge--success',
  paused: 'badge--warning',
  done: 'badge--success',
  stopped: 'badge--neutral',
  error: 'badge--danger',
}

const config = autoConfig
const showRisk = ref(false)
const readOnlyRisk = ref(false)
const riskInput = ref('')
const riskRemaining = ref(10)
const riskSaving = ref(false)
let riskTimer: number | undefined

const chapter = computed(() => store.currentChapter)
const chapterProgramCount = computed(() => {
  if (auto.chapterId === chapter.value?.id && auto.programTotal > 0) return auto.programTotal
  return store.programs.length
})
const consent = computed(() => !!store.settings?.autoPracticeConsent)
const llmConfigured = computed(() => !!store.settings?.llmConfigured)
const isActive = computed(() => auto.phase === 'running' || auto.phase === 'paused')
const dailyReached = computed(() => auto.dailyCount >= config.dailyLimit)
const startDisabled = computed(
  () =>
    isActive.value ||
    !chapter.value ||
    dailyReached.value ||
    (config.strategy === 'llm' && !llmConfigured.value),
)
const progressPercent = computed(() =>
  auto.total > 0 ? Math.min(100, Math.round((auto.completed / auto.total) * 100)) : 0,
)
const riskPhrase = computed(
  () => store.settings?.autoPracticeRiskPhrase || '我已阅读风险提示且自愿承担上述风险',
)
const canConfirmRisk = computed(() => riskRemaining.value === 0 && riskInput.value.trim() === riskPhrase.value)
const riskHint = computed(() => {
  const value = riskInput.value.trim()
  if (value === '') return '需与上方文字完全一致'
  if (value !== riskPhrase.value) return '文字不一致，请重新输入'
  return riskRemaining.value > 0 ? `文字一致，请等待倒计时结束（${riskRemaining.value}s）` : '文字一致，可以确认'
})
const riskHintMatched = computed(() => riskInput.value.trim() === riskPhrase.value)
const phaseLabel = computed(() => phaseLabels[auto.phase])
const phaseBadge = computed(() => phaseBadges[auto.phase])
const pauseLabel = computed(() => {
  if (auto.pausedUntil === 0) return '已暂停，等待手动继续'
  return `预计 ${new Date(auto.pausedUntil).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })} 自动继续`
})
const logEntries = computed(() => auto.log.slice(0, 10))
const dailyLimitText = computed(() => auto.dailyLimit || config.dailyLimit)

function clearRiskTimer() {
  if (riskTimer !== undefined) {
    window.clearInterval(riskTimer)
    riskTimer = undefined
  }
}

function openRisk(readOnly: boolean) {
  clearRiskTimer()
  readOnlyRisk.value = readOnly
  showRisk.value = true
  riskInput.value = ''
  riskRemaining.value = 10
  if (!readOnly) {
    riskTimer = window.setInterval(() => {
      riskRemaining.value = Math.max(0, riskRemaining.value - 1)
      if (riskRemaining.value === 0) {
        clearRiskTimer()
      }
    }, 1000)
  }
}

function closeRisk() {
  showRisk.value = false
  clearRiskTimer()
}

function cancelRisk() {
  closeRisk()
  if (!consent.value) {
    cancelAutoChapterSelection()
    setView('chapters')
  }
}

async function confirmRisk() {
  if (!canConfirmRisk.value || riskSaving.value) return
  riskSaving.value = true
  try {
    store.settings = await api.acceptAutoPracticeRisk(riskPhrase.value)
    closeRisk()
    pushToast('已记录风险确认', 'success')
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  } finally {
    riskSaving.value = false
  }
}

function chooseStrategy(strategy: AutoStrategy) {
  if (strategy === 'llm' && !llmConfigured.value) return
  if (!isActive.value) {
    config.strategy = strategy
  }
}

function start() {
  if (config.strategy === 'llm' && !llmConfigured.value) {
    pushToast('请先在设置中配置 LLM', 'error')
    return
  }
  void startAutoPractice({ ...config })
}

function confirmStop() {
  if (window.confirm('确定停止当前自动刷题任务？')) {
    stopAuto()
  }
}

function goChapters() {
  beginAutoChapterSelection()
}

function goPrograms() {
  cancelAutoChapterSelection()
  setView('programs')
}

function goSettings() {
  setView('settings')
}

function goWrongBook() {
  setView('wrongbook')
}

function onMountedAuto() {
  refreshDailyState()
  if (isActive.value) {
    config.strategy = auto.strategy
  } else if (!llmConfigured.value) {
    config.strategy = 'random'
  }
  if (!consent.value) {
    openRisk(false)
  }
}

onMounted(onMountedAuto)
onUnmounted(clearRiskTimer)
</script>

<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1>自动刷题</h1>
        <p class="muted">按设定的节奏自动完成当前章节答题，出现异常立即停止</p>
      </div>
      <div class="page-header__actions">
        <span v-if="consent" class="badge badge--success">已同意风险</span>
        <span v-else class="badge badge--warning">未确认风险</span>
        <button v-if="consent" class="btn btn--ghost btn--small" type="button" @click="openRisk(true)">
          重新阅读风险提示
        </button>
      </div>
    </header>

    <section class="card">
      <div class="card__header">
        <div>
          <h2>答题范围</h2>
          <p class="muted">自动刷题会遍历当前章节的全部程序，并跳过确定已通过的题目。</p>
        </div>
        <span v-if="chapter" class="badge badge--neutral">
          {{ chapterProgramCount ? `${chapterProgramCount} 个程序` : '开始后加载程序' }}
        </span>
      </div>
      <template v-if="chapter">
        <p class="auto-program__title">
          <strong>{{ chapter.name }}</strong>
          <span class="muted"> · 章节 ID {{ chapter.id }}</span>
          <span v-if="chapterProgramCount" class="muted"> · {{ chapterProgramCount }} 个程序</span>
        </p>
        <p class="muted">
          若提交历史未同步，部分已通过题目可能无法识别；建议先在
          <button class="btn btn--ghost btn--small auto-inline-button" type="button" @click="goWrongBook">错题本</button>
          同步一次历史。
        </p>
        <div class="button-row">
          <button class="btn btn--ghost" type="button" @click="goPrograms">查看程序</button>
          <button class="btn btn--ghost" type="button" :disabled="isActive" @click="goChapters">更换章节</button>
        </div>
      </template>
      <EmptyState v-else title="当前没有选择题章节" description="请先在章节中选择一个章节，再回来配置自动刷题。">
        <button class="btn btn--primary" type="button" :disabled="isActive" @click="goChapters">去选择章节</button>
      </EmptyState>
    </section>

    <section v-if="auto.phase !== 'idle'" class="card auto-status">
      <div class="auto-status__top">
        <div>
          <h2>任务状态 <span class="badge" :class="phaseBadge">{{ phaseLabel }}</span></h2>
          <p v-if="auto.chapterName" class="muted">
            章节「{{ auto.chapterName }}」
            <span v-if="auto.programTotal"> · 程序 {{ auto.programIndex }}/{{ auto.programTotal }}</span>
            <span v-if="auto.progId"> · {{ auto.progId }}</span>
          </p>
          <p class="muted">{{ auto.message }}</p>
        </div>
        <span class="badge badge--neutral">{{ auto.strategy === 'llm' ? 'LLM 答题' : '随机探索' }}</span>
      </div>

      <div class="auto-status__stats">
        <div class="auto-stat">
          <span class="auto-stat__label">进度</span>
          <strong class="auto-stat__value">{{ auto.completed }} / {{ auto.total }}</strong>
        </div>
        <div class="auto-stat">
          <span class="auto-stat__label">已通过</span>
          <strong class="auto-stat__value auto-stat__value--success">{{ auto.passed }}</strong>
        </div>
        <div class="auto-stat">
          <span class="auto-stat__label">未通过</span>
          <strong class="auto-stat__value auto-stat__value--danger">{{ auto.failed }}</strong>
        </div>
        <div class="auto-stat">
          <span class="auto-stat__label">跳过已通过</span>
          <strong class="auto-stat__value">{{ auto.skipped }}</strong>
        </div>
        <div class="auto-stat">
          <span class="auto-stat__label">轮次</span>
          <strong class="auto-stat__value">第 {{ auto.round }} 轮</strong>
        </div>
        <div class="auto-stat">
          <span class="auto-stat__label">今日次数</span>
          <strong class="auto-stat__value">{{ auto.dailyCount }} / {{ dailyLimitText }}</strong>
        </div>
      </div>

      <div class="progress auto-status__progress">
        <span class="progress__bar" :style="{ width: `${progressPercent}%` }"></span>
      </div>
      <p v-if="auto.phase === 'paused'" class="auto-pause-note">{{ pauseLabel }}</p>
      <p v-if="auto.phase === 'running' && auto.currentNo > 0" class="muted">
        正在处理第 {{ auto.currentNo }} 题（qid {{ auto.currentQID }}）
        <span v-if="auto.programTotal"> · 程序 {{ auto.programIndex }}/{{ auto.programTotal }} {{ auto.progId }}</span>
      </p>

      <div class="auto-status__actions">
        <button v-if="isActive" class="btn btn--ghost" type="button" @click="auto.phase === 'paused' ? resumeAuto() : pauseAuto()">
          {{ auto.phase === 'paused' ? '继续任务' : '暂停任务' }}
        </button>
        <button v-if="isActive" class="btn btn--danger" type="button" @click="confirmStop">停止任务</button>
      </div>

      <div class="auto-log">
        <p v-if="logEntries.length === 0" class="muted">暂无运行记录</p>
        <div v-for="entry in logEntries" :key="entry.id" class="auto-log__row" :class="`auto-log__row--${entry.tone}`">
          <span class="auto-log__time">{{ entry.time }}</span>
          <span>{{ entry.message }}</span>
        </div>
      </div>
    </section>

    <section class="card">
      <div class="card__header">
        <h2>答题策略</h2>
        <span class="muted">单选</span>
      </div>
      <fieldset class="auto-fieldset" :disabled="isActive">
        <div class="auto-strategy-grid">
          <button
            class="auto-strategy"
            :class="{ 'auto-strategy--active': config.strategy === 'llm' }"
            type="button"
            :disabled="!llmConfigured"
            :aria-pressed="config.strategy === 'llm'"
            @click="chooseStrategy('llm')"
          >
            <span class="auto-strategy__radio" aria-hidden="true"></span>
            <span class="auto-strategy__thumb">LLM</span>
            <span class="auto-strategy__body">
              <span class="auto-strategy__title">
                LLM 答题
                <span class="badge" :class="llmConfigured ? 'badge--success' : 'badge--neutral'">
                  {{ llmConfigured ? '已就绪' : '未配置' }}
                </span>
              </span>
              <span class="auto-strategy__desc">
                {{
                  llmConfigured
                    ? `模型阅读题干与选项后给出答案，当前模型：${store.settings?.llmModel || '已配置'}。`
                    : '需在设置中填写 API 地址与模型后才能选择。'
                }}
              </span>
            </span>
          </button>

          <button
            class="auto-strategy auto-strategy--random"
            :class="{ 'auto-strategy--active': config.strategy === 'random' }"
            type="button"
            :aria-pressed="config.strategy === 'random'"
            @click="chooseStrategy('random')"
          >
            <span class="auto-strategy__radio" aria-hidden="true"></span>
            <span class="auto-strategy__thumb auto-strategy__thumb--danger">?</span>
            <span class="auto-strategy__body">
              <span class="auto-strategy__title">
                随机探索
                <span class="badge badge--danger">高风险</span>
              </span>
              <span class="auto-strategy__desc">先提交错误答案换取正确答案，再连续提交两次正确答案，无需 LLM。</span>
            </span>
          </button>
        </div>

        <p v-if="!llmConfigured" class="auto-config-link">
          <span class="muted">未配置 LLM：</span>
          <button class="btn btn--ghost btn--small" type="button" @click="goSettings">前往设置</button>
        </p>

        <p v-if="config.strategy === 'random'" class="auto-risk-warning">
          ⚠ 高风险：错误 → 正确 → 正确 的固定提交序列过于明显，平台容易识别为刷题脚本，进度或成绩被清零的概率会大幅增加。
        </p>
      </fieldset>
    </section>

    <section class="card">
      <div class="card__header">
        <h2>节奏与安全限制</h2>
        <span class="muted">开始后可随时暂停</span>
      </div>
      <fieldset class="auto-fieldset" :disabled="isActive">
        <div class="auto-groups">
          <div class="auto-group">
            <h3 class="auto-group__title"><span class="auto-dot"></span>节奏控制</h3>
            <div class="auto-fields">
              <label class="field">
                <span class="field__label">题目间隔</span>
                <span class="auto-range">
                  <input v-model.number="config.intervalMin" class="input auto-range__input" type="number" min="1" max="300" />
                  <span>~</span>
                  <input v-model.number="config.intervalMax" class="input auto-range__input" type="number" min="1" max="300" />
                  <span>秒</span>
                </span>
                <span class="field__hint">每题之间随机等待</span>
              </label>
              <label class="field">
                <span class="field__label">提交前等待</span>
                <span class="auto-range">
                  <input v-model.number="config.preSubmitMin" class="input auto-range__input" type="number" min="1" max="60" />
                  <span>~</span>
                  <input v-model.number="config.preSubmitMax" class="input auto-range__input" type="number" min="1" max="60" />
                  <span>秒</span>
                </span>
                <span class="field__hint">读完题后随机等待再提交</span>
              </label>
              <label class="field">
                <span class="field__label">每轮题数</span>
                <span class="auto-range">
                  <input v-model.number="config.questionsPerRound" class="input auto-range__input" type="number" min="1" max="50" />
                  <span>题</span>
                </span>
                <span class="field__hint">达到后进入轮间休息</span>
              </label>
              <label class="field">
                <span class="field__label">轮间休息</span>
                <span class="auto-range">
                  <input v-model.number="config.breakMin" class="input auto-range__input" type="number" min="1" max="120" />
                  <span>~</span>
                  <input v-model.number="config.breakMax" class="input auto-range__input" type="number" min="1" max="120" />
                  <span>分钟</span>
                </span>
                <span class="field__hint">每轮结束后的随机休息</span>
              </label>
            </div>
          </div>

          <div class="auto-group">
            <h3 class="auto-group__title">
              <span class="auto-dot auto-dot--danger"></span>{{ config.strategy === 'llm' ? '熔断保护' : '安全限制' }}
            </h3>
            <div class="auto-fields">
              <template v-if="config.strategy === 'llm'">
                <label class="field">
                  <span class="field__label">连续答错</span>
                  <span class="auto-range">
                    <input v-model.number="config.consecutiveWrong" class="input auto-range__input" type="number" min="1" max="20" />
                    <span>题后</span>
                    <select v-model="config.consecutiveWrongAction" class="select auto-select">
                      <option value="stop">停止任务</option>
                      <option value="pause">暂停 10 分钟</option>
                    </select>
                  </span>
                </label>
                <label class="field">
                  <span class="field__label">正确率低于</span>
                  <span class="auto-range">
                    <input v-model.number="config.correctRateThreshold" class="input auto-range__input" type="number" min="1" max="100" />
                    <span>% 时暂停 30 分钟</span>
                  </span>
                </label>
              </template>
              <label class="field">
                <span class="field__label">遇到验证码</span>
                <select v-model="config.captchaAction" class="select">
                  <option value="stop">停止并通知</option>
                  <option value="pause">暂停 30 分钟</option>
                </select>
              </label>
              <label class="field">
                <span class="field__label">单日上限</span>
                <span class="auto-range">
                  <input v-model.number="config.dailyLimit" class="input auto-range__input" type="number" min="1" max="500" />
                  <span>题，达到后停止</span>
                </span>
              </label>
            </div>
            <p v-if="config.strategy === 'random'" class="auto-note">
              随机探索每题都会先提交一次错误答案，错误率天然偏高；因此不启用「连续答错 / 正确率」熔断，仅保留验证码与单日上限。
            </p>
          </div>
        </div>
      </fieldset>

      <div class="auto-startbar">
        <span class="muted">
          {{ dailyReached ? '今日自动刷题次数已达上限' : '已通过题目会自动跳过；任务开始后可随时暂停或停止。' }}
        </span>
        <button class="btn btn--primary" type="button" :disabled="startDisabled" @click="start">
          {{ isActive ? '任务进行中' : '开始自动刷题' }}
        </button>
      </div>
    </section>

    <div v-if="showRisk" class="risk-overlay" role="dialog" aria-modal="true" aria-labelledby="auto-risk-title">
      <div class="risk-modal">
        <div class="risk-modal__head">
          <span class="risk-modal__icon" aria-hidden="true">!</span>
          <div>
            <h2 id="auto-risk-title">自动刷题风险提示</h2>
            <p class="muted">首次使用前请完整阅读并确认</p>
          </div>
        </div>
        <ul class="risk-list">
          <li>平台可能记录提交时间、正确率与行为序列；异常速度或固定模式可能导致<strong>进度被清空、对应成绩被清零</strong>。</li>
          <li>「随机探索」会先提交错误答案，再连续提交两次正确答案；<strong>错误 → 正确 → 正确</strong> 的固定序列非常容易被识别。</li>
          <li>「LLM 答题」会把题干与选项发送给你配置的第三方服务，存在内容外泄和额外费用风险。</li>
          <li>自动答题跳过了思考与练习过程，长期使用会削弱复习效果。</li>
          <li>本工具不保证规避任何检测。确认即表示你理解上述风险，并自行承担全部后果。</li>
        </ul>

        <template v-if="!readOnlyRisk">
          <div class="risk-agreement">
            <p>请输入以下文字以继续：</p>
            <code class="risk-phrase">{{ riskPhrase }}</code>
            <input
              v-model="riskInput"
              class="input"
              type="text"
              autocomplete="off"
              spellcheck="false"
              placeholder="在此输入上述文字"
              aria-label="风险确认文字"
            />
            <p class="risk-hint" :class="{ 'risk-hint--ok': riskHintMatched }">{{ riskHint }}</p>
          </div>
          <div class="risk-actions">
            <span class="muted risk-actions__note">确认后仅在本机记住，之后直接进入配置页。</span>
            <div class="risk-actions__buttons">
              <button class="btn btn--ghost" type="button" @click="cancelRisk">取消</button>
              <button class="btn btn--primary" type="button" :disabled="!canConfirmRisk || riskSaving" @click="confirmRisk">
                {{
                  riskSaving
                    ? '保存中…'
                    : riskRemaining > 0
                      ? `确认并进入（${riskRemaining}s）`
                      : '确认并进入'
                }}
              </button>
            </div>
          </div>
        </template>
        <div v-else class="risk-actions">
          <span class="muted risk-actions__note">已同意过风险提示；本窗口仅供重新阅读。</span>
          <button class="btn btn--primary" type="button" @click="closeRisk">关闭</button>
        </div>
      </div>
    </div>
  </section>
</template>
