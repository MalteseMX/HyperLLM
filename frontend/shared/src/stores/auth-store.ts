import { createContext, useContext } from 'react'
import type {
  ApiClient,
  RecoveryCodesDTO,
  TOTPSetupDTO,
  TokenResponseDTO,
} from '../lib/api-client'

export interface AuthPrincipal {
  id: string
  email: string
  display_name: string | null
  status: string
  totp_enabled: boolean
  role?: string
  created_at: string
  updated_at: string
}

export interface LoginParams {
  email: string
  password: string
  totp_code?: string
  recovery_code?: string
}

export interface LoginOutcome {
  secondFactorRequired: boolean
}

export interface AuthAdapter<T extends AuthPrincipal = AuthPrincipal> {
  client: ApiClient
  login: (params: LoginParams) => Promise<TokenResponseDTO>
  logout: () => Promise<void>
  getMe: () => Promise<T>
  setupTOTP: () => Promise<TOTPSetupDTO>
  confirmTOTP: (code: string) => Promise<RecoveryCodesDTO>
  regenerateRecoveryCodes: () => Promise<RecoveryCodesDTO>
}

export interface AuthContextValue<T extends AuthPrincipal = AuthPrincipal> {
  isBootstrapping: boolean
  isAuthenticated: boolean
  principal: T | null
  login: (params: LoginParams) => Promise<LoginOutcome>
  logout: () => Promise<void>
  refreshPrincipal: () => Promise<void>
  updatePrincipalLocal: (patch: Partial<T>) => void
  setupTOTP: () => Promise<TOTPSetupDTO>
  confirmTOTP: (code: string) => Promise<RecoveryCodesDTO>
  regenerateRecoveryCodes: () => Promise<RecoveryCodesDTO>
}

export const AuthContext = createContext<AuthContextValue | null>(null)

export function useAuth<T extends AuthPrincipal = AuthPrincipal>(): AuthContextValue<T> {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error('useAuth must be used inside AuthProvider')
  }
  return ctx as AuthContextValue<T>
}
