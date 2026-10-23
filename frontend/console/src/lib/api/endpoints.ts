import { request } from '@/lib/api/client'
import type { LoginRequest, TokenResponse, UserAccount } from '@/lib/api/types'

export function login(body: LoginRequest): Promise<TokenResponse> {
  return request('/v1/console/auth/login', { method: 'POST', body, auth: false })
}

export function logout(): Promise<void> {
  return request('/v1/console/auth/logout', { method: 'POST' })
}

export function getCurrentUser(): Promise<UserAccount> {
  return request('/v1/console/me')
}
