import { BoxesIcon, Building2Icon, UserRoundIcon } from 'lucide-react'
import { Link, Outlet, useLocation, useNavigate } from 'react-router'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Sidebar, SidebarContent, SidebarGroup, SidebarGroupContent, SidebarHeader, SidebarInset, SidebarMenu, SidebarMenuButton, SidebarMenuItem, SidebarProvider, SidebarRail, SidebarTrigger } from '@/components/ui/sidebar'
import { useAuth } from '@/features/auth/auth-context'

export function AppShell() {
  const { user, logout } = useAuth()
  const location = useLocation()
  const navigate = useNavigate()
  const items = [
    { label: '工作区', to: '/workspaces', icon: Building2Icon },
    { label: '模型', to: '/models', icon: BoxesIcon },
  ]

  async function handleLogout() {
    try {
      await logout()
    } finally {
      navigate('/login', { replace: true })
    }
  }

  return (
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarHeader><SidebarMenu><SidebarMenuItem>
          <SidebarMenuButton size="lg" render={<Link to="/" />} tooltip="HyperLLM">
            <UserRoundIcon /><span className="font-semibold">HyperLLM</span>
          </SidebarMenuButton>
        </SidebarMenuItem></SidebarMenu></SidebarHeader>
        <SidebarContent><SidebarGroup><SidebarGroupContent><SidebarMenu>
          {items.map((item) => (
            <SidebarMenuItem key={item.to}>
              <SidebarMenuButton render={<Link to={item.to} />} isActive={location.pathname.startsWith(item.to)} tooltip={item.label}>
                <item.icon /><span>{item.label}</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          ))}
        </SidebarMenu></SidebarGroupContent></SidebarGroup></SidebarContent>
        <SidebarRail />
      </Sidebar>
      <SidebarInset>
        <header className="flex h-12 shrink-0 items-center gap-2 border-b px-3">
          <SidebarTrigger />
          <span className="text-sm">{items.find((item) => location.pathname.startsWith(item.to))?.label ?? '账户'}</span>
          <div className="ml-auto">
            <DropdownMenu>
              <DropdownMenuTrigger render={<Button variant="ghost" size="sm">{user?.displayName || user?.email || '账户'}</Button>} />
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>{user?.email}</DropdownMenuLabel><DropdownMenuSeparator />
                <DropdownMenuItem onClick={() => navigate('/account')}>账户安全</DropdownMenuItem>
                <DropdownMenuItem variant="destructive" onClick={() => void handleLogout()}>退出登录</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </header>
        <div className="flex min-w-0 flex-1 flex-col gap-6 p-4 md:p-6"><Outlet /></div>
      </SidebarInset>
    </SidebarProvider>
  )
}
