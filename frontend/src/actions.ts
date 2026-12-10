import { clearAutoPracticeDaily, resetAutoState } from './auto'
import { api, errorMessage } from './api'
import { resetPracticeState, setView, store } from './store'
import { pushToast } from './toast'
import type { Chapter, SaveSettingsInput, Unpracticed } from './types'

export async function initialize() {
  try {
    store.settings = await api.getSettings()
    store.auth = await api.getAuthState()
    store.ready = true
    if (!store.settings.uid || !store.settings.hasPassword) {
      setView('setup')
      return
    }
    setView('login')
    await performLogin()
  } catch (error) {
    store.ready = true
    setView('setup')
    pushToast(errorMessage(error), 'error')
  }
}

export async function performLogin() {
  store.loading = true
  store.error = ''
  store.progress = ''
  try {
    const state = await api.login()
    store.auth = state
    if (state.state === 'need_captcha') {
      await refreshCaptcha()
      setView('login')
      return
    }
    if (state.state === 'logged_in') {
      setView('chapters')
      await loadChapters()
    }
  } catch (error) {
    store.error = errorMessage(error)
    try {
      store.auth = await api.getAuthState()
    } catch {
      // 状态刷新失败时保留原始错误
    }
    if (store.auth.state === 'need_captcha') {
      await refreshCaptcha()
    }
    setView('login')
    pushToast(store.error, 'error')
  } finally {
    store.loading = false
    store.progress = ''
  }
}

export async function refreshCaptcha() {
  try {
    store.challenge = await api.getCaptcha()
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  }
}

export async function loginWithCaptcha(captcha: string) {
  if (!store.challenge) {
    pushToast('请先获取验证码', 'error')
    return
  }
  store.loading = true
  store.error = ''
  try {
    const state = await api.loginWithCaptcha(store.challenge.id, captcha)
    store.auth = state
    if (state.state === 'logged_in') {
      store.challenge = null
      setView('chapters')
      await loadChapters()
    } else {
      store.error = state.message
      if (state.state === 'need_captcha') {
        await refreshCaptcha()
      }
    }
  } catch (error) {
    store.error = errorMessage(error)
    try {
      store.auth = await api.getAuthState()
    } catch {
      // 保留原始错误
    }
    if (store.auth.state === 'need_captcha') {
      await refreshCaptcha()
    }
    pushToast(store.error, 'error')
  } finally {
    store.loading = false
    store.progress = ''
  }
}

export async function logout() {
  try {
    resetAutoState()
    await api.logout()
    store.auth = await api.getAuthState()
    resetPracticeState()
    store.challenge = null
    setView('login')
    pushToast('已退出登录', 'info')
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  }
}

export async function loadChapters(forceRefresh = false) {
  store.loading = true
  store.error = ''
  try {
    const result = await api.getChapters(forceRefresh)
    store.chapters = result.chapters
    store.chapterSource = result.source
    if (store.statsChapterID === 0 && result.chapters.length > 0) {
      store.statsChapterID = result.chapters[0].id
    }
    if (store.exportChapterID === 0 && result.chapters.length > 0) {
      store.exportChapterID = result.chapters[0].id
    }
  } catch (error) {
    store.error = errorMessage(error)
    pushToast(store.error, 'error')
  } finally {
    store.loading = false
  }
}

export async function loadProgressOverview(force = false) {
  if (store.progressLoading) return
  store.progressLoading = true
  try {
    const overview = await api.getProgressOverview(force)
    store.chapterProgress = overview.chapters
    store.programProgress = overview.programs
    store.progressPartial = overview.partial
    store.progressFetchedAt = overview.fetchedAt
    store.progressLogUpdatedAt = overview.logUpdatedAt
    store.progressSource = overview.source
    store.progressLoaded = true
  } catch {
    // 进度是增强信息，失败不阻塞章节与程序浏览；已有数据继续展示
    if (!store.progressLoaded) {
      store.progressPartial = true
    }
  } finally {
    store.progressLoading = false
  }
}

export function beginAutoChapterSelection() {
  store.selectingChapterForAuto = true
  setView('chapters')
}

export function cancelAutoChapterSelection() {
  store.selectingChapterForAuto = false
}

export function openChapter(chapter: Chapter) {
  store.currentChapter = chapter
  store.exportChapterID = chapter.id
  store.programs = []
  if (store.selectingChapterForAuto) {
    store.selectingChapterForAuto = false
    setView('auto')
    return
  }
  setView('programs')
}

export async function loadPrograms(chapterID: number, forceRefresh = false) {
  store.loading = true
  store.error = ''
  try {
    const result = await api.getPrograms(chapterID, forceRefresh)
    store.programs = result.programs
    store.programSource = result.source
  } catch (error) {
    store.error = errorMessage(error)
    pushToast(store.error, 'error')
  } finally {
    store.loading = false
  }
}

export async function openProgram(program: { id: number; progId: string; qn: number }) {
  store.currentProgram = program
  store.questionIndex = 0
  setView('quiz')
  await loadQuestions(program.id)
}

export async function loadQuestions(progAutoID: number, forceRefresh = false) {
  store.loading = true
  store.error = ''
  try {
    const result = await api.getQuestions(progAutoID, forceRefresh)
    store.questions = result.program
    store.questionSource = result.source
    if (store.questionIndex >= result.program.questions.length) {
      store.questionIndex = 0
    }
    const current = result.program.questions[store.questionIndex]
    if (current) {
      void refreshStateFor(current.qid)
    }
  } catch (error) {
    store.error = errorMessage(error)
    pushToast(store.error, 'error')
  } finally {
    store.loading = false
  }
}

export function currentQuestion() {
  if (!store.questions || store.questions.questions.length === 0) {
    return null
  }
  return store.questions.questions[store.questionIndex] || null
}

export function selectAnswer(qid: number, key: string) {
  store.selected[qid] = key
}

export async function submitCurrent() {
  const question = currentQuestion()
  if (!question) return
  const answer = store.selected[question.qid]
  if (!answer) {
    pushToast('请先选择一个答案', 'error')
    return
  }
  if (store.submittingQID !== 0) return
  store.submittingQID = question.qid
  try {
    const feedback = await api.submitAnswer(question.qid, answer)
    store.feedback[question.qid] = feedback
    store.questionStates[question.qid] = feedback.state
    if (store.progressLoaded) {
      void loadProgressOverview()
    }
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  } finally {
    store.submittingQID = 0
  }
}

export async function refreshCurrentState() {
  const question = currentQuestion()
  if (!question) return
  await refreshStateFor(question.qid, true)
}

export async function refreshStateFor(qid: number, notify = false) {
  try {
    store.questionStates[qid] = await api.refreshVerdict(qid)
  } catch (error) {
    if (notify) {
      pushToast(errorMessage(error), 'error')
    }
  }
}

export async function goToQuestion(index: number) {
  if (!store.questions) return
  if (index < 0 || index >= store.questions.questions.length) return
  store.questionIndex = index
  const question = store.questions.questions[index]
  if (question && !store.questionStates[question.qid]) {
    void refreshStateFor(question.qid)
  }
}

export async function loadHistory(page: number) {
  store.loading = true
  store.error = ''
  try {
    store.logPage = await api.getHistoryPage(page)
    store.logPageInput = store.logPage.pn
  } catch (error) {
    store.error = errorMessage(error)
    pushToast(store.error, 'error')
  } finally {
    store.loading = false
  }
}

export async function loadStats(chapterID: number) {
  const target = chapterID > 0 ? chapterID : store.statsChapterID || store.chapters[0]?.id || 0
  if (target === 0) {
    pushToast('请先加载章节列表', 'error')
    return
  }
  store.statsChapterID = target
  store.loading = true
  store.error = ''
  try {
    store.statsPage = await api.getStats(target, 1)
    if (store.statsPage.warning) {
      pushToast(store.statsPage.warning, 'error')
    }
  } catch (error) {
    store.error = errorMessage(error)
    pushToast(store.error, 'error')
  } finally {
    store.loading = false
  }
}

export async function loadWrongBook() {
  store.loading = true
  store.error = ''
  try {
    store.wrongbook = await api.listWrongBook()
  } catch (error) {
    store.error = errorMessage(error)
    pushToast(store.error, 'error')
  } finally {
    store.loading = false
  }
}

export async function syncWrongBook(continueOnly = false) {
  if (store.syncRunning) return
  store.syncRunning = true
  store.syncCurrent = 0
  store.syncTotal = 0
  store.syncMessage = continueOnly ? '正在从失败页继续同步…' : '正在同步全部提交历史…'
  try {
    const result = continueOnly ? await api.continueSyncWrongBook() : await api.syncWrongBook()
    if (!result.partial) {
      store.syncMessage = `同步完成：${result.itemCount} 道错题`
    }
    await loadWrongBook()
  } catch (error) {
    store.syncMessage = errorMessage(error)
    pushToast(store.syncMessage, 'error')
  } finally {
    store.syncRunning = false
  }
}

export async function openCachedQuestion(qid: number) {
  try {
    const result = await api.findQuestion(qid)
    if (!result.found) {
      pushToast('该题尚未缓存，请先在章节中浏览对应程序', 'error')
      return
    }
    store.questions = result.program
    store.currentProgram = null
    store.questionSource = null
    const index = result.program.questions.findIndex((question) => question.qid === qid)
    store.questionIndex = index >= 0 ? index : 0
    setView('quiz')
    void refreshStateFor(qid)
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  }
}

export async function saveSettings(input: SaveSettingsInput, autoLogin = false) {
  const previous = store.settings
  const saved = await api.saveSettings(input)
  store.settings = saved
  pushToast('设置已保存', 'success')
  const identityChanged =
    !previous ||
    previous.baseUrl !== saved.baseUrl ||
    previous.uid !== saved.uid ||
    input.password.length > 0
  if (!saved.uid || !saved.hasPassword) {
    resetPracticeState()
    setView('setup')
    return
  }
  if (identityChanged) {
    resetAutoState()
    resetPracticeState()
    store.challenge = null
    store.auth = await api.getAuthState()
    if (store.auth.state === 'logged_in') {
      setView('chapters')
      await loadChapters(true)
      return
    }
    setView('login')
    if (autoLogin) {
      await performLogin()
    }
  }
}
export async function clearAllData() {
  resetAutoState()
  clearAutoPracticeDaily()
  await api.clearAllData()
  store.settings = await api.getSettings()
  store.auth = await api.getAuthState()
  resetPracticeState()
  store.wrongbook = null
  store.challenge = null
  setView('setup')
  pushToast('本地数据已清除', 'success')
}

export async function exportData(scope: 'chapter' | 'wrongbook' | 'all', format: 'markdown' | 'json', chapterID: number) {
  try {
    const result = await api.exportData({ scope, format, chapterId: chapterID })
    if (result.canceled) {
      return
    }
    const skipped = result.skipped > 0 ? `，跳过 ${result.skipped} 道未缓存题目` : ''
    pushToast(`已导出 ${result.itemCount} 道题目到 ${result.path}${skipped}`, 'success')
  } catch (error) {
    pushToast(errorMessage(error), 'error')
  }
}

export function openUnpracticed(item: Unpracticed) {
  void openCachedQuestion(item.qid)
}
