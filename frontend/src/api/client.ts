export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

type AuthHandlers = {
  onUnauthorized: () => void
  onMustChangePassword: () => void
}

let authHandlers: AuthHandlers | null = null

export function setAuthHandlers(handlers: AuthHandlers | null) {
  authHandlers = handlers
}

type RequestOptions = {
  method?: 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE'
  body?: unknown
  silentAuth?: boolean
}

export async function api<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const method = options.method ?? 'GET'
  const headers: Record<string, string> = { 'X-Requested-With': 'fetch', Accept: 'application/json' }
  let body: string | undefined
  if (method !== 'GET') {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(options.body ?? {})
  }

  let response: Response
  try {
    response = await fetch(`/api${path}`, { method, headers, body, credentials: 'include' })
  } catch {
    throw new ApiError(0, 'network_error', 'Нет соединения с сервером')
  }

  if (response.status === 204) {
    return undefined as T
  }

  let data: unknown = null
  const text = await response.text()
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = null
    }
  }

  if (!response.ok) {
    const payload = (data ?? {}) as { error?: string; message?: string }
    const error = new ApiError(
      response.status,
      payload.error ?? 'http_error',
      payload.message ?? 'Не удалось выполнить запрос',
    )
    if (!options.silentAuth) {
      if (response.status === 401) {
        authHandlers?.onUnauthorized()
      } else if (response.status === 403 && error.code === 'must_change_password') {
        authHandlers?.onMustChangePassword()
      }
    }
    throw error
  }

  return data as T
}

export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message
  }
  return 'Что-то пошло не так'
}

export function isAuthRedirectError(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    (error.status === 401 || (error.status === 403 && error.code === 'must_change_password'))
  )
}

function downloadName(header: string | null) {
  const match = header?.match(/filename\*=UTF-8''([^;]+)/)
  if (match) {
    try {
      return decodeURIComponent(match[1])
    } catch {
      return 'tasks.xlsx'
    }
  }
  return header?.match(/filename="([^"]+)"/)?.[1] ?? 'tasks.xlsx'
}

export async function downloadFile(path: string): Promise<void> {
  let response: Response
  try {
    response = await fetch(`/api${path}`, { headers: { 'X-Requested-With': 'fetch' }, credentials: 'include' })
  } catch {
    throw new ApiError(0, 'network_error', 'Нет соединения с сервером')
  }
  if (!response.ok) {
    const payload: { error?: string; message?: string } = await response.json().catch(() => ({}))
    if (response.status === 401) authHandlers?.onUnauthorized()
    throw new ApiError(response.status, payload.error ?? 'http_error', payload.message ?? 'Не удалось выгрузить файл')
  }
  const blob = await response.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = downloadName(response.headers.get('Content-Disposition'))
  document.body.append(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}
