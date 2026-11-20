import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TooltipProvider } from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import { ModelsPage } from '../models-page'

function renderPage() {
  const qc = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  })
  return render(
    <MemoryRouter initialEntries={['/models']}>
      <QueryClientProvider client={qc}>
        <TooltipProvider>
          <ModelsPage />
        </TooltipProvider>
      </QueryClientProvider>
    </MemoryRouter>,
  )
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('ModelsPage', () => {
  it('groups routes into ascending priority buckets and sends explicit null max_concurrency when unlimited', async () => {
    vi.spyOn(adminApi, 'listModelGroups').mockResolvedValue({
      items: [
        {
          id: 'mg-1',
          name: 'flagship',
          description: 'Primary group',
          routing_strategy: 'priority_weighted',
          status: 'active',
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      ],
      limit: 50,
      offset: 0,
      has_more: false,
    })

    vi.spyOn(adminApi, 'getModelGroup').mockResolvedValue({
      id: 'mg-1',
      name: 'flagship',
      description: 'Primary group',
      routing_strategy: 'priority_weighted',
      status: 'active',
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    })

    vi.spyOn(adminApi, 'listDownstreamModels').mockResolvedValue([
      {
        id: 'dm-1',
        model_group_id: 'mg-1',
        name: 'gpt-4o',
        display_name: 'GPT-4o',
        capabilities: { text: true, streaming: true },
        status: 'active',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
    ])

    vi.spyOn(adminApi, 'getDownstreamModel').mockResolvedValue({
      id: 'dm-1',
      model_group_id: 'mg-1',
      name: 'gpt-4o',
      display_name: 'GPT-4o',
      capabilities: { text: true, streaming: true },
      status: 'active',
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    })

    vi.spyOn(adminApi, 'listProviders').mockResolvedValue({
      items: [
        {
          id: 'prov-1',
          name: 'OpenAI Primary',
          base_url: 'https://api.openai.com',
          has_credential: true,
          status: 'active',
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      ],
      limit: 100,
      offset: 0,
      has_more: false,
    })

    vi.spyOn(adminApi, 'listProviderModels').mockResolvedValue([
      {
        id: 'pm-1',
        provider_id: 'prov-1',
        upstream_model: 'gpt-4o-2024-11-20',
        protocol: 'openai_chat',
        capabilities: { text: true, streaming: true },
        status: 'active',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
    ])

    vi.spyOn(adminApi, 'listRoutes').mockResolvedValue([
      {
        id: 'rt-1',
        downstream_model_id: 'dm-1',
        provider_model_id: 'pm-1',
        priority: 1,
        weight: 50,
        max_concurrency: null,
        status: 'active',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
      {
        id: 'rt-0',
        downstream_model_id: 'dm-1',
        provider_model_id: 'pm-1',
        priority: 0,
        weight: 100,
        max_concurrency: 16,
        status: 'active',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
    ])

    vi.spyOn(adminApi, 'getRoute').mockResolvedValue({
      id: 'rt-0',
      downstream_model_id: 'dm-1',
      provider_model_id: 'pm-1',
      priority: 0,
      weight: 100,
      max_concurrency: 16,
      status: 'active',
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    })

    const updateRouteSpy = vi.spyOn(adminApi, 'updateRoute').mockResolvedValue({
      id: 'rt-0',
      downstream_model_id: 'dm-1',
      provider_model_id: 'pm-1',
      priority: 0,
      weight: 100,
      max_concurrency: null,
      status: 'active',
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:01:00Z',
    })

    renderPage()

    const bucket0 = await screen.findByText('优先级 Bucket #0')
    const bucket1 = await screen.findByText('优先级 Bucket #1')
    expect(bucket0.compareDocumentPosition(bucket1) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(await screen.findByText('16 并发')).toBeInTheDocument()

    fireEvent.click(screen.getAllByRole('button', { name: '编辑' })[0]!)
    expect(await screen.findByText('编辑路由规则')).toBeInTheDocument()

    // Toggle max_concurrency off -> sends explicit null
    const limitSwitch = await screen.findByRole('switch', { name: '启用最大并发限制' })
    fireEvent.click(limitSwitch)
    fireEvent.click(screen.getByRole('button', { name: '保存修改' }))

    await waitFor(() =>
      expect(updateRouteSpy).toHaveBeenCalledWith('rt-0', {
        priority: 0,
        weight: 100,
        max_concurrency: null,
        status: 'active',
      }),
    )
  })
})
