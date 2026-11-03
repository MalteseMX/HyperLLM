import { request } from '@/lib/api/client'
import type { LoginRequest, TokenResponse, UserAccount, TotpSetup, RecoveryCodes } from '@/lib/api/types'

export function login(body: LoginRequest): Promise<TokenResponse> {
  return request('/v1/console/auth/login', { method: 'POST', body, auth: false })
}

export function logout(): Promise<void> {
  return request('/v1/console/auth/logout', { method: 'POST' })
}

export function getCurrentUser(): Promise<UserAccount> {
  return request('/v1/console/me')
}

export function updateCurrentUser(displayName: string): Promise<UserAccount> {
  return request('/v1/console/me', { method: 'PATCH', body: { displayName } })
}

export function setupTotp(): Promise<TotpSetup> {
  return request('/v1/console/auth/totp/setup', { method: 'POST' })
}

export function confirmTotp(code: string): Promise<RecoveryCodes> {
  return request('/v1/console/auth/totp/confirm', { method: 'POST', body: { code }, expectedUnauthorizedMessage: 'invalid totp code' })
}

export function regenerateRecoveryCodes(): Promise<RecoveryCodes> {
  return request('/v1/console/auth/recovery-codes', { method: 'POST' })
}

export function listWorkspaces(): Promise<import('./types').Workspace[]> {
  return request('/v1/console/workspaces')
}

export function getWorkspace(id: string): Promise<import('./types').Workspace> {
  return request(`/v1/console/workspaces/${encodeURIComponent(id)}`)
}

export function saveWorkspace(id: string | null, body: { name: string; slug: string }): Promise<import('./types').Workspace> {
  return request(id ? `/v1/console/workspaces/${encodeURIComponent(id)}` : '/v1/console/workspaces', { method: id ? 'PATCH' : 'POST', body })
}

export function listMembers(id: string): Promise<import('./types').WorkspaceMember[]> {
  return request(`/v1/console/workspaces/${encodeURIComponent(id)}/members`)
}

export function addMember(workspaceId: string, body: { email: string; role: string }): Promise<import('./types').WorkspaceMember> {
  return request(`/v1/console/workspaces/${encodeURIComponent(workspaceId)}/members`, { method: 'POST', body })
}

export function updateMember(workspaceId: string, userId: string, role: string): Promise<import('./types').WorkspaceMember> {
  return request(`/v1/console/workspaces/${encodeURIComponent(workspaceId)}/members/${encodeURIComponent(userId)}`, { method: 'PATCH', body: { role } })
}

export function removeMember(workspaceId: string, userId: string): Promise<void> {
  return request(`/v1/console/workspaces/${encodeURIComponent(workspaceId)}/members/${encodeURIComponent(userId)}`, { method: 'DELETE' })
}

export function listProjects(workspaceId: string): Promise<import('./types').Project[]> {
  return request(`/v1/console/workspaces/${encodeURIComponent(workspaceId)}/projects`)
}

export function getProject(id: string): Promise<import('./types').Project> {
  return request(`/v1/console/projects/${encodeURIComponent(id)}`)
}

export function createProject(workspaceId: string, body: { name: string; slug: string }): Promise<import('./types').Project> {
  return request(`/v1/console/workspaces/${encodeURIComponent(workspaceId)}/projects`, { method: 'POST', body })
}

export function updateProject(id: string, body: { name: string; slug: string; status: string }): Promise<import('./types').Project> {
  return request(`/v1/console/projects/${encodeURIComponent(id)}`, { method: 'PATCH', body })
}

export function listApiKeys(projectId: string): Promise<import('./types').ApiKey[]> {
  return request(`/v1/console/projects/${encodeURIComponent(projectId)}/api-keys`)
}

export function createApiKey(projectId: string, body: { name: string; expiresAt: string | null }): Promise<{ key: import('./types').ApiKey; plaintext: string }> {
  return request(`/v1/console/projects/${encodeURIComponent(projectId)}/api-keys`, { method: 'POST', body })
}

export function revokeApiKey(id: string): Promise<import('./types').ApiKey> {
  return request(`/v1/console/api-keys/${encodeURIComponent(id)}/revoke`, { method: 'POST' })
}

export function getWallet(workspaceId: string): Promise<import('./types').Wallet> {
  return request(`/v1/console/workspaces/${encodeURIComponent(workspaceId)}/wallet`)
}

export function listRequestLogs(
  workspaceId: string,
  filters: {
    from?: string
    to?: string
    model?: string
    outcome?: string
    projectId?: string
    limit?: number
    offset?: number
  },
): Promise<import('./types').RequestLogPage> {
  const params = new URLSearchParams()
  if (filters.from) params.set('from', filters.from)
  if (filters.to) params.set('to', filters.to)
  if (filters.model) params.set('model', filters.model)
  if (filters.outcome) params.set('outcome', filters.outcome)
  if (filters.projectId) params.set('project_id', filters.projectId)
  if (filters.limit !== undefined) params.set('limit', String(filters.limit))
  if (filters.offset !== undefined) params.set('offset', String(filters.offset))
  const qs = params.toString()
  return request(`/v1/console/workspaces/${encodeURIComponent(workspaceId)}/request-logs${qs ? `?${qs}` : ''}`)
}

export function listModels(): Promise<import('./types').CatalogModel[]> {
  return request('/v1/console/models')
}
