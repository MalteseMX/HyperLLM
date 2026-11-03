import { BrowserRouter, Navigate, Route, Routes } from 'react-router'
import { AppShell } from '@/components/layout/app-shell'
import { RequireAuth } from '@/components/layout/require-auth'
import { AccountPage } from '@/features/account/account-page'
import { ModelPage, ModelsPage } from '@/features/models/models-page'
import { WalletPage } from '@/features/workspaces/wallet-page'
import { RequestLogsPage } from '@/features/workspaces/request-logs-page'
import { ProjectPage, ProjectsPage, WorkspaceApiKeysPage } from '@/features/workspaces/projects-page'
import { MembersPage } from '@/features/workspaces/members-page'
import { WorkspaceLayout, WorkspaceOverview, WorkspacesPage } from '@/features/workspaces/workspaces-page'
import { LoginPage } from '@/features/auth/login-page'

function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<RequireAuth />}>
          <Route element={<AppShell />}>
            <Route path="/" element={<Navigate to="/workspaces" replace />} />
            <Route path="/workspaces" element={<WorkspacesPage />} />
            <Route path="/workspaces/:workspaceId" element={<WorkspaceLayout />}><Route index element={<WorkspaceOverview />} /><Route path="members" element={<MembersPage />} /><Route path="api-keys" element={<WorkspaceApiKeysPage />} /><Route path="projects" element={<ProjectsPage />} /><Route path="projects/:projectId" element={<ProjectPage />} /><Route path="wallet" element={<WalletPage />} /><Route path="request-logs" element={<RequestLogsPage />} /></Route>
            <Route path="/models" element={<ModelsPage />} />
            <Route path="/models/:modelId" element={<ModelPage />} />
            <Route path="/account" element={<AccountPage />} />
            <Route path="*" element={<h1 className="text-xl font-semibold">页面不存在</h1>} />
          </Route>
        </Route>
      </Routes>
    </BrowserRouter>
  )
}

export default App
