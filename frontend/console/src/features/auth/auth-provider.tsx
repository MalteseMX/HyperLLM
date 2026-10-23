import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { queryClient } from '@/app/query-client'
import { refreshSession } from '@/lib/api/client'
import {
  getCurrentUser,
  login as loginRequest,
  logout as logoutRequest,
} from '@/lib/api/endpoints'
import type { UserAccount } from '@/lib/api/types'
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
  const [user, setUser] = useState<UserAccount | null>(null)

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
        const account = await getCurrentUser()
        if (active) {
          setUser(account)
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
      queryClient.clear()
      setUser(null)
      setStatus('anonymous')
    })
  }, [])

  const login = useCallback(async (input: LoginInput) => {
    const tokens = await loginRequest(input)
    beginSession(tokens)
    try {
      const account = await getCurrentUser()
      setUser(account)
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
      setUser(null)
      setStatus('anonymous')
    }
  }, [])

  const value = useMemo<AuthContextValue>(
    () => ({ status, user, setUser, login, logout }),
    [status, user, login, logout],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
