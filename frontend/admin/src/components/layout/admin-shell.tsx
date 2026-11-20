import { AppShell, StatusBadge, useAuth } from '@hyperllm/shared'
import type { AdminAccountDTO } from '@/lib/types/admin'
import { ADMIN_NAV_GROUPS, ADMIN_NAV_ITEMS } from './nav-items'

export function AdminShell() {
  const { principal } = useAuth<AdminAccountDTO>()
  const isSuper = principal?.role === 'super_admin'

  return (
    <AppShell
      appName="HyperLLM"
      appSubtitle="运营控制面 · Admin"
      logoLabel="H"
      logoClassName="bg-[#564ade]"
      sidebarStorageKey="hyperllm.admin.sidebar.collapsed"
      navGroups={ADMIN_NAV_GROUPS}
      navItems={ADMIN_NAV_ITEMS}
      toolbarBadge={
        principal ? (
          <StatusBadge
            label={isSuper ? 'super_admin' : 'admin'}
            tone={isSuper ? 'default' : 'secondary'}
          />
        ) : null
      }
    />
  )
}
