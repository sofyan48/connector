import { createPinia } from 'pinia'
import { createApp } from 'vue'
import App from './App.vue'
import { router } from './router'
import 'vue-sonner/style.css'
import './style.css'

// Pinia first, as the router checks the session
createApp(App).use(createPinia()).use(router).mount('#app')
