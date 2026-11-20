import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, createApiClient, getErrorMessage } from '../api-client'

describe('createApiClient & single-flight 401 refresh', () => {
  afterEach(() => {
    window.localStorage.clear()
    vi.restoreAllMocks()
  })

  it('keeps access token in memory only and deduplicates concurrent 401 refreshes', async () => {
    const fetchMock = vi.fn<typeof fetch>()
    vi.stubGlobal('fetch', fetchMock)

    const client = createApiClient({
      baseUrl: '/api',
      refreshStorageKey: 'test.refresh_token',
    })
    client.setTokenPair({
      access_token: 'old-access',
      refresh_token: 'old-refresh',
      access_expires_at: '2026-12-31T00:00:00Z',
      refresh_expires_at: '2027-01-07T00:00:00Z',
    })

    // Access token must NEVER be written to localStorage or sessionStorage.
    expect(window.localStorage.getItem('test.refresh_token')).toBe('old-refresh')
    expect(Object.values(window.localStorage)).not.toContain('old-access')
    expect(Object.values(window.sessionStorage)).not.toContain('old-access')

    let refreshCalls = 0
    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input)
      const headers = (init?.headers ?? {}) as Record<string, string>
      if (url === '/api/auth/refresh') {
        refreshCalls++
        return new Response(
          JSON.stringify({
            code: 'ok',
            message: 'ok',
            data: {
              access_token: 'new-access',
              refresh_token: 'new-refresh',
              access_expires_at: '2026-12-31T01:00:00Z',
              refresh_expires_at: '2027-01-07T01:00:00Z',
            },
            errors: [],
            request_id: 'req-refresh',
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }

      if (headers.Authorization === 'Bearer old-access') {
        return new Response(
          JSON.stringify({
            code: 'unauthenticated',
            message: 'expired',
            data: null,
            errors: [],
            request_id: 'req-401',
          }),
          { status: 401, headers: { 'Content-Type': 'application/json' } },
        )
      }

      return new Response(
        JSON.stringify({
          code: 'ok',
          message: 'ok',
          data: { okPath: url },
          errors: [],
          request_id: 'req-ok',
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      )
    })

    const [r1, r2, r3] = await Promise.all([
      client.request<{ okPath: string }>('/workspaces'),
      client.request<{ okPath: string }>('/providers'),
      client.request<{ okPath: string }>('/admins/me'),
    ])

    expect(refreshCalls).toBe(1)
    expect(r1.okPath).toBe('/api/workspaces')
    expect(r2.okPath).toBe('/api/providers')
    expect(r3.okPath).toBe('/api/admins/me')
    expect(client.getAccessToken()).toBe('new-access')
    expect(window.localStorage.getItem('test.refresh_token')).toBe('new-refresh')
  })

  it('clears tokens and triggers onUnauthorized when refresh fails', async () => {
    const fetchMock = vi.fn<typeof fetch>()
    vi.stubGlobal('fetch', fetchMock)

    const onUnauth = vi.fn()
    const client = createApiClient({
      baseUrl: '/api',
      refreshStorageKey: 'test.refresh_fail',
    })
    client.setUnauthorizedHandler(onUnauth)
    client.setTokenPair({
      access_token: 'expired-access',
      refresh_token: 'expired-refresh',
      access_expires_at: '2026-12-31T00:00:00Z',
      refresh_expires_at: '2027-01-07T00:00:00Z',
    })

    fetchMock.mockImplementation(async () =>
      new Response(
        JSON.stringify({
          code: 'unauthenticated',
          message: 'session revoked',
          data: null,
          errors: [],
          request_id: 'req-dead',
        }),
        { status: 401, headers: { 'Content-Type': 'application/json' } },
      ),
    )

    await expect(client.request('/admins/me')).rejects.toBeInstanceOf(ApiError)
    expect(onUnauth).toHaveBeenCalledTimes(1)
    expect(client.getAccessToken()).toBeNull()
    expect(window.localStorage.getItem('test.refresh_fail')).toBeNull()
  })

  it('maps 428 and 422 domain invariants with request_id preserved', () => {
    const err428 = new ApiError({
      status: 428,
      code: 'second_factor_required',
      message: 'second factor verification required',
      requestId: 'req-428-id',
      isAuthFlow: true,
    })
    expect(err428.isSecondFactorRequired).toBe(true)
    expect(getErrorMessage(err428)).toContain('两步验证')

    const errOwner = new ApiError({
      status: 422,
      code: 'unprocessable_entity',
      message: 'workspace must retain at least one owner',
      requestId: 'req-422-owner',
    })
    expect(getErrorMessage(errOwner)).toContain('owner')
    expect(errOwner.requestId).toBe('req-422-owner')
  })
})
