import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { refreshSession } from '@/lib/api/client'
import {
  getCurrentAdmin,
  login as loginRequest,
  logout as logoutRequest,
} from '@/lib/api/endpoints'
import type { AdminAccount } from '@/lib/api/types'
import {
  beginSession,
  clearSession,
  getRefreshToken,
  subscribeSession,
} from '@/lib/session'
import {
  AuthContext,
  type AuthContextValue,
  type AuthStatus,
  type LoginInput,
} from '@/features/auth/auth-context'

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>('booting')
  const [admin, setAdmin] = useState<AdminAccount | null>(null)

  useEffect(() => {
    let active = true

    async function restore() {
      if (!getRefreshToken()) {
        setStatus('anonymous')
        return
      }
      const refreshed = await refreshSession()
      if (!refreshed) {
        if (active) {
          setStatus('anonymous')
        }
        return
      }
      try {
        const account = await getCurrentAdmin()
        if (active) {
          setAdmin(account)
          setStatus('authenticated')
        }
      } catch {
        clearSession()
        if (active) {
          setStatus('anonymous')
        }
      }
    }

    void restore()

    return () => {
      active = false
    }
  }, [])

  useEffect(() => {
    return subscribeSession(() => {
      setAdmin(null)
      setStatus('anonymous')
    })
  }, [])

  const login = useCallback(async (input: LoginInput) => {
    const tokens = await loginRequest(input)
    beginSession(tokens)
    try {
      const account = await getCurrentAdmin()
      setAdmin(account)
      setStatus('authenticated')
    } catch (error) {
      clearSession()
      throw error
    }
  }, [])

  const logout = useCallback(async () => {
    try {
      await logoutRequest()
    } finally {
      clearSession()
      setAdmin(null)
      setStatus('anonymous')
    }
  }, [])

  const value = useMemo<AuthContextValue>(
    () => ({ status, admin, login, logout }),
    [status, admin, login, logout],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
