import { createContext, useContext } from 'react'
import type { UserAccount } from '@/lib/api/types'

export type AuthStatus = 'booting' | 'anonymous' | 'authenticated'

export interface LoginInput {
  email: string
  password: string
  totpCode?: string
  recoveryCode?: string
}

export interface AuthContextValue {
  status: AuthStatus
  user: UserAccount | null
  setUser: (user: UserAccount) => void
  login: (input: LoginInput) => Promise<void>
  logout: () => Promise<void>
}

export const AuthContext = createContext<AuthContextValue | null>(null)

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext)
  if (!context) {
    throw new Error('useAuth must be used inside AuthProvider')
  }
  return context
}
