import type { AuthPrincipal } from '@hyperllm/shared'

export type AccountStatus = 'active' | 'suspended' | 'closed'
export type WorkspaceStatus = 'active' | 'suspended' | 'closed'
export type MemberRole = 'owner' | 'admin' | 'member'
export type ProjectStatus = 'active' | 'archived'
export type APIKeyStatus = 'active' | 'revoked'
export type CatalogStatus = 'active' | 'disabled' | 'archived'
export type WalletStatus = 'active' | 'suspended' | 'closed'

export interface UserAccountDTO extends AuthPrincipal {
  status: AccountStatus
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

export interface APIKeyCreateResultDTO {
  key: APIKeyDTO
  plaintext: string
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

export interface ConsoleModelDTO {
  id: string
  model_group_id: string
  model_group: string
  name: string
  display_name: string | null
  capabilities: Record<string, boolean>
  status: CatalogStatus
  created_at: string
  updated_at: string
}

/**
 * Compile-time isolated desensitized telemetry DTO for tenants.
 * Never exposes upstream provider routing details, wallet IDs, or archive pointers.
 */
export interface ConsoleRequestLogDTO {
  request_id: string
  occurred_at: string
  workspace_id: string
  project_id: string | null
  api_key_id: string | null
  inbound_protocol: string
  upstream_protocol: string | null
  model: string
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
}
