import { useEffect } from 'react'
import { useQuery } from '@tanstack/react-query'
import { BoxesIcon, Building2Icon, FolderIcon, KeyRoundIcon, LayoutDashboardIcon, ScrollTextIcon, UsersIcon, UserRoundIcon, WalletIcon } from 'lucide-react'
import { Link, Outlet, useLocation, useNavigate } from 'react-router'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Sidebar, SidebarContent, SidebarGroup, SidebarGroupContent, SidebarHeader, SidebarInset, SidebarMenu, SidebarMenuButton, SidebarMenuItem, SidebarProvider, SidebarRail, SidebarTrigger } from '@/components/ui/sidebar'
import { useAuth } from '@/features/auth/auth-context'
import { listWorkspaces } from '@/lib/api/endpoints'

export function AppShell() {
  const { user, logout } = useAuth()
  const location = useLocation()
  const navigate = useNavigate()
  const workspaces = useQuery({ queryKey: ['workspaces'], queryFn: listWorkspaces })
  const routeWorkspaceId = location.pathname.match(/^\/workspaces\/([^/]+)/)?.[1]
  const savedWorkspaceId = localStorage.getItem('console-workspace-id')
  const selectedWorkspace = workspaces.data?.find((workspace) => workspace.id === routeWorkspaceId)
    ?? workspaces.data?.find((workspace) => workspace.id === savedWorkspaceId)
    ?? workspaces.data?.[0]
  const workspaceId = selectedWorkspace?.id

  useEffect(() => {
    if (routeWorkspaceId && workspaces.data?.some((workspace) => workspace.id === routeWorkspaceId)) {
      localStorage.setItem('console-workspace-id', routeWorkspaceId)
    }
  }, [routeWorkspaceId, workspaces.data])

  const items = [
    { label: '工作区', to: '/workspaces', icon: Building2Icon, active: location.pathname === '/workspaces' },
    ...(workspaceId ? [
      { label: '概览', to: `/workspaces/${workspaceId}`, icon: LayoutDashboardIcon, active: location.pathname === `/workspaces/${workspaceId}` },
      { label: '项目', to: `/workspaces/${workspaceId}/projects`, icon: FolderIcon, active: location.pathname.startsWith(`/workspaces/${workspaceId}/projects`) },
      { label: 'API 密钥', to: `/workspaces/${workspaceId}/api-keys`, icon: KeyRoundIcon, active: location.pathname.startsWith(`/workspaces/${workspaceId}/api-keys`) },
      { label: '成员', to: `/workspaces/${workspaceId}/members`, icon: UsersIcon, active: location.pathname.startsWith(`/workspaces/${workspaceId}/members`) },
      { label: '钱包', to: `/workspaces/${workspaceId}/wallet`, icon: WalletIcon, active: location.pathname.startsWith(`/workspaces/${workspaceId}/wallet`) },
      { label: '请求日志', to: `/workspaces/${workspaceId}/request-logs`, icon: ScrollTextIcon, active: location.pathname.startsWith(`/workspaces/${workspaceId}/request-logs`) },
    ] : []),
    { label: '模型', to: '/models', icon: BoxesIcon, active: location.pathname.startsWith('/models') },
  ]

  function switchWorkspace(id: string) {
    localStorage.setItem('console-workspace-id', id)
    const section = location.pathname.match(/^\/workspaces\/[^/]+\/(members|projects|wallet|api-keys|request-logs)/)?.[1]
    navigate(`/workspaces/${id}${section ? `/${section}` : ''}`)
  }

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
        <SidebarContent><SidebarGroup><SidebarGroupContent>
          {selectedWorkspace && <select aria-label="切换工作区" className="border-input bg-background mb-3 h-9 w-full rounded-md border px-2 text-sm group-data-[collapsible=icon]:hidden" value={selectedWorkspace.id} onChange={(event) => switchWorkspace(event.target.value)}>{workspaces.data?.map((workspace) => <option value={workspace.id} key={workspace.id}>{workspace.name}</option>)}</select>}
          <SidebarMenu>
          {items.map((item) => (
            <SidebarMenuItem key={item.to}>
              <SidebarMenuButton render={<Link to={item.to} />} isActive={item.active} tooltip={item.label}>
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
          <span className="text-sm">{items.find((item) => item.active)?.label ?? '账户'}</span>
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
