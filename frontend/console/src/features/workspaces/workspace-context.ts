import { useOutletContext } from 'react-router'
import type { Workspace, WorkspaceMember } from '@/lib/api/types'

export type WorkspaceContext = {
  workspace: Workspace
  members: WorkspaceMember[]
  membersPending: boolean
  membersError: Error | null
  retryMembers: () => void
  role: WorkspaceMember['role'] | undefined
}

export function useWorkspace() {
  return useOutletContext<WorkspaceContext>()
}
