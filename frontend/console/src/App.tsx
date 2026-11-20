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
import { ConsoleShell } from '@/components/layout/console-shell'
import { LoginPage } from '@/features/auth/login-page'
import { consoleAuthAdapter } from '@/lib/api/auth-adapter'
import { WorkspaceProvider } from '@/stores/workspace-context'

const OverviewPage = lazy(() =>
  import('@/features/overview/overview-page').then((m) => ({ default: m.OverviewPage })),
)
const ProjectsPage = lazy(() =>
  import('@/features/projects/projects-page').then((m) => ({ default: m.ProjectsPage })),
)
const RequestLogsPage = lazy(() =>
  import('@/features/request-logs/request-logs-page').then((m) => ({
    default: m.RequestLogsPage,
  })),
)
const ModelsPage = lazy(() =>
  import('@/features/models/models-page').then((m) => ({ default: m.ModelsPage })),
)
const MembersPage = lazy(() =>
  import('@/features/members/members-page').then((m) => ({ default: m.MembersPage })),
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

function RequireUser() {
  const { isAuthenticated, isBootstrapping } = useAuth()
  if (isBootstrapping) {
    return <AuthSplash title="HyperLLM" subtitle="正在恢复开发者控制台会话…" />
  }
  if (!isAuthenticated) {
    return <Navigate to="/login" replace />
  }
  return (
    <WorkspaceProvider>
      <ConsoleShell />
    </WorkspaceProvider>
  )
}

function GuestOnly() {
  const { isAuthenticated, isBootstrapping } = useAuth()
  if (isBootstrapping) {
    return <AuthSplash title="HyperLLM" subtitle="正在检查会话状态…" />
  }
  if (isAuthenticated) {
    return <Navigate to="/overview" replace />
  }
  return <Outlet />
}

const router = createBrowserRouter([
  {
    element: <GuestOnly />,
    children: [{ path: '/login', element: <LoginPage /> }],
  },
  {
    element: <RequireUser />,
    children: [
      { index: true, element: <Navigate to="/overview" replace /> },
      {
        path: 'overview',
        element: (
          <Suspense fallback={<PageFallback />}>
            <OverviewPage />
          </Suspense>
        ),
      },
      {
        path: 'projects',
        element: (
          <Suspense fallback={<PageFallback />}>
            <ProjectsPage />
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
        path: 'models',
        element: (
          <Suspense fallback={<PageFallback />}>
            <ModelsPage />
          </Suspense>
        ),
      },
      {
        path: 'members',
        element: (
          <Suspense fallback={<PageFallback />}>
            <MembersPage />
          </Suspense>
        ),
      },
      { path: '*', element: <Navigate to="/overview" replace /> },
    ],
  },
])

export function App() {
  return (
    <ErrorBoundary>
      <ColorSchemeProvider>
        <QueryClientProvider client={queryClient}>
          <AuthProvider adapter={consoleAuthAdapter}>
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
