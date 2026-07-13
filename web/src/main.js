import { createApp } from 'vue'
import Antd from 'ant-design-vue'
import App from './App.vue'
import router from './router'
import 'ant-design-vue/dist/reset.css'
import './styles/main.css'

// Mock API only enabled in dev mode (Vite) or when explicitly enabled.
// In production build, the web app talks to the real gateway.
if (import.meta.env.DEV || import.meta.env.VITE_ENABLE_MOCK === 'true') {
  // Dynamic import keeps mock out of production bundle when not needed.
  import('./api/mock')
}

const app = createApp(App)
app.use(Antd)
app.use(router)
app.mount('#app')
