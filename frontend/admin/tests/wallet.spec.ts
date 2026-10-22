import { expect, test } from '@playwright/test'
import { pageResult, respond, startAdmin } from './fixtures'

const workspace = {
  id: 'workspace-1', name: '测试工作区', slug: 'test-workspace', status: 'active',
  createdAt: '2026-12-01T00:00:00Z', updatedAt: '2026-12-01T00:00:00Z',
}
const wallet = {
  id: 'wallet-1', workspaceId: workspace.id, currency: 'CNY', status: 'active',
  balance: '100', version: 1, lastAppliedLedgerSeq: 100,
  createdAt: workspace.createdAt, updatedAt: workspace.updatedAt,
}
function entry(seq: number) {
  return {
    id: `ledger-${seq}`, seq, requestId: null, walletId: wallet.id, workspaceId: workspace.id,
    priceVersionId: null, kind: 'adjustment', direction: 'credit', heldAmount: '0', amount: '10',
    usageSource: 'reported', createdAt: workspace.createdAt,
    usage: { inputTokens: 0, outputTokens: 0, cacheReadTokens: 0, cacheWriteTokens: 0 },
  }
}

test('adjusting a wallet preserves unloaded ledger history', async ({ page }) => {
  let adjusted = false
  const cursors: number[] = []
  await startAdmin(page, '/workspaces/workspace-1?tab=wallet', async (route, url) => {
    if (url.pathname.endsWith('/wallet/adjustments')) {
      adjusted = true
      await respond(route, entry(101))
    } else if (url.pathname.endsWith('/ledger')) {
      const after = Number(url.searchParams.get('after_seq') ?? 0)
      cursors.push(after)
      const all = Array.from({ length: adjusted ? 101 : 100 }, (_, index) => entry(index + 1))
      const items = all.filter((item) => item.seq > after).slice(0, 50)
      await respond(route, { items, nextAfterSeq: items.at(-1)?.seq ?? null })
    } else if (url.pathname.endsWith('/wallet')) await respond(route, wallet)
    else if (url.pathname.endsWith('/workspaces/workspace-1')) await respond(route, workspace)
    else await respond(route, pageResult([]))
  })
  await expect(page.getByRole('row')).toHaveCount(51)
  await page.getByRole('button', { name: '调整余额' }).click()
  await page.getByLabel('金额', { exact: true }).fill('10')
  await page.getByRole('button', { name: '提交调整' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await page.getByRole('button', { name: '加载更多' }).click()
  await expect(page.getByRole('row')).toHaveCount(101)
  expect(cursors).toContain(50)
  expect(cursors).not.toContain(101)
  await page.getByRole('button', { name: '加载更多' }).click()
  await expect(page.getByRole('row')).toHaveCount(102)
})


test('wallet follows an adjustment until its balance is applied', async ({ page }) => {
  let adjusted = false
  let applied = false
  await startAdmin(page, '/workspaces/workspace-1?tab=wallet', async (route, url) => {
    if (url.pathname.endsWith('/wallet/adjustments')) {
      adjusted = true
      await respond(route, entry(101))
    } else if (url.pathname.endsWith('/ledger')) {
      await respond(route, { items: adjusted ? [entry(101)] : [], nextAfterSeq: null })
    } else if (url.pathname.endsWith('/wallet')) {
      await respond(route, applied ? { ...wallet, balance: '110', lastAppliedLedgerSeq: 101 } : wallet)
    } else if (url.pathname.endsWith('/workspaces/workspace-1')) await respond(route, workspace)
    else await respond(route, pageResult([]))
  })
  await page.getByRole('button', { name: '调整余额' }).click()
  await page.getByLabel('金额', { exact: true }).fill('10')
  await page.getByRole('button', { name: '提交调整' }).click()
  await expect(page.getByText('调账已提交，等待入账')).toBeVisible()
  applied = true
  await expect(page.getByText('本次调账已到账')).toBeVisible({ timeout: 10_000 })
  await expect(page.getByText(/110\.00/)).toBeVisible()
})

test('delayed adjustments keep progress visible and support manual refresh', async ({ page }) => {
  await page.clock.install()
  let applied = false
  await startAdmin(page, '/workspaces/workspace-1?tab=wallet', async (route, url) => {
    if (url.pathname.endsWith('/wallet/adjustments')) await respond(route, entry(101))
    else if (url.pathname.endsWith('/ledger')) await respond(route, { items: [], nextAfterSeq: null })
    else if (url.pathname.endsWith('/wallet')) await respond(route,
      applied ? { ...wallet, balance: '110', lastAppliedLedgerSeq: 101 } : wallet)
    else if (url.pathname.endsWith('/workspaces/workspace-1')) await respond(route, workspace)
    else await respond(route, pageResult([]))
  })
  await page.getByRole('button', { name: '调整余额' }).click()
  await page.getByLabel('金额', { exact: true }).fill('10')
  await page.getByRole('button', { name: '提交调整' }).click()
  await expect(page.getByText('调账已提交，等待入账')).toBeVisible()
  await page.clock.fastForward(61_000)
  await expect(page.getByText('入账时间较长', { exact: false })).toBeVisible()
  applied = true
  await page.getByRole('button', { name: '刷新余额' }).click()
  await expect(page.getByText('本次调账已到账')).toBeVisible()
})
