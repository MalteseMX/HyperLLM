export interface FieldError {
  field: string
  code: string
  message: string
}

export interface APIEnvelope<T> {
  code: string
  message: string
  data: T
  errors: FieldError[]
  request_id: string
}

export interface PageResult<T> {
  items: T[]
  limit: number
  offset: number
  has_more: boolean
}

export interface TokenResponseDTO {
  access_token: string
  refresh_token: string
  access_expires_at: string
  refresh_expires_at: string
}

export interface TOTPSetupDTO {
  secret: string
  otpauth_uri: string
}

export interface RecoveryCodesDTO {
  codes: string[]
}

export class ApiError extends Error {
  status: number
  code: string
  errors: FieldError[]
  requestId: string
  isAuthFlow: boolean

  constructor(options: {
    status: number
    code: string
    message: string
    errors?: FieldError[]
    requestId?: string
    isAuthFlow?: boolean
  }) {
    super(options.message || `请求失败（HTTP ${options.status}）`)
    this.name = 'ApiError'
    this.status = options.status
    this.code = options.code
    this.errors = options.errors ?? []
    this.requestId = options.requestId ?? ''
    this.isAuthFlow = options.isAuthFlow ?? false
  }

  get isSecondFactorRequired(): boolean {
    return this.status === 428 || this.code === 'second_factor_required'
  }
}

export function getRequestIDFromError(err: unknown): string {
  if (err instanceof ApiError && err.requestId) {
    return err.requestId
  }
  return ''
}

export function getErrorMessage(err: unknown): string {
  if (!(err instanceof ApiError)) {
    if (err instanceof Error && err.message.trim()) {
      return err.message
    }
    return '网络请求失败，请检查服务连接后重试'
  }

  const raw = err.message.toLowerCase()
  if (err.isSecondFactorRequired) {
    return '当前账号已开启两步验证，请输入 6 位动态码或一次性恢复码'
  }

  if (err.status === 422 || err.code === 'unprocessable_entity') {
    if (raw.includes('at least one owner')) {
      return '操作被拒绝：每个工作区必须至少保留 1 名所有者（owner）'
    }
    if (raw.includes('at least one active super_admin')) {
      return '操作被拒绝：平台必须至少保留 1 名活跃超级管理员（super_admin）'
    }
    if (raw.includes('mutually exclusive')) {
      return '筛选冲突：按工作区筛选与按操作者筛选不能同时使用'
    }
    return err.message || '业务规则校验未通过，无法执行此操作'
  }

  switch (err.code) {
    case 'validation_failed':
      if (err.errors.length > 0) {
        return err.errors[0].message || '请求参数校验失败，请检查填写内容'
      }
      return err.message || '请求参数校验失败，请检查填写内容'
    case 'unauthenticated':
      return err.isAuthFlow
        ? '邮箱、密码或二步验证码不正确，或账号已锁定/停用'
        : '登录会话已失效，请重新登录'
    case 'forbidden':
      return '当前账号权限不足，无法执行该操作'
    case 'not_found':
      return err.message || '目标资源不存在或已被清理'
    case 'conflict':
      if (raw.includes('totp')) {
        return '两步验证已处于开启状态，无法重复初始化'
      }
      return '数据冲突：同名标识、邮箱或关联组合已存在'
    case 'service_unavailable':
      return '后端依赖服务暂不可用（ClickHouse / RustFS / 密钥配置未就绪），请稍后重试'
    case 'internal_error':
      return '服务器发生内部错误，请携带 request_id 联系运维排查'
  }

  if (err.status === 401) {
    return err.isAuthFlow ? '认证失败，请核对凭据或锁定状态' : '会话已过期，请重新登录'
  }
  if (err.status === 403) return '权限不足，拒绝访问'
  if (err.status === 404) return '未找到目标资源'
  if (err.status === 409) return '唯一约束冲突，请更换名称或标识'
  if (err.status === 503) return '依赖服务暂不可用，请稍后再试'
  if (err.status >= 500) return '服务内部异常，请稍后重试'
  return err.message || `请求失败（HTTP ${err.status}）`
}

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  auth?: boolean
  body?: unknown
  query?: Record<string, string | number | boolean | undefined | null>
  signal?: AbortSignal
}

export interface ApiClientConfig {
  /** Base path prefix for API calls, e.g. "/api" */
  baseUrl?: string
  /** localStorage key for persisting only the refresh token (never access token). */
  refreshStorageKey: string
  /** Endpoint path for token refresh relative to baseUrl (default "/auth/refresh"). */
  refreshPath?: string
}

export interface ApiClient {
  request: <T>(path: string, options?: RequestOptions) => Promise<T>
  hasStoredRefreshToken: () => boolean
  getAccessToken: () => string | null
  setTokenPair: (pair: TokenResponseDTO) => void
  clearSession: () => void
  refreshSession: () => Promise<boolean>
  setUnauthorizedHandler: (handler: (() => void) | null) => void
}

function buildUrl(
  baseUrl: string,
  path: string,
  query?: Record<string, string | number | boolean | undefined | null>,
): string {
  const normalizedBase = baseUrl.replace(/\/+$/, '')
  const normalizedPath = path.startsWith('/') ? path : `/${path}`
  const full = `${normalizedBase}${normalizedPath}`
  if (!query) {
    return full
  }
  const params = new URLSearchParams()
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== null && String(v).trim() !== '') {
      params.set(k, String(v))
    }
  }
  const qs = params.toString()
  return qs ? `${full}?${qs}` : full
}

export function createApiClient(config: ApiClientConfig): ApiClient {
  const baseUrl = config.baseUrl ?? '/api'
  const refreshPath = config.refreshPath ?? '/auth/refresh'

  // Access token is strictly confined to module memory (never localStorage/sessionStorage).
  let accessToken: string | null = null
  let refreshInFlight: Promise<string | null> | null = null
  let unauthorizedHandler: (() => void) | null = null

  const readRefreshToken = (): string | null => {
    try {
      return window.localStorage.getItem(config.refreshStorageKey)
    } catch {
      return null
    }
  }

  const writeRefreshToken = (token: string | null): void => {
    try {
      if (token) {
        window.localStorage.setItem(config.refreshStorageKey, token)
      } else {
        window.localStorage.removeItem(config.refreshStorageKey)
      }
    } catch {
      // Ignore storage access errors in private mode.
    }
  }

  const clearSession = (): void => {
    accessToken = null
    writeRefreshToken(null)
  }

  const setTokenPair = (pair: TokenResponseDTO): void => {
    accessToken = pair.access_token
    writeRefreshToken(pair.refresh_token)
  }

  const performRawFetch = async (
    path: string,
    options: RequestOptions,
    overrideBearer?: string | null,
  ): Promise<{ response: Response; envelope: APIEnvelope<unknown> | null; requestId: string }> => {
    const { method = 'GET', auth = true, body, query, signal } = options
    const url = buildUrl(baseUrl, path, query)

    const headers: Record<string, string> = {
      Accept: 'application/json',
    }
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json'
    }
    if (auth) {
      const token = overrideBearer !== undefined ? overrideBearer : accessToken
      if (token) {
        headers.Authorization = `Bearer ${token}`
      }
    }

    const response = await fetch(url, {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
      signal,
    })

    const headerReqId = response.headers.get('X-Request-Id') ?? ''
    const contentType = response.headers.get('content-type') ?? ''
    let envelope: APIEnvelope<unknown> | null = null
    if (contentType.includes('application/json')) {
      try {
        envelope = (await response.json()) as APIEnvelope<unknown>
      } catch {
        envelope = null
      }
    }
    return {
      response,
      envelope,
      requestId: envelope?.request_id || headerReqId,
    }
  }

  // Single-flight refresh promise deduplicates boot StrictMode calls and concurrent 401 retries.
  const runSingleFlightRefresh = async (): Promise<string | null> => {
    if (refreshInFlight) {
      return refreshInFlight
    }
    const refreshToken = readRefreshToken()
    if (!refreshToken) {
      clearSession()
      return null
    }

    refreshInFlight = (async () => {
      try {
        const { response, envelope } = await performRawFetch(refreshPath, {
          method: 'POST',
          auth: false,
          body: { refresh_token: refreshToken },
        })
        if (!response.ok || !envelope || !envelope.data || typeof envelope.data !== 'object') {
          clearSession()
          return null
        }
        const pair = envelope.data as TokenResponseDTO
        if (!pair.access_token || !pair.refresh_token) {
          clearSession()
          return null
        }
        setTokenPair(pair)
        return pair.access_token
      } catch {
        clearSession()
        return null
      } finally {
        refreshInFlight = null
      }
    })()

    return refreshInFlight
  }

  const request = async <T>(path: string, options: RequestOptions = {}): Promise<T> => {
    const auth = options.auth ?? true
    const firstToken = accessToken
    let result = await performRawFetch(path, options, firstToken)

    if (auth && result.response.status === 401) {
      if (accessToken && accessToken !== firstToken) {
        result = await performRawFetch(path, options, accessToken)
      } else if (readRefreshToken()) {
        const nextToken = await runSingleFlightRefresh()
        if (nextToken) {
          result = await performRawFetch(path, options, nextToken)
        } else {
          clearSession()
          unauthorizedHandler?.()
        }
      } else {
        clearSession()
        unauthorizedHandler?.()
      }
    }

    const { response, envelope, requestId } = result
    if (!response.ok) {
      throw new ApiError({
        status: response.status,
        code: envelope?.code ?? '',
        message: envelope?.message ?? '',
        errors: envelope?.errors ?? [],
        requestId,
        isAuthFlow: !auth,
      })
    }

    if (response.status === 204 || !envelope) {
      return undefined as T
    }
    return envelope.data as T
  }

  return {
    request,
    hasStoredRefreshToken: () => Boolean(readRefreshToken()),
    getAccessToken: () => accessToken,
    setTokenPair,
    clearSession,
    refreshSession: async () => {
      if (accessToken) {
        return true
      }
      const next = await runSingleFlightRefresh()
      return Boolean(next)
    },
    setUnauthorizedHandler: (handler) => {
      unauthorizedHandler = handler
    },
  }
}
