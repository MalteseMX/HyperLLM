import { request, withQuery } from '@/lib/api/client'
import type {
  AdminAccount,
  AuditLog,
  DownstreamModel,
  LoginRequest,
  ModelGroup,
  PageResult,
  PriceScope,
  PriceVersion,
  Project,
  Provider,
  ProviderModel,
  RecoveryCodes,
  RequestLogPage,
  RequestPayload,
  Route,
  TokenResponse,
  TotpSetup,
  UserAccount,
  Wallet,
  Workspace,
  WorkspaceMember,
} from '@/lib/api/types'

const ADMIN = '/v1/admin'

export interface PageParams {
  limit?: number
  offset?: number
}

function pageParams(page: PageParams = {}) {
  return { limit: page.limit, offset: page.offset }
}

// Auth

export function login(body: LoginRequest): Promise<TokenResponse> {
  return request<TokenResponse>(`${ADMIN}/auth/login`, {
    method: 'POST',
    body,
    auth: false,
    retryOn401: false,
  })
}

export function logout(): Promise<void> {
  return request<void>(`${ADMIN}/auth/logout`, { method: 'POST' })
}

export function getCurrentAdmin(): Promise<AdminAccount> {
  return request<AdminAccount>(`${ADMIN}/admins/me`)
}

export function setupTotp(): Promise<TotpSetup> {
  return request<TotpSetup>(`${ADMIN}/auth/totp/setup`, { method: 'POST' })
}

export function confirmTotp(code: string): Promise<RecoveryCodes> {
  return request<RecoveryCodes>(`${ADMIN}/auth/totp/confirm`, {
    method: 'POST',
    body: { code },
  })
}

export function regenerateRecoveryCodes(): Promise<RecoveryCodes> {
  return request<RecoveryCodes>(`${ADMIN}/auth/recovery-codes`, { method: 'POST' })
}

// Admins

export interface CreateAdminBody {
  email: string
  displayName?: string
  role?: string
  password: string
}

export interface UpdateAdminBody {
  email?: string
  displayName?: string
  role?: string
  status?: string
}

export function listAdmins(page?: PageParams, signal?: AbortSignal): Promise<PageResult<AdminAccount>> {
  return request<PageResult<AdminAccount>>(
    withQuery(`${ADMIN}/admins`, pageParams(page)),
    { signal },
  )
}

export function createAdmin(body: CreateAdminBody): Promise<AdminAccount> {
  return request<AdminAccount>(`${ADMIN}/admins`, { method: 'POST', body })
}

export function updateAdmin(id: string, body: UpdateAdminBody): Promise<AdminAccount> {
  return request<AdminAccount>(`${ADMIN}/admins/${id}`, { method: 'PATCH', body })
}

// Users

export interface CreateUserBody {
  email: string
  displayName?: string
  password: string
}

export interface UpdateUserBody {
  email?: string
  displayName?: string
  status?: string
}

export function listUsers(page?: PageParams, signal?: AbortSignal): Promise<PageResult<UserAccount>> {
  return request<PageResult<UserAccount>>(
    withQuery(`${ADMIN}/users`, pageParams(page)),
    { signal },
  )
}

export function createUser(body: CreateUserBody): Promise<UserAccount> {
  return request<UserAccount>(`${ADMIN}/users`, { method: 'POST', body })
}

export function updateUser(id: string, body: UpdateUserBody): Promise<UserAccount> {
  return request<UserAccount>(`${ADMIN}/users/${id}`, { method: 'PATCH', body })
}

export function listUserWorkspaces(userId: string): Promise<Workspace[]> {
  return request<Workspace[]>(`${ADMIN}/workspaces/by-user/${userId}`)
}

// Workspaces

export interface CreateWorkspaceBody {
  name: string
  slug: string
  ownerUserId?: string
  zdrEnabled?: boolean
}

export interface UpdateWorkspaceBody {
  name?: string
  slug?: string
  status?: string
  zdrEnabled?: boolean
}

export function listWorkspaces(page?: PageParams, signal?: AbortSignal): Promise<PageResult<Workspace>> {
  return request<PageResult<Workspace>>(
    withQuery(`${ADMIN}/workspaces`, pageParams(page)),
    { signal },
  )
}

export function getWorkspace(id: string): Promise<Workspace> {
  return request<Workspace>(`${ADMIN}/workspaces/${id}`)
}

export function createWorkspace(body: CreateWorkspaceBody): Promise<Workspace> {
  return request<Workspace>(`${ADMIN}/workspaces`, { method: 'POST', body })
}

export function updateWorkspace(
  id: string,
  body: UpdateWorkspaceBody,
): Promise<Workspace> {
  return request<Workspace>(`${ADMIN}/workspaces/${id}`, { method: 'PATCH', body })
}

export function listWorkspaceMembers(id: string): Promise<WorkspaceMember[]> {
  return request<WorkspaceMember[]>(`${ADMIN}/workspaces/${id}/members`)
}

export function addWorkspaceMember(
  id: string,
  body: { userId: string; role: string },
): Promise<WorkspaceMember> {
  return request<WorkspaceMember>(`${ADMIN}/workspaces/${id}/members`, {
    method: 'POST',
    body,
  })
}

export function updateWorkspaceMember(
  id: string,
  userId: string,
  role: string,
): Promise<WorkspaceMember> {
  return request<WorkspaceMember>(
    `${ADMIN}/workspaces/${id}/members/${userId}`,
    { method: 'PATCH', body: { role } },
  )
}

export function removeWorkspaceMember(id: string, userId: string): Promise<void> {
  return request<void>(`${ADMIN}/workspaces/${id}/members/${userId}`, {
    method: 'DELETE',
  })
}

// Projects

export interface CreateProjectBody {
  name: string
  slug: string
}

export interface UpdateProjectBody {
  name?: string
  slug?: string
  status?: string
}

export function listProjects(workspaceId: string): Promise<Project[]> {
  return request<Project[]>(`${ADMIN}/workspaces/${workspaceId}/projects`)
}

export function createProject(
  workspaceId: string,
  body: CreateProjectBody,
): Promise<Project> {
  return request<Project>(`${ADMIN}/workspaces/${workspaceId}/projects`, {
    method: 'POST',
    body,
  })
}

export function getProject(id: string): Promise<Project> {
  return request<Project>(`${ADMIN}/projects/${id}`)
}

export function updateProject(id: string, body: UpdateProjectBody): Promise<Project> {
  return request<Project>(`${ADMIN}/projects/${id}`, { method: 'PATCH', body })
}

// Providers

export interface CreateProviderBody {
  name: string
  baseUrl: string
  credential?: string
}

export interface UpdateProviderBody {
  name?: string
  baseUrl?: string
  status?: string
}

export function listProviders(page?: PageParams, signal?: AbortSignal): Promise<PageResult<Provider>> {
  return request<PageResult<Provider>>(
    withQuery(`${ADMIN}/providers`, pageParams(page)),
    { signal },
  )
}

export function getProvider(id: string): Promise<Provider> {
  return request<Provider>(`${ADMIN}/providers/${id}`)
}

export function createProvider(body: CreateProviderBody): Promise<Provider> {
  return request<Provider>(`${ADMIN}/providers`, { method: 'POST', body })
}

export function updateProvider(
  id: string,
  body: UpdateProviderBody,
): Promise<Provider> {
  return request<Provider>(`${ADMIN}/providers/${id}`, { method: 'PATCH', body })
}

export function setProviderCredential(
  id: string,
  credential: string,
): Promise<Provider> {
  return request<Provider>(`${ADMIN}/providers/${id}/credential`, {
    method: 'PUT',
    body: { credential },
  })
}

export function deleteProviderCredential(id: string): Promise<Provider> {
  return request<Provider>(`${ADMIN}/providers/${id}/credential`, {
    method: 'DELETE',
  })
}

// Provider models

export interface CreateProviderModelBody {
  upstreamModel: string
  protocol: string
  capabilities?: Record<string, unknown> | null
}

export interface UpdateProviderModelBody {
  upstreamModel?: string
  protocol?: string
  capabilities?: Record<string, unknown> | null
  status?: string
}

export function listProviderModels(providerId: string): Promise<ProviderModel[]> {
  return request<ProviderModel[]>(`${ADMIN}/providers/${providerId}/models`)
}

export function getProviderModel(id: string): Promise<ProviderModel> {
  return request<ProviderModel>(`${ADMIN}/provider-models/${id}`)
}

export function createProviderModel(
  providerId: string,
  body: CreateProviderModelBody,
): Promise<ProviderModel> {
  return request<ProviderModel>(`${ADMIN}/providers/${providerId}/models`, {
    method: 'POST',
    body,
  })
}

export function updateProviderModel(
  id: string,
  body: UpdateProviderModelBody,
): Promise<ProviderModel> {
  return request<ProviderModel>(`${ADMIN}/provider-models/${id}`, {
    method: 'PATCH',
    body,
  })
}

// Catalog

export interface CreateModelGroupBody {
  name: string
  description?: string
  routingStrategy?: string
}

export interface UpdateModelGroupBody {
  name?: string
  description?: string
  routingStrategy?: string
  status?: string
}

export function listModelGroups(page?: PageParams): Promise<PageResult<ModelGroup>> {
  return request<PageResult<ModelGroup>>(
    withQuery(`${ADMIN}/model-groups`, pageParams(page)),
  )
}

export function getModelGroup(id: string): Promise<ModelGroup> {
  return request<ModelGroup>(`${ADMIN}/model-groups/${id}`)
}

export function createModelGroup(body: CreateModelGroupBody): Promise<ModelGroup> {
  return request<ModelGroup>(`${ADMIN}/model-groups`, { method: 'POST', body })
}

export function updateModelGroup(
  id: string,
  body: UpdateModelGroupBody,
): Promise<ModelGroup> {
  return request<ModelGroup>(`${ADMIN}/model-groups/${id}`, {
    method: 'PATCH',
    body,
  })
}

export interface CreateDownstreamModelBody {
  name: string
  displayName?: string
  capabilities?: Record<string, unknown> | null
}

export interface UpdateDownstreamModelBody {
  name?: string
  displayName?: string
  capabilities?: Record<string, unknown> | null
  status?: string
}

export function listDownstreamModels(groupId: string): Promise<DownstreamModel[]> {
  return request<DownstreamModel[]>(
    `${ADMIN}/model-groups/${groupId}/downstream-models`,
  )
}

export function getDownstreamModel(id: string): Promise<DownstreamModel> {
  return request<DownstreamModel>(`${ADMIN}/downstream-models/${id}`)
}

export function createDownstreamModel(
  groupId: string,
  body: CreateDownstreamModelBody,
): Promise<DownstreamModel> {
  return request<DownstreamModel>(
    `${ADMIN}/model-groups/${groupId}/downstream-models`,
    { method: 'POST', body },
  )
}

export function updateDownstreamModel(
  id: string,
  body: UpdateDownstreamModelBody,
): Promise<DownstreamModel> {
  return request<DownstreamModel>(`${ADMIN}/downstream-models/${id}`, {
    method: 'PATCH',
    body,
  })
}

export interface CreateRouteBody {
  providerModelId: string
  priority: number
  weight: number
  maxConcurrency?: number | null
}

export interface UpdateRouteBody {
  priority?: number
  weight?: number
  maxConcurrency?: number | null
  status?: string
}

export function listRoutes(downstreamModelId: string): Promise<Route[]> {
  return request<Route[]>(`${ADMIN}/downstream-models/${downstreamModelId}/routes`)
}

export function getRoute(id: string): Promise<Route> {
  return request<Route>(`${ADMIN}/routes/${id}`)
}

export function createRoute(
  downstreamModelId: string,
  body: CreateRouteBody,
): Promise<Route> {
  return request<Route>(`${ADMIN}/downstream-models/${downstreamModelId}/routes`, {
    method: 'POST',
    body,
  })
}

export function updateRoute(id: string, body: UpdateRouteBody): Promise<Route> {
  return request<Route>(`${ADMIN}/routes/${id}`, { method: 'PATCH', body })
}

// Prices

export interface CreatePriceBody {
  scope: PriceScope
  downstreamModelId?: string
  providerModelId?: string
  currency: string
  inputPerMillion: string
  outputPerMillion: string
  cacheReadPerMillion: string
  cacheWritePerMillion: string
  effectiveAt: string
}

export function listPrices(
  scope: PriceScope,
  targetId: string,
): Promise<PriceVersion[]> {
  return request<PriceVersion[]>(
    withQuery(`${ADMIN}/price-versions`, { scope, target_id: targetId }),
  )
}

export function getPrice(id: string): Promise<PriceVersion> {
  return request<PriceVersion>(`${ADMIN}/price-versions/${id}`)
}

export function createPrice(body: CreatePriceBody): Promise<PriceVersion> {
  return request<PriceVersion>(`${ADMIN}/price-versions`, {
    method: 'POST',
    body,
  })
}

// Wallet

export function getWallet(workspaceId: string): Promise<Wallet> {
  return request<Wallet>(`${ADMIN}/workspaces/${workspaceId}/wallet`)
}

export function createWallet(workspaceId: string, currency: string): Promise<Wallet> {
  return request<Wallet>(`${ADMIN}/workspaces/${workspaceId}/wallet`, {
    method: 'POST',
    body: { currency },
  })
}

export function adjustWallet(
  workspaceId: string,
  body: { direction: 'credit' | 'debit'; amount: string },
): Promise<Wallet> {
  return request<Wallet>(
    `${ADMIN}/workspaces/${workspaceId}/wallet/adjustments`,
    { method: 'POST', body },
  )
}

export function listRequestLogs(
  workspaceId: string,
  params: {
    from?: string
    to?: string
    model?: string
    outcome?: string
    project_id?: string
    limit?: number
    offset?: number
  },
): Promise<RequestLogPage> {
  return request<RequestLogPage>(
    withQuery(`${ADMIN}/workspaces/${workspaceId}/request-logs`, params),
  )
}

export function getRequestLogPayload(
  workspaceId: string,
  requestId: string,
): Promise<RequestPayload> {
  return request<RequestPayload>(
    `${ADMIN}/workspaces/${workspaceId}/request-logs/${requestId}/payload`,
  )
}

// Audit

export interface AuditFilters {
  workspaceId?: string
  actorType?: string
  actorId?: string
  limit?: number
  offset?: number
}

export function listAuditLogs(filters: AuditFilters): Promise<PageResult<AuditLog>> {
  return request<PageResult<AuditLog>>(
    withQuery(`${ADMIN}/audit-logs`, {
      workspace_id: filters.workspaceId,
      actor_type: filters.actorType,
      actor_id: filters.actorId,
      limit: filters.limit,
      offset: filters.offset,
    }),
  )
}
