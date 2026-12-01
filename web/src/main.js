import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import 'element-plus/dist/index.css'
import './workspace.css'
import App from './App.vue'
import { router } from './router'
import { useSession } from './stores/session'

const app = createApp(App)
app.use(createPinia())
app.use(ElementPlus, { locale: zhCn })
window.addEventListener('supportflow:unauthorized', () => {
  useSession().clear()
  router.replace('/login')
})
app.use(router)
app.mount('#app')
