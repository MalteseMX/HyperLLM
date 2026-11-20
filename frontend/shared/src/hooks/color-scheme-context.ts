import { createContext, useContext } from 'react'
import type { ColorSchemePreference, ResolvedColorScheme } from '../lib/theme'

export interface ColorSchemeContextValue {
  preference: ColorSchemePreference
  systemScheme: ResolvedColorScheme
  resolvedScheme: ResolvedColorScheme
  setPreference: (next: ColorSchemePreference) => void
  /**
   * Smart two-state toggle (Modern Web Guidance dark-mode-toggle):
   * Switches to the opposite of the currently rendered scheme; if that matches OS,
   * clears the override so the app resumes tracking system changes.
   */
  toggleScheme: () => void
}

export const ColorSchemeContext = createContext<ColorSchemeContextValue | null>(null)

export function useColorScheme(): ColorSchemeContextValue {
  const ctx = useContext(ColorSchemeContext)
  if (!ctx) {
    throw new Error('useColorScheme must be used inside ColorSchemeProvider')
  }
  return ctx
}
