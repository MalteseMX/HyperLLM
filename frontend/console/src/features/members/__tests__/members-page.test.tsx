import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthContext, type AuthContextValue, TooltipProvider } from '@hyperllm/shared'
import { consoleApi } from '@/lib/api/console'
import type { MemberRole, UserAccountDTO, WorkspaceDTO } from '@/lib/types/console'
import { WorkspaceContext, type WorkspaceContextValue } from '@/stores/workspace-store'
import { MembersPage } from '../members-page'

const sampleWs: WorkspaceDTO = {
  id: 'ws-1',
  name: 'AI Lab',
  slug: 'ai-lab',
  status: 'active',
  zdr_enabled: false,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const currentUser: UserAccountDTO = {
  id: 'u-admin',
  email: 'admin@acme.dev',
  display_name: 'Admin User',
  status: 'active',
  totp_enabled: false,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

function renderMembersWithRole(role: MemberRole) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const authValue: AuthContextValue = {
    isBootstrapping: false,
    isAuthenticated: true,
    principal: currentUser,
    login: async () => ({ secondFactorRequired: false }),
    logout: async () => {},
    refreshPrincipal: async () => {},
    updatePrincipalLocal: vi.fn(),
    setupTOTP: async () => ({ secret: '', otpauth_uri: '' }),
    confirmTOTP: async () => ({ codes: [] }),
    regenerateRecoveryCodes: async () => ({ codes: [] }),
  }
  const wsValue: WorkspaceContextValue = {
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
    <MemoryRouter>
      <QueryClientProvider client={qc}>
        <AuthContext.Provider value={authValue}>
          <WorkspaceContext.Provider value={wsValue}>
            <TooltipProvider>
              <MembersPage />
            </TooltipProvider>
          </WorkspaceContext.Provider>
        </AuthContext.Provider>
      </QueryClientProvider>
    </MemoryRouter>,
  )
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('MembersPage RBAC guards', () => {
  it('prevents workspace admin from mutating or removing owner while permitting member edits', async () => {
    vi.spyOn(consoleApi, 'listMembers').mockResolvedValue([
      {
        workspace_id: 'ws-1',
        user_account_id: 'u-owner',
        role: 'owner',
        email: 'owner@acme.dev',
        display_name: 'Founder',
        created_at: '2026-01-01T00:00:00Z',
      },
      {
        workspace_id: 'ws-1',
        user_account_id: 'u-member',
        role: 'member',
        email: 'dev@acme.dev',
        display_name: 'Developer',
        created_at: '2026-01-01T00:00:00Z',
      },
    ])

    renderMembersWithRole('admin')

    expect(await screen.findByText('Founder')).toBeInTheDocument()
    expect(screen.getByText('仅 Owner 可操作')).toBeInTheDocument()
    expect(screen.getByLabelText('调整 dev@acme.dev 角色')).toBeInTheDocument()
    expect(screen.queryByLabelText('调整 owner@acme.dev 角色')).not.toBeInTheDocument()
  })
})
