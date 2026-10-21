import {
  BoxesIcon,
  Building2Icon,
  ScrollTextIcon,
  ServerIcon,
  ShieldCheckIcon,
  UserRoundIcon,
  UsersIcon,
} from 'lucide-react'
import { Link, Outlet, useLocation, useNavigate } from 'react-router'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from '@/components/ui/breadcrumb'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
} from '@/components/ui/sidebar'
import { useAuth } from '@/features/auth/auth-context'

interface NavItem {
  label: string
  to: string
  icon: typeof Building2Icon
  matches: string[]
}

const NAV_GROUPS: Array<{ label: string; items: NavItem[] }> = [
  {
    label: '租户',
    items: [
      {
        label: '工作区',
        to: '/workspaces',
        icon: Building2Icon,
        matches: ['/workspaces'],
      },
      { label: '用户', to: '/users', icon: UsersIcon, matches: ['/users'] },
    ],
  },
  {
    label: '目录',
    items: [
      {
        label: '供应商',
        to: '/providers',
        icon: ServerIcon,
        matches: ['/providers', '/provider-models'],
      },
      {
        label: '模型组',
        to: '/catalog/model-groups',
        icon: BoxesIcon,
        matches: ['/catalog'],
      },
    ],
  },
  {
    label: '治理',
    items: [
      {
        label: '管理员',
        to: '/admins',
        icon: ShieldCheckIcon,
        matches: ['/admins'],
      },
      {
        label: '审计日志',
        to: '/audit-logs',
        icon: ScrollTextIcon,
        matches: ['/audit-logs'],
      },
    ],
  },
]

const ALL_ITEMS = NAV_GROUPS.flatMap((group) => group.items)

function isActive(pathname: string, item: NavItem): boolean {
  return item.matches.some(
    (prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`),
  )
}

function sectionLabel(pathname: string): string {
  const item = ALL_ITEMS.find((candidate) => isActive(pathname, candidate))
  if (item) {
    return item.label
  }
  if (pathname.startsWith('/account')) {
    return '账户安全'
  }
  return ''
}

export function AppShell() {
  const { admin, logout } = useAuth()
  const location = useLocation()
  const navigate = useNavigate()
  const section = sectionLabel(location.pathname)

  const displayName = admin?.displayName?.trim() || admin?.email || ''
  const initials = displayName.slice(0, 2).toUpperCase()

  async function handleLogout() {
    await logout()
    navigate('/login', { replace: true })
  }

  return (
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarHeader>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton size="lg" render={<Link to="/" />} tooltip="HyperLLM">
                <UserRoundIcon />
                <span className="font-semibold">HyperLLM</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarHeader>
        <SidebarContent>
          {NAV_GROUPS.map((group) => (
            <SidebarGroup key={group.label}>
              <SidebarGroupLabel>{group.label}</SidebarGroupLabel>
              <SidebarGroupContent>
                <SidebarMenu>
                  {group.items.map((item) => (
                    <SidebarMenuItem key={item.to}>
                      <SidebarMenuButton
                        render={<Link to={item.to} />}
                        isActive={isActive(location.pathname, item)}
                        tooltip={item.label}
                      >
                        <item.icon />
                        <span>{item.label}</span>
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  ))}
                </SidebarMenu>
              </SidebarGroupContent>
            </SidebarGroup>
          ))}
        </SidebarContent>
        <SidebarFooter />
        <SidebarRail />
      </Sidebar>

      <SidebarInset>
        <header className="flex h-12 shrink-0 items-center gap-2 border-b px-3">
          <SidebarTrigger />
          <Breadcrumb>
            <BreadcrumbList>
              <BreadcrumbItem>
                <BreadcrumbLink render={<Link to="/" />}>HyperLLM</BreadcrumbLink>
              </BreadcrumbItem>
              {section ? (
                <>
                  <BreadcrumbSeparator />
                  <BreadcrumbItem>
                    <BreadcrumbPage>{section}</BreadcrumbPage>
                  </BreadcrumbItem>
                </>
              ) : null}
            </BreadcrumbList>
          </Breadcrumb>
          <div className="ml-auto">
            <DropdownMenu>
              <DropdownMenuTrigger
                render={
                  <Button variant="ghost" size="sm" className="gap-2">
                    <Avatar size="sm">
                      <AvatarFallback>{initials || 'A'}</AvatarFallback>
                    </Avatar>
                    <span className="hidden max-w-48 truncate sm:inline">
                      {admin?.email ?? ''}
                    </span>
                  </Button>
                }
              />
              <DropdownMenuContent align="end" className="w-56">
                <DropdownMenuLabel className="truncate">
                  {admin?.email ?? ''}
                </DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuItem onClick={() => navigate('/account')}>
                  账户安全
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => void handleLogout()}
                >
                  退出登录
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </header>
        <div className="flex min-w-0 flex-1 flex-col gap-6 p-4 md:p-6">
          <Outlet />
        </div>
      </SidebarInset>
    </SidebarProvider>
  )
}
