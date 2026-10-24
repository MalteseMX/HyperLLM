import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { PencilIcon, PlusIcon } from 'lucide-react'
import { Link, Navigate, useParams } from 'react-router'
import { CopyButton } from '@/components/common/copy-button'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { JsonBlock } from '@/components/common/json-block'
import { PageHeader } from '@/components/common/page-header'
import { StatusBadge } from '@/components/common/status-badge'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { getDownstreamModel, listRoutes } from '@/lib/api/endpoints'
import type { Route } from '@/lib/api/types'
import { formatDateTime, shortId } from '@/lib/format'
import { DownstreamModelDialog } from '@/features/catalog/downstream-model-dialog'
import { RouteDialog } from '@/features/catalog/route-dialog'
import { useProviderModelLookup } from '@/features/catalog/use-provider-model-lookup'
import { PriceVersionsSection } from '@/features/pricing/price-versions-section'

export function DownstreamModelPage() {
  const params = useParams()
  const modelId = params.modelId ?? ''
  const [editOpen, setEditOpen] = useState(false)
  const [routeOpen, setRouteOpen] = useState(false)
  const [editingRoute, setEditingRoute] = useState<Route | null>(null)

  const modelQuery = useQuery({
    queryKey: ['downstream', modelId],
    queryFn: () => getDownstreamModel(modelId),
    enabled: modelId !== '',
  })

  const routesQuery = useQuery({
    queryKey: ['downstream', modelId, 'routes'],
    queryFn: () => listRoutes(modelId),
    enabled: modelId !== '',
  })

  const lookup = useProviderModelLookup()

  if (!modelId) {
    return <Navigate to="/catalog/model-groups" replace />
  }

  if (modelQuery.isPending) {
    return <TableSkeleton rows={4} />
  }

  if (modelQuery.isError) {
    return (
      <ErrorState
        error={modelQuery.error}
        onRetry={() => void modelQuery.refetch()}
      />
    )
  }

  const model = modelQuery.data
  if (!model) {
    return null
  }

  const routes = routesQuery.data ?? []

  function openCreateRoute() {
    setEditingRoute(null)
    setRouteOpen(true)
  }

  function openEditRoute(route: Route) {
    setEditingRoute(route)
    setRouteOpen(true)
  }

  return (
    <div className="flex min-w-0 flex-col gap-6">
      <PageHeader
        title={model.name}
        description={model.displayName}
        backTo={`/catalog/model-groups/${model.modelGroupId}`}
        actions={
          <>
            <StatusBadge status={model.status} />
            <Button variant="outline" onClick={() => setEditOpen(true)}>
              <PencilIcon />
              编辑
            </Button>
          </>
        }
      />

      <section className="flex flex-col gap-4">
        <h2 className="text-base font-medium">设置</h2>
        <dl className="grid gap-4 text-sm sm:grid-cols-2">
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">名称</dt>
            <dd className="font-mono text-xs">{model.name}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">展示名</dt>
            <dd>{model.displayName || '—'}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">模型组 ID</dt>
            <dd className="flex items-center gap-1 font-mono text-xs">
              {model.modelGroupId}
              <CopyButton value={model.modelGroupId} />
            </dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">更新时间</dt>
            <dd className="tabular-nums">{formatDateTime(model.updatedAt)}</dd>
          </div>
        </dl>
      </section>

      <Separator />

      <section className="flex flex-col gap-3">
        <h2 className="text-base font-medium">能力</h2>
        <JsonBlock value={model.capabilities} empty="未配置能力。" />
      </section>

      <Separator />

      <section className="flex flex-col gap-4">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-base font-medium">路由</h2>
          <Button size="sm" onClick={openCreateRoute}>
            <PlusIcon />
            新建路由
          </Button>
        </div>

        {routesQuery.isPending ? (
          <TableSkeleton rows={3} />
        ) : routesQuery.isError ? (
          <ErrorState
            error={routesQuery.error}
            onRetry={() => void routesQuery.refetch()}
          />
        ) : routes.length === 0 ? (
          <EmptyState
            title="还没有路由"
              action={<Button onClick={openCreateRoute}>新建路由</Button>}
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>供应商模型</TableHead>
                <TableHead className="text-right">优先级</TableHead>
                <TableHead className="text-right">权重</TableHead>
                <TableHead className="text-right">最大并发</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>更新时间</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {routes.map((route) => {
                const ref = lookup.byId.get(route.providerModelId)
                return (
                  <TableRow key={route.id}>
                    <TableCell>
                      <div className="flex items-center gap-1">
                        <Link to={`/provider-models/${route.providerModelId}`} className="max-w-72 truncate hover:underline">
                          {ref
                            ? `${ref.providerName} / ${ref.model.upstreamModel}`
                            : shortId(route.providerModelId)}
                        </Link>
                        {!ref ? (
                          <CopyButton value={route.providerModelId} />
                        ) : null}
                      </div>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {route.priority}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {route.weight}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {route.maxConcurrency ?? '—'}
                    </TableCell>
                    <TableCell>
                      <StatusBadge status={route.status} />
                    </TableCell>
                    <TableCell className="tabular-nums">
                      {formatDateTime(route.updatedAt)}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label="编辑路由"
                        onClick={() => openEditRoute(route)}
                      >
                        <PencilIcon />
                      </Button>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        )}
      </section>

      <Separator />

      <PriceVersionsSection scope="downstream" targetId={model.id} />

      <DownstreamModelDialog
        open={editOpen}
        onOpenChange={setEditOpen}
        groupId={model.modelGroupId}
        model={model}
      />

      <RouteDialog
        key={editingRoute?.id ?? 'new-route'}
        open={routeOpen}
        onOpenChange={setRouteOpen}
        downstreamModelId={model.id}
        route={editingRoute}
      />
    </div>
  )
}
