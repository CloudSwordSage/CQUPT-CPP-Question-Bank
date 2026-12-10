// 统一封装 Wails 绑定调用：把 Go 错误转换为可直接展示的字符串。
import {
  AppService,
  AuthService,
  ExportService,
  HistoryService,
  LLMService,
  PracticeService,
  ProgressService,
  SettingsService,
  StatsService,
  WrongBookService,
} from '../bindings/github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/services/index.js'
import type {
  AuthState,
  Challenge,
  ChaptersResult,
  ConnectionResult,
  ExportRequest,
  ExportResult,
  FindQuestionResult,
  LLMAnswerResult,
  LLMConnectionResult,
  LLMSaveInput,
  LogPage,
  ProgramsResult,
  ProgressOverview,
  QuestionState,
  QuestionsResult,
  SaveSettingsInput,
  SettingsView,
  StatsPage,
  SubmitFeedback,
  SyncResult,
  WrongBookView,
} from './types'

export function errorMessage(error: unknown): string {
  if (typeof error === 'string') {
    return error
  }
  if (error && typeof error === 'object' && 'message' in error) {
    const message = (error as { message?: unknown }).message
    if (typeof message === 'string' && message.length > 0) {
      return message
    }
  }
  return String(error)
}

async function invoke<T>(promise: Promise<unknown>): Promise<T> {
  return (await promise) as T
}

export const api = {
  getVersion: (): Promise<string> => invoke(AppService.GetVersion()),
  openDataDir: (): Promise<void> => invoke(AppService.OpenDataDir()),
  openLogDir: (): Promise<void> => invoke(AppService.OpenLogDir()),

  getSettings: (): Promise<SettingsView> => invoke(SettingsService.GetSettings()),
  saveSettings: (input: SaveSettingsInput): Promise<SettingsView> => invoke(SettingsService.SaveSettings(input)),
  saveLLMSettings: (input: LLMSaveInput): Promise<SettingsView> => invoke(SettingsService.SaveLLMSettings(input)),
  acceptAutoPracticeRisk: (phrase: string): Promise<SettingsView> =>
    invoke(SettingsService.AcceptAutoPracticeRisk(phrase)),
  testConnection: (): Promise<ConnectionResult> => invoke(SettingsService.TestConnection()),
  testLLMConnection: (input: LLMSaveInput): Promise<LLMConnectionResult> => invoke(LLMService.TestConnection(input)),
  askLLMQuestion: (qid: number): Promise<LLMAnswerResult> => invoke(LLMService.AnswerQuestion(qid)),
  clearCache: (): Promise<void> => invoke(SettingsService.ClearCache()),
  clearAllData: (): Promise<void> => invoke(SettingsService.ClearAllData()),

  getAuthState: (): Promise<AuthState> => invoke(AuthService.GetState()),
  login: (): Promise<AuthState> => invoke(AuthService.Login()),
  getCaptcha: (): Promise<Challenge> => invoke(AuthService.GetCaptcha()),
  loginWithCaptcha: (challengeID: string, captcha: string): Promise<AuthState> =>
    invoke(AuthService.LoginWithCaptcha(challengeID, captcha)),
  logout: (): Promise<void> => invoke(AuthService.Logout()),

  getChapters: (forceRefresh = false): Promise<ChaptersResult> => invoke(PracticeService.GetChapters(forceRefresh)),
  getPrograms: (chapterID: number, forceRefresh = false): Promise<ProgramsResult> =>
    invoke(PracticeService.GetPrograms(chapterID, forceRefresh)),
  getQuestions: (progAutoID: number, forceRefresh = false): Promise<QuestionsResult> =>
    invoke(PracticeService.GetQuestions(progAutoID, forceRefresh)),
  submitAnswer: (qid: number, answer: string): Promise<SubmitFeedback> =>
    invoke(PracticeService.SubmitAnswer(qid, answer)),
  refreshVerdict: (qid: number): Promise<QuestionState> => invoke(PracticeService.RefreshVerdict(qid)),
  refreshVerdicts: async (qids: number[]): Promise<QuestionState[]> =>
    (await invoke<QuestionState[] | null>(PracticeService.RefreshVerdicts(qids))) || [],
  findQuestion: (qid: number): Promise<FindQuestionResult> => invoke(PracticeService.FindQuestion(qid)),

  getHistoryPage: (page: number): Promise<LogPage> => invoke(HistoryService.GetPage(page)),
  getStats: (chapterID: number, page = 1): Promise<StatsPage> => invoke(StatsService.GetStats(chapterID, page)),
  getProgressOverview: (force = false): Promise<ProgressOverview> => invoke(ProgressService.GetOverview(force)),

  syncWrongBook: (): Promise<SyncResult> => invoke(WrongBookService.Sync()),
  continueSyncWrongBook: (): Promise<SyncResult> => invoke(WrongBookService.ContinueSync()),
  listWrongBook: (): Promise<WrongBookView> => invoke(WrongBookService.List()),

  exportData: (request: ExportRequest): Promise<ExportResult> => invoke(ExportService.Export(request)),
}
