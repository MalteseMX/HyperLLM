import { expect, test } from '@playwright/test'
import { pageResult, respond, startAdmin } from './fixtures'

for (const path of ['/users', '/admins', '/workspaces', '/providers', '/catalog/model-groups', '/audit-logs']) {
  test(`${path} keeps a way back from an empty trailing page`, async ({ page }) => {
    await startAdmin(page, path, async (route, url) => {
      const offset = Number(url.searchParams.get('offset') ?? 0)
      const limit = Number(url.searchParams.get('limit') ?? 25)
      const items = offset === 0 ? Array.from({ length: 25 }, (_, index) => ({
        id: `resource-${index}`, email: `user-${index}@example.com`, displayName: `用户 ${index}`,
        name: `资源 ${index}`, slug: `resource-${index}`, status: 'active', role: 'admin',
        baseUrl: 'https://example.com/v1', hasCredential: false, routingStrategy: 'priority',
        createdAt: '2026-12-01T00:00:00Z', updatedAt: '2026-12-01T00:00:00Z',
        actorType: 'admin', actorId: null, action: 'test.action', objectType: 'provider',
        objectId: null, workspaceId: null, before: null, after: null, requestId: null,
      })) : []
      await respond(route, pageResult(items, offset, limit))
    })
    await expect(page.getByRole('row')).toHaveCount(26)
    await page.getByRole('button', { name: '下一页' }).click()
    await expect(page.getByRole('button', { name: '上一页' })).toBeEnabled()
    await expect(page.getByRole('button', { name: '下一页' })).toBeDisabled()
    await expect(page.getByText('这一页没有记录', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: '上一页' }).click()
    await expect(page.getByRole('row')).toHaveCount(26)
  })
}
