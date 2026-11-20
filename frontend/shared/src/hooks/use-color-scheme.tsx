import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import {
  THEME_STORAGE_KEY,
  readStoredColorScheme,
  readSystemColorScheme,
  syncColorSchemeMeta,
  type ColorSchemePreference,
  type ResolvedColorScheme,
} from '../lib/theme'
import { ColorSchemeContext, type ColorSchemeContextValue } from './color-scheme-context'

export function ColorSchemeProvider({ children }: { children: ReactNode }) {
  const [preference, setPreferenceState] = useState<ColorSchemePreference>(readStoredColorScheme)
  const [systemScheme, setSystemScheme] = useState<ResolvedColorScheme>(readSystemColorScheme)

  const resolvedScheme: ResolvedColorScheme =
    preference === 'system' ? systemScheme : preference

  useEffect(() => {
    syncColorSchemeMeta(preference, resolvedScheme)
  }, [preference, resolvedScheme])

  useEffect(() => {
    if (!window.matchMedia) return
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = (e: MediaQueryListEvent) => {
      setSystemScheme(e.matches ? 'dark' : 'light')
    }
    media.addEventListener('change', onChange)
    return () => media.removeEventListener('change', onChange)
  }, [])

  useEffect(() => {
    const onStorage = (e: StorageEvent) => {
      if (e.key === THEME_STORAGE_KEY) {
        setPreferenceState(
          e.newValue === 'light' || e.newValue === 'dark' ? e.newValue : 'system',
        )
      }
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [])

  const setPreference = useCallback((next: ColorSchemePreference) => {
    setPreferenceState(next)
    try {
      if (next === 'system') {
        window.localStorage.removeItem(THEME_STORAGE_KEY)
      } else {
        window.localStorage.setItem(THEME_STORAGE_KEY, next)
      }
    } catch {
      // Theme still applies to current session even if persistence fails.
    }
  }, [])

  const toggleScheme = useCallback(() => {
    const target: ResolvedColorScheme = resolvedScheme === 'dark' ? 'light' : 'dark'
    if (target === systemScheme) {
      setPreference('system')
    } else {
      setPreference(target)
    }
  }, [resolvedScheme, systemScheme, setPreference])

  const value = useMemo<ColorSchemeContextValue>(
    () => ({
      preference,
      systemScheme,
      resolvedScheme,
      setPreference,
      toggleScheme,
    }),
    [preference, systemScheme, resolvedScheme, setPreference, toggleScheme],
  )

  return <ColorSchemeContext.Provider value={value}>{children}</ColorSchemeContext.Provider>
}
