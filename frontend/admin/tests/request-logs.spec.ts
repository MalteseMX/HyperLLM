import { expect, test } from '@playwright/test'
import { pageResult, respond, startAdmin } from './fixtures'

const workspace = {
  id: 'workspace-1', name: '测试工作区', slug: 'test-workspace', status: 'active',
  createdAt: '2026-12-01T00:00:00Z', updatedAt: '2026-12-01T00:00:00Z',
}

const sampleLogs = [
  {
    requestId: '11111111-1111-1111-1111-111111111111',
    occurredAt: '2026-12-10T10:00:00Z',
    workspaceId: workspace.id,
    projectId: null,
    apiKeyId: null,
    walletId: null,
    inboundProtocol: 'anthropic_messages',
    upstreamProtocol: 'openai_chat',
    model: 'claude-sonnet',
    providerId: null,
    providerModel: 'gpt-5',
    stream: true,
    statusCode: 200,
    outcome: 'success',
    errorType: null,
    ttftMs: 42,
    durationMs: 1250,
    usage: { inputTokens: 1000, outputTokens: 250, cacheReadTokens: 800, cacheWriteTokens: 0 },
    usageSource: 'upstream',
    amount: '0.00450000',
    currency: 'USD',
  },
  {
    requestId: '22222222-2222-2222-2222-222222222222',
    occurredAt: '2026-12-10T09:50:00Z',
    workspaceId: workspace.id,
    projectId: null,
    apiKeyId: null,
    walletId: null,
    inboundProtocol: 'openai_chat',
    upstreamProtocol: 'openai_chat',
    model: 'gpt-5',
    providerId: null,
    providerModel: 'gpt-5',
    stream: false,
    statusCode: 502,
    outcome: 'error',
    errorType: 'upstream_error',
    ttftMs: 310,
    durationMs: 310,
    usage: { inputTokens: 0, outputTokens: 0, cacheReadTokens: 0, cacheWriteTokens: 0 },
    usageSource: null,
    amount: '0.00000000',
    currency: 'USD',
  },
]

test('request logs tab renders metadata, latency, tokens, cost and filters by model', async ({ page }) => {
  const seenModels: Array<string | null> = []
  await startAdmin(page, '/workspaces/workspace-1?tab=request-logs', async (route, url) => {
    if (url.pathname.endsWith('/request-logs')) {
      const model = url.searchParams.get('model')
      seenModels.push(model)
      const items = model ? sampleLogs.filter((item) => item.model === model) : sampleLogs
      await respond(route, { items, limit: 50, offset: 0, hasMore: false })
    } else if (url.pathname.endsWith('/workspaces/workspace-1')) {
      await respond(route, workspace)
    } else {
      await respond(route, pageResult([]))
    }
  })

  await expect(page.getByText('claude-sonnet')).toBeVisible()
  await expect(page.getByText('TTFT 42 ms')).toBeVisible()
  await expect(page.getByText('upstream_error')).toBeVisible()

  await page.getByLabel('模型').fill('gpt-5')
  await page.getByRole('button', { name: '查询' }).click()
  await expect(page.getByText('claude-sonnet')).toHaveCount(0)
  await expect(page.getByText('upstream_error')).toBeVisible()
  expect(seenModels).toContain('gpt-5')
})
