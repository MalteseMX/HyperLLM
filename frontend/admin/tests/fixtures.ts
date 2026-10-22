import type { Page, Route } from '@playwright/test'

export const admin = {
  id: 'admin-1',
  email: 'admin@example.com',
  displayName: '测试管理员',
  role: 'admin',
  status: 'active',
  totpEnabled: true,
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
}

export const tokens = {
  tokenType: 'Bearer',
  accessToken: 'test-access',
  refreshToken: 'test-refresh',
  accessExpiresAt: '2099-01-01T00:00:00Z',
  refreshExpiresAt: '2099-02-01T00:00:00Z',
}

export function pageResult<T>(items: T[], offset = 0, limit = 25) {
  return { items, offset, limit, total: null }
}

export async function respond(route: Route, data: unknown) {
  await route.fulfill({ json: { code: 'ok', message: 'ok', data, requestId: 'test-request' } })
}

export async function fail(route: Route, message: string, status = 503, code = 'service_unavailable') {
  await route.fulfill({ status, json: { code, message, requestId: 'test-request', errors: [] } })
}

export async function mockApi(page: Page, handler: (route: Route, url: URL) => Promise<void>) {
  await page.route('**/api/v1/admin/**', async (route) => {
    const url = new URL(route.request().url())
    if (url.pathname.endsWith('/auth/refresh')) {
      await respond(route, tokens)
    } else if (url.pathname.endsWith('/admins/me')) {
      await respond(route, admin)
    } else {
      await handler(route, url)
    }
  })
}

export async function startAdmin(page: Page, path: string, handler: (route: Route, url: URL) => Promise<void>) {
  await page.addInitScript(() => {
    window.localStorage.setItem('hyperllm.admin.refresh-token', 'test-refresh')
  })
  await mockApi(page, handler)
  await page.goto(path)
}
