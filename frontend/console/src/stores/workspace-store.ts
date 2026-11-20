import { createContext, useContext } from 'react'
import type { MemberRole, WorkspaceDTO } from '@/lib/types/console'

export interface WorkspaceContextValue {
  workspaces: WorkspaceDTO[]
  isLoading: boolean
  isError: boolean
  error: unknown
  refetchWorkspaces: () => Promise<void>
  activeWorkspace: WorkspaceDTO | null
  activeWorkspaceId: string
  setActiveWorkspaceId: (id: string) => void
  myRole: MemberRole | null
  isOwner: boolean
  canManage: boolean
}

export const WorkspaceContext = createContext<WorkspaceContextValue | null>(null)

export function useWorkspace(): WorkspaceContextValue {
  const ctx = useContext(WorkspaceContext)
  if (!ctx) {
    throw new Error('useWorkspace must be used inside WorkspaceProvider')
  }
  return ctx
}
