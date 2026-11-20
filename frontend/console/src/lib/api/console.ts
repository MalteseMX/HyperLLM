import {
  createApiClient,
  type LoginParams,
  type PageResult,
  type RecoveryCodesDTO,
  type TOTPSetupDTO,
  type TokenResponseDTO,
} from '@hyperllm/shared'
import type {
  APIKeyCreateResultDTO,
  APIKeyDTO,
  ConsoleModelDTO,
  ConsoleRequestLogDTO,
  MemberRole,
  ProjectDTO,
  ProjectStatus,
  UserAccountDTO,
  WalletDTO,
  WorkspaceDTO,
  WorkspaceMemberDTO,
} from '../types/console'

const resolvedBase =
  (import.meta.env.VITE_API_BASE_URL as string | undefined)?.trim().replace(/\/+$/, '') || '/api'

export const consoleClient = createApiClient({
  baseUrl: resolvedBase,
  refreshStorageKey: 'hyperllm.console.refresh_token',
})

/**
 * All 27 /v1/console self-service endpoints.
 */
export const consoleApi = {
  // 1. Auth & Personal Profile (8)
  login: (params: LoginParams) =>
    consoleClient.request<TokenResponseDTO>('/auth/login', {
      method: 'POST',
      auth: false,
      body: params,
    }),
  refresh: (refresh_token: string) =>
    consoleClient.request<TokenResponseDTO>('/auth/refresh', {
      method: 'POST',
      auth: false,
      body: { refresh_token },
    }),
  logout: () => consoleClient.request<null>('/auth/logout', { method: 'POST' }),
  setupTOTP: () => consoleClient.request<TOTPSetupDTO>('/auth/totp/setup', { method: 'POST' }),
  confirmTOTP: (code: string) =>
    consoleClient.request<RecoveryCodesDTO>('/auth/totp/confirm', {
      method: 'POST',
      body: { code },
    }),
  regenerateRecoveryCodes: () =>
    consoleClient.request<RecoveryCodesDTO>('/auth/recovery-codes', { method: 'POST' }),
  getMe: () => consoleClient.request<UserAccountDTO>('/me'),
  updateMe: (body: { display_name?: string | null }) =>
    consoleClient.request<UserAccountDTO>('/me', { method: 'PATCH', body }),

  // 2. Workspaces & Members (9)
  listWorkspaces: () => consoleClient.request<WorkspaceDTO[]>('/workspaces'),
  createWorkspace: (body: { name: string; slug: string }) =>
    consoleClient.request<WorkspaceDTO>('/workspaces', { method: 'POST', body }),
  getWorkspace: (id: string) => consoleClient.request<WorkspaceDTO>(`/workspaces/${id}`),
  updateWorkspace: (id: string, body: { name?: string; slug?: string }) =>
    consoleClient.request<WorkspaceDTO>(`/workspaces/${id}`, { method: 'PATCH', body }),

  listMembers: (workspaceId: string) =>
    consoleClient.request<WorkspaceMemberDTO[]>(`/workspaces/${workspaceId}/members`),
  addMember: (
    workspaceId: string,
    body: { email?: string; user_id?: string; role: MemberRole },
  ) =>
    consoleClient.request<WorkspaceMemberDTO>(`/workspaces/${workspaceId}/members`, {
      method: 'POST',
      body,
    }),
  updateMemberRole: (workspaceId: string, userId: string, role: MemberRole) =>
    consoleClient.request<WorkspaceMemberDTO>(`/workspaces/${workspaceId}/members/${userId}`, {
      method: 'PATCH',
      body: { role },
    }),
  deleteMember: (workspaceId: string, userId: string) =>
    consoleClient.request<null>(`/workspaces/${workspaceId}/members/${userId}`, {
      method: 'DELETE',
    }),

  // 3. Projects & API Keys (6)
  listProjects: (workspaceId: string) =>
    consoleClient.request<ProjectDTO[]>(`/workspaces/${workspaceId}/projects`),
  createProject: (workspaceId: string, body: { name: string; slug: string }) =>
    consoleClient.request<ProjectDTO>(`/workspaces/${workspaceId}/projects`, {
      method: 'POST',
      body,
    }),
  getProject: (id: string) => consoleClient.request<ProjectDTO>(`/projects/${id}`),
  updateProject: (
    id: string,
    body: { name?: string; slug?: string; status?: ProjectStatus },
  ) => consoleClient.request<ProjectDTO>(`/projects/${id}`, { method: 'PATCH', body }),
  listAPIKeys: (projectId: string) =>
    consoleClient.request<APIKeyDTO[]>(`/projects/${projectId}/api-keys`),
  createAPIKey: (
    projectId: string,
    body: { name: string; expires_at?: string | null },
  ) =>
    consoleClient.request<APIKeyCreateResultDTO>(`/projects/${projectId}/api-keys`, {
      method: 'POST',
      body,
    }),
  revokeAPIKey: (apiKeyId: string) =>
    consoleClient.request<APIKeyDTO>(`/api-keys/${apiKeyId}/revoke`, { method: 'POST' }),

  // 4. Wallet, Request Logs & Models (5)
  getWallet: (workspaceId: string) =>
    consoleClient.request<WalletDTO>(`/workspaces/${workspaceId}/wallet`),
  listRequestLogs: (
    workspaceId: string,
    query?: {
      from?: string
      to?: string
      model?: string
      outcome?: string
      project_id?: string
      limit?: number
      offset?: number
    },
  ) =>
    consoleClient.request<PageResult<ConsoleRequestLogDTO>>(
      `/workspaces/${workspaceId}/request-logs`,
      { query },
    ),
  listModels: () => consoleClient.request<ConsoleModelDTO[]>('/models'),
  getModel: (name: string) =>
    consoleClient.request<ConsoleModelDTO>(`/models/${encodeURIComponent(name)}`),
}
