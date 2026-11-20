import type { LucideIcon } from 'lucide-react'

export interface NavItemConfig {
  path: string
  label: string
  group: string
  keywords: string[]
  icon: LucideIcon
}

export interface PaletteCommand {
  id: string
  label: string
  subtitle: string
  keywords: string[]
  icon: LucideIcon
  run: () => void
}

export function matchNavItem(pathname: string, items: NavItemConfig[]): NavItemConfig {
  const exact = items.find((item) => item.path === pathname)
  if (exact) return exact
  const prefix = items
    .filter((item) => item.path !== '/' && pathname.startsWith(item.path))
    .sort((a, b) => b.path.length - a.path.length)[0]
  return prefix ?? items[0]
}
