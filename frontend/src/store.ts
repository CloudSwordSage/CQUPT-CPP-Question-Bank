import { reactive } from 'vue'
import type {
  AuthState,
  Challenge,
  Chapter,
  LogPage,
  Program,
  ProgramQuestions,
  QuestionState,
  SettingsView,
  Source,
  StatsPage,
  SubmitFeedback,
  SyncResult,
  WrongBookView,
} from './types'

export type ViewName =
  | 'setup'
  | 'login'
  | 'chapters'
  | 'programs'
  | 'quiz'
  | 'history'
  | 'stats'
  | 'wrongbook'
  | 'settings'

export interface AppStore {
  view: ViewName
  ready: boolean
  loading: boolean
  error: string
  progress: string

  auth: AuthState
  settings: SettingsView | null
  challenge: Challenge | null

  chapters: Chapter[]
  chapterSource: Source | null
  currentChapter: Chapter | null

  programs: Program[]
  programSource: Source | null
  currentProgram: Program | null

  questions: ProgramQuestions | null
  questionSource: Source | null
  questionIndex: number
  selected: Record<number, string>
  feedback: Record<number, SubmitFeedback>
  questionStates: Record<number, QuestionState>
  submittingQID: number

  logPage: LogPage | null
  logPageInput: number

  statsChapterID: number
  statsPage: StatsPage | null

  wrongbook: WrongBookView | null
  syncRunning: boolean
  syncCurrent: number
  syncTotal: number
  syncMessage: string

  exportChapterID: number
}

export const store = reactive<AppStore>({
  view: 'setup',
  ready: false,
  loading: false,
  error: '',
  progress: '',

  auth: {
    state: 'unconfigured',
    message: '',
    ocrAvailable: false,
    ocrStatus: '',
  },
  settings: null,
  challenge: null,

  chapters: [],
  chapterSource: null,
  currentChapter: null,

  programs: [],
  programSource: null,
  currentProgram: null,

  questions: null,
  questionSource: null,
  questionIndex: 0,
  selected: {},
  feedback: {},
  questionStates: {},
  submittingQID: 0,

  logPage: null,
  logPageInput: 1,

  statsChapterID: 0,
  statsPage: null,

  wrongbook: null,
  syncRunning: false,
  syncCurrent: 0,
  syncTotal: 0,
  syncMessage: '',

  exportChapterID: 0,
})

export function setView(view: ViewName) {
  store.view = view
  store.error = ''
}

export function resetPracticeState() {
  store.chapters = []
  store.chapterSource = null
  store.currentChapter = null
  store.programs = []
  store.programSource = null
  store.currentProgram = null
  store.questions = null
  store.questionSource = null
  store.questionIndex = 0
  store.selected = {}
  store.feedback = {}
  store.questionStates = {}
  store.logPage = null
  store.logPageInput = 1
  store.statsPage = null
}
