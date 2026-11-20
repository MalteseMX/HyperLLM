import type { AuthPrincipal } from '@hyperllm/shared'

export type AccountStatus = 'active' | 'suspended' | 'closed'
export type AdminRole = 'super_admin' | 'admin'
export type WorkspaceStatus = 'active' | 'suspended' | 'closed'
export type MemberRole = 'owner' | 'admin' | 'member'
export type ProjectStatus = 'active' | 'archived'
export type APIKeyStatus = 'active' | 'revoked'
export type CatalogStatus = 'active' | 'disabled' | 'archived'
export type ProtocolType = 'openai_chat' | 'openai_responses' | 'anthropic_messages'
export type RoutingStrategy =
  | 'priority_weighted'
  | 'least_inflight'
  | 'least_latency'
  | 'cost_first'
  | 'sticky_cache'
export type PriceScope = 'downstream' | 'provider'
export type WalletStatus = 'active' | 'suspended' | 'closed'
export type AdjustmentDirection = 'credit' | 'debit'

export interface AdminAccountDTO extends AuthPrincipal {
  role: AdminRole
  status: AccountStatus
}

export interface UserAccountDTO {
  id: string
  email: string
  display_name: string | null
  status: AccountStatus
  totp_enabled: boolean
  created_at: string
  updated_at: string
}

export interface WorkspaceDTO {
  id: string
  name: string
  slug: string
  status: WorkspaceStatus
  zdr_enabled: boolean
  created_at: string
  updated_at: string
}

export interface WorkspaceMemberDTO {
  workspace_id: string
  user_account_id: string
  role: MemberRole
  email: string
  display_name: string | null
  created_at: string
}

export interface ProjectDTO {
  id: string
  workspace_id: string
  name: string
  slug: string
  status: ProjectStatus
  created_at: string
  updated_at: string
}

export interface APIKeyDTO {
  id: string
  workspace_id: string
  project_id: string
  name: string
  key_prefix: string
  status: APIKeyStatus
  expires_at: string | null
  last_used_at: string | null
  created_at: string
  revoked_at: string | null
}

export interface ProviderDTO {
  id: string
  name: string
  base_url: string
  has_credential: boolean
  status: CatalogStatus
  created_at: string
  updated_at: string
}

export interface ProviderModelDTO {
  id: string
  provider_id: string
  upstream_model: string
  protocol: ProtocolType
  capabilities: Record<string, boolean>
  status: CatalogStatus
  created_at: string
  updated_at: string
}

export interface ModelGroupDTO {
  id: string
  name: string
  description: string | null
  routing_strategy: RoutingStrategy
  status: CatalogStatus
  created_at: string
  updated_at: string
}

export interface DownstreamModelDTO {
  id: string
  model_group_id: string
  name: string
  display_name: string | null
  capabilities: Record<string, boolean>
  status: CatalogStatus
  created_at: string
  updated_at: string
}

export interface RouteDTO {
  id: string
  downstream_model_id: string
  provider_model_id: string
  priority: number
  weight: number
  max_concurrency: number | null
  status: CatalogStatus
  created_at: string
  updated_at: string
}

export interface PriceVersionDTO {
  id: string
  scope: PriceScope
  downstream_model_id: string | null
  provider_model_id: string | null
  currency: string
  input_per_million: string
  output_per_million: string
  cache_read_per_million: string
  cache_write_per_million: string
  effective_at: string
  created_at: string
}

export interface WalletDTO {
  id: string
  workspace_id: string
  currency: string
  status: WalletStatus
  balance: string
  version: number
  created_at: string
  updated_at: string
}

export interface WalletAdjustmentDTO {
  id: string
  wallet_id: string
  workspace_id: string
  actor_admin_id: string | null
  idempotency_key: string | null
  direction: AdjustmentDirection
  amount: string
  balance_after: string
  reason: string | null
  created_at: string
}

export interface AdminRequestLogDTO {
  request_id: string
  occurred_at: string
  workspace_id: string
  project_id: string | null
  api_key_id: string | null
  wallet_id: string | null
  inbound_protocol: string
  upstream_protocol: string | null
  model: string
  provider_id: string | null
  provider_model: string | null
  stream: boolean
  status_code: number
  outcome: string
  error_type: string | null
  ttft_ms: number
  duration_ms: number
  input_tokens: number
  output_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  usage_source: string | null
  amount: string
  currency: string | null
  zdr: boolean
  risk_flagged: boolean
  retention_tier: string
  has_archive: boolean
}

export interface ArchivedToolCallDTO {
  id: string
  name: string
  arguments: string
}

export interface ArchivedResponseDTO {
  text: string
  thinking: string
  tool_calls: ArchivedToolCallDTO[]
  finish_reason: string
  truncated: boolean
  error: string | null
}

export interface RequestArchivePayloadDTO {
  request_id: string
  inbound_protocol: string
  upstream_protocol: string
  model: string
  request_body: string | null
  request_body_expired: boolean
  response: ArchivedResponseDTO
}

export interface AuditLogDTO {
  id: string
  workspace_id: string | null
  actor_admin_id: string | null
  actor_user_id: string | null
  action: string
  object_type: string
  object_id: string
  before_json: unknown
  after_json: unknown
  ip: string | null
  created_at: string
}
