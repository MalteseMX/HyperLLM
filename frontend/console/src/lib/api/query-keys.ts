export const consoleQueryKeys = {
  workspaces: {
    all: ['console', 'workspaces'] as const,
    detail: (id: string) => ['console', 'workspaces', 'detail', id] as const,
    members: (id: string) => ['console', 'workspaces', 'members', id] as const,
    projects: (id: string) => ['console', 'workspaces', 'projects', id] as const,
    wallet: (id: string) => ['console', 'workspaces', 'wallet', id] as const,
    requestLogs: (id: string, filters: Record<string, unknown>) =>
      ['console', 'workspaces', 'requestLogs', id, filters] as const,
  },
  projects: {
    detail: (id: string) => ['console', 'projects', 'detail', id] as const,
    apiKeys: (id: string) => ['console', 'projects', 'apiKeys', id] as const,
  },
  models: {
    all: ['console', 'models'] as const,
    detail: (name: string) => ['console', 'models', 'detail', name] as const,
  },
}
