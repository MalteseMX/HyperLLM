import {
  clearSession,
  getAccessToken,
  getRefreshToken,
  updateSessionTokens,
} from '@/lib/session'
import type { ApiEnvelope, ApiFieldError, TokenResponse } from '@/lib/api/types'

const API_BASE = (import.meta.env.VITE_API_BASE ?? '/api').replace(/\/$/, '')

export type QueryValue = string | number | boolean | null | undefined

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly requestId: string
  readonly fieldErrors: ApiFieldError[]

  constructor(
    status: number,
    code: string,
    message: string,
    requestId: string,
    fieldErrors: ApiFieldError[] = [],
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.requestId = requestId
    this.fieldErrors = fieldErrors
  }
}

export function withQuery(path: string, params: Record<string, QueryValue>): string {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== null && value !== '') {
      search.set(key, String(value))
    }
  }
  const query = search.toString()
  return query ? `${path}?${query}` : path
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE'
  body?: unknown
  auth?: boolean
  retryOn401?: boolean
  expectedUnauthorizedMessage?: string
  signal?: AbortSignal
}

async function readJson(response: Response): Promise<unknown> {
  const text = await response.text()
  if (!text) {
    return null
  }
  try {
    return JSON.parse(text) as unknown
  } catch {
    return null
  }
}

function asEnvelope(value: unknown): ApiEnvelope<unknown> | null {
  if (typeof value !== 'object' || value === null) {
    return null
  }
  const candidate = value as Partial<ApiEnvelope<unknown>>
  if (typeof candidate.code !== 'string' || typeof candidate.message !== 'string') {
    return null
  }
  return {
    code: candidate.code,
    message: candidate.message,
    data: candidate.data,
    errors: Array.isArray(candidate.errors) ? candidate.errors : [],
    requestId: typeof candidate.requestId === 'string' ? candidate.requestId : '',
  }
}

async function send(path: string, options: RequestOptions): Promise<Response> {
  const headers = new Headers()
  if (options.body !== undefined) {
    headers.set('Content-Type', 'application/json')
  }
  const accessToken = getAccessToken()
  if (options.auth !== false && accessToken) {
    headers.set('Authorization', `Bearer ${accessToken}`)
  }
  return fetch(`${API_BASE}${path}`, {
    method: options.method ?? 'GET',
    headers,
    body: options.body === undefined ? undefined : JSON.stringify(options.body),
    signal: options.signal,
  })
}

let refreshInFlight: Promise<boolean> | null = null

async function performRefresh(): Promise<boolean> {
  const refreshToken = getRefreshToken()
  if (!refreshToken) {
    return false
  }
  let response: Response
  try {
    response = await fetch(`${API_BASE}/v1/console/auth/refresh`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refreshToken }),
    })
  } catch {
    return false
  }
  const envelope = asEnvelope(await readJson(response))
  if (!response.ok || !envelope || envelope.code !== 'ok' || !envelope.data) {
    clearSession()
    return false
  }
  updateSessionTokens(envelope.data as TokenResponse)
  return true
}

export function refreshSession(): Promise<boolean> {
  if (!refreshInFlight) {
    refreshInFlight = performRefresh().finally(() => {
      refreshInFlight = null
    })
  }
  return refreshInFlight
}

export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  let response: Response
  try {
    response = await send(path, options)
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      throw error
    }
    throw new ApiError(0, 'network_error', '网络请求失败', '')
  }

  const apiSensitive = options.auth !== false
  async function expectedUnauthorized(candidate: Response): Promise<boolean> {
    if (candidate.status !== 401 || !options.expectedUnauthorizedMessage) return false
    const envelope = asEnvelope(await readJson(candidate.clone()))
    return envelope?.message === options.expectedUnauthorizedMessage
  }
  if (response.status === 401 && apiSensitive && options.retryOn401 !== false && !(await expectedUnauthorized(response))) {
    const refreshed = await refreshSession()
    if (refreshed) {
      response = await send(path, options)
    }
  }

  const payload = await readJson(response)
  const envelope = asEnvelope(payload)

  if (!response.ok || (envelope && envelope.code !== 'ok')) {
    if (response.status === 401 && apiSensitive && (!options.expectedUnauthorizedMessage || envelope?.message !== options.expectedUnauthorizedMessage)) {
      clearSession()
    }
    throw new ApiError(
      response.status,
      envelope?.code ?? 'request_failed',
      envelope?.message ?? response.statusText ?? '请求失败',
      envelope?.requestId ?? '',
      envelope?.errors ?? [],
    )
  }

  if (envelope) {
    return envelope.data as T
  }
  return payload as T
}
