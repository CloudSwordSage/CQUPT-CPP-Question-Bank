import { reactive } from 'vue'

export interface Toast {
  id: number
  message: string
  type: 'info' | 'success' | 'error'
}

export const toasts = reactive<Toast[]>([])

let nextID = 1

export function pushToast(message: string, type: Toast['type'] = 'info') {
  const id = nextID++
  toasts.push({ id, message, type })
  window.setTimeout(() => {
    const index = toasts.findIndex((toast) => toast.id === id)
    if (index >= 0) {
      toasts.splice(index, 1)
    }
  }, 5000)
}

export function dismissToast(id: number) {
  const index = toasts.findIndex((toast) => toast.id === id)
  if (index >= 0) {
    toasts.splice(index, 1)
  }
}
