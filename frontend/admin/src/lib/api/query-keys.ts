export const adminQueryKeys = {
  admins: {
    all: ['admin', 'admins'] as const,
    list: (offset: number, limit = 50) => ['admin', 'admins', 'list', offset, limit] as const,
    detail: (id: string) => ['admin', 'admins', 'detail', id] as const,
  },
  users: {
    all: ['admin', 'users'] as const,
    list: (offset: number, limit = 50) => ['admin', 'users', 'list', offset, limit] as const,
    detail: (id: string) => ['admin', 'users', 'detail', id] as const,
    workspaces: (userId: string) => ['admin', 'users', 'workspaces', userId] as const,
  },
  workspaces: {
    all: ['admin', 'workspaces'] as const,
    list: (offset: number, limit = 50) => ['admin', 'workspaces', 'list', offset, limit] as const,
    detail: (id: string) => ['admin', 'workspaces', 'detail', id] as const,
    members: (id: string) => ['admin', 'workspaces', 'members', id] as const,
    projects: (id: string) => ['admin', 'workspaces', 'projects', id] as const,
    wallet: (id: string) => ['admin', 'workspaces', 'wallet', id] as const,
    adjustments: (id: string, offset: number, limit = 50) =>
      ['admin', 'workspaces', 'adjustments', id, offset, limit] as const,
    requestLogs: (id: string, filters: Record<string, unknown>) =>
      ['admin', 'workspaces', 'requestLogs', id, filters] as const,
  },
  projects: {
    detail: (id: string) => ['admin', 'projects', 'detail', id] as const,
    apiKeys: (id: string) => ['admin', 'projects', 'apiKeys', id] as const,
  },
  catalog: {
    providersAll: ['admin', 'providers'] as const,
    providers: (offset: number, limit = 50) => ['admin', 'providers', 'list', offset, limit] as const,
    providerDetail: (id: string) => ['admin', 'providers', 'detail', id] as const,
    providerModels: (providerId: string) => ['admin', 'providers', 'models', providerId] as const,
    providerModelDetail: (id: string) => ['admin', 'providerModels', id] as const,
    modelGroupsAll: ['admin', 'modelGroups'] as const,
    modelGroups: (offset: number, limit = 50) =>
      ['admin', 'modelGroups', 'list', offset, limit] as const,
    modelGroupDetail: (id: string) => ['admin', 'modelGroups', 'detail', id] as const,
    downstreamModels: (groupId: string) => ['admin', 'downstreamModels', 'group', groupId] as const,
    downstreamModelDetail: (id: string) => ['admin', 'downstreamModels', 'detail', id] as const,
    routes: (downstreamModelId: string) => ['admin', 'routes', downstreamModelId] as const,
    routeDetail: (id: string) => ['admin', 'routes', 'detail', id] as const,
    prices: (scope: string, targetId: string) => ['admin', 'prices', scope, targetId] as const,
    priceDetail: (id: string) => ['admin', 'prices', 'detail', id] as const,
  },
  payloads: {
    detail: (wsId: string, reqId: string) => ['admin', 'payload', wsId, reqId] as const,
  },
  auditLogs: {
    list: (filters: Record<string, unknown>) => ['admin', 'auditLogs', filters] as const,
  },
}
