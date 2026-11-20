import { useCallback, useMemo, useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useAuth } from '@hyperllm/shared'
import { consoleApi } from '@/lib/api/console'
import { consoleQueryKeys } from '@/lib/api/query-keys'
import type { MemberRole, UserAccountDTO } from '@/lib/types/console'
import { WorkspaceContext, type WorkspaceContextValue } from './workspace-store'

const ACTIVE_WORKSPACE_KEY = 'hyperllm.console.workspace_id'

function readStoredWorkspaceId(): string {
  try {
    return window.localStorage.getItem(ACTIVE_WORKSPACE_KEY) ?? ''
  } catch {
    return ''
  }
}

export function WorkspaceProvider({ children }: { children: ReactNode }) {
  const { isAuthenticated, principal } = useAuth<UserAccountDTO>()
  const [selectedId, setSelectedId] = useState<string>(() => readStoredWorkspaceId())

  const workspacesQuery = useQuery({
    queryKey: consoleQueryKeys.workspaces.all,
    queryFn: () => consoleApi.listWorkspaces(),
    enabled: isAuthenticated,
  })

  const workspaces = useMemo(() => workspacesQuery.data ?? [], [workspacesQuery.data])

  const activeWorkspace = useMemo(() => {
    if (workspaces.length === 0) return null
    return workspaces.find((ws) => ws.id === selectedId) ?? workspaces[0] ?? null
  }, [selectedId, workspaces])

  const activeWorkspaceId = activeWorkspace?.id ?? ''

  const detailQuery = useQuery({
    queryKey: consoleQueryKeys.workspaces.detail(activeWorkspaceId),
    queryFn: () => consoleApi.getWorkspace(activeWorkspaceId),
    enabled: isAuthenticated && Boolean(activeWorkspaceId),
  })

  const membersQuery = useQuery({
    queryKey: consoleQueryKeys.workspaces.members(activeWorkspaceId),
    queryFn: () => consoleApi.listMembers(activeWorkspaceId),
    enabled: isAuthenticated && Boolean(activeWorkspaceId),
  })

  const resolvedWorkspace = detailQuery.data ?? activeWorkspace

  const myRole: MemberRole | null = useMemo(() => {
    if (!principal || !membersQuery.data) return null
    return membersQuery.data.find((m) => m.user_account_id === principal.id)?.role ?? null
  }, [membersQuery.data, principal])

  const setActiveWorkspaceId = useCallback((id: string) => {
    setSelectedId(id)
    try {
      if (id) {
        window.localStorage.setItem(ACTIVE_WORKSPACE_KEY, id)
      } else {
        window.localStorage.removeItem(ACTIVE_WORKSPACE_KEY)
      }
    } catch {
      // Ignore storage write errors in restricted browsing contexts.
    }
  }, [])

  const refetchWorkspaces = useCallback(async () => {
    await workspacesQuery.refetch()
  }, [workspacesQuery])

  const value: WorkspaceContextValue = useMemo(
    () => ({
      workspaces,
      isLoading: workspacesQuery.isLoading,
      isError: workspacesQuery.isError,
      error: workspacesQuery.error,
      refetchWorkspaces,
      activeWorkspace: resolvedWorkspace,
      activeWorkspaceId,
      setActiveWorkspaceId,
      myRole,
      isOwner: myRole === 'owner',
      canManage: myRole === 'owner' || myRole === 'admin',
    }),
    [
      activeWorkspaceId,
      myRole,
      refetchWorkspaces,
      resolvedWorkspace,
      setActiveWorkspaceId,
      workspaces,
      workspacesQuery.error,
      workspacesQuery.isError,
      workspacesQuery.isLoading,
    ],
  )

  return <WorkspaceContext.Provider value={value}>{children}</WorkspaceContext.Provider>
}
