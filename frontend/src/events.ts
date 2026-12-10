import { Events } from '@wailsio/runtime'
import * as EV from '../bindings/events/index.js'
import { store, setView } from './store'
import { pushToast } from './toast'
import type { AuthState, SyncDone, SyncProgress } from './types'

export function registerEvents() {
  Events.On(EV.AuthChanged, (event) => {
    const data = event?.data as unknown as AuthState | null
    if (data) {
      store.auth = data
    }
  })
  Events.On(EV.AuthExpired, (event) => {
    const data = event?.data as unknown as { reason?: string } | null
    pushToast(data?.reason || '登录已失效，请重新登录', 'error')
    if (store.view !== 'setup') {
      setView('login')
    }
  })
  Events.On(EV.AuthProgress, (event) => {
    const data = event?.data as unknown as { message?: string } | null
    store.progress = data?.message || ''
  })
  Events.On(EV.SyncProgress, (event) => {
    const data = event?.data as unknown as SyncProgress | null
    if (!data) return
    store.syncRunning = true
    store.syncCurrent = data.current || 0
    store.syncTotal = data.total || 0
  })
  Events.On(EV.SyncDone, (event) => {
    const data = event?.data as unknown as SyncDone | null
    store.syncRunning = false
    if (!data) return
    if (data.partial) {
      store.syncMessage = `同步部分完成：${data.failedPages?.length || 0} 页失败，可继续同步`
      pushToast(store.syncMessage, 'error')
    } else {
      store.syncMessage = `同步完成：${data.itemCount} 道错题`
      pushToast(store.syncMessage, 'success')
    }
  })
}
