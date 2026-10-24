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

export interface UserAccount {
  id: string
  email: string
  displayName: string | null
  status: string
  totpEnabled: boolean
  createdAt: string
  updatedAt: string
}

export interface TotpSetup {
  secret: string
  otpauthUri: string
}

export interface RecoveryCodes {
  codes: string[]
}

export interface Workspace {
  id: string
  name: string
  slug: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface WorkspaceMember {
  workspaceId: string
  userId: string
  email: string
  displayName: string | null
  role: 'owner' | 'admin' | 'member'
  createdAt: string
}

export interface Project {
  id: string
  workspaceId: string
  name: string
  slug: string
  status: 'active' | 'archived'
  createdAt: string
  updatedAt: string
}

export interface ApiKey {
  id: string
  workspaceId: string
  projectId: string
  name: string
  keyPrefix: string
  status: string
  expiresAt: string | null
  lastUsedAt: string | null
  createdAt: string
  revokedAt: string | null
}

export interface Wallet {
  id: string
  workspaceId: string
  currency: string
  status: string
  balance: string
  updatedAt: string
}

export interface LedgerEntry {
  id: string
  seq: number
  requestId: string | null
  kind: string
  direction: string
  amount: string
  heldAmount: string
  usageSource: string
  usage: { inputTokens: number; outputTokens: number; cacheReadTokens: number; cacheWriteTokens: number }
  createdAt: string
}

export interface LedgerSlice {
  items: LedgerEntry[]
  nextAfterSeq: number | null
}

export interface CatalogModel {
  id: string
  modelGroupId: string
  modelGroup: string
  name: string
  displayName: string
  capabilities: Record<string, unknown>
  status: string
}
