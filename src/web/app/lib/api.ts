/** An error reported by Connector, or a failed request. The message can be shown to the user. */
export class ApiError extends Error {
  readonly status: number

  constructor(message: string, status = 200) {
    super(message)
    this.status = status
  }
}

let onUnauthorized = () => {}

/** Called when a request is refused because the session has ended */
export function setUnauthorizedHandler(handler: () => void) {
  onUnauthorized = handler
}

let csrfToken: Promise<string> | undefined

function readToken(doc: Document) {
  return doc.querySelector('meta[name="connector.csrf.Token"]')?.getAttribute('content') ?? ''
}

function getCsrfToken() {
  csrfToken ??= (async () => {
    const token = readToken(document)
    if (!token.startsWith('{{')) return token
    // The Vite dev server does not fill in the token. It has the page of Connector itself at /backend-page
    return loadToken('/backend-page')
  })()
  return csrfToken
}

async function loadToken(page: string) {
  const html = await (await fetch(page, { cache: 'no-store' })).text()
  return readToken(new DOMParser().parseFromString(html, 'text/html'))
}

/** The token belongs to a cookie, which can change or expire while the page is open. Returns the answer to a second try */
async function withToken<T>(send: (token: string) => Promise<T>): Promise<T> {
  try {
    return await send(await getCsrfToken())
  }
  catch (e) {
    if (!(e instanceof ApiError) || e.status !== 403 || !e.message.includes('CSRF token')) throw e
    csrfToken = loadToken(import.meta.env?.DEV ? '/backend-page' : '/')
    // Try again with the next request if the page cannot be loaded
    csrfToken.catch(() => csrfToken = undefined)
    return send(await csrfToken)
  }
}

export type Params = Record<string, string | number | boolean | undefined>

function encode(params: Params) {
  const result = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined) result.set(key, String(value))
  }
  return result
}

/** Add a query string to a path */
export function withQuery(path: string, params: Params = {}) {
  const query = encode(params).toString()
  return query ? `${path}?${query}` : path
}

const defaultTimeout = 15_000

async function send(path: string, init?: RequestInit, timeout = defaultTimeout): Promise<Response> {
  let response: Response
  try {
    response = await fetch(path, { ...init, signal: AbortSignal.timeout(timeout) })
  }
  catch (e) {
    if (e instanceof DOMException && e.name === 'TimeoutError') throw new ApiError('Connector took too long to answer', 0)
    throw new ApiError('Connector cannot be reached', 0)
  }

  // Without a session, most APIs redirect to the page of this panel
  const loginRequired = response.redirected && new URL(response.url).pathname === '/'
  if (response.status === 401 || loginRequired) {
    onUnauthorized()
    throw new ApiError('Your session has ended', 401)
  }
  if (!response.ok) {
    // Some handlers explain the problem in plain text
    const plain = response.headers.get('Content-Type')?.startsWith('text/plain')
    const reason = plain ? (await response.text()).trim().slice(0, 300) : ''
    throw new ApiError(reason || `Request failed (${response.status})`, response.status)
  }
  return response
}

async function request<T>(path: string, init?: RequestInit, timeout?: number): Promise<T> {
  const response = await send(path, init, timeout)
  const text = await response.text()
  let data: unknown
  try {
    data = text === '' ? null : JSON.parse(text)
  }
  catch {
    throw new ApiError('Connector sent an unexpected response')
  }

  // Connector reports errors with status 200 and an "error" field
  if (data && typeof data === 'object' && 'error' in data) {
    throw new ApiError(String(data.error))
  }
  return data as T
}

async function submit<T>(method: string, path: string, body: BodyInit, timeout?: number) {
  return withToken(token => request<T>(path, { method, headers: { 'X-CSRF-Token': token }, body }, timeout))
}

export const api = {
  get: <T>(path: string, params?: Params, timeout?: number) => request<T>(withQuery(path, params), undefined, timeout),
  post: <T>(path: string, params: Params = {}, timeout?: number) => submit<T>('POST', path, encode(params), timeout),
  put: <T>(path: string, params: Params = {}) => submit<T>('PUT', path, encode(params)),
  delete: <T>(path: string, params: Params = {}) => submit<T>('DELETE', withQuery(path, params), ''),
  postJson: <T>(path: string, data: unknown) => submit<T>('POST', path, new Blob([JSON.stringify(data)], { type: 'application/json' })),

  /** Send files or other multipart data */
  upload: <T>(path: string, form: FormData, timeout = 120_000) => submit<T>('POST', path, form, timeout),

  /** Send files to a handler that does not answer with JSON */
  async uploadPlain(path: string, form: FormData, timeout = 600_000) {
    await withToken(token => send(path, { method: 'POST', headers: { 'X-CSRF-Token': token }, body: form }, timeout))
  },

  /** Load something that is not JSON, such as a log file */
  async text(path: string, params?: Params) {
    return (await send(withQuery(path, params))).text()
  },

  async csrfToken() {
    return getCsrfToken()
  },
}

export function errorMessage(error: unknown) {
  return error instanceof Error ? error.message : 'Something went wrong'
}
