import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TooltipProvider } from '@hyperllm/shared'
import { consoleApi } from '@/lib/api/console'
import type { MemberRole, WorkspaceDTO } from '@/lib/types/console'
import { WorkspaceContext, type WorkspaceContextValue } from '@/stores/workspace-store'
import { ProjectsPage } from '../projects-page'

const sampleWs: WorkspaceDTO = {
  id: 'ws-1',
  name: 'AI Lab',
  slug: 'ai-lab',
  status: 'active',
  zdr_enabled: true,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

function renderProjectsWithRole(role: MemberRole) {
  const qc = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  })
  const wsCtx: WorkspaceContextValue = {
    workspaces: [sampleWs],
    isLoading: false,
    isError: false,
    error: null,
    refetchWorkspaces: async () => {},
    activeWorkspace: sampleWs,
    activeWorkspaceId: sampleWs.id,
    setActiveWorkspaceId: vi.fn(),
    myRole: role,
    isOwner: role === 'owner',
    canManage: role === 'owner' || role === 'admin',
  }
  return render(
    <MemoryRouter initialEntries={['/projects']}>
      <QueryClientProvider client={qc}>
        <TooltipProvider>
          <WorkspaceContext.Provider value={wsCtx}>
            <ProjectsPage />
          </WorkspaceContext.Provider>
        </TooltipProvider>
      </QueryClientProvider>
    </MemoryRouter>,
  )
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('ProjectsPage', () => {
  it('shows one-time API key plaintext reveal modal and requires acknowledgement for admins', async () => {
    vi.spyOn(consoleApi, 'listProjects').mockResolvedValue([
      {
        id: 'proj-1',
        workspace_id: 'ws-1',
        name: 'Production',
        slug: 'production',
        status: 'active',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
    ])
    vi.spyOn(consoleApi, 'getProject').mockResolvedValue({
      id: 'proj-1',
      workspace_id: 'ws-1',
      name: 'Production',
      slug: 'production',
      status: 'active',
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    })
    vi.spyOn(consoleApi, 'listAPIKeys').mockResolvedValue([])
    const createKeySpy = vi.spyOn(consoleApi, 'createAPIKey').mockResolvedValue({
      key: {
        id: 'key-1',
        workspace_id: 'ws-1',
        project_id: 'proj-1',
        name: 'prod-bot',
        key_prefix: 'hl_live_abc',
        status: 'active',
        expires_at: null,
        last_used_at: null,
        created_at: '2026-01-01T00:00:00Z',
        revoked_at: null,
      },
      plaintext: 'hl_live_abc_secret_once_998877',
    })

    renderProjectsWithRole('admin')

    const createBtn = await screen.findByRole('button', { name: '创建 API Key' })
    fireEvent.click(createBtn)

    fireEvent.change(await screen.findByLabelText(/密钥用途名称/), {
      target: { value: 'prod-bot' },
    })
    fireEvent.click(screen.getByRole('button', { name: '签发 API Key' }))

    await waitFor(() =>
      expect(createKeySpy).toHaveBeenCalledWith('proj-1', { name: 'prod-bot', expires_at: null }),
    )

    expect(await screen.findByText('hl_live_abc_secret_once_998877')).toBeInTheDocument()
    const doneBtn = screen.getByRole('button', { name: '完成并关闭' })
    expect(doneBtn).toBeDisabled()

    fireEvent.click(screen.getByRole('checkbox'))
    expect(doneBtn).toBeEnabled()
  })

  it('guards listAPIKeys and hides write actions when myRole is member', async () => {
    vi.spyOn(consoleApi, 'listProjects').mockResolvedValue([
      {
        id: 'proj-1',
        workspace_id: 'ws-1',
        name: 'Production',
        slug: 'production',
        status: 'active',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
    ])
    vi.spyOn(consoleApi, 'getProject').mockResolvedValue({
      id: 'proj-1',
      workspace_id: 'ws-1',
      name: 'Production',
      slug: 'production',
      status: 'active',
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    })
    const keysSpy = vi.spyOn(consoleApi, 'listAPIKeys')

    renderProjectsWithRole('member')

    expect(await screen.findByText('当前为只读成员角色 (member)')).toBeInTheDocument()
    expect(keysSpy).not.toHaveBeenCalled()
    expect(screen.queryByRole('button', { name: '新建项目' })).not.toBeInTheDocument()
  })
})
