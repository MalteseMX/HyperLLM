export interface ApiFieldError {
  field: string
  code: string
  message: string
}

export interface ApiEnvelope<T> {
  code: string
  message: string
  data: T
  errors: ApiFieldError[]
  requestId: string
}

export interface PageResult<T> {
  items: T[]
  limit: number
  offset: number
  total: number | null
}

export interface TokenResponse {
  tokenType: string
  accessToken: string
  accessExpiresAt: string
  refreshToken: string
  refreshExpiresAt: string
}

export interface LoginRequest {
  email: string
  password: string
  totpCode?: string
  recoveryCode?: string
}

export interface AdminAccount {
  id: string
  email: string
  displayName: string
  role: string
  status: string
  totpEnabled: boolean
  createdAt: string
  updatedAt: string
}

export interface UserAccount {
  id: string
  email: string
  displayName: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface Workspace {
  id: string
  name: string
  slug: string
  status: string
  zdrEnabled: boolean
  createdAt: string
  updatedAt: string
}

export interface WorkspaceMember {
  workspaceId: string
  userId: string
  role: string
  createdAt: string
}

export interface Project {
  id: string
  workspaceId: string
  name: string
  slug: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface Provider {
  id: string
  name: string
  baseUrl: string
  hasCredential: boolean
  status: string
  createdAt: string
  updatedAt: string
}

export type Protocol = 'openai_chat' | 'openai_responses' | 'anthropic_messages'

export interface ProviderModel {
  id: string
  providerId: string
  upstreamModel: string
  protocol: Protocol
  capabilities: Record<string, unknown> | null
  status: string
  createdAt: string
  updatedAt: string
}

export interface ModelGroup {
  id: string
  name: string
  description: string | null
  routingStrategy: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface DownstreamModel {
  id: string
  modelGroupId: string
  name: string
  displayName: string | null
  capabilities: Record<string, unknown> | null
  status: string
  createdAt: string
  updatedAt: string
}

export interface Route {
  id: string
  downstreamModelId: string
  providerModelId: string
  priority: number
  weight: number
  maxConcurrency: number | null
  status: string
  createdAt: string
  updatedAt: string
}

export type PriceScope = 'downstream' | 'provider'

export interface PriceVersion {
  id: string
  scope: PriceScope
  downstreamModelId: string | null
  providerModelId: string | null
  currency: string
  inputPerMillion: string
  outputPerMillion: string
  cacheReadPerMillion: string
  cacheWritePerMillion: string
  effectiveAt: string
  createdAt: string
}

export interface Wallet {
  id: string
  workspaceId: string
  currency: string
  status: string
  balance: string
  version: number
  createdAt: string
  updatedAt: string
}

export interface RequestLogUsage {
  inputTokens: number
  outputTokens: number
  cacheReadTokens: number
  cacheWriteTokens: number
}

export interface RequestLogItem {
  requestId: string
  occurredAt: string
  workspaceId: string
  projectId: string | null
  apiKeyId: string | null
  walletId: string | null
  inboundProtocol: string
  upstreamProtocol: string | null
  model: string
  providerId: string | null
  providerModel: string | null
  stream: boolean
  statusCode: number
  outcome: 'success' | 'error' | 'canceled' | string
  errorType: string | null
  ttftMs: number
  durationMs: number
  usage: RequestLogUsage
  usageSource: string | null
  amount: string
  currency: string | null
  zdr: boolean
  riskFlagged: boolean
  retentionTier: 'standard' | 'zdr' | 'zdr_flagged' | string
  hasArchive: boolean
}

export interface RequestLogPage {
  items: RequestLogItem[]
  limit: number
  offset: number
  hasMore: boolean
}

export interface RequestPayloadToolCall {
  id: string
  name: string
  arguments: string
}

export interface ArchivedResponseBody {
  text: string | null
  thinking: string | null
  toolCalls: RequestPayloadToolCall[]
  finishReason: string | null
  error: string | null
  rawBody: string | null
}

export interface RequestPayload {
  requestId: string
  occurredAt: string
  workspaceId: string
  projectId: string | null
  apiKeyId: string | null
  model: string
  inboundProtocol: string
  upstreamProtocol: string | null
  stream: boolean
  zdr: boolean
  riskFlagged: boolean
  retentionTier: string
  statusCode: number
  outcome: string
  errorType: string | null
  requestBody: string | null
  response: ArchivedResponseBody | null
}

export interface AuditLog {
  id: string
  workspaceId: string | null
  actorType: string
  actorId: string | null
  action: string
  objectType: string
  objectId: string | null
  before: Record<string, unknown> | null
  after: Record<string, unknown> | null
  ip: string | null
  createdAt: string
}

export interface TotpSetup {
  secret: string
  otpauthUri: string
}

export interface RecoveryCodes {
  codes: string[]
}
