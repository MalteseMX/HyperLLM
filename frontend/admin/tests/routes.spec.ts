import { expect, test } from '@playwright/test'
import { fail, pageResult, respond, startAdmin } from './fixtures'

const dates = { createdAt: '2026-12-01T00:00:00Z', updatedAt: '2026-12-01T00:00:00Z' }
const providers = ['ready', 'unrelated'].map((id) => ({
  id, name: id === 'ready' ? '可用供应商' : '其他供应商', baseUrl: 'https://example.com',
  status: 'active', hasCredential: true, ...dates,
}))
const model = { id: 'provider-model', providerId: 'ready', upstreamModel: 'test-model', protocol: 'openai_chat', capabilities: null, status: 'active', ...dates }

for (const selectedFails of [false, true]) {
  test(`route selection handles ${selectedFails ? 'selected model errors' : 'unrelated model requests'}`, async ({ page }) => {
    let failSelected = selectedFails
    await startAdmin(page, '/catalog/downstream-models/downstream', async (route, url) => {
      if (url.pathname.endsWith('/downstream-models/downstream')) {
        await respond(route, { id: 'downstream', modelGroupId: 'group', modelKey: 'chat', displayName: 'Chat', capabilities: null, status: 'active', ...dates })
      } else if (url.pathname.endsWith('/routes')) {
        await respond(route, [])
      } else if (url.pathname.endsWith('/providers')) {
        await respond(route, pageResult(providers))
      } else if (url.pathname.endsWith('/providers/ready/models')) {
        if (failSelected) await fail(route, '供应商模型查询失败')
        else await respond(route, [model])
      } else if (url.pathname.endsWith('/providers/unrelated/models')) {
        await fail(route, '其他供应商暂时不可用')
      } else {
        await respond(route, null)
      }
    })
    await page.getByRole('button', { name: '新建路由', exact: true }).first().click()
    const provider = page.getByRole('combobox', { name: '供应商', exact: true })
    await expect(provider).toBeEnabled()
    await provider.click()
    await page.getByRole('option', { name: '可用供应商', exact: true }).click()
    if (selectedFails) {
      const error = page.getByRole('alert').filter({ hasText: '供应商模型查询失败' })
      await expect(error).toBeVisible()
      await expect(error).toContainText('test-request')
      await expect(page.getByText('该供应商没有模型', { exact: true })).toHaveCount(0)
      failSelected = false
      await error.getByRole('button', { name: '重试', exact: true }).click()
    }
    const models = page.getByRole('combobox', { name: '供应商模型', exact: true })
    await expect(models).toBeEnabled()
    await models.click()
    await expect(page.getByRole('option', { name: /test-model/ })).toBeVisible()
  })
}
