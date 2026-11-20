import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ArrowRight,
  Coins,
  GitBranch,
  Layers,
  Loader2,
  Pencil,
  Plus,
  Route as RouteIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  DiagnosticSection,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  EmptyState,
  FormField,
  Input,
  PageHeader,
  PaginationBar,
  QueryErrorCard,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  Skeleton,
  StatusBadge,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  Textarea,
  cn,
  formatCatalogStatus,
  formatLocalDateTime,
  formatProtocol,
  formatRoutingStrategy,
  getErrorMessage,
  listEnabledCapabilities,
  middleTruncate,
  useUrlFilters,
} from '@hyperllm/shared'
import { CapabilitiesEditor } from '@/components/catalog/capabilities-editor'
import { adminApi } from '@/lib/api/admin'
import { adminQueryKeys } from '@/lib/api/query-keys'
import type {
  CatalogStatus,
  DownstreamModelDTO,
  ModelGroupDTO,
  ProviderDTO,
  ProviderModelDTO,
  RouteDTO,
  RoutingStrategy,
} from '@/lib/types/admin'

const PAGE_SIZE = 50
const FILTER_DEFAULTS = {
  offset: '0',
  group_id: '',
  model_id: '',
}

interface ProviderModelLookupEntry {
  provider: ProviderDTO
  providerModel: ProviderModelDTO
}

export function ModelsPage() {
  const { values: filters, setFilters } = useUrlFilters(FILTER_DEFAULTS)
  const offset = Math.max(0, Number.parseInt(filters.offset, 10) || 0)

  const [createGroupOpen, setCreateGroupOpen] = useState(false)
  const [editGroupOpen, setEditGroupOpen] = useState(false)
  const [createModelOpen, setCreateModelOpen] = useState(false)
  const [editModelId, setEditModelId] = useState<string | null>(null)
  const [routeDialogState, setRouteDialogState] = useState<
    { mode: 'create' } | { mode: 'edit'; routeId: string } | null
  >(null)

  const groupsQuery = useQuery({
    queryKey: adminQueryKeys.catalog.modelGroups(offset, PAGE_SIZE),
    queryFn: () => adminApi.listModelGroups({ limit: PAGE_SIZE, offset }),
  })

  const groupItems = useMemo(() => groupsQuery.data?.items ?? [], [groupsQuery.data?.items])
  const selectedGroupId = useMemo(() => {
    if (filters.group_id && groupItems.some((g) => g.id === filters.group_id)) {
      return filters.group_id
    }
    return groupItems[0]?.id ?? ''
  }, [filters.group_id, groupItems])

  const groupDetailQuery = useQuery({
    queryKey: adminQueryKeys.catalog.modelGroupDetail(selectedGroupId),
    queryFn: () => adminApi.getModelGroup(selectedGroupId),
    enabled: Boolean(selectedGroupId),
  })

  const downstreamModelsQuery = useQuery({
    queryKey: adminQueryKeys.catalog.downstreamModels(selectedGroupId),
    queryFn: () => adminApi.listDownstreamModels(selectedGroupId),
    enabled: Boolean(selectedGroupId),
  })

  const downstreamItems = useMemo(
    () => downstreamModelsQuery.data ?? [],
    [downstreamModelsQuery.data],
  )

  const selectedModelId = useMemo(() => {
    if (filters.model_id && downstreamItems.some((dm) => dm.id === filters.model_id)) {
      return filters.model_id
    }
    return downstreamItems[0]?.id ?? ''
  }, [downstreamItems, filters.model_id])

  const selectedModelDetailQuery = useQuery({
    queryKey: adminQueryKeys.catalog.downstreamModelDetail(selectedModelId),
    queryFn: () => adminApi.getDownstreamModel(selectedModelId),
    enabled: Boolean(selectedModelId),
  })

  const routesQuery = useQuery({
    queryKey: adminQueryKeys.catalog.routes(selectedModelId),
    queryFn: () => adminApi.listRoutes(selectedModelId),
    enabled: Boolean(selectedModelId),
  })

  const providersQuery = useQuery({
    queryKey: adminQueryKeys.catalog.providers(0, 100),
    queryFn: () => adminApi.listProviders({ limit: 100, offset: 0 }),
  })

  const providers = useMemo(() => providersQuery.data?.items ?? [], [providersQuery.data?.items])

  const providerModelsQueries = useQueries({
    queries: providers.map((provider) => ({
      queryKey: adminQueryKeys.catalog.providerModels(provider.id),
      queryFn: () => adminApi.listProviderModels(provider.id),
    })),
  })

  const providerModelMap = useMemo(() => {
    const map = new Map<string, ProviderModelLookupEntry>()
    providers.forEach((provider, idx) => {
      const models = providerModelsQueries[idx]?.data ?? []
      for (const pm of models) {
        map.set(pm.id, { provider, providerModel: pm })
      }
    })
    return map
  }, [providerModelsQueries, providers])

  const routeBuckets = useMemo(() => {
    const routes = routesQuery.data ?? []
    const byPriority = new Map<number, RouteDTO[]>()
    for (const r of routes) {
      const bucket = byPriority.get(r.priority) ?? []
      bucket.push(r)
      byPriority.set(r.priority, bucket)
    }
    return Array.from(byPriority.entries())
      .sort(([a], [b]) => a - b)
      .map(([priority, list]) => ({
        priority,
        routes: list.toSorted((a, b) => b.weight - a.weight),
      }))
  }, [routesQuery.data])

  const activeGroup = groupDetailQuery.data ?? groupItems.find((g) => g.id === selectedGroupId) ?? null
  const activeModel =
    selectedModelDetailQuery.data ?? downstreamItems.find((m) => m.id === selectedModelId) ?? null

  return (
    <div className="space-y-6">
      <PageHeader
        title="模型组与路由"
        subtitle="按模型组规划调度策略，对外暴露稳定模型名，并以 Priority 分桶方式编排多上游路由与故障降级。"
        actions={
          <Button type="button" onClick={() => setCreateGroupOpen(true)}>
            <Plus className="size-4" strokeWidth={1.75} />
            新建模型组
          </Button>
        }
      />

      {groupsQuery.isError ? (
        <QueryErrorCard error={groupsQuery.error} onRetry={() => void groupsQuery.refetch()} />
      ) : groupsQuery.isLoading ? (
        <div className="grid gap-5 lg:grid-cols-[290px_1fr]">
          <Skeleton className="h-96 rounded-[20px]" />
          <Skeleton className="h-96 rounded-[20px]" />
        </div>
      ) : groupItems.length === 0 ? (
        <Card>
          <CardContent className="p-0">
            <EmptyState
              icon={<GitBranch />}
              title="暂无模型组"
              description="先创建一个模型组（如 flagship-chat），再在其下声明对外模型与上游加权路由。"
              action={
                <Button type="button" onClick={() => setCreateGroupOpen(true)}>
                  <Plus className="size-4" />
                  新建模型组
                </Button>
              }
            />
          </CardContent>
        </Card>
      ) : (
        <div className="grid items-start gap-5 lg:grid-cols-[290px_1fr]">
          <div className="space-y-3">
            <Card>
              <CardHeader className="pb-2">
                <CardTitle className="text-[15px]">模型组清单</CardTitle>
                <CardDescription>点击切换组别、路由算法与下游模型。</CardDescription>
              </CardHeader>
              <CardContent className="space-y-1.5 p-3 pt-1">
                {groupItems.map((group) => {
                  const selected = group.id === selectedGroupId
                  const statusMeta = formatCatalogStatus(group.status)
                  return (
                    <button
                      key={group.id}
                      type="button"
                      onClick={() => setFilters({ group_id: group.id, model_id: '' })}
                      className={cn(
                        'w-full rounded-[12px] px-3 py-2.5 text-left transition-colors',
                        selected
                          ? 'bg-(--sidebar-selected-bg) text-(--sidebar-selected-fg)'
                          : 'hover:bg-(--fill-2)',
                      )}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="truncate text-[13.5px] font-semibold">{group.name}</span>
                        <StatusBadge label={statusMeta.label} tone={statusMeta.tone} />
                      </div>
                      <div
                        className={cn(
                          'mt-1 truncate text-[11px]',
                          selected ? 'text-(--sidebar-selected-fg)/80' : 'text-muted-foreground',
                        )}
                      >
                        {formatRoutingStrategy(group.routing_strategy)}
                      </div>
                    </button>
                  )
                })}
              </CardContent>
            </Card>

            <PaginationBar
              offset={offset}
              limit={PAGE_SIZE}
              hasMore={groupsQuery.data?.has_more ?? false}
              isFetching={groupsQuery.isFetching}
              onOffsetChange={(nextOffset) => setFilters({ offset: String(nextOffset) })}
            />
          </div>

          <div className="space-y-5">
            {activeGroup ? (
              <Card>
                <CardHeader>
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <CardTitle>{activeGroup.name}</CardTitle>
                        <StatusBadge
                          label={formatCatalogStatus(activeGroup.status).label}
                          tone={formatCatalogStatus(activeGroup.status).tone}
                        />
                      </div>
                      <CardDescription>
                        调度策略：{formatRoutingStrategy(activeGroup.routing_strategy)}
                        {activeGroup.description ? ` · ${activeGroup.description}` : ''}
                      </CardDescription>
                    </div>
                    <div className="flex flex-wrap gap-2">
                      <Button type="button" variant="outline" size="sm" onClick={() => setEditGroupOpen(true)}>
                        <Pencil className="size-3.5" />
                        编辑模型组
                      </Button>
                      <Button type="button" size="sm" onClick={() => setCreateModelOpen(true)}>
                        <Plus className="size-3.5" />
                        新增对外模型
                      </Button>
                    </div>
                  </div>
                </CardHeader>

                <CardContent className="space-y-3 pt-0">
                  {downstreamModelsQuery.isLoading ? (
                    <Skeleton className="h-12 w-full rounded-[12px]" />
                  ) : downstreamModelsQuery.isError ? (
                    <QueryErrorCard
                      error={downstreamModelsQuery.error}
                      onRetry={() => void downstreamModelsQuery.refetch()}
                    />
                  ) : downstreamItems.length === 0 ? (
                    <EmptyState
                      icon={<Layers />}
                      title="该模型组尚未定义对外模型"
                      description="添加对外模型名（例如 gpt-4o），随后即可为其绑定优先级分桶路由。"
                      action={
                        <Button type="button" size="sm" onClick={() => setCreateModelOpen(true)}>
                          <Plus className="size-3.5" />
                          添加首个对外模型
                        </Button>
                      }
                    />
                  ) : (
                    <div className="flex flex-wrap gap-2">
                      {downstreamItems.map((dm) => {
                        const isSelected = dm.id === selectedModelId
                        const dmStatus = formatCatalogStatus(dm.status)
                        return (
                          <button
                            key={dm.id}
                            type="button"
                            onClick={() => setFilters({ model_id: dm.id })}
                            className={cn(
                              'flex items-center gap-2 rounded-[12px] px-3.5 py-2 text-left text-[13px] transition-all',
                              isSelected
                                ? 'bg-(--accent-fill) text-white shadow-xs'
                                : 'bg-(--bg-grouped) text-foreground hover:bg-(--fill-2)',
                            )}
                          >
                            <span className="font-mono font-semibold">{dm.name}</span>
                            {dm.display_name ? (
                              <span className={cn('text-xs', isSelected ? 'text-white/85' : 'text-muted-foreground')}>
                                {dm.display_name}
                              </span>
                            ) : null}
                            <StatusBadge
                              label={dmStatus.label}
                              tone={isSelected ? 'secondary' : dmStatus.tone}
                            />
                          </button>
                        )
                      })}
                    </div>
                  )}
                </CardContent>
              </Card>
            ) : null}

            {activeModel ? (
              <div className="space-y-4">
                <Card>
                  <CardHeader>
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="space-y-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <CardTitle className="font-mono text-base">{activeModel.name}</CardTitle>
                          {activeModel.display_name ? (
                            <Badge variant="secondary">{activeModel.display_name}</Badge>
                          ) : null}
                          <StatusBadge
                            label={formatCatalogStatus(activeModel.status).label}
                            tone={formatCatalogStatus(activeModel.status).tone}
                          />
                        </div>
                        <CardDescription>
                          已开启 {listEnabledCapabilities(activeModel.capabilities).length} 项对外协议能力声明
                        </CardDescription>
                      </div>
                      <div className="flex flex-wrap gap-2">
                        <Link
                          to={`/providers?tab=prices&scope=downstream&target_id=${activeModel.id}`}
                        >
                          <Button type="button" variant="outline" size="sm">
                            <Coins className="size-3.5" />
                            定价版本
                            <ArrowRight className="size-3" />
                          </Button>
                        </Link>
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          onClick={() => setEditModelId(activeModel.id)}
                        >
                          <Pencil className="size-3.5" />
                          编辑模型与能力
                        </Button>
                        <Button
                          type="button"
                          size="sm"
                          onClick={() => setRouteDialogState({ mode: 'create' })}
                        >
                          <Plus className="size-3.5" />
                          新增路由
                        </Button>
                      </div>
                    </div>
                  </CardHeader>

                  {listEnabledCapabilities(activeModel.capabilities).length > 0 ? (
                    <CardContent className="flex flex-wrap gap-1.5 pt-0">
                      {listEnabledCapabilities(activeModel.capabilities).map((cap) => (
                        <Badge key={cap} variant="outline" className="font-mono text-[11px]">
                          {cap}
                        </Badge>
                      ))}
                    </CardContent>
                  ) : null}
                </Card>

                {routesQuery.isError ? (
                  <QueryErrorCard error={routesQuery.error} onRetry={() => void routesQuery.refetch()} />
                ) : routesQuery.isLoading ? (
                  <Skeleton className="h-48 w-full rounded-[20px]" />
                ) : routeBuckets.length === 0 ? (
                  <Card>
                    <CardContent className="p-0">
                      <EmptyState
                        icon={<RouteIcon />}
                        title="当前对外模型尚未配置路由"
                        description="绑定至少一个上游 ProviderModel 并设置 priority / weight，网关方可调度转发。"
                        action={
                          <Button
                            type="button"
                            onClick={() => setRouteDialogState({ mode: 'create' })}
                          >
                            <Plus className="size-4" />
                            新增首条路由
                          </Button>
                        }
                      />
                    </CardContent>
                  </Card>
                ) : (
                  <div className="space-y-4">
                    {routeBuckets.map((bucket) => (
                      <Card key={bucket.priority}>
                        <CardHeader className="pb-2">
                          <div className="flex items-center justify-between gap-2">
                            <CardTitle className="text-[15px]">
                              优先级 Bucket #{bucket.priority}
                            </CardTitle>
                            <span className="text-xs text-muted-foreground">
                              数字越小优先级越高；桶内节点按模型组策略分发，全不可用时顺延降级下一桶
                            </span>
                          </div>
                        </CardHeader>
                        <CardContent className="p-0">
                          <Table>
                            <TableHeader>
                              <TableRow>
                                <TableHead>上游渠道与模型</TableHead>
                                <TableHead>协议</TableHead>
                                <TableHead className="text-right">权重 (weight)</TableHead>
                                <TableHead className="text-right">并发上限</TableHead>
                                <TableHead>状态</TableHead>
                                <TableHead className="text-right">操作</TableHead>
                              </TableRow>
                            </TableHeader>
                            <TableBody>
                              {bucket.routes.map((route) => {
                                const lookup = providerModelMap.get(route.provider_model_id)
                                const protoMeta = lookup
                                  ? formatProtocol(lookup.providerModel.protocol)
                                  : { label: '—', tone: 'outline' as const }
                                const statusMeta = formatCatalogStatus(route.status)
                                return (
                                  <TableRow
                                    key={route.id}
                                    className="cursor-pointer"
                                    onClick={() =>
                                      setRouteDialogState({ mode: 'edit', routeId: route.id })
                                    }
                                  >
                                    <TableCell>
                                      {lookup ? (
                                        <div>
                                          <div className="font-medium text-foreground">
                                            {lookup.provider.name}
                                          </div>
                                          <div className="font-mono text-xs text-muted-foreground">
                                            {lookup.providerModel.upstream_model}
                                          </div>
                                        </div>
                                      ) : (
                                        <span className="font-mono text-xs text-muted-foreground">
                                          {middleTruncate(route.provider_model_id, 10, 6)}
                                        </span>
                                      )}
                                    </TableCell>
                                    <TableCell>
                                      <StatusBadge label={protoMeta.label} tone={protoMeta.tone} />
                                    </TableCell>
                                    <TableCell className="text-right font-mono text-xs tabular-nums">
                                      <span>{route.weight}</span>
                                      {route.weight === 0 ? (
                                        <Badge variant="outline" className="ml-1.5 text-[10px]">
                                          权重为0
                                        </Badge>
                                      ) : null}
                                    </TableCell>
                                    <TableCell className="text-right font-mono text-xs tabular-nums text-muted-foreground">
                                      {route.max_concurrency === null
                                        ? '不限制'
                                        : `${route.max_concurrency} 并发`}
                                    </TableCell>
                                    <TableCell>
                                      <StatusBadge label={statusMeta.label} tone={statusMeta.tone} />
                                    </TableCell>
                                    <TableCell className="text-right">
                                      <Button
                                        type="button"
                                        variant="ghost"
                                        size="xs"
                                        onClick={(e) => {
                                          e.stopPropagation()
                                          setRouteDialogState({ mode: 'edit', routeId: route.id })
                                        }}
                                      >
                                        <Pencil className="size-3.5" />
                                        编辑
                                      </Button>
                                    </TableCell>
                                  </TableRow>
                                )
                              })}
                            </TableBody>
                          </Table>
                        </CardContent>
                      </Card>
                    ))}
                  </div>
                )}
              </div>
            ) : null}
          </div>
        </div>
      )}

      <CreateModelGroupDialog
        open={createGroupOpen}
        onOpenChange={setCreateGroupOpen}
        onCreated={(group) => setFilters({ group_id: group.id, model_id: '' })}
      />

      {activeGroup ? (
        <EditModelGroupSheet
          group={activeGroup}
          open={editGroupOpen}
          onOpenChange={setEditGroupOpen}
        />
      ) : null}

      {activeGroup ? (
        <CreateDownstreamModelDialog
          groupId={activeGroup.id}
          open={createModelOpen}
          onOpenChange={setCreateModelOpen}
          onCreated={(dm) => setFilters({ model_id: dm.id })}
        />
      ) : null}

      <EditDownstreamModelSheet
        modelId={editModelId}
        onClose={() => setEditModelId(null)}
      />

      {activeModel ? (
        <RouteDialog
          downstreamModel={activeModel}
          providerModelMap={providerModelMap}
          state={routeDialogState}
          onClose={() => setRouteDialogState(null)}
        />
      ) : null}
    </div>
  )
}

function CreateModelGroupDialog({
  open,
  onOpenChange,
  onCreated,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (group: ModelGroupDTO) => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [strategy, setStrategy] = useState<RoutingStrategy>('priority_weighted')

  const mutation = useMutation({
    mutationFn: () =>
      adminApi.createModelGroup({
        name: name.trim(),
        description: description.trim() ? description.trim() : null,
        routing_strategy: strategy,
      }),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.catalog.modelGroupsAll })
      toast.success(`已创建模型组 ${created.name}`)
      setName('')
      setDescription('')
      setStrategy('priority_weighted')
      onOpenChange(false)
      onCreated(created)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[460px]">
        <DialogHeader>
          <DialogTitle>新建模型组</DialogTitle>
          <DialogDescription>统一配置一组对外模型的上游负载均衡与故障降级算法。</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (!name.trim()) {
              toast.error('请输入模型组名称')
              return
            }
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <FormField htmlFor="mg-name" label="模型组名称" required>
            <Input
              id="mg-name"
              placeholder="例如 flagship-reasoning"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </FormField>
          <FormField htmlFor="mg-strategy" label="调度策略">
            <Select
              value={strategy}
              onValueChange={(next) => {
                if (next) setStrategy(next as RoutingStrategy)
              }}
            >
              <SelectTrigger id="mg-strategy">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="priority_weighted">优先级加权 (priority_weighted)</SelectItem>
                <SelectItem value="least_inflight">最小在途负载 (least_inflight)</SelectItem>
                <SelectItem value="least_latency">最低延迟 EWMA (least_latency)</SelectItem>
                <SelectItem value="cost_first">渠道成本优先 (cost_first)</SelectItem>
                <SelectItem value="sticky_cache">前缀缓存粘性 (sticky_cache)</SelectItem>
              </SelectContent>
            </Select>
          </FormField>
          <FormField htmlFor="mg-desc" label="备注说明（可选）">
            <Textarea
              id="mg-desc"
              rows={2}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </FormField>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '创建中…' : '创建模型组'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function EditModelGroupSheet({
  group,
  open,
  onOpenChange,
}: {
  group: ModelGroupDTO
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent>
        <SheetHeader>
          <SheetTitle>编辑模型组</SheetTitle>
          <SheetDescription className="font-mono text-xs">{group.id}</SheetDescription>
        </SheetHeader>
        {open ? (
          <EditModelGroupInner
            key={`${group.id}-${group.updated_at}`}
            group={group}
            onClose={() => onOpenChange(false)}
          />
        ) : null}
      </SheetContent>
    </Sheet>
  )
}

function EditModelGroupInner({
  group,
  onClose,
}: {
  group: ModelGroupDTO
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState(group.name)
  const [description, setDescription] = useState(group.description ?? '')
  const [strategy, setStrategy] = useState<RoutingStrategy>(group.routing_strategy)
  const [status, setStatus] = useState<CatalogStatus>(group.status)

  const mutation = useMutation({
    mutationFn: () =>
      adminApi.updateModelGroup(group.id, {
        name: name.trim(),
        description: description.trim() ? description.trim() : null,
        routing_strategy: strategy,
        status,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.catalog.modelGroupsAll })
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.catalog.modelGroupDetail(group.id),
      })
      toast.success('模型组配置已保存')
      onClose()
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <div className="space-y-5 px-6 py-4">
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (!name.trim()) {
            toast.error('模型组名称不能为空')
            return
          }
          mutation.mutate()
        }}
        className="space-y-4"
      >
        <FormField htmlFor="edit-mg-name" label="模型组名称" required>
          <Input id="edit-mg-name" value={name} onChange={(e) => setName(e.target.value)} />
        </FormField>
        <FormField htmlFor="edit-mg-strategy" label="调度策略">
          <Select
            value={strategy}
            onValueChange={(next) => {
              if (next) setStrategy(next as RoutingStrategy)
            }}
          >
            <SelectTrigger id="edit-mg-strategy">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="priority_weighted">优先级加权 (priority_weighted)</SelectItem>
              <SelectItem value="least_inflight">最小在途负载 (least_inflight)</SelectItem>
              <SelectItem value="least_latency">最低延迟 EWMA (least_latency)</SelectItem>
              <SelectItem value="cost_first">渠道成本优先 (cost_first)</SelectItem>
              <SelectItem value="sticky_cache">前缀缓存粘性 (sticky_cache)</SelectItem>
            </SelectContent>
          </Select>
        </FormField>
        <FormField htmlFor="edit-mg-status" label="状态">
          <Select
            value={status}
            onValueChange={(next) => {
              if (next) setStatus(next as CatalogStatus)
            }}
          >
            <SelectTrigger id="edit-mg-status">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="active">启用 (active)</SelectItem>
              <SelectItem value="disabled">已停用 (disabled)</SelectItem>
              <SelectItem value="archived">已归档 (archived)</SelectItem>
            </SelectContent>
          </Select>
        </FormField>
        <FormField htmlFor="edit-mg-desc" label="备注说明">
          <Textarea
            id="edit-mg-desc"
            rows={3}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        </FormField>
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={onClose}>
            取消
          </Button>
          <Button type="submit" disabled={mutation.isPending}>
            {mutation.isPending ? '保存中…' : '保存修改'}
          </Button>
        </div>
      </form>

      <DiagnosticSection
        fields={[
          { label: 'ModelGroup ID', value: group.id },
          { label: '创建时间', value: formatLocalDateTime(group.created_at) },
          { label: '更新时间', value: formatLocalDateTime(group.updated_at) },
        ]}
        rawJson={group}
      />
    </div>
  )
}

function CreateDownstreamModelDialog({
  groupId,
  open,
  onOpenChange,
  onCreated,
}: {
  groupId: string
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (dm: DownstreamModelDTO) => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [capabilities, setCapabilities] = useState<Record<string, boolean>>({
    text: true,
    streaming: true,
    usage: true,
    tool_call: true,
    tool_result: true,
  })

  const mutation = useMutation({
    mutationFn: () =>
      adminApi.createDownstreamModel(groupId, {
        name: name.trim(),
        display_name: displayName.trim() ? displayName.trim() : null,
        capabilities,
      }),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.catalog.downstreamModels(groupId),
      })
      toast.success(`已创建对外模型 ${created.name}`)
      setName('')
      setDisplayName('')
      onOpenChange(false)
      onCreated(created)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>新增对外模型 (DownstreamModel)</DialogTitle>
          <DialogDescription>
            配置客户 API 调用的 model 标识符，并声明该对外模型的标准能力矩阵。
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (!name.trim()) {
              toast.error('请输入模型对外标识 name')
              return
            }
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <div className="grid gap-3 sm:grid-cols-2">
            <FormField htmlFor="create-dm-name" label="模型标识 (name)" required>
              <Input
                id="create-dm-name"
                placeholder="例如 gpt-4o"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </FormField>
            <FormField htmlFor="create-dm-display" label="显示名称（可选）">
              <Input
                id="create-dm-display"
                placeholder="例如 GPT-4o 旗舰多模态"
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
              />
            </FormField>
          </div>
          <CapabilitiesEditor value={capabilities} onChange={setCapabilities} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '创建中…' : '创建对外模型'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function EditDownstreamModelSheet({
  modelId,
  onClose,
}: {
  modelId: string | null
  onClose: () => void
}) {
  const detailQuery = useQuery({
    queryKey: adminQueryKeys.catalog.downstreamModelDetail(modelId ?? ''),
    queryFn: () => adminApi.getDownstreamModel(modelId ?? ''),
    enabled: Boolean(modelId),
  })

  return (
    <Sheet
      open={Boolean(modelId)}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <SheetContent className="flex flex-col sm:max-w-2xl">
        <SheetHeader>
          <SheetTitle>编辑对外模型与能力集</SheetTitle>
          <SheetDescription className="font-mono text-xs">{modelId ?? ''}</SheetDescription>
        </SheetHeader>
        <div className="flex-1 overflow-y-auto px-6 py-4">
          {detailQuery.isLoading ? (
            <Skeleton className="h-48 w-full rounded-[16px]" />
          ) : detailQuery.isError ? (
            <QueryErrorCard error={detailQuery.error} onRetry={() => void detailQuery.refetch()} />
          ) : detailQuery.data ? (
            <EditDownstreamModelInner
              key={`${detailQuery.data.id}-${detailQuery.data.updated_at}`}
              model={detailQuery.data}
              onClose={onClose}
            />
          ) : null}
        </div>
      </SheetContent>
    </Sheet>
  )
}

function EditDownstreamModelInner({
  model,
  onClose,
}: {
  model: DownstreamModelDTO
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState(model.name)
  const [displayName, setDisplayName] = useState(model.display_name ?? '')
  const [status, setStatus] = useState<CatalogStatus>(model.status)
  const [capabilities, setCapabilities] = useState<Record<string, boolean>>(model.capabilities ?? {})

  const mutation = useMutation({
    mutationFn: () =>
      adminApi.updateDownstreamModel(model.id, {
        name: name.trim(),
        display_name: displayName.trim() ? displayName.trim() : null,
        status,
        capabilities,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.catalog.downstreamModels(model.model_group_id),
      })
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.catalog.downstreamModelDetail(model.id),
      })
      toast.success('对外模型配置已更新')
      onClose()
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <div className="space-y-5">
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (!name.trim()) {
            toast.error('模型标识不能为空')
            return
          }
          mutation.mutate()
        }}
        className="space-y-4"
      >
        <div className="grid gap-3 sm:grid-cols-2">
          <FormField htmlFor="edit-dm-name" label="模型标识 (name)" required>
            <Input id="edit-dm-name" value={name} onChange={(e) => setName(e.target.value)} />
          </FormField>
          <FormField htmlFor="edit-dm-display" label="显示名称">
            <Input
              id="edit-dm-display"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
            />
          </FormField>
        </div>
        <FormField htmlFor="edit-dm-status" label="状态">
          <Select
            value={status}
            onValueChange={(next) => {
              if (next) setStatus(next as CatalogStatus)
            }}
          >
            <SelectTrigger id="edit-dm-status">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="active">启用 (active)</SelectItem>
              <SelectItem value="disabled">已停用 (disabled)</SelectItem>
              <SelectItem value="archived">已归档 (archived)</SelectItem>
            </SelectContent>
          </Select>
        </FormField>

        <div className="space-y-1.5">
          <div className="text-[13px] font-medium text-foreground">对外能力声明矩阵</div>
          <CapabilitiesEditor value={capabilities} onChange={setCapabilities} />
        </div>

        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={onClose}>
            取消
          </Button>
          <Button type="submit" disabled={mutation.isPending}>
            {mutation.isPending ? '保存中…' : '保存修改'}
          </Button>
        </div>
      </form>

      <DiagnosticSection
        fields={[
          { label: 'DownstreamModel ID', value: model.id },
          { label: 'ModelGroup ID', value: model.model_group_id },
          { label: '更新时间', value: formatLocalDateTime(model.updated_at) },
        ]}
        rawJson={model}
      />
    </div>
  )
}

function RouteDialog({
  downstreamModel,
  providerModelMap,
  state,
  onClose,
}: {
  downstreamModel: DownstreamModelDTO
  providerModelMap: Map<string, ProviderModelLookupEntry>
  state: { mode: 'create' } | { mode: 'edit'; routeId: string } | null
  onClose: () => void
}) {
  const editRouteId = state?.mode === 'edit' ? state.routeId : null
  const detailQuery = useQuery({
    queryKey: adminQueryKeys.catalog.routeDetail(editRouteId ?? ''),
    queryFn: () => adminApi.getRoute(editRouteId ?? ''),
    enabled: Boolean(editRouteId),
  })

  return (
    <Dialog
      open={Boolean(state)}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="sm:max-w-[480px]">
        <DialogHeader>
          <DialogTitle>{state?.mode === 'edit' ? '编辑路由规则' : '新增路由规则'}</DialogTitle>
          <DialogDescription>
            对外模型 <span className="font-mono font-medium">{downstreamModel.name}</span> 的上游映射。
          </DialogDescription>
        </DialogHeader>

        {state?.mode === 'edit' ? (
          detailQuery.isLoading ? (
            <Skeleton className="h-44 w-full rounded-[14px]" />
          ) : detailQuery.isError ? (
            <QueryErrorCard error={detailQuery.error} onRetry={() => void detailQuery.refetch()} />
          ) : detailQuery.data ? (
            <RouteFormInner
              key={`${detailQuery.data.id}-${detailQuery.data.updated_at}`}
              mode="edit"
              downstreamModelId={downstreamModel.id}
              providerModelMap={providerModelMap}
              initial={detailQuery.data}
              onClose={onClose}
            />
          ) : null
        ) : state?.mode === 'create' ? (
          <RouteFormInner
            key="create-route"
            mode="create"
            downstreamModelId={downstreamModel.id}
            providerModelMap={providerModelMap}
            onClose={onClose}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function RouteFormInner({
  mode,
  downstreamModelId,
  providerModelMap,
  initial,
  onClose,
}: {
  mode: 'create' | 'edit'
  downstreamModelId: string
  providerModelMap: Map<string, ProviderModelLookupEntry>
  initial?: RouteDTO
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const options = Array.from(providerModelMap.values())

  const [providerModelId, setProviderModelId] = useState(
    initial?.provider_model_id ?? options[0]?.providerModel.id ?? '',
  )
  const [priority, setPriority] = useState(String(initial?.priority ?? 0))
  const [weight, setWeight] = useState(String(initial?.weight ?? 100))
  const [limitConcurrency, setLimitConcurrency] = useState(
    initial?.max_concurrency !== null && initial?.max_concurrency !== undefined,
  )
  const [maxConcurrency, setMaxConcurrency] = useState(
    initial?.max_concurrency !== null && initial?.max_concurrency !== undefined
      ? String(initial.max_concurrency)
      : '32',
  )
  const [status, setStatus] = useState<CatalogStatus>(initial?.status ?? 'active')

  const mutation = useMutation({
    mutationFn: () => {
      const pNum = Number.parseInt(priority, 10)
      const wNum = Number.parseInt(weight, 10)
      if (!Number.isInteger(pNum) || pNum < 0) {
        throw new Error('优先级 priority 须为大于等于 0 的整数')
      }
      if (!Number.isInteger(wNum) || wNum < 0) {
        throw new Error('权重 weight 须为大于等于 0 的整数')
      }

      let maxConcValue: number | null = null
      if (limitConcurrency) {
        const mc = Number.parseInt(maxConcurrency, 10)
        if (!Number.isInteger(mc) || mc < 1) {
          throw new Error('限制并发上限时，须填写大于等于 1 的正整数')
        }
        maxConcValue = mc
      }

      if (mode === 'create') {
        if (!providerModelId) {
          throw new Error('请选择目标上游 ProviderModel')
        }
        return adminApi.createRoute(downstreamModelId, {
          provider_model_id: providerModelId,
          priority: pNum,
          weight: wNum,
          max_concurrency: maxConcValue,
        })
      }

      return adminApi.updateRoute(initial!.id, {
        priority: pNum,
        weight: wNum,
        max_concurrency: maxConcValue,
        status,
      })
    },
    onSuccess: (saved) => {
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.catalog.routes(downstreamModelId),
      })
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.catalog.routeDetail(saved.id),
      })
      toast.success(mode === 'create' ? '已新增路由节点' : '路由规则已保存')
      onClose()
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const boundLookup = initial ? providerModelMap.get(initial.provider_model_id) : undefined

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        mutation.mutate()
      }}
      className="space-y-4"
    >
      {mode === 'create' ? (
        <FormField htmlFor="route-pm" label="上游模型 (ProviderModel)" required>
          <Select
            value={providerModelId || undefined}
            onValueChange={(next) => {
              if (next) setProviderModelId(next)
            }}
          >
            <SelectTrigger id="route-pm">
              <SelectValue placeholder={options.length ? '选择上游模型…' : '暂无可用上游模型'} />
            </SelectTrigger>
            <SelectContent>
              {options.map(({ provider, providerModel }) => (
                <SelectItem key={providerModel.id} value={providerModel.id}>
                  {provider.name} · {providerModel.upstream_model} ({providerModel.protocol})
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </FormField>
      ) : (
        <div className="rounded-[12px] bg-(--bg-grouped) px-3.5 py-2.5 text-xs">
          <div className="text-muted-foreground">已绑定上游模型</div>
          <div className="mt-0.5 font-medium text-foreground">
            {boundLookup
              ? `${boundLookup.provider.name} · ${boundLookup.providerModel.upstream_model} (${boundLookup.providerModel.protocol})`
              : initial?.provider_model_id}
          </div>
        </div>
      )}

      <div className="grid gap-3 sm:grid-cols-2">
        <FormField
          htmlFor="route-priority"
          label="优先级桶 (priority)"
          required
          hint="0 最高；高优先级桶全部熔断或满载时降级下一桶。"
        >
          <Input
            id="route-priority"
            type="number"
            min={0}
            value={priority}
            onChange={(e) => setPriority(e.target.value)}
          />
        </FormField>
        <FormField
          htmlFor="route-weight"
          label="桶内权重 (weight)"
          required
          hint="大于 0 按比例分配，设 0 表示不主动参与分配。"
        >
          <Input
            id="route-weight"
            type="number"
            min={0}
            value={weight}
            onChange={(e) => setWeight(e.target.value)}
          />
        </FormField>
      </div>

      <div className="rounded-[14px] bg-(--bg-grouped) p-3.5 space-y-3">
        <div className="flex items-center justify-between gap-3">
          <div>
            <div className="text-[13px] font-medium text-foreground">限制单路由最大并发 (max_concurrency)</div>
            <div className="text-xs text-muted-foreground">关闭则发送 null 表示不限制在途并发。</div>
          </div>
          <Switch
            checked={limitConcurrency}
            aria-label="启用最大并发限制"
            onCheckedChange={setLimitConcurrency}
          />
        </div>
        {limitConcurrency ? (
          <FormField htmlFor="route-max-conc" label="最大并发请求数" required>
            <Input
              id="route-max-conc"
              type="number"
              min={1}
              value={maxConcurrency}
              onChange={(e) => setMaxConcurrency(e.target.value)}
            />
          </FormField>
        ) : null}
      </div>

      {mode === 'edit' ? (
        <FormField htmlFor="route-status" label="路由状态">
          <Select
            value={status}
            onValueChange={(next) => {
              if (next) setStatus(next as CatalogStatus)
            }}
          >
            <SelectTrigger id="route-status">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="active">启用 (active)</SelectItem>
              <SelectItem value="disabled">已停用 (disabled)</SelectItem>
              <SelectItem value="archived">已归档 (archived)</SelectItem>
            </SelectContent>
          </Select>
        </FormField>
      ) : null}

      {initial ? (
        <DiagnosticSection
          fields={[
            { label: 'Route ID', value: initial.id },
            { label: 'ProviderModel ID', value: initial.provider_model_id },
          ]}
          rawJson={initial}
        />
      ) : null}

      <DialogFooter>
        <Button type="button" variant="outline" onClick={onClose}>
          取消
        </Button>
        <Button type="submit" disabled={mutation.isPending}>
          {mutation.isPending ? (
            <>
              <Loader2 className="size-4 animate-spin" />
              保存中…
            </>
          ) : mode === 'create' ? (
            '新增路由'
          ) : (
            '保存修改'
          )}
        </Button>
      </DialogFooter>
    </form>
  )
}
