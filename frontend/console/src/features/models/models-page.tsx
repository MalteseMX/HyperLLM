import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Check, Copy, Sparkles, X } from 'lucide-react'
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  DiagnosticSection,
  EmptyState,
  FilterBar,
  PageHeader,
  PROTOCOL_CAPABILITIES,
  QueryErrorCard,
  SegmentedControl,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  Skeleton,
  StatusBadge,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  formatCatalogStatus,
  formatLocalDateTime,
  listEnabledCapabilities,
  useClipboard,
} from '@hyperllm/shared'
import { consoleApi } from '@/lib/api/console'
import { consoleQueryKeys } from '@/lib/api/query-keys'

type CapFilter = 'all' | 'thinking' | 'tool_call' | 'image' | 'state_store'

export function ModelsPage() {
  const [search, setSearch] = useState('')
  const [capFilter, setCapFilter] = useState<CapFilter>('all')
  const [selectedName, setSelectedName] = useState<string | null>(null)
  const { copiedKey, copy } = useClipboard()

  const modelsQuery = useQuery({
    queryKey: consoleQueryKeys.models.all,
    queryFn: () => consoleApi.listModels(),
  })

  const detailQuery = useQuery({
    queryKey: consoleQueryKeys.models.detail(selectedName ?? ''),
    queryFn: () => consoleApi.getModel(selectedName ?? ''),
    enabled: Boolean(selectedName),
  })

  const filtered = useMemo(() => {
    const items = modelsQuery.data ?? []
    const q = search.trim().toLowerCase()
    return items.filter((m) => {
      if (capFilter !== 'all' && !m.capabilities?.[capFilter]) {
        return false
      }
      if (!q) return true
      return (
        m.name.toLowerCase().includes(q) ||
        (m.display_name?.toLowerCase().includes(q) ?? false) ||
        m.model_group.toLowerCase().includes(q)
      )
    })
  }, [capFilter, modelsQuery.data, search])

  return (
    <div className="space-y-6">
      <PageHeader
        title="可用模型目录"
        subtitle="浏览当前处于激活状态的对外模型标识符与声明协议能力；上行供应商渠道路由由平台自动智能调度。"
      />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <FilterBar
          searchValue={search}
          onSearchChange={setSearch}
          onSearchSubmit={() => {}}
          searchPlaceholder="搜索模型名或模型组…"
          hasActiveFilters={Boolean(search.trim()) || capFilter !== 'all'}
          onReset={() => {
            setSearch('')
            setCapFilter('all')
          }}
        />

        <SegmentedControl
          ariaLabel="按能力筛选模型"
          value={capFilter}
          onValueChange={setCapFilter}
          options={[
            { value: 'all', label: '全部模型' },
            { value: 'thinking', label: '支持 Thinking' },
            { value: 'tool_call', label: '工具调用' },
            { value: 'image', label: '视觉理解' },
            { value: 'state_store', label: '有状态存储' },
          ]}
        />
      </div>

      {modelsQuery.isError ? (
        <QueryErrorCard error={modelsQuery.error} onRetry={() => void modelsQuery.refetch()} />
      ) : (
        <Card>
          <CardContent className="p-0">
            {modelsQuery.isLoading ? (
              <div className="space-y-3 p-6">
                <Skeleton className="h-10 w-full rounded-[10px]" />
                <Skeleton className="h-10 w-full rounded-[10px]" />
                <Skeleton className="h-10 w-full rounded-[10px]" />
              </div>
            ) : filtered.length === 0 ? (
              <EmptyState
                icon={<Sparkles />}
                title="未找到匹配的模型"
                description="尝试清空能力筛选条件或更改关键词。"
              />
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>模型标识 (model)</TableHead>
                    <TableHead>显示名称</TableHead>
                    <TableHead>所属模型组</TableHead>
                    <TableHead>支持能力预览</TableHead>
                    <TableHead>状态</TableHead>
                    <TableHead className="text-right">操作</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {filtered.map((model) => {
                    const enabledCaps = listEnabledCapabilities(model.capabilities)
                    const statusMeta = formatCatalogStatus(model.status)
                    return (
                      <TableRow
                        key={model.id}
                        className="cursor-pointer"
                        onClick={() => setSelectedName(model.name)}
                      >
                        <TableCell className="font-mono text-xs font-semibold text-foreground">
                          {model.name}
                        </TableCell>
                        <TableCell className="text-xs text-muted-foreground">
                          {model.display_name ?? '—'}
                        </TableCell>
                        <TableCell>
                          <Badge variant="secondary">{model.model_group}</Badge>
                        </TableCell>
                        <TableCell>
                          <div className="flex flex-wrap items-center gap-1">
                            {enabledCaps.slice(0, 4).map((cap) => (
                              <Badge key={cap} variant="outline" className="font-mono text-[10px]">
                                {cap}
                              </Badge>
                            ))}
                            {enabledCaps.length > 4 ? (
                              <span className="text-[11px] text-muted-foreground">
                                +{enabledCaps.length - 4} 项
                              </span>
                            ) : null}
                          </div>
                        </TableCell>
                        <TableCell>
                          <StatusBadge label={statusMeta.label} tone={statusMeta.tone} />
                        </TableCell>
                        <TableCell className="space-x-1 text-right">
                          <Button
                            type="button"
                            variant="ghost"
                            size="xs"
                            onClick={(e) => {
                              e.stopPropagation()
                              void copy(model.name, {
                                key: model.name,
                                successMessage: `已复制模型名 ${model.name}`,
                              })
                            }}
                          >
                            {copiedKey === model.name ? (
                              <Check className="size-3.5 text-(--status-success-fg)" />
                            ) : (
                              <Copy className="size-3.5" />
                            )}
                            复制 ID
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="xs"
                            onClick={(e) => {
                              e.stopPropagation()
                              setSelectedName(model.name)
                            }}
                          >
                            能力详情
                          </Button>
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      )}

      <Sheet
        open={Boolean(selectedName)}
        onOpenChange={(open) => {
          if (!open) setSelectedName(null)
        }}
      >
        <SheetContent className="flex flex-col sm:max-w-xl">
          <SheetHeader>
            <SheetTitle className="font-mono">{selectedName ?? '模型详情'}</SheetTitle>
            <SheetDescription>
              {detailQuery.data?.display_name || detailQuery.data?.model_group || '模型协议与能力清单'}
            </SheetDescription>
          </SheetHeader>

          <div className="flex-1 space-y-5 overflow-y-auto px-6 py-4">
            {detailQuery.isLoading ? (
              <Skeleton className="h-60 w-full rounded-[16px]" />
            ) : detailQuery.isError ? (
              <QueryErrorCard error={detailQuery.error} onRetry={() => void detailQuery.refetch()} />
            ) : detailQuery.data ? (
              <>
                <Card className="bg-(--bg-grouped) shadow-none dark:shadow-none">
                  <CardHeader className="pb-2">
                    <div className="flex items-center justify-between gap-2">
                      <CardTitle className="text-[15px]">API 请求参数片段</CardTitle>
                      <Button
                        type="button"
                        variant="ghost"
                        size="xs"
                        onClick={() =>
                          void copy(detailQuery.data.name, {
                            key: 'detail-name',
                            successMessage: '已复制模型标识符',
                          })
                        }
                      >
                        <Copy className="size-3.5" />
                        复制模型名
                      </Button>
                    </div>
                    <CardDescription>
                      适用于 OpenAI Chat/Responses 或 Anthropic Messages 接口。
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    <pre className="rounded-[12px] bg-card p-3 font-mono text-xs text-foreground">
                      {JSON.stringify(
                        {
                          model: detailQuery.data.name,
                          stream: true,
                        },
                        null,
                        2,
                      )}
                    </pre>
                  </CardContent>
                </Card>

                <div className="space-y-2">
                  <h3 className="text-[13px] font-semibold text-foreground">
                    协议能力清单 (19 项)
                  </h3>
                  <div className="grid gap-2 sm:grid-cols-2">
                    {PROTOCOL_CAPABILITIES.map((cap) => {
                      const supported = Boolean(detailQuery.data?.capabilities?.[cap.key])
                      return (
                        <div
                          key={cap.key}
                          className="flex items-center justify-between gap-2 rounded-[12px] bg-(--bg-grouped) px-3 py-2 text-xs"
                        >
                          <div className="min-w-0">
                            <div className="font-medium text-foreground">{cap.label}</div>
                            <div className="truncate font-mono text-[10px] text-muted-foreground">
                              {cap.key}
                            </div>
                          </div>
                          {supported ? (
                            <Check
                              className="size-4 shrink-0 text-(--status-success-fg)"
                              aria-label="支持"
                            />
                          ) : (
                            <X
                              className="size-4 shrink-0 text-muted-foreground/45"
                              aria-label="未开启"
                            />
                          )}
                        </div>
                      )
                    })}
                  </div>
                </div>

                <DiagnosticSection
                  fields={[
                    { label: 'Model ID', value: detailQuery.data.id },
                    { label: 'ModelGroup', value: detailQuery.data.model_group },
                    { label: '更新时间', value: formatLocalDateTime(detailQuery.data.updated_at) },
                  ]}
                  rawJson={detailQuery.data}
                />
              </>
            ) : null}
          </div>
        </SheetContent>
      </Sheet>
    </div>
  )
}
