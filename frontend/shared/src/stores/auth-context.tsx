import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError } from '../lib/api-client'
import {
  AuthContext,
  type AuthAdapter,
  type AuthContextValue,
  type AuthPrincipal,
  type LoginOutcome,
  type LoginParams,
} from './auth-store'

export function AuthProvider<T extends AuthPrincipal>({
  adapter,
  children,
}: {
  adapter: AuthAdapter<T>
  children: ReactNode
}) {
  const queryClient = useQueryClient()
  const adapterRef = useRef(adapter)
  useEffect(() => {
    adapterRef.current = adapter
  }, [adapter])
  const client = adapter.client

  const [isBootstrapping, setIsBootstrapping] = useState<boolean>(
    () => !client.getAccessToken() && client.hasStoredRefreshToken(),
  )
  const [isAuthenticated, setIsAuthenticated] = useState<boolean>(() =>
    Boolean(client.getAccessToken()),
  )
  const [principal, setPrincipal] = useState<T | null>(null)

  const clearLocalAuth = useCallback(() => {
    client.clearSession()
    queryClient.clear()
    setIsAuthenticated(false)
    setPrincipal(null)
  }, [client, queryClient])

  useEffect(() => {
    client.setUnauthorizedHandler(clearLocalAuth)
    return () => client.setUnauthorizedHandler(null)
  }, [client, clearLocalAuth])

  useEffect(() => {
    let active = true

    const bootstrap = async () => {
      if (client.getAccessToken()) {
        try {
          const me = await adapterRef.current.getMe()
          if (active) {
            setIsAuthenticated(true)
            setPrincipal(me)
          }
        } catch {
          // If 401 happened, unauthorizedHandler will clear state.
        } finally {
          if (active) setIsBootstrapping(false)
        }
        return
      }

      if (!client.hasStoredRefreshToken()) {
        if (active) setIsBootstrapping(false)
        return
      }

      try {
        const refreshed = await client.refreshSession()
        if (!refreshed) {
          if (active) {
            clearLocalAuth()
            setIsBootstrapping(false)
          }
          return
        }
        const me = await adapterRef.current.getMe()
        if (active) {
          setIsAuthenticated(true)
          setPrincipal(me)
        }
      } catch {
        if (active) {
          clearLocalAuth()
        }
      } finally {
        if (active) setIsBootstrapping(false)
      }
    }

    void bootstrap()
    return () => {
      active = false
    }
  }, [client, clearLocalAuth])

  const login = useCallback(
    async (params: LoginParams): Promise<LoginOutcome> => {
      try {
        const pair = await adapterRef.current.login({
          email: params.email.trim(),
          password: params.password,
          totp_code: params.totp_code?.trim() || undefined,
          recovery_code: params.recovery_code?.trim() || undefined,
        })
        queryClient.clear()
        client.setTokenPair(pair)
        const me = await adapterRef.current.getMe()
        setIsAuthenticated(true)
        setPrincipal(me)
        return { secondFactorRequired: false }
      } catch (err) {
        if (err instanceof ApiError && err.isSecondFactorRequired) {
          return { secondFactorRequired: true }
        }
        throw err
      }
    },
    [client, queryClient],
  )

  const logout = useCallback(async () => {
    try {
      if (client.getAccessToken()) {
        await adapterRef.current.logout()
      }
    } catch {
      // Clear local session regardless of server logout errors.
    } finally {
      clearLocalAuth()
    }
  }, [client, clearLocalAuth])

  const refreshPrincipal = useCallback(async () => {
    const me = await adapterRef.current.getMe()
    setPrincipal(me)
  }, [])

  const updatePrincipalLocal = useCallback((patch: Partial<T>) => {
    setPrincipal((prev) => (prev ? { ...prev, ...patch } : prev))
  }, [])

  const setupTOTP = useCallback(() => adapterRef.current.setupTOTP(), [])

  const confirmTOTP = useCallback(async (code: string) => {
    const res = await adapterRef.current.confirmTOTP(code.trim())
    setPrincipal((prev) => (prev ? { ...prev, totp_enabled: true } : prev))
    return res
  }, [])

  const regenerateRecoveryCodes = useCallback(
    () => adapterRef.current.regenerateRecoveryCodes(),
    [],
  )

  const value = useMemo<AuthContextValue<T>>(
    () => ({
      isBootstrapping,
      isAuthenticated,
      principal,
      login,
      logout,
      refreshPrincipal,
      updatePrincipalLocal,
      setupTOTP,
      confirmTOTP,
      regenerateRecoveryCodes,
    }),
    [
      isBootstrapping,
      isAuthenticated,
      principal,
      login,
      logout,
      refreshPrincipal,
      updatePrincipalLocal,
      setupTOTP,
      confirmTOTP,
      regenerateRecoveryCodes,
    ],
  )

  return <AuthContext.Provider value={value as AuthContextValue}>{children}</AuthContext.Provider>
}
