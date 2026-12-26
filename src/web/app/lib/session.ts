import { reactive } from 'vue'
import { api } from './api'

export const session = reactive({
  authenticated: false,
  /** False when Connector runs with -noauth: there is no user and nothing to log out from */
  authEnabled: true,
  username: '',
})

/** Ask Connector whether this browser is logged in */
export async function checkSession() {
  if (session.authenticated) return true
  if (!(await api.get<boolean>('/api/auth/checkLogin'))) return false

  session.authEnabled = await api.get<boolean>('/api/auth/authEnabled')
  session.username = session.authEnabled ? await api.get<string>('/api/auth/username') : ''
  session.authenticated = true
  return true
}

/** True on a new system, where the first account still has to be created */
export async function needsSetup() {
  return (await api.get<number>('/api/auth/userCount')) === 0
}

export async function login(username: string, password: string, remember: boolean) {
  const result = await api.post<string | { redirect: string }>('/api/auth/login', {
    username,
    password,
    rmbme: remember,
  })
  if (result && typeof result === 'object') {
    window.location.href = result.redirect
    return
  }
  await checkSession()
}

export async function register(username: string, password: string) {
  await api.post('/api/auth/register', { username, password })
  await login(username, password, false)
}

export async function logout() {
  try {
    await api.get('/api/auth/logout')
  }
  catch (e) {
    // Connector refuses this when the session has already ended, which is what we want
    if (await api.get<boolean>('/api/auth/checkLogin')) throw e
  }
  session.authenticated = false
  session.username = ''
}
