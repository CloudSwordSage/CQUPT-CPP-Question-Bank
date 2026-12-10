import { createApp } from 'vue'
import App from './App.vue'
import './style.css'

// 桌面应用不应暴露 WebView 的默认网页交互：
// 非输入区域禁用右键菜单，文本选择由 CSS 全局禁用；输入框保留编辑菜单。
function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) {
    return false
  }
  return target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable
}

document.addEventListener('contextmenu', (event) => {
  if (!isEditableTarget(event.target)) {
    event.preventDefault()
  }
})

createApp(App).mount('#app')
