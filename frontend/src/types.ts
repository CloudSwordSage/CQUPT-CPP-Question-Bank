export interface User {
  uid: string
  uname: string
  role: number
  organ: string
}

export interface Chapter {
  id: number
  name: string
}

export interface Program {
  id: number
  progId: string
  qn: number
}

export interface Option {
  key: string
  text: string
}

export interface Question {
  qid: number
  no: number
  stem: string
  options: Option[]
  parseMode: 'structured' | 'plain'
  rawHtml: string
}

export interface ProgramQuestions {
  programId: number
  progId: string
  code: string
  questions: Question[]
}

export interface Source {
  fromCache: boolean
  stale: boolean
  fetchedAt: string
}

export interface ChaptersResult {
  source: Source
  chapters: Chapter[]
}

export interface ProgramsResult {
  source: Source
  chapterId: number
  programs: Program[]
}

export interface QuestionsResult {
  source: Source
  program: ProgramQuestions
}

export type Verdict = 'pass' | 'fail' | 'pending'

export interface QuestionState {
  qid: number
  verdict: Verdict
  lastTwo: boolean[]
  submissionCount: number
  updatedAt: string
  hint: string
  sourceTime: string
}

export interface SubmitFeedback {
  right: boolean
  correctAnswer: string
  summary: string
  state: QuestionState
}

export interface AuthState {
  state: 'unconfigured' | 'logged_out' | 'logged_in' | 'need_captcha' | 'auth_failed'
  user?: User
  message: string
  ocrAvailable: boolean
  ocrStatus: string
}

export interface Challenge {
  id: string
  imageBase64: string
  expiresAt: number
}

export interface SettingsView {
  baseUrl: string
  uid: string
  hasPassword: boolean
  ocrEnabled: boolean
  highAccuracyModel: boolean
  cacheTtlHours: number
  dataDir: string
  logDir: string
  ocrAvailable: boolean
  ocrStatus: string
  appVersion: string
  llmBaseUrl: string
  llmModel: string
  hasLlmKey: boolean
  llmTemperature: number
  llmTimeoutSeconds: number
  llmConfigured: boolean
  autoPracticeConsent: boolean
  autoPracticeRiskPhrase: string
}

export interface LLMSaveInput {
  baseUrl: string
  model: string
  apiKey: string
  temperature: number
  timeoutSeconds: number
  clearKey: boolean
}

export interface LLMAnswerResult {
  answer: string
  model: string
  latencyMs: number
}

export interface LLMConnectionResult {
  ok: boolean
  message: string
  latencyMs: number
  model: string
}

export interface SaveSettingsInput {
  baseUrl: string
  uid: string
  password: string
  ocrEnabled: boolean
  highAccuracyModel: boolean
  cacheTtlHours: number
}

export interface ConnectionResult {
  ok: boolean
  message: string
  latencyMs: number
}

export interface LogRow {
  qid: number
  progAutoId: number
  chapterId: number
  progId: string
  time: string | null
  myAnswer: string
  correct: boolean
}

export interface LogPage {
  range: { startDay: string; endDay: string; updateTime: string; updateBy: string }
  withAnswer: boolean
  rows: LogRow[]
  pn: number
  totalPage: number
  total: number
}

export interface StatsRow {
  CCHAPTERNAME: string
  CQUESTIONSUM: number
  THE_NUMBER_OF: number
  THE_CORRECTED_RATE: number
}export interface Unpracticed {
  qid: number
  progAutoId: number
  progId: string
  excerpt: string
}

export interface StatsPage {
  chapters: Chapter[]
  rows: StatsRow[]
  unpracticed: Unpracticed[]
  chapterId: number
  chapTotal: number
  page: number
  updateTime: string
  warning: string
}

export interface ChapterProgress {
  chapterId: number
  chapterName: string
  total: number
  done: number
  passed: number
  programs: number
  completionRate: number
  correctRate: number
}

export interface ProgramProgress {
  progAutoId: number
  progId: string
  chapterId: number
  total: number
  done: number
  passed: number
  completionRate: number
  correctRate: number
}

export interface ProgressOverview {
  chapters: ChapterProgress[]
  programs: ProgramProgress[]
  fetchedAt: string
  logUpdatedAt: string
  partial: boolean
  failedPages: number[]
  source: string
}

export interface WrongItem {
  qid: number
  progAutoId: number
  progId: string
  chapterId: number
  excerpt: string
  lastSubmitAt: string
  wrongCount: number
  verdict: Verdict
  hint: string
}

export interface WrongBookView {
  items: WrongItem[]
  lastSyncedAt: string
  partial: boolean
  failedPages: number[]
}

export interface SyncResult {
  totalPages: number
  completedPages: number
  failedPages: number[]
  itemCount: number
  partial: boolean
  lastSyncedAt: string
}

export interface ExportRequest {
  scope: 'chapter' | 'wrongbook' | 'all'
  format: 'markdown' | 'json'
  chapterId: number
}

export interface ExportResult {
  path: string
  itemCount: number
  skipped: number
  canceled: boolean
}

export interface FindQuestionResult {
  found: boolean
  question: Question
  program: ProgramQuestions
}

export interface SyncProgress {
  stage: string
  current: number
  total: number
}

export interface SyncDone {
  partial: boolean
  failedPages: number[]
  itemCount: number
}
