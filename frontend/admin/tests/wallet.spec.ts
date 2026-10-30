import { expect, test } from '@playwright/test'
import { pageResult, respond, startAdmin } from './fixtures'

const workspace = {
  id: 'workspace-1', name: '测试工作区', slug: 'test-workspace', status: 'active',
  createdAt: '2026-12-01T00:00:00Z', updatedAt: '2026-12-01T00:00:00Z',
}
const wallet = {
  id: 'wallet-1', workspaceId: workspace.id, currency: 'CNY', status: 'active',
  balance: '100', version: 1,
  createdAt: workspace.createdAt, updatedAt: workspace.updatedAt,
}

test('credit adjustment immediately updates displayed wallet balance', async ({ page }) => {
  await startAdmin(page, '/workspaces/workspace-1?tab=wallet', async (route, url) => {
    if (url.pathname.endsWith('/wallet/adjustments')) {
      await respond(route, { ...wallet, balance: '110.00000000', version: 2 })
    } else if (url.pathname.endsWith('/wallet')) {
      await respond(route, wallet)
    } else if (url.pathname.endsWith('/workspaces/workspace-1')) {
      await respond(route, workspace)
    } else {
      await respond(route, pageResult([]))
    }
  })

  await expect(page.getByText(/100\.00/)).toBeVisible()
  await page.getByRole('button', { name: '调整余额' }).click()
  await page.getByLabel('金额', { exact: true }).fill('10')
  await page.getByRole('button', { name: '提交调整' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.getByText('本次调账已生效')).toBeVisible()
  await expect(page.getByText(/110\.00/)).toBeVisible()
})

test('manual refresh fetches latest realtime wallet balance', async ({ page }) => {
  let balance = '100.00000000'
  await startAdmin(page, '/workspaces/workspace-1?tab=wallet', async (route, url) => {
    if (url.pathname.endsWith('/wallet')) {
      await respond(route, { ...wallet, balance })
    } else if (url.pathname.endsWith('/workspaces/workspace-1')) {
      await respond(route, workspace)
    } else {
      await respond(route, pageResult([]))
    }
  })

  await expect(page.getByText(/100\.00/)).toBeVisible()
  balance = '92.50000000'
  await page.getByRole('button', { name: '刷新余额' }).click()
  await expect(page.getByText(/92\.50/)).toBeVisible()
})
