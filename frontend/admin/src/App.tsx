import { Suspense, lazy } from 'react'
import { QueryClientProvider } from '@tanstack/react-query'
import { Navigate, Outlet, RouterProvider, createBrowserRouter } from 'react-router'
import {
  AuthProvider,
  AuthSplash,
  ColorSchemeProvider,
  ErrorBoundary,
  Skeleton,
  Toaster,
  TooltipProvider,
  createControlPlaneQueryClient,
  useAuth,
} from '@hyperllm/shared'
import { AdminShell } from '@/components/layout/admin-shell'
import { LoginPage } from '@/features/auth/login-page'
import { adminAuthAdapter } from '@/lib/api/auth-adapter'

const WorkspacesPage = lazy(() =>
  import('@/features/workspaces/workspaces-page').then((m) => ({ default: m.WorkspacesPage })),
)
const WorkspaceDetailPage = lazy(() =>
  import('@/features/workspaces/workspace-detail-page').then((m) => ({
    default: m.WorkspaceDetailPage,
  })),
)
const AccountsPage = lazy(() =>
  import('@/features/accounts/accounts-page').then((m) => ({ default: m.AccountsPage })),
)
const ProvidersPage = lazy(() =>
  import('@/features/providers/providers-page').then((m) => ({ default: m.ProvidersPage })),
)
const ModelsPage = lazy(() =>
  import('@/features/models/models-page').then((m) => ({ default: m.ModelsPage })),
)
const RequestLogsPage = lazy(() =>
  import('@/features/request-logs/request-logs-page').then((m) => ({
    default: m.RequestLogsPage,
  })),
)
const AuditLogsPage = lazy(() =>
  import('@/features/audit-logs/audit-logs-page').then((m) => ({ default: m.AuditLogsPage })),
)

const queryClient = createControlPlaneQueryClient()

function PageFallback() {
  return (
    <div className="space-y-4 py-2">
      <Skeleton className="h-9 w-56 rounded-[12px]" />
      <Skeleton className="h-56 w-full rounded-[20px]" />
    </div>
  )
}

function RequireAdmin() {
  const { isAuthenticated, isBootstrapping } = useAuth()
  if (isBootstrapping) {
    return <AuthSplash title="HyperLLM" subtitle="正在恢复运营控制面会话…" />
  }
  if (!isAuthenticated) {
    return <Navigate to="/login" replace />
  }
  return <AdminShell />
}

function GuestOnly() {
  const { isAuthenticated, isBootstrapping } = useAuth()
  if (isBootstrapping) {
    return <AuthSplash title="HyperLLM" subtitle="正在检查会话状态…" />
  }
  if (isAuthenticated) {
    return <Navigate to="/workspaces" replace />
  }
  return <Outlet />
}

const router = createBrowserRouter([
  {
    element: <GuestOnly />,
    children: [{ path: '/login', element: <LoginPage /> }],
  },
  {
    element: <RequireAdmin />,
    children: [
      { index: true, element: <Navigate to="/workspaces" replace /> },
      {
        path: 'workspaces',
        element: (
          <Suspense fallback={<PageFallback />}>
            <WorkspacesPage />
          </Suspense>
        ),
      },
      {
        path: 'workspaces/:id',
        element: (
          <Suspense fallback={<PageFallback />}>
            <WorkspaceDetailPage />
          </Suspense>
        ),
      },
      {
        path: 'accounts',
        element: (
          <Suspense fallback={<PageFallback />}>
            <AccountsPage />
          </Suspense>
        ),
      },
      {
        path: 'providers',
        element: (
          <Suspense fallback={<PageFallback />}>
            <ProvidersPage />
          </Suspense>
        ),
      },
      {
        path: 'models',
        element: (
          <Suspense fallback={<PageFallback />}>
            <ModelsPage />
          </Suspense>
        ),
      },
      {
        path: 'request-logs',
        element: (
          <Suspense fallback={<PageFallback />}>
            <RequestLogsPage />
          </Suspense>
        ),
      },
      {
        path: 'audit-logs',
        element: (
          <Suspense fallback={<PageFallback />}>
            <AuditLogsPage />
          </Suspense>
        ),
      },
      { path: '*', element: <Navigate to="/workspaces" replace /> },
    ],
  },
])

export function App() {
  return (
    <ErrorBoundary>
      <ColorSchemeProvider>
        <QueryClientProvider client={queryClient}>
          <AuthProvider adapter={adminAuthAdapter}>
            <TooltipProvider>
              <RouterProvider router={router} />
              <Toaster />
            </TooltipProvider>
          </AuthProvider>
        </QueryClientProvider>
      </ColorSchemeProvider>
    </ErrorBoundary>
  )
}
