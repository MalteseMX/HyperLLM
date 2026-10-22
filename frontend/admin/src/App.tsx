import { BrowserRouter, Navigate, Route, Routes } from 'react-router'
import { NotFoundPage } from '@/app/not-found-page'
import { AppShell } from '@/components/layout/app-shell'
import { RequireAuth } from '@/components/layout/require-auth'
import { AccountPage } from '@/features/account/account-page'
import { AdminsPage } from '@/features/admins/admins-page'
import { AuditLogsPage } from '@/features/audit/audit-logs-page'
import { LoginPage } from '@/features/auth/login-page'
import { DownstreamModelPage } from '@/features/catalog/downstream-model-page'
import { ModelGroupDetailPage } from '@/features/catalog/model-group-detail-page'
import { ModelGroupsPage } from '@/features/catalog/model-groups-page'
import { ProviderDetailPage } from '@/features/providers/provider-detail-page'
import { ProviderModelPage } from '@/features/providers/provider-model-page'
import { ProvidersPage } from '@/features/providers/providers-page'
import { UsersPage } from '@/features/users/users-page'
import { WorkspaceDetailPage } from '@/features/workspaces/workspace-detail-page'
import { WorkspacesPage } from '@/features/workspaces/workspaces-page'

function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<RequireAuth />}>
          <Route element={<AppShell />}>
            <Route path="/" element={<Navigate to="/workspaces" replace />} />
            <Route path="/account" element={<AccountPage />} />
            <Route path="/workspaces" element={<WorkspacesPage />} />
            <Route
              path="/workspaces/:workspaceId"
              element={<WorkspaceDetailPage />}
            />
            <Route path="/users" element={<UsersPage />} />
            <Route path="/admins" element={<AdminsPage />} />
            <Route path="/providers" element={<ProvidersPage />} />
            <Route path="/providers/:providerId" element={<ProviderDetailPage />} />
            <Route
              path="/provider-models/:providerModelId"
              element={<ProviderModelPage />}
            />
            <Route path="/catalog/model-groups" element={<ModelGroupsPage />} />
            <Route
              path="/catalog/model-groups/:groupId"
              element={<ModelGroupDetailPage />}
            />
            <Route
              path="/catalog/downstream-models/:modelId"
              element={<DownstreamModelPage />}
            />
            <Route path="/audit-logs" element={<AuditLogsPage />} />
            <Route path="*" element={<NotFoundPage />} />
          </Route>
        </Route>
      </Routes>
    </BrowserRouter>
  )
}

export default App
