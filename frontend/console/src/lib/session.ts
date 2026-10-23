import type { TokenResponse } from '@/lib/api/types'

const REFRESH_TOKEN_KEY = 'hyperllm.console.refresh-token'

let accessToken: string | null = null
let refreshToken: string | null = readStoredRefreshToken()

const listeners = new Set<() => void>()

function readStoredRefreshToken(): string | null {
  try {
    return window.localStorage.getItem(REFRESH_TOKEN_KEY)
  } catch {
    return null
  }
}

function storeRefreshToken(token: string | null) {
  try {
    if (token === null) {
      window.localStorage.removeItem(REFRESH_TOKEN_KEY)
    } else {
      window.localStorage.setItem(REFRESH_TOKEN_KEY, token)
    }
  } catch {
    // Storage can be unavailable in private modes; the session still works in memory.
  }
}

function notify() {
  for (const listener of listeners) {
    listener()
  }
}

export function getAccessToken(): string | null {
  return accessToken
}

export function getRefreshToken(): string | null {
  return refreshToken
}

export function beginSession(tokens: TokenResponse) {
  accessToken = tokens.accessToken
  refreshToken = tokens.refreshToken
  storeRefreshToken(refreshToken)
}

export function updateSessionTokens(tokens: TokenResponse) {
  accessToken = tokens.accessToken
  refreshToken = tokens.refreshToken
  storeRefreshToken(refreshToken)
}

export function clearSession() {
  accessToken = null
  refreshToken = null
  storeRefreshToken(null)
  notify()
}

export function subscribeSession(listener: () => void): () => void {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}
