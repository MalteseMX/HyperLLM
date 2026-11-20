import { useMemo } from 'react'
import { Link } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { ArrowRight, Building2 } from 'lucide-react'
import {
  Button,
  Card,
  CardContent,
  EmptyState,
  PageHeader,
  QueryErrorCard,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Skeleton,
  useUrlFilters,
} from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import { adminQueryKeys } from '@/lib/api/query-keys'
import { WorkspaceRequestLogsPanel } from '../workspaces/workspace-request-logs-panel'

const FILTER_DEFAULTS = {
  workspace_id: '',
}

export function RequestLogsPage() {
  const { values, setFilters } = useUrlFilters(FILTER_DEFAULTS)

  const workspacesQuery = useQuery({
    queryKey: adminQueryKeys.workspaces.list(0, 100),
    queryFn: () => adminApi.listWorkspaces({ limit: 100, offset: 0 }),
  })

  const workspaces = useMemo(() => workspacesQuery.data?.items ?? [], [workspacesQuery.data?.items])

  const effectiveWorkspaceId = useMemo(() => {
    if (values.workspace_id && workspaces.some((ws) => ws.id === values.workspace_id)) {
      return values.workspace_id
    }
    return workspaces[0]?.id ?? ''
  }, [values.workspace_id, workspaces])

  return (
    <div className="space-y-6">
      <PageHeader
        title="请求日志抽查"
        subtitle="按工作区检索 ClickHouse 网关请求指标，并对存在对象存储归档的请求触发强制审计后查阅原文。"
        actions={
          effectiveWorkspaceId ? (
            <Link to={`/workspaces/${effectiveWorkspaceId}`}>
              <Button type="button" variant="outline">
                前往工作区详情
                <ArrowRight className="size-4" />
              </Button>
            </Link>
          ) : null
        }
      />

      {workspacesQuery.isError ? (
        <QueryErrorCard error={workspacesQuery.error} onRetry={() => void workspacesQuery.refetch()} />
      ) : workspacesQuery.isLoading ? (
        <Skeleton className="h-24 w-full rounded-[20px]" />
      ) : workspaces.length === 0 ? (
        <Card>
          <CardContent className="p-0">
            <EmptyState
              icon={<Building2 />}
              title="暂无可查询的工作区"
              description="先创建一个工作区后再检索对应网关请求日志。"
            />
          </CardContent>
        </Card>
      ) : (
        <>
          <Card>
            <CardContent className="flex flex-wrap items-center justify-between gap-4 pt-5">
              <div className="space-y-0.5">
                <div className="text-sm font-semibold text-foreground">目标查询工作区</div>
                <div className="text-xs text-muted-foreground">
                  请求日志与归档隔离保存在各自工作区下，支持按模型、结果状态和本地时间范围过滤。
                </div>
              </div>
              <div className="min-w-[260px]">
                <Select
                  value={effectiveWorkspaceId}
                  onValueChange={(next) => {
                    if (next) setFilters({ workspace_id: next })
                  }}
                >
                  <SelectTrigger aria-label="选择目标工作区">
                    <SelectValue placeholder="选择工作区…" />
                  </SelectTrigger>
                  <SelectContent>
                    {workspaces.map((ws) => (
                      <SelectItem key={ws.id} value={ws.id}>
                        {ws.name} ({ws.slug})
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </CardContent>
          </Card>

          {effectiveWorkspaceId ? (
            <WorkspaceRequestLogsPanel workspaceId={effectiveWorkspaceId} />
          ) : null}
        </>
      )}
    </div>
  )
}
