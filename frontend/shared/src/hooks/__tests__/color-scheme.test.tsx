import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it } from 'vitest'
import { useColorScheme } from '../color-scheme-context'
import { ColorSchemeProvider } from '../use-color-scheme'

function setupMeta() {
  document.head.innerHTML = '<meta name="color-scheme" content="light dark">'
}

describe('ColorSchemeProvider', () => {
  afterEach(() => {
    window.localStorage.clear()
    document.head.innerHTML = ''
  })

  it('defaults to system and clears override when smart-toggled back to OS scheme', () => {
    setupMeta()
    const wrapper = ({ children }: { children: ReactNode }) => (
      <ColorSchemeProvider>{children}</ColorSchemeProvider>
    )
    const { result } = renderHook(() => useColorScheme(), { wrapper })

    expect(result.current.preference).toBe('system')
    expect(result.current.resolvedScheme).toBe('light')
    expect(document.querySelector('meta[name="color-scheme"]')?.getAttribute('content')).toBe(
      'light dark',
    )

    act(() => {
      result.current.toggleScheme()
    })
    expect(result.current.preference).toBe('dark')
    expect(window.localStorage.getItem('color-scheme')).toBe('dark')
    expect(document.querySelector('meta[name="color-scheme"]')?.getAttribute('content')).toBe(
      'dark',
    )

    // Toggling back matches OS (light) -> clears explicit override and returns to system tracking.
    act(() => {
      result.current.toggleScheme()
    })
    expect(result.current.preference).toBe('system')
    expect(window.localStorage.getItem('color-scheme')).toBeNull()
    expect(document.querySelector('meta[name="color-scheme"]')?.getAttribute('content')).toBe(
      'light dark',
    )
  })
})
