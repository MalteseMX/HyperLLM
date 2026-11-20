import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TooltipProvider } from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import { AuditLogsPage } from '../audit-logs-page'

function renderPage(initialEntry = '/audit-logs') {
  const qc = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  })
  return render(
    <MemoryRouter initialEntries={[initialEntry]}>
      <QueryClientProvider client={qc}>
        <TooltipProvider>
          <AuditLogsPage />
        </TooltipProvider>
      </QueryClientProvider>
    </MemoryRouter>,
  )
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('AuditLogsPage', () => {
  it('enforces mutually exclusive workspace_id vs actor_type+actor_id query modes', async () => {
    vi.spyOn(adminApi, 'listWorkspaces').mockResolvedValue({
      items: [
        {
          id: 'ws-99',
          name: 'Prod Workspace',
          slug: 'prod',
          status: 'active',
          zdr_enabled: false,
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      ],
      limit: 100,
      offset: 0,
      has_more: false,
    })

    const auditSpy = vi.spyOn(adminApi, 'listAuditLogs').mockResolvedValue({
      items: [
        {
          id: 'audit-1',
          workspace_id: 'ws-99',
          actor_admin_id: 'adm-1',
          actor_user_id: null,
          action: 'adjust',
          object_type: 'wallet',
          object_id: 'w-1',
          before_json: { balance: '10.00' },
          after_json: { balance: '25.00' },
          ip: '127.0.0.1',
          created_at: '2026-01-01T08:00:00Z',
        },
      ],
      limit: 50,
      offset: 0,
      has_more: false,
    })

    renderPage()

    await waitFor(() => expect(auditSpy).toHaveBeenCalledWith({ limit: 50, offset: 0 }))

    // Switch to workspace mode -> must pass workspace_id and NOT actor_type/actor_id
    fireEvent.click(screen.getByRole('tab', { name: '按工作区' }))
    await waitFor(() =>
      expect(auditSpy).toHaveBeenLastCalledWith({
        workspace_id: 'ws-99',
        limit: 50,
        offset: 0,
      }),
    )

    // Open diff sheet by clicking row
    fireEvent.click(await screen.findByText('人工调账'))
    expect(await screen.findByText('审计变更前后快照')).toBeInTheDocument()
    expect(screen.getAllByText(/25\.00/).length).toBeGreaterThanOrEqual(1)
  })
})
