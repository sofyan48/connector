import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '@/lib/api'

/** Who is logged in to the admin panel */
export const useSessionStore = defineStore('session', () => {
  const authenticated = ref(false)
  /** False when Connector runs with -noauth: there is no user and nothing to log out from */
  const authEnabled = ref(true)
  const username = ref('')

  /** Ask Connector whether this browser is logged in */
  async function check() {
    if (authenticated.value) return true
    if (!(await api.get<boolean>('/api/auth/checkLogin'))) return false

    authEnabled.value = await api.get<boolean>('/api/auth/authEnabled')
    username.value = authEnabled.value ? await api.get<string>('/api/auth/username') : ''
    authenticated.value = true
    return true
  }

  /** True on a new system, where the first account still has to be created */
  async function needsSetup() {
    return (await api.get<number>('/api/auth/userCount')) === 0
  }

  async function login(name: string, password: string, remember: boolean) {
    const result = await api.post<string | { redirect: string }>('/api/auth/login', {
      username: name,
      password,
      rmbme: remember,
    })
    if (result && typeof result === 'object') {
      window.location.href = result.redirect
      return
    }
    await check()
  }

  async function register(name: string, password: string) {
    await api.post('/api/auth/register', { username: name, password })
    await login(name, password, false)
  }

  /** Forget the user, once the session has ended */
  function clear() {
    authenticated.value = false
    username.value = ''
  }

  async function logout() {
    try {
      await api.get('/api/auth/logout')
    }
    catch (e) {
      // Connector refuses this when the session has already ended, which is what we want
      if (await api.get<boolean>('/api/auth/checkLogin')) throw e
    }
    clear()
  }

  return { authenticated, authEnabled, username, check, needsSetup, login, register, clear, logout }
})
