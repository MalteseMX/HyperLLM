import { expect, test } from '@playwright/test'
import { pageResult, respond, startAdmin } from './fixtures'

const dates = { createdAt: '2026-12-01T00:00:00Z', updatedAt: '2026-12-01T00:00:00Z' }
const created = { id: 'new-provider', name: 'AAA新供应商', baseUrl: 'https://new.example.com/v1', hasCredential: false, status: 'active', ...dates }

test('provider creation from a later page opens the created provider', async ({ page }) => {
  await startAdmin(page, '/providers', async (route, url) => {
    if (url.pathname.endsWith('/providers') && route.request().method() === 'POST') {
      await respond(route, created)
    } else if (url.pathname.endsWith('/providers/new-provider')) {
      await respond(route, created)
    } else if (url.pathname.endsWith('/models')) {
      await respond(route, [])
    } else {
      const offset = Number(url.searchParams.get('offset') ?? 0)
      const limit = Number(url.searchParams.get('limit') ?? 25)
      const providers = Array.from({ length: 25 }, (_, index) => ({
        ...created, id: `provider-${offset + index}`, name: `原有供应商 ${offset + index}`,
      }))
      await respond(route, pageResult(providers, offset, limit))
    }
  })
  await page.getByRole('button', { name: '下一页', exact: true }).click()
  await expect(page.getByRole('link', { name: '原有供应商 25', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '新建供应商', exact: true }).click()
  const sheet = page.getByRole('dialog', { name: '新建供应商', exact: true })
  await sheet.getByLabel('名称', { exact: true }).fill(created.name)
  await sheet.getByLabel('Base URL', { exact: true }).fill(created.baseUrl)
  await sheet.getByRole('button', { name: '创建', exact: true }).click()
  await expect(page).toHaveURL(/\/providers\/new-provider$/)
  await expect(page.getByRole('heading', { name: created.name, exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '新建模型', exact: true }).first()).toBeEnabled()
})
