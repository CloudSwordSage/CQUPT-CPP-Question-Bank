// 自动刷题任务状态机。
//
// 任务在前端运行：沿用现有 PracticeService 的提交与判定逻辑，
// LLM 只负责生成选项字母。停止时通过 token 使在途请求的结果失效，
// 避免用户在停止后仍然提交答案。
import { reactive } from 'vue'
import { api, errorMessage } from './api'
import { store } from './store'
import { pushToast } from './toast'
import type { Chapter, Program, Question, QuestionState, SubmitFeedback, Verdict } from './types'

export type AutoStrategy = 'llm' | 'random'
export type AutoPhase = 'idle' | 'running' | 'paused' | 'done' | 'stopped' | 'error'
export type AutoAction = 'stop' | 'pause'

export interface AutoConfig {
  strategy: AutoStrategy
  intervalMin: number
  intervalMax: number
  preSubmitMin: number
  preSubmitMax: number
  questionsPerRound: number
  breakMin: number
  breakMax: number
  consecutiveWrong: number
  consecutiveWrongAction: AutoAction
  correctRateThreshold: number
  captchaAction: AutoAction
  dailyLimit: number
}

export interface AutoLogEntry {
  id: number
  time: string
  message: string
  tone: 'info' | 'success' | 'error'
}

export const defaultAutoConfig: AutoConfig = {
  strategy: 'llm',
  intervalMin: 8,
  intervalMax: 20,
  preSubmitMin: 2,
  preSubmitMax: 5,
  questionsPerRound: 10,
  breakMin: 5,
  breakMax: 12,
  consecutiveWrong: 3,
  consecutiveWrongAction: 'stop',
  correctRateThreshold: 40,
  captchaAction: 'stop',
  dailyLimit: 80,
}

// autoConfig 在视图切换（例如选择章节）之间保留用户已填写的配置。
export const autoConfig = reactive<AutoConfig>({ ...defaultAutoConfig })

export const auto = reactive({
  phase: 'idle' as AutoPhase,
  message: '',
  strategy: 'llm' as AutoStrategy,
  chapterId: 0,
  chapterName: '',
  programTotal: 0,
  programIndex: 0,
  programId: 0,
  progId: '',
  total: 0,
  skipped: 0,
  completed: 0,
  passed: 0,
  failed: 0,
  round: 1,
  currentNo: 0,
  currentQID: 0,
  consecutiveWrong: 0,
  answered: 0,
  correct: 0,
  pausedUntil: 0,
  dailyCount: 0,
  dailyLimit: 0,
  log: [] as AutoLogEntry[],
})

const DAILY_KEY = 'cqupt-qb:auto-practice-daily'
const MAX_QUESTION_ATTEMPTS = 3
const BETWEEN_SUBMIT_MIN_MS = 1500
const BETWEEN_SUBMIT_MAX_MS = 3000

let taskToken = 0
let logSequence = 0

class AutoCancelled extends Error {}

interface QuestionOutcome {
  pass: boolean
  firstCorrect: boolean
  detail: string
}

interface ChapterQuestion {
  question: Question
  programId: number
  progId: string
  programIndex: number
}

function todayKey(): string {
  const date = new Date()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${date.getFullYear()}-${month}-${day}`
}

function readDaily(): number {
  try {
    const raw = window.localStorage.getItem(DAILY_KEY)
    if (!raw) return 0
    const parsed = JSON.parse(raw) as { date?: string; count?: number }
    if (parsed.date !== todayKey()) return 0
    const count = Number(parsed.count)
    return Number.isFinite(count) && count > 0 ? Math.floor(count) : 0
  } catch {
    return 0
  }
}

function writeDaily(count: number) {
  try {
    window.localStorage.setItem(DAILY_KEY, JSON.stringify({ date: todayKey(), count }))
  } catch {
    // 本地存储不可用时只影响当日次数统计
  }
}

function bumpDaily() {
  const next = readDaily() + 1
  writeDaily(next)
  auto.dailyCount = next
}

export function refreshDailyState() {
  auto.dailyCount = readDaily()
}

// resetAutoState 取消在途任务并清空运行快照；用于退出登录、切换账号或清除数据。
export function resetAutoState() {
  taskToken += 1
  auto.phase = 'idle'
  auto.message = ''
  auto.strategy = 'llm'
  auto.chapterId = 0
  auto.chapterName = ''
  auto.programTotal = 0
  auto.programIndex = 0
  auto.programId = 0
  auto.progId = ''
  auto.total = 0
  auto.skipped = 0
  auto.completed = 0
  auto.passed = 0
  auto.failed = 0
  auto.round = 1
  auto.currentNo = 0
  auto.currentQID = 0
  auto.consecutiveWrong = 0
  auto.answered = 0
  auto.correct = 0
  auto.pausedUntil = 0
  auto.dailyLimit = 0
  auto.dailyCount = readDaily()
  auto.log = []
}

// clearAutoPracticeDaily 重置当日自动刷题计数；清除全部本地数据时使用。
export function clearAutoPracticeDaily() {
  try {
    window.localStorage.removeItem(DAILY_KEY)
  } catch {
    // 本地存储不可用时忽略
  }
  auto.dailyCount = 0
}

function clampInteger(value: number, min: number, max: number, fallback: number): number {
  const parsed = Math.round(Number(value))
  if (!Number.isFinite(parsed)) return fallback
  return Math.min(max, Math.max(min, parsed))
}

function normalizeConfig(input: AutoConfig): AutoConfig {
  const intervalMin = clampInteger(input.intervalMin, 1, 300, defaultAutoConfig.intervalMin)
  const intervalMax = Math.max(intervalMin, clampInteger(input.intervalMax, 1, 300, defaultAutoConfig.intervalMax))
  const preSubmitMin = clampInteger(input.preSubmitMin, 1, 60, defaultAutoConfig.preSubmitMin)
  const preSubmitMax = Math.max(preSubmitMin, clampInteger(input.preSubmitMax, 1, 60, defaultAutoConfig.preSubmitMax))
  const breakMin = clampInteger(input.breakMin, 1, 120, defaultAutoConfig.breakMin)
  const breakMax = Math.max(breakMin, clampInteger(input.breakMax, 1, 120, defaultAutoConfig.breakMax))
  return {
    strategy: input.strategy === 'random' ? 'random' : 'llm',
    intervalMin,
    intervalMax,
    preSubmitMin,
    preSubmitMax,
    questionsPerRound: clampInteger(input.questionsPerRound, 1, 50, defaultAutoConfig.questionsPerRound),
    breakMin,
    breakMax,
    consecutiveWrong: clampInteger(input.consecutiveWrong, 1, 20, defaultAutoConfig.consecutiveWrong),
    consecutiveWrongAction: input.consecutiveWrongAction === 'pause' ? 'pause' : 'stop',
    correctRateThreshold: clampInteger(input.correctRateThreshold, 1, 100, defaultAutoConfig.correctRateThreshold),
    captchaAction: input.captchaAction === 'pause' ? 'pause' : 'stop',
    dailyLimit: clampInteger(input.dailyLimit, 1, 500, defaultAutoConfig.dailyLimit),
  }
}

function randomInteger(min: number, max: number): number {
  const low = Math.ceil(min)
  const high = Math.floor(max)
  if (high <= low) return low
  return Math.floor(Math.random() * (high - low + 1)) + low
}

function addLog(message: string, tone: AutoLogEntry['tone'] = 'info') {
  logSequence += 1
  auto.log.unshift({
    id: logSequence,
    time: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
    message,
    tone,
  })
  if (auto.log.length > 40) {
    auto.log.length = 40
  }
}

function assertActive(token: number) {
  if (token !== taskToken) {
    throw new AutoCancelled('任务已停止')
  }
}

function delay(milliseconds: number, token: number): Promise<void> {
  return new Promise((resolve) => {
    const started = Date.now()
    const timer = window.setInterval(() => {
      if (token !== taskToken || Date.now() - started >= milliseconds) {
        window.clearInterval(timer)
        resolve()
      }
    }, 150)
  })
}

async function waitForPause(token: number) {
  assertActive(token)
  while (auto.phase === 'paused') {
    assertActive(token)
    if (auto.pausedUntil > 0 && Date.now() >= auto.pausedUntil) {
      auto.phase = 'running'
      auto.pausedUntil = 0
      auto.message = '暂停结束，继续任务…'
      addLog('暂停结束，自动继续', 'info')
      return
    }
    await delay(500, token)
  }
  assertActive(token)
}

export function pauseAuto() {
  if (auto.phase !== 'running') return
  auto.phase = 'paused'
  auto.pausedUntil = 0
  auto.message = '任务已暂停'
  addLog('任务已暂停', 'info')
}

export function resumeAuto() {
  if (auto.phase !== 'paused') return
  auto.phase = 'running'
  auto.pausedUntil = 0
  auto.message = '继续任务…'
  addLog('任务已继续', 'info')
}

export function stopAuto() {
  if (auto.phase !== 'running' && auto.phase !== 'paused') return
  taskToken += 1
  auto.phase = 'stopped'
  auto.pausedUntil = 0
  auto.message = '任务已停止'
  addLog('任务已手动停止', 'info')
}

export async function startAutoPractice(input: AutoConfig) {
  if (auto.phase === 'running' || auto.phase === 'paused') return
  const config = normalizeConfig(input)
  const chapter = validateAutoStart(config)
  if (!chapter) return
  const token = beginTask(chapter, config)
  const pending = await loadChapterQuestions(token, chapter)
  if (!pending) return
  if (pending.length === 0) {
    auto.phase = 'done'
    auto.message = '当前章节没有需要作答的题目'
    addLog(`章节「${chapter.name}」已全部通过或没有可作答题目`, 'success')
    return
  }
  addLog(
    `开始自动刷题：章节「${chapter.name}」，${auto.programTotal} 个程序，${pending.length} 道未通过题目，策略 ${
      config.strategy === 'llm' ? 'LLM' : '随机探索'
    }`,
    'info',
  )
  void runLoop(token, pending, config).catch((error: unknown) => {
    if (error instanceof AutoCancelled || token !== taskToken) return
    auto.phase = 'error'
    auto.message = errorMessage(error)
    addLog(`任务异常停止：${auto.message}`, 'error')
  })
}

function validateAutoStart(config: AutoConfig): Chapter | null {
  const chapter = store.currentChapter
  if (!chapter || chapter.id <= 0) {
    pushToast('请先在章节中选择一个章节', 'error')
    return null
  }
  if (!store.settings?.autoPracticeConsent) {
    pushToast('请先阅读并确认自动刷题风险提示', 'error')
    return null
  }
  if (config.strategy === 'llm' && !store.settings.llmConfigured) {
    pushToast('请先在设置中配置 LLM', 'error')
    return null
  }
  if (store.auth.state !== 'logged_in') {
    pushToast('登录状态不可用，请重新登录', 'error')
    return null
  }
  if (readDaily() >= config.dailyLimit) {
    pushToast(`今日自动刷题次数已达上限（${config.dailyLimit} 题）`, 'error')
    return null
  }
  return chapter
}

function beginTask(chapter: Chapter, config: AutoConfig): number {
  const token = ++taskToken
  auto.phase = 'running'
  auto.message = '正在加载章节程序…'
  auto.strategy = config.strategy
  auto.chapterId = chapter.id
  auto.chapterName = chapter.name
  auto.programTotal = 0
  auto.programIndex = 0
  auto.programId = 0
  auto.progId = ''
  auto.total = 0
  auto.skipped = 0
  auto.completed = 0
  auto.passed = 0
  auto.failed = 0
  auto.round = 1
  auto.currentNo = 0
  auto.currentQID = 0
  auto.consecutiveWrong = 0
  auto.answered = 0
  auto.correct = 0
  auto.pausedUntil = 0
  auto.dailyCount = readDaily()
  auto.dailyLimit = config.dailyLimit
  auto.log = []
  return token
}

async function loadChapterQuestions(token: number, chapter: Chapter): Promise<ChapterQuestion[] | null> {
  let programs: Program[] = []
  try {
    auto.message = `正在加载章节「${chapter.name}」的程序…`
    const result = await api.getPrograms(chapter.id, false)
    programs = result.programs
  } catch (error) {
    const message = errorMessage(error)
    addLog(`加载章节程序失败：${message}`, 'error')
    finishTask(token, 'error', `加载章节程序失败：${message}`, new Set<number>(), new Set<number>())
    return null
  }
  if (token !== taskToken) return null
  auto.programTotal = programs.length
  if (programs.length === 0) {
    addLog(`章节「${chapter.name}」没有程序`, 'info')
    return []
  }
  const candidates = await loadProgramQuestions(token, chapter, programs)
  if (!candidates) return null
  if (candidates.length === 0) {
    addLog(`章节「${chapter.name}」没有可作答题目`, 'info')
    return []
  }
  const states = await loadChapterVerdicts(token, candidates)
  if (!states) return null
  for (const state of states) {
    store.questionStates[state.qid] = state
  }
  const passedQIDs = collectPassedQIDs(candidates, states)
  auto.skipped = passedQIDs.size
  const pending = candidates.filter((item) => !passedQIDs.has(item.question.qid))
  auto.total = pending.length
  return pending
}

async function loadProgramQuestions(
  token: number,
  chapter: Chapter,
  programs: Program[],
): Promise<ChapterQuestion[] | null> {
  const candidates: ChapterQuestion[] = []
  for (let index = 0; index < programs.length; index++) {
    const program = programs[index]
    auto.message = `正在加载「${chapter.name}」题目 ${index + 1}/${programs.length}：${program.progId}`
    try {
      const result = await api.getQuestions(program.id, false)
      for (const question of result.program.questions) {
        candidates.push({
          question,
          programId: program.id,
          progId: program.progId,
          programIndex: index + 1,
        })
      }
    } catch (error) {
      addLog(`加载程序 ${program.progId} 的题目失败：${errorMessage(error)}`, 'error')
    }
    if (token !== taskToken) return null
  }
  return candidates
}

async function loadChapterVerdicts(
  token: number,
  candidates: ChapterQuestion[],
): Promise<QuestionState[] | null> {
  const qids = candidates.map((item) => item.question.qid)
  const states: QuestionState[] = []
  for (let offset = 0; offset < qids.length; offset += 200) {
    const end = Math.min(qids.length, offset + 200)
    auto.message = `正在刷新题目判定 ${offset + 1}-${end}/${qids.length}…`
    try {
      const part = await api.refreshVerdicts(qids.slice(offset, end))
      states.push(...part)
    } catch (error) {
      addLog(`刷新题目判定失败，使用本地已知状态：${errorMessage(error)}`, 'error')
    }
    if (token !== taskToken) return null
  }
  return states
}

function collectPassedQIDs(candidates: ChapterQuestion[], states: QuestionState[]): Set<number> {
  const passedQIDs = new Set(states.filter((state) => state.verdict === 'pass').map((state) => state.qid))
  for (const item of candidates) {
    if (store.questionStates[item.question.qid]?.verdict === 'pass') {
      passedQIDs.add(item.question.qid)
    }
  }
  return passedQIDs
}

interface TaskState {
  token: number
  config: AutoConfig
  queue: ChapterQuestion[]
  retry: ChapterQuestion[]
  attempts: Map<number, number>
  failed: Set<number>
  passed: Set<number>
  attempted: Set<number>
  consecutiveWrong: number
  consecutiveErrors: number
  sessionAnswered: number
  sessionCorrect: number
  roundProcessed: number
}

interface AnswerAttempt {
  outcome: QuestionOutcome | null
  stop: boolean
}

async function runLoop(token: number, initial: ChapterQuestion[], config: AutoConfig) {
  const state: TaskState = {
    token,
    config,
    queue: [...initial],
    retry: [],
    attempts: new Map(),
    failed: new Set(),
    passed: new Set(),
    attempted: new Set(),
    consecutiveWrong: 0,
    consecutiveErrors: 0,
    sessionAnswered: 0,
    sessionCorrect: 0,
    roundProcessed: 0,
  }

  while (true) {
    assertActive(token)
    await waitForPause(token)
    if (state.queue.length === 0) {
      if (state.retry.length === 0) {
        finishTask(token, 'done', '', state.passed, state.failed)
        return
      }
      await startRetryRound(state)
      continue
    }
    if (await runOneQuestion(state)) return
  }
}

async function startRetryRound(state: TaskState) {
  state.queue = state.retry
  state.retry = []
  state.roundProcessed = 0
  auto.round += 1
  const breakSeconds = randomInteger(state.config.breakMin * 60, state.config.breakMax * 60)
  auto.message = `第 ${auto.round} 轮：重试 ${state.queue.length} 道题目，休息 ${Math.ceil(breakSeconds / 60)} 分钟…`
  addLog(`进入第 ${auto.round} 轮，重试 ${state.queue.length} 道题目`, 'info')
  await delay(breakSeconds * 1000, state.token)
}

async function runOneQuestion(state: TaskState): Promise<boolean> {
  const daily = readDaily()
  auto.dailyCount = daily
  if (daily >= state.config.dailyLimit) {
    finishTask(state.token, 'done', `今日自动刷题次数已达上限（${state.config.dailyLimit} 题）`, state.passed, state.failed)
    return true
  }
  const item = state.queue.shift()
  if (!item) return false
  showCurrentQuestion(item)
  await waitBeforeQuestion(state, item.question)
  const attempt = await tryAnswer(state, item)
  if (attempt.stop) return true
  if (!attempt.outcome) return false
  applyOutcome(state, item, attempt.outcome)
  await maybeBreakRound(state)
  return applySafetyBreakers(state)
}

function showCurrentQuestion(item: ChapterQuestion) {
  auto.currentQID = item.question.qid
  auto.currentNo = item.question.no
  auto.programId = item.programId
  auto.progId = item.progId
  auto.programIndex = item.programIndex
}

async function waitBeforeQuestion(state: TaskState, question: Question) {
  if (state.attempted.size === 0) return
  const waitSeconds = randomInteger(state.config.intervalMin, state.config.intervalMax)
  auto.message = `第 ${question.no} 题：等待 ${waitSeconds} 秒后开始…`
  await delay(waitSeconds * 1000, state.token)
  await waitForPause(state.token)
}

async function tryAnswer(state: TaskState, item: ChapterQuestion): Promise<AnswerAttempt> {
  try {
    const outcome =
      state.config.strategy === 'random'
        ? await answerRandom(item.question, state.token, state.config)
        : await answerLLM(item.question, state.token, state.config)
    state.consecutiveErrors = 0
    return { outcome, stop: false }
  } catch (error) {
    if (error instanceof AutoCancelled || state.token !== taskToken) throw new AutoCancelled()
    return handleAnswerError(state, item, error)
  }
}

async function handleAnswerError(state: TaskState, item: ChapterQuestion, error: unknown): Promise<AnswerAttempt> {
  const question = item.question
  const message = errorMessage(error)
  if (isAuthError(message) || store.auth.state === 'need_captcha' || store.auth.state === 'auth_failed') {
    addLog(
      `第 ${question.no} 题：登录或验证码异常，${state.config.captchaAction === 'stop' ? '已停止' : '暂停 30 分钟'}`,
      'error',
    )
    state.queue.unshift(item)
    if (state.config.captchaAction === 'stop') {
      finishTask(state.token, 'error', `登录或验证码异常：${message}`, state.passed, state.failed)
      return { outcome: null, stop: true }
    }
    startTimedPause(30 * 60 * 1000, `登录或验证码异常，30 分钟后继续：${message}`)
    return { outcome: null, stop: false }
  }
  state.consecutiveErrors += 1
  state.failed.add(question.qid)
  auto.failed = state.failed.size
  const attemptCount = recordAttempt(state, question.qid)
  addLog(`第 ${question.no} 题请求失败：${message}`, 'error')
  if (attemptCount < MAX_QUESTION_ATTEMPTS) {
    state.retry.push(item)
  }
  if (state.consecutiveErrors >= 3) {
    finishTask(state.token, 'error', `连续 3 次请求失败，已停止：${message}`, state.passed, state.failed)
    return { outcome: null, stop: true }
  }
  auto.message = `请求失败，稍后重试：${message}`
  await delay(3000, state.token)
  return { outcome: null, stop: false }
}

function recordAttempt(state: TaskState, qid: number): number {
  const attemptCount = (state.attempts.get(qid) || 0) + 1
  state.attempts.set(qid, attemptCount)
  return attemptCount
}

function applyOutcome(state: TaskState, item: ChapterQuestion, outcome: QuestionOutcome) {
  const question = item.question
  assertActive(state.token)
  bumpDaily()
  const attemptCount = recordAttempt(state, question.qid)
  if (!state.attempted.has(question.qid)) {
    state.attempted.add(question.qid)
    auto.completed = state.attempted.size
  }
  auto.answered += 1
  if (outcome.firstCorrect) {
    auto.correct += 1
  }
  if (state.config.strategy === 'llm') {
    state.sessionAnswered += 1
    if (outcome.firstCorrect) {
      state.sessionCorrect += 1
    }
  }
  if (outcome.pass) {
    state.passed.add(question.qid)
    state.failed.delete(question.qid)
    state.consecutiveWrong = 0
    addLog(`第 ${question.no} 题通过（${outcome.detail}）`, 'success')
  } else {
    state.failed.add(question.qid)
    if (state.config.strategy === 'llm') {
      state.consecutiveWrong += 1
    }
    addLog(`第 ${question.no} 题未通过（${outcome.detail}）`, 'error')
    if (attemptCount < MAX_QUESTION_ATTEMPTS) {
      state.retry.push(item)
    }
  }
  auto.passed = state.passed.size
  auto.failed = state.failed.size
  auto.consecutiveWrong = state.consecutiveWrong
  state.roundProcessed += 1
}

async function maybeBreakRound(state: TaskState) {
  if (state.roundProcessed < state.config.questionsPerRound || state.queue.length === 0) return
  state.roundProcessed = 0
  auto.round += 1
  const breakSeconds = randomInteger(state.config.breakMin * 60, state.config.breakMax * 60)
  auto.message = `第 ${auto.round - 1} 轮完成，休息 ${Math.ceil(breakSeconds / 60)} 分钟…`
  addLog(`第 ${auto.round - 1} 轮完成，休息 ${Math.ceil(breakSeconds / 60)} 分钟`, 'info')
  await delay(breakSeconds * 1000, state.token)
}

function applySafetyBreakers(state: TaskState): boolean {
  assertActive(state.token)
  if (state.config.strategy !== 'llm') return false
  if (state.consecutiveWrong >= state.config.consecutiveWrong) {
    if (state.config.consecutiveWrongAction === 'pause') {
      startTimedPause(10 * 60 * 1000, `连续答错 ${state.consecutiveWrong} 题，暂停 10 分钟`)
      state.consecutiveWrong = 0
      auto.consecutiveWrong = 0
      return false
    }
    finishTask(state.token, 'error', `连续答错 ${state.consecutiveWrong} 题，已停止`, state.passed, state.failed)
    return true
  }
  if (
    state.sessionAnswered >= 5 &&
    (state.sessionCorrect / state.sessionAnswered) * 100 < state.config.correctRateThreshold
  ) {
    startTimedPause(30 * 60 * 1000, `正确率低于 ${state.config.correctRateThreshold}%，暂停 30 分钟`)
    state.sessionAnswered = 0
    state.sessionCorrect = 0
    return false
  }
  return false
}

async function answerLLM(question: Question, token: number, config: AutoConfig): Promise<QuestionOutcome> {
  auto.message = `第 ${question.no} 题：正在请求 LLM…`
  const result = await api.askLLMQuestion(question.qid)
  assertActive(token)
  const answer = normalizeChoice(result.answer)
  if (!answer) {
    throw new Error('LLM 未返回 A-D 选项')
  }
  addLog(`第 ${question.no} 题：LLM 选择 ${answer}（${result.latencyMs} ms）`, 'info')
  await preSubmitWait(question, token, config)
  let feedback = await submit(question.qid, answer, token)
  if (!feedback.right) {
    return { pass: false, firstCorrect: false, detail: `LLM 答案 ${answer} 错误` }
  }
  let verdict = feedback.state.verdict
  if (verdict !== 'pass') {
    await betweenSubmissions(token)
    feedback = await submit(question.qid, answer, token)
    verdict = feedback.state.verdict
  }
  verdict = await finalVerdict(question.qid, verdict, token)
  return { pass: verdict === 'pass', firstCorrect: true, detail: `LLM 答案 ${answer}` }
}

async function answerRandom(question: Question, token: number, config: AutoConfig): Promise<QuestionOutcome> {
  const keys = optionKeys(question)
  const first = keys[randomInteger(0, keys.length - 1)]
  auto.message = `第 ${question.no} 题：随机探索…`
  await preSubmitWait(question, token, config)
  const firstFeedback = await submit(question.qid, first, token)
  if (!firstFeedback.right) {
    return finishRandomFromWrong(question, first, firstFeedback, token)
  }
  return finishRandomFromCorrect(question, first, firstFeedback, token, keys)
}

async function finishRandomFromWrong(
  question: Question,
  first: string,
  firstFeedback: SubmitFeedback,
  token: number,
): Promise<QuestionOutcome> {
  const correct = normalizeChoice(firstFeedback.correctAnswer)
  if (!correct) {
    throw new Error('平台未返回可识别的正确答案')
  }
  addLog(`第 ${question.no} 题：随机提交 ${first} 答错，正确答案 ${correct}`, 'info')
  await betweenSubmissions(token)
  await submit(question.qid, correct, token)
  await betweenSubmissions(token)
  const last = await submit(question.qid, correct, token)
  const verdict = await finalVerdict(question.qid, last.state.verdict, token)
  return { pass: verdict === 'pass', firstCorrect: false, detail: `随机探索 ${correct} × 2` }
}

async function finishRandomFromCorrect(
  question: Question,
  first: string,
  firstFeedback: SubmitFeedback,
  token: number,
  keys: string[],
): Promise<QuestionOutcome> {
  addLog(`第 ${question.no} 题：随机选项 ${first} 恰好正确，补一次错误提交`, 'info')
  const wrong = keys.find((key) => key !== first)
  if (wrong) {
    await betweenSubmissions(token)
    const wrongFeedback = await submit(question.qid, wrong, token)
    if (wrongFeedback.right) {
      const another = keys.find((key) => key !== first && key !== wrong)
      if (!another) {
        throw new Error('选项不足，无法构造探索序列')
      }
      await betweenSubmissions(token)
      await submit(question.qid, another, token)
    }
  }
  const correct = normalizeChoice(firstFeedback.correctAnswer) || first
  await betweenSubmissions(token)
  await submit(question.qid, correct, token)
  await betweenSubmissions(token)
  const last = await submit(question.qid, correct, token)
  const verdict = await finalVerdict(question.qid, last.state.verdict, token)
  return { pass: verdict === 'pass', firstCorrect: true, detail: `随机探索 ${correct} × 2` }
}

async function finalVerdict(qid: number, verdict: Verdict, token: number): Promise<Verdict> {
  if (verdict === 'pass') return verdict
  return refreshFinalState(qid, token)
}

async function preSubmitWait(question: Question, token: number, config: AutoConfig) {
  const seconds = randomInteger(config.preSubmitMin, config.preSubmitMax)
  auto.message = `第 ${question.no} 题：提交前等待 ${seconds} 秒…`
  await delay(seconds * 1000, token)
  await waitForPause(token)
}

async function betweenSubmissions(token: number) {
  await delay(randomInteger(BETWEEN_SUBMIT_MIN_MS, BETWEEN_SUBMIT_MAX_MS), token)
  await waitForPause(token)
}

async function submit(qid: number, answer: string, token: number): Promise<SubmitFeedback> {
  assertActive(token)
  store.selected[qid] = answer
  const feedback = await api.submitAnswer(qid, answer)
  assertActive(token)
  store.feedback[qid] = feedback
  store.questionStates[qid] = feedback.state
  return feedback
}

async function refreshFinalState(qid: number, token: number): Promise<Verdict> {
  const state = await api.refreshVerdict(qid)
  assertActive(token)
  store.questionStates[qid] = state
  return state.verdict
}

function normalizeChoice(content: string): string {
  const upper = String(content || '').toUpperCase()
  for (const char of upper) {
    if (char >= 'A' && char <= 'D') {
      return char
    }
  }
  return ''
}

function optionKeys(question: Question): string[] {
  const keys = question.options
    .map((option) => option.key.toUpperCase())
    .filter((key) => key >= 'A' && key <= 'D')
  const unique = Array.from(new Set(keys))
  return unique.length > 0 ? unique : ['A', 'B', 'C', 'D']
}

function isAuthError(message: string): boolean {
  return /登录|会话|验证码|captcha|未授权|unauthorized|session/i.test(message)
}

function startTimedPause(milliseconds: number, message: string) {
  auto.phase = 'paused'
  auto.pausedUntil = Date.now() + milliseconds
  auto.message = message
  addLog(message, 'error')
}

function finishTask(
  token: number,
  phase: 'done' | 'stopped' | 'error',
  message: string,
  passed: Set<number>,
  failed: Set<number>,
) {
  if (token !== taskToken) return
  auto.passed = passed.size
  auto.failed = failed.size
  auto.completed = Math.min(auto.completed, auto.total)
  auto.pausedUntil = 0
  if (message) {
    auto.phase = phase
    auto.message = message
    addLog(message, phase === 'error' ? 'error' : 'info')
    return
  }
  const allPassed = failed.size === 0
  auto.phase = 'done'
  auto.message = allPassed
    ? `任务完成：${passed.size} 道题目已通过`
    : `任务结束：${passed.size} 道通过，${failed.size} 道未通过，可重新启动重试`
  addLog(auto.message, allPassed ? 'success' : 'error')
}
