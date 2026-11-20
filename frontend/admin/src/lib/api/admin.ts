import {
  createApiClient,
  type LoginParams,
  type PageResult,
  type RecoveryCodesDTO,
  type TOTPSetupDTO,
  type TokenResponseDTO,
} from '@hyperllm/shared'
import type {
  APIKeyDTO,
  AccountStatus,
  AdjustmentDirection,
  AdminAccountDTO,
  AdminRequestLogDTO,
  AdminRole,
  AuditLogDTO,
  CatalogStatus,
  DownstreamModelDTO,
  MemberRole,
  ModelGroupDTO,
  PriceScope,
  PriceVersionDTO,
  ProjectDTO,
  ProjectStatus,
  ProtocolType,
  ProviderDTO,
  ProviderModelDTO,
  RequestArchivePayloadDTO,
  RouteDTO,
  RoutingStrategy,
  UserAccountDTO,
  WalletAdjustmentDTO,
  WalletDTO,
  WalletStatus,
  WorkspaceDTO,
  WorkspaceMemberDTO,
  WorkspaceStatus,
} from '../types/admin'

const resolvedBase =
  (import.meta.env.VITE_API_BASE_URL as string | undefined)?.trim().replace(/\/+$/, '') || '/api'

export const adminClient = createApiClient({
  baseUrl: resolvedBase,
  refreshStorageKey: 'hyperllm.admin.refresh_token',
})

export const adminApi = {
  // 2.1 Auth & Personal Security (7)
  login: (params: LoginParams) =>
    adminClient.request<TokenResponseDTO>('/auth/login', {
      method: 'POST',
      auth: false,
      body: params,
    }),
  refresh: (refresh_token: string) =>
    adminClient.request<TokenResponseDTO>('/auth/refresh', {
      method: 'POST',
      auth: false,
      body: { refresh_token },
    }),
  logout: () => adminClient.request<null>('/auth/logout', { method: 'POST' }),
  setupTOTP: () => adminClient.request<TOTPSetupDTO>('/auth/totp/setup', { method: 'POST' }),
  confirmTOTP: (code: string) =>
    adminClient.request<RecoveryCodesDTO>('/auth/totp/confirm', {
      method: 'POST',
      body: { code },
    }),
  regenerateRecoveryCodes: () =>
    adminClient.request<RecoveryCodesDTO>('/auth/recovery-codes', { method: 'POST' }),
  getMe: () => adminClient.request<AdminAccountDTO>('/admins/me'),

  // 2.2 Admins & Users (8)
  listAdmins: (query?: { limit?: number; offset?: number }) =>
    adminClient.request<PageResult<AdminAccountDTO>>('/admins', { query }),
  createAdmin: (body: {
    email: string
    display_name?: string | null
    role?: AdminRole
    password: string
  }) => adminClient.request<AdminAccountDTO>('/admins', { method: 'POST', body }),
  getAdmin: (id: string) => adminClient.request<AdminAccountDTO>(`/admins/${id}`),
  updateAdmin: (
    id: string,
    body: {
      email?: string
      display_name?: string | null
      role?: AdminRole
      status?: AccountStatus
    },
  ) => adminClient.request<AdminAccountDTO>(`/admins/${id}`, { method: 'PATCH', body }),

  listUsers: (query?: { limit?: number; offset?: number }) =>
    adminClient.request<PageResult<UserAccountDTO>>('/users', { query }),
  createUser: (body: { email: string; display_name?: string | null; password: string }) =>
    adminClient.request<UserAccountDTO>('/users', { method: 'POST', body }),
  getUser: (id: string) => adminClient.request<UserAccountDTO>(`/users/${id}`),
  updateUser: (
    id: string,
    body: { email?: string; display_name?: string | null; status?: AccountStatus },
  ) => adminClient.request<UserAccountDTO>(`/users/${id}`, { method: 'PATCH', body }),

  // 2.3 Workspaces, Members, Projects & API Keys (15)
  listWorkspaces: (query?: { limit?: number; offset?: number }) =>
    adminClient.request<PageResult<WorkspaceDTO>>('/workspaces', { query }),
  listWorkspacesByUser: (userId: string) =>
    adminClient.request<WorkspaceDTO[]>(`/workspaces/by-user/${userId}`),
  createWorkspace: (body: {
    name: string
    slug: string
    owner_user_id?: string | null
    zdr_enabled?: boolean
  }) => adminClient.request<WorkspaceDTO>('/workspaces', { method: 'POST', body }),
  getWorkspace: (id: string) => adminClient.request<WorkspaceDTO>(`/workspaces/${id}`),
  updateWorkspace: (
    id: string,
    body: { name?: string; slug?: string; status?: WorkspaceStatus; zdr_enabled?: boolean },
  ) => adminClient.request<WorkspaceDTO>(`/workspaces/${id}`, { method: 'PATCH', body }),

  listMembers: (workspaceId: string) =>
    adminClient.request<WorkspaceMemberDTO[]>(`/workspaces/${workspaceId}/members`),
  addMember: (workspaceId: string, body: { user_id: string; role: MemberRole }) =>
    adminClient.request<WorkspaceMemberDTO>(`/workspaces/${workspaceId}/members`, {
      method: 'POST',
      body,
    }),
  updateMemberRole: (workspaceId: string, userId: string, role: MemberRole) =>
    adminClient.request<WorkspaceMemberDTO>(`/workspaces/${workspaceId}/members/${userId}`, {
      method: 'PATCH',
      body: { role },
    }),
  deleteMember: (workspaceId: string, userId: string) =>
    adminClient.request<null>(`/workspaces/${workspaceId}/members/${userId}`, {
      method: 'DELETE',
    }),

  listProjects: (workspaceId: string) =>
    adminClient.request<ProjectDTO[]>(`/workspaces/${workspaceId}/projects`),
  createProject: (workspaceId: string, body: { name: string; slug: string }) =>
    adminClient.request<ProjectDTO>(`/workspaces/${workspaceId}/projects`, {
      method: 'POST',
      body,
    }),
  getProject: (id: string) => adminClient.request<ProjectDTO>(`/projects/${id}`),
  updateProject: (
    id: string,
    body: { name?: string; slug?: string; status?: ProjectStatus },
  ) => adminClient.request<ProjectDTO>(`/projects/${id}`, { method: 'PATCH', body }),
  listAPIKeys: (projectId: string) =>
    adminClient.request<APIKeyDTO[]>(`/projects/${projectId}/api-keys`),
  revokeAPIKey: (apiKeyId: string) =>
    adminClient.request<APIKeyDTO>(`/api-keys/${apiKeyId}/revoke`, { method: 'POST' }),

  // 2.4 Providers, Provider Models, Model Groups, Downstream Models & Routes (22)
  listProviders: (query?: { limit?: number; offset?: number }) =>
    adminClient.request<PageResult<ProviderDTO>>('/providers', { query }),
  createProvider: (body: { name: string; base_url: string; credential?: string | null }) =>
    adminClient.request<ProviderDTO>('/providers', { method: 'POST', body }),
  getProvider: (id: string) => adminClient.request<ProviderDTO>(`/providers/${id}`),
  updateProvider: (
    id: string,
    body: { name?: string; base_url?: string; status?: CatalogStatus },
  ) => adminClient.request<ProviderDTO>(`/providers/${id}`, { method: 'PATCH', body }),
  putProviderCredential: (id: string, credential: string) =>
    adminClient.request<ProviderDTO>(`/providers/${id}/credential`, {
      method: 'PUT',
      body: { credential },
    }),
  deleteProviderCredential: (id: string) =>
    adminClient.request<ProviderDTO>(`/providers/${id}/credential`, { method: 'DELETE' }),

  listProviderModels: (providerId: string) =>
    adminClient.request<ProviderModelDTO[]>(`/providers/${providerId}/models`),
  createProviderModel: (
    providerId: string,
    body: {
      upstream_model: string
      protocol: ProtocolType
      capabilities?: Record<string, boolean>
    },
  ) =>
    adminClient.request<ProviderModelDTO>(`/providers/${providerId}/models`, {
      method: 'POST',
      body,
    }),
  getProviderModel: (id: string) =>
    adminClient.request<ProviderModelDTO>(`/provider-models/${id}`),
  updateProviderModel: (
    id: string,
    body: {
      upstream_model?: string
      protocol?: ProtocolType
      capabilities?: Record<string, boolean>
      status?: CatalogStatus
    },
  ) => adminClient.request<ProviderModelDTO>(`/provider-models/${id}`, { method: 'PATCH', body }),

  listModelGroups: (query?: { limit?: number; offset?: number }) =>
    adminClient.request<PageResult<ModelGroupDTO>>('/model-groups', { query }),
  createModelGroup: (body: {
    name: string
    description?: string | null
    routing_strategy?: RoutingStrategy
  }) => adminClient.request<ModelGroupDTO>('/model-groups', { method: 'POST', body }),
  getModelGroup: (id: string) => adminClient.request<ModelGroupDTO>(`/model-groups/${id}`),
  updateModelGroup: (
    id: string,
    body: {
      name?: string
      description?: string | null
      routing_strategy?: RoutingStrategy
      status?: CatalogStatus
    },
  ) => adminClient.request<ModelGroupDTO>(`/model-groups/${id}`, { method: 'PATCH', body }),

  listDownstreamModels: (groupId: string) =>
    adminClient.request<DownstreamModelDTO[]>(`/model-groups/${groupId}/downstream-models`),
  createDownstreamModel: (
    groupId: string,
    body: {
      name: string
      display_name?: string | null
      capabilities?: Record<string, boolean>
    },
  ) =>
    adminClient.request<DownstreamModelDTO>(`/model-groups/${groupId}/downstream-models`, {
      method: 'POST',
      body,
    }),
  getDownstreamModel: (id: string) =>
    adminClient.request<DownstreamModelDTO>(`/downstream-models/${id}`),
  updateDownstreamModel: (
    id: string,
    body: {
      name?: string
      display_name?: string | null
      capabilities?: Record<string, boolean>
      status?: CatalogStatus
    },
  ) =>
    adminClient.request<DownstreamModelDTO>(`/downstream-models/${id}`, { method: 'PATCH', body }),

  listRoutes: (downstreamModelId: string) =>
    adminClient.request<RouteDTO[]>(`/downstream-models/${downstreamModelId}/routes`),
  createRoute: (
    downstreamModelId: string,
    body: {
      provider_model_id: string
      priority: number
      weight: number
      max_concurrency?: number | null
    },
  ) =>
    adminClient.request<RouteDTO>(`/downstream-models/${downstreamModelId}/routes`, {
      method: 'POST',
      body,
    }),
  getRoute: (id: string) => adminClient.request<RouteDTO>(`/routes/${id}`),
  updateRoute: (
    id: string,
    body: {
      priority?: number
      weight?: number
      max_concurrency?: number | null
      status?: CatalogStatus
    },
  ) => adminClient.request<RouteDTO>(`/routes/${id}`, { method: 'PATCH', body }),

  // 2.5 Pricing, Wallets, Adjustments, Request Logs, Payloads & Audit (11)
  listPriceVersions: (scope: PriceScope, targetId: string) =>
    adminClient.request<PriceVersionDTO[]>('/price-versions', {
      query: { scope, target_id: targetId },
    }),
  createPriceVersion: (body: {
    scope: PriceScope
    downstream_model_id?: string | null
    provider_model_id?: string | null
    currency: string
    input_per_million: string
    output_per_million: string
    cache_read_per_million: string
    cache_write_per_million: string
    effective_at: string
  }) => adminClient.request<PriceVersionDTO>('/price-versions', { method: 'POST', body }),
  getPriceVersion: (id: string) => adminClient.request<PriceVersionDTO>(`/price-versions/${id}`),

  getWallet: (workspaceId: string) =>
    adminClient.request<WalletDTO>(`/workspaces/${workspaceId}/wallet`),
  createWallet: (workspaceId: string, currency: string) =>
    adminClient.request<WalletDTO>(`/workspaces/${workspaceId}/wallet`, {
      method: 'POST',
      body: { currency },
    }),
  updateWalletStatus: (workspaceId: string, status: WalletStatus) =>
    adminClient.request<WalletDTO>(`/workspaces/${workspaceId}/wallet`, {
      method: 'PATCH',
      body: { status },
    }),
  listWalletAdjustments: (
    workspaceId: string,
    query?: { limit?: number; offset?: number },
  ) =>
    adminClient.request<PageResult<WalletAdjustmentDTO>>(
      `/workspaces/${workspaceId}/wallet/adjustments`,
      { query },
    ),
  adjustWallet: (
    workspaceId: string,
    body: {
      direction: AdjustmentDirection
      amount: string
      idempotency_key?: string | null
      reason?: string | null
    },
  ) =>
    adminClient.request<WalletAdjustmentDTO>(`/workspaces/${workspaceId}/wallet/adjustments`, {
      method: 'POST',
      body,
    }),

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
    adminClient.request<PageResult<AdminRequestLogDTO>>(
      `/workspaces/${workspaceId}/request-logs`,
      { query },
    ),
  getRequestPayload: (workspaceId: string, requestId: string) =>
    adminClient.request<RequestArchivePayloadDTO>(
      `/workspaces/${workspaceId}/request-logs/${requestId}/payload`,
    ),

  listAuditLogs: (query?: {
    workspace_id?: string
    actor_type?: 'admin' | 'user'
    actor_id?: string
    limit?: number
    offset?: number
  }) => adminClient.request<PageResult<AuditLogDTO>>('/audit-logs', { query }),
}
