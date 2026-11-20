import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TooltipProvider } from '@hyperllm/shared'
import { consoleApi } from '@/lib/api/console'
import type { WorkspaceDTO } from '@/lib/types/console'
import { WorkspaceContext, type WorkspaceContextValue } from '@/stores/workspace-store'
import { RequestLogsPage } from '../request-logs-page'

const sampleWs: WorkspaceDTO = {
  id: 'ws-1',
  name: 'AI Lab',
  slug: 'ai-lab',
  status: 'active',
  zdr_enabled: true,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('Console ZDR RequestLogsPage', () => {
  it('displays desensitized telemetry without payload inspector or upstream channel leakage', async () => {
    vi.spyOn(consoleApi, 'listProjects').mockResolvedValue([
      {
        id: 'proj-1',
        workspace_id: 'ws-1',
        name: 'App Backend',
        slug: 'app-backend',
        status: 'active',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
    ])
    vi.spyOn(consoleApi, 'listRequestLogs').mockResolvedValue({
      items: [
        {
          request_id: 'req-zdr-999',
          occurred_at: '2026-01-01T12:00:00Z',
          workspace_id: 'ws-1',
          project_id: 'proj-1',
          api_key_id: 'key-1',
          inbound_protocol: 'openai_responses',
          upstream_protocol: 'anthropic_messages',
          model: 'gpt-4o',
          stream: true,
          status_code: 200,
          outcome: 'success',
          error_type: null,
          ttft_ms: 95,
          duration_ms: 820,
          input_tokens: 1500,
          output_tokens: 320,
          cache_read_tokens: 500,
          cache_write_tokens: 0,
          usage_source: 'provider',
          amount: '0.00425000',
          currency: 'USD',
          zdr: true,
          risk_flagged: false,
          retention_tier: 'zdr',
        },
      ],
      limit: 50,
      offset: 0,
      has_more: false,
    })

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wsCtx: WorkspaceContextValue = {
      workspaces: [sampleWs],
      isLoading: false,
      isError: false,
      error: null,
      refetchWorkspaces: async () => {},
      activeWorkspace: sampleWs,
      activeWorkspaceId: 'ws-1',
      setActiveWorkspaceId: vi.fn(),
      myRole: 'member',
      isOwner: false,
      canManage: false,
    }

    render(
      <MemoryRouter initialEntries={['/request-logs']}>
        <QueryClientProvider client={qc}>
          <TooltipProvider>
            <WorkspaceContext.Provider value={wsCtx}>
              <RequestLogsPage />
            </WorkspaceContext.Provider>
          </TooltipProvider>
        </QueryClientProvider>
      </MemoryRouter>,
    )

    expect(await screen.findByText('gpt-4o')).toBeInTheDocument()
    expect(screen.getByText('$0.00425')).toBeInTheDocument()
    expect(screen.getByText('App Backend')).toBeInTheDocument()

    // Click row -> opens telemetry drawer (NOT payload inspector)
    fireEvent.click(screen.getByText('gpt-4o'))
    expect(await screen.findByText('请求遥测详情')).toBeInTheDocument()
    expect(screen.queryByText(/归档原文/)).not.toBeInTheDocument()
  })

  it('exposes zero payload or archive endpoints on consoleApi', () => {
    const apiMethods = Object.keys(consoleApi).join(',')
    expect(apiMethods).not.toMatch(/payload|archive|provider|walletAdjustment|audit/i)
  })
})
