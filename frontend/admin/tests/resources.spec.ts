import { expect, test } from '@playwright/test'
import { fail, pageResult, respond, startAdmin } from './fixtures'

const dates = { createdAt: '2026-12-01T00:00:00Z', updatedAt: '2026-12-01T00:00:00Z' }
const users = Array.from({ length: 201 }, (_, index) => ({
  id: `user-${index}`, email: `person-${index}@example.com`, displayName: `用户 ${index}`,
  status: 'active', ...dates,
}))

test('workspace owner options include later pages and support keyboard search', async ({ page }) => {
  let ownerId: string | undefined
  await startAdmin(page, '/workspaces', async (route, url) => {
    if (url.pathname.endsWith('/users')) {
      const offset = Number(url.searchParams.get('offset') ?? 0)
      const limit = Number(url.searchParams.get('limit') ?? 25)
      await respond(route, pageResult(users.slice(offset, offset + limit), offset, limit))
    } else if (url.pathname.endsWith('/workspaces') && route.request().method() === 'POST') {
      ownerId = route.request().postDataJSON().ownerUserId
      await respond(route, { id: 'workspace', name: '新工作区', slug: 'workspace', status: 'active', ...dates })
    } else {
      await respond(route, pageResult([]))
    }
  })
  await page.getByRole('button', { name: '新建工作区', exact: true }).first().click()
  const sheet = page.getByRole('dialog', { name: '新建工作区', exact: true })
  const owner = sheet.getByRole('combobox', { name: '所有者', exact: true })
  await expect(owner).toBeEnabled()
  await owner.fill('person-200@')
  await expect(page.getByRole('option', { name: 'person-200@example.com', exact: true })).toBeVisible()
  await owner.press('ArrowDown')
  await owner.press('Enter')
  await expect(owner).toHaveValue('person-200@example.com')
  await sheet.getByLabel('名称', { exact: true }).fill('新工作区')
  await sheet.getByLabel('slug', { exact: true }).fill('workspace')
  await sheet.getByRole('button', { name: '创建', exact: true }).click()
  await expect.poll(() => ownerId).toBe('user-200')
})

test('resource option failures display a retry action', async ({ page }) => {
  let unavailable = true
  await startAdmin(page, '/workspaces', async (route, url) => {
    if (url.pathname.endsWith('/users')) {
      if (unavailable) await fail(route, '用户候选集加载失败')
      else await respond(route, pageResult([users[200]]))
    } else {
      await respond(route, pageResult([]))
    }
  })
  await page.getByRole('button', { name: '新建工作区', exact: true }).first().click()
  const error = page.getByRole('alert').filter({ hasText: '用户候选集加载失败' })
  await expect(error).toBeVisible()
  await expect(error).toContainText('test-request')
  unavailable = false
  await error.getByRole('button', { name: '重试', exact: true }).click()
  const owner = page.getByRole('combobox', { name: '所有者', exact: true })
  await expect(owner).toBeEnabled()
  await owner.fill('user-200')
  await page.getByRole('option', { name: 'person-200@example.com', exact: true }).click()
  await expect(owner).toHaveValue('person-200@example.com')
})

test('audit workspace and actor filters include resources beyond the first page', async ({ page }) => {
  const selectedWorkspaces: string[] = []
  const selectedActors: string[] = []
  await startAdmin(page, '/audit-logs', async (route, url) => {
    const offset = Number(url.searchParams.get('offset') ?? 0)
    const limit = Number(url.searchParams.get('limit') ?? 25)
    if (url.pathname.endsWith('/workspaces')) {
      const workspaces = users.map((_, index) => ({ id: `workspace-${index}`, name: `工作区 ${index}`, slug: `workspace-${index}`, status: 'active', ...dates }))
      await respond(route, pageResult(workspaces.slice(offset, offset + limit), offset, limit))
    } else if (url.pathname.endsWith('/admins') || url.pathname.endsWith('/users')) {
      await respond(route, pageResult(users.slice(offset, offset + limit), offset, limit))
    } else {
      if (url.searchParams.has('workspace_id')) selectedWorkspaces.push(url.searchParams.get('workspace_id')!)
      if (url.searchParams.has('actor_id')) selectedActors.push(url.searchParams.get('actor_id')!)
      await respond(route, pageResult([]))
    }
  })
  const workspace = page.getByRole('combobox', { name: '工作区', exact: true })
  await expect(workspace).toBeEnabled()
  await workspace.fill('workspace-200')
  await page.getByRole('option', { name: '工作区 200', exact: true }).click()
  await expect.poll(() => selectedWorkspaces.at(-1)).toBe('workspace-200')
  await page.getByRole('button', { name: '重置筛选', exact: true }).first().click()
  await page.getByRole('combobox', { name: '操作者类型', exact: true }).click()
  await page.getByRole('option', { name: '管理员', exact: true }).click()
  const actor = page.getByRole('combobox', { name: '操作者', exact: true })
  await expect(actor).toBeEnabled()
  await actor.fill('user-200')
  await page.getByRole('option', { name: 'person-200@example.com', exact: true }).click()
  await expect.poll(() => selectedActors.at(-1)).toBe('user-200')
})

test('route provider options include later pages and model search', async ({ page }) => {
  const providers = users.map((_, index) => ({ id: `provider-${index}`, name: `供应商 ${index}`, baseUrl: 'https://example.com', hasCredential: false, status: 'active', ...dates }))
  await startAdmin(page, '/catalog/downstream-models/downstream', async (route, url) => {
    if (url.pathname.endsWith('/downstream-models/downstream')) {
      await respond(route, { id: 'downstream', modelGroupId: 'group', modelKey: 'chat', displayName: 'Chat', capabilities: null, status: 'active', ...dates })
    } else if (url.pathname.endsWith('/providers')) {
      const offset = Number(url.searchParams.get('offset') ?? 0)
      const limit = Number(url.searchParams.get('limit') ?? 25)
      await respond(route, pageResult(providers.slice(offset, offset + limit), offset, limit))
    } else if (url.pathname.endsWith('/providers/provider-200/models')) {
      await respond(route, [{ id: 'model-200', providerId: 'provider-200', upstreamModel: 'tail-model', protocol: 'openai_chat', capabilities: null, status: 'active', ...dates }])
    } else {
      await respond(route, [])
    }
  })
  await page.getByRole('button', { name: '新建路由', exact: true }).first().click()
  const provider = page.getByRole('combobox', { name: '供应商', exact: true })
  await expect(provider).toBeEnabled()
  await provider.fill('provider-200')
  await page.getByRole('option', { name: '供应商 200', exact: true }).click()
  const models = page.getByRole('combobox', { name: '供应商模型', exact: true })
  await expect(models).toBeEnabled()
  await models.fill('tail-model')
  await page.getByRole('option', { name: /tail-model/ }).click()
  await expect(models).toHaveValue(/tail-model/)
})
