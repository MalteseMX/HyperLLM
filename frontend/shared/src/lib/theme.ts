export type ColorSchemePreference = 'system' | 'light' | 'dark'
export type ResolvedColorScheme = 'light' | 'dark'

export const THEME_STORAGE_KEY = 'color-scheme'

export function readStoredColorScheme(): ColorSchemePreference {
  try {
    const val = window.localStorage.getItem(THEME_STORAGE_KEY)
    if (val === 'light' || val === 'dark') {
      return val
    }
  } catch {
    // Ignore storage access errors in restricted browsing contexts.
  }
  return 'system'
}

export function readSystemColorScheme(): ResolvedColorScheme {
  if (typeof window === 'undefined' || !window.matchMedia) {
    return 'light'
  }
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export function syncColorSchemeMeta(
  preference: ColorSchemePreference,
  resolved: ResolvedColorScheme,
): void {
  const colorSchemeMeta = document.querySelector('meta[name="color-scheme"]')
  const metaContent = preference === 'system' ? 'light dark' : preference
  if (colorSchemeMeta) {
    colorSchemeMeta.setAttribute('content', metaContent)
  }

  const themeColor = resolved === 'dark' ? '#000000' : '#f2f2f7'
  let dynamicThemeMeta = document.querySelector('meta[name="theme-color"][data-dynamic="true"]')
  if (preference === 'system') {
    dynamicThemeMeta?.remove()
  } else {
    if (!dynamicThemeMeta) {
      dynamicThemeMeta = document.createElement('meta')
      dynamicThemeMeta.setAttribute('name', 'theme-color')
      dynamicThemeMeta.setAttribute('data-dynamic', 'true')
      document.head.appendChild(dynamicThemeMeta)
    }
    dynamicThemeMeta.setAttribute('content', themeColor)
  }
}
