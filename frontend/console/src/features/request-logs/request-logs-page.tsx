import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { RefreshCw, ScrollText, ShieldCheck } from 'lucide-react'
import {
  Button,
  Card,
  CardContent,
  DiagnosticSection,
  EmptyState,
  FilterBar,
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
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  formatCompactCount,
  formatCurrencyAmount,
  formatDurationMs,
  formatLocalDateTime,
  formatProtocol,
  formatRequestOutcome,
  formatRetentionTier,
  fromDatetimeLocalToUtcIso,
  middleTruncate,
  useUrlFilters,
} from '@hyperllm/shared'
import { consoleApi } from '@/lib/api/console'
import { consoleQueryKeys } from '@/lib/api/query-keys'
import type { ConsoleRequestLogDTO } from '@/lib/types/console'
import { useWorkspace } from '@/stores/workspace-store'

const PAGE_SIZE = 50
const FILTER_DEFAULTS = {
  project_id: 'all',
  model: '',
  outcome: 'all',
  from: '',
  to: '',
  offset: '0',
}

export function RequestLogsPage() {
  const { activeWorkspace, activeWorkspaceId } = useWorkspace()
  const { values, setFilters, resetFilters } = useUrlFilters(FILTER_DEFAULTS)

  const [modelDraft, setModelDraft] = useState(values.model)
  const [selectedLog, setSelectedLog] = useState<ConsoleRequestLogDTO | null>(null)

  const offset = Math.max(0, Number.parseInt(values.offset, 10) || 0)
  const fromIso = fromDatetimeLocalToUtcIso(values.from)
  const toIso = fromDatetimeLocalToUtcIso(values.to)

  const projectsQuery = useQuery({
    queryKey: consoleQueryKeys.workspaces.projects(activeWorkspaceId),
    queryFn: () => consoleApi.listProjects(activeWorkspaceId),
    enabled: Boolean(activeWorkspaceId),
  })

  const projectMap = useMemo(() => {
    const map = new Map<string, string>()
    for (const proj of projectsQuery.data ?? []) {
      map.set(proj.id, proj.name)
    }
    return map
  }, [projectsQuery.data])

  const queryParams = {
    project_id: values.project_id === 'all' ? undefined : values.project_id,
    model: values.model || undefined,
    outcome: values.outcome === 'all' ? undefined : values.outcome,
    from: fromIso,
    to: toIso,
    limit: PAGE_SIZE,
    offset,
  }

  const logsQuery = useQuery({
    queryKey: consoleQueryKeys.workspaces.requestLogs(activeWorkspaceId, queryParams),
    queryFn: () => consoleApi.listRequestLogs(activeWorkspaceId, queryParams),
    enabled: Boolean(activeWorkspaceId),
  })

  const items = logsQuery.data?.items ?? []
  const hasActiveFilters =
    values.project_id !== 'all' ||
    values.model !== '' ||
    values.outcome !== 'all' ||
    values.from !== '' ||
    values.to !== ''

  return (
    <div className="space-y-6">
      <PageHeader
        title="请求日志"
        subtitle="按项目、模型与结果状态实时查看脱敏网关遥测流水、延迟指标及 Token 扣费明细。"
        badge={
          activeWorkspace?.zdr_enabled ? (
            <StatusBadge label="ZDR 脱敏视图" tone="default" />
          ) : (
            <StatusBadge label="隐私脱敏视图" tone="secondary" />
          )
        }
        actions={
          <Button
            type="button"
            variant="outline"
            disabled={!activeWorkspaceId || logsQuery.isFetching}
            onClick={() => void logsQuery.refetch()}
          >
            <RefreshCw className={`size-4 ${logsQuery.isFetching ? 'animate-spin' : ''}`} />
            刷新
          </Button>
        }
      />

      <div
        role="status"
        className="flex items-start gap-2.5 rounded-[14px] bg-(--bg-cell) px-4 py-3 text-xs text-muted-foreground shadow-(--shadow-card)"
      >
        <ShieldCheck className="mt-0.5 size-4 shrink-0 text-(--accent-text)" aria-hidden="true" />
        <span>
          控制台仅返回计量、协议与延迟遥测字段；平台内部上游渠道编号、内部钱包 ID 与请求响应内容在服务端接口层已做编译级隔离。
        </span>
      </div>

      {!activeWorkspaceId ? (
        <Card>
          <CardContent className="p-0">
            <EmptyState
              icon={<ScrollText />}
              title="请先选择工作区"
              description="选中工作区后即可查看该工作区下的脱敏请求流水。"
            />
          </CardContent>
        </Card>
      ) : (
        <>
          <FilterBar
            searchValue={modelDraft}
            onSearchChange={setModelDraft}
            onSearchSubmit={() => setFilters({ model: modelDraft.trim(), offset: '0' })}
            searchPlaceholder="按对外模型名检索，例如 gpt-4o"
            hasActiveFilters={hasActiveFilters}
            onReset={() => {
              setModelDraft('')
              resetFilters()
            }}
          >
            <Select
              value={values.project_id}
              onValueChange={(next) => {
                if (next) setFilters({ project_id: next, offset: '0' })
              }}
            >
              <SelectTrigger aria-label="按项目筛选" className="w-[160px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">全部项目</SelectItem>
                {(projectsQuery.data ?? []).map((proj) => (
                  <SelectItem key={proj.id} value={proj.id}>
                    {proj.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>

            <Select
              value={values.outcome}
              onValueChange={(next) => {
                if (next) setFilters({ outcome: next, offset: '0' })
              }}
            >
              <SelectTrigger aria-label="按调用结果筛选" className="w-[130px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">全部结果</SelectItem>
                <SelectItem value="success">成功</SelectItem>
                <SelectItem value="error">失败</SelectItem>
                <SelectItem value="timeout">超时</SelectItem>
                <SelectItem value="canceled">已取消</SelectItem>
              </SelectContent>
            </Select>

            <Input
              type="datetime-local"
              aria-label="起始时间"
              className="w-[185px]"
              value={values.from}
              onChange={(e) => setFilters({ from: e.target.value, offset: '0' })}
            />
            <Input
              type="datetime-local"
              aria-label="截止时间"
              className="w-[185px]"
              value={values.to}
              onChange={(e) => setFilters({ to: e.target.value, offset: '0' })}
            />
          </FilterBar>

          {logsQuery.isError ? (
            <QueryErrorCard error={logsQuery.error} onRetry={() => void logsQuery.refetch()} />
          ) : (
            <Card>
              <CardContent className="p-0">
                {logsQuery.isLoading ? (
                  <div className="space-y-3 p-6">
                    <Skeleton className="h-10 w-full rounded-[10px]" />
                    <Skeleton className="h-10 w-full rounded-[10px]" />
                    <Skeleton className="h-10 w-full rounded-[10px]" />
                  </div>
                ) : items.length === 0 ? (
                  <EmptyState
                    icon={<ScrollText />}
                    title="暂无匹配的请求记录"
                    description="当前筛选条件下未检索到 ClickHouse 网关请求日志。"
                  />
                ) : (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>请求时间</TableHead>
                        <TableHead>模型 / 入站协议</TableHead>
                        <TableHead>所属项目</TableHead>
                        <TableHead>状态与结果</TableHead>
                        <TableHead className="text-right">TTFT / 总耗时</TableHead>
                        <TableHead className="text-right">Token 用量</TableHead>
                        <TableHead className="text-right">计费</TableHead>
                        <TableHead>留存级别</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {items.map((log) => {
                        const outcomeMeta = formatRequestOutcome(log.outcome)
                        const protoMeta = formatProtocol(log.inbound_protocol)
                        const retentionMeta = formatRetentionTier(log.retention_tier)
                        const projectName = log.project_id
                          ? (projectMap.get(log.project_id) ?? middleTruncate(log.project_id, 8, 4))
                          : '—'
                        return (
                          <TableRow
                            key={log.request_id}
                            className="cursor-pointer"
                            onClick={() => setSelectedLog(log)}
                          >
                            <TableCell className="text-xs tabular-nums text-muted-foreground">
                              {formatLocalDateTime(log.occurred_at)}
                            </TableCell>
                            <TableCell>
                              <div className="font-mono text-xs font-medium text-foreground">
                                {log.model}
                              </div>
                              <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-muted-foreground">
                                <span>{protoMeta.label}</span>
                                {log.stream ? <span>· 流式</span> : null}
                              </div>
                            </TableCell>
                            <TableCell className="text-xs text-muted-foreground">
                              {projectName}
                            </TableCell>
                            <TableCell>
                              <div className="flex items-center gap-1.5">
                                <span className="font-mono text-xs tabular-nums text-muted-foreground">
                                  {log.status_code}
                                </span>
                                <StatusBadge label={outcomeMeta.label} tone={outcomeMeta.tone} />
                              </div>
                            </TableCell>
                            <TableCell className="text-right font-mono text-xs tabular-nums">
                              <div>{formatDurationMs(log.ttft_ms)}</div>
                              <div className="text-[11px] text-muted-foreground">
                                {formatDurationMs(log.duration_ms)}
                              </div>
                            </TableCell>
                            <TableCell className="text-right font-mono text-xs tabular-nums">
                              <div>
                                {formatCompactCount(log.input_tokens)} /{' '}
                                {formatCompactCount(log.output_tokens)}
                              </div>
                              {log.cache_read_tokens > 0 ? (
                                <div className="text-[11px] text-(--status-success-fg)">
                                  命中缓存 {formatCompactCount(log.cache_read_tokens)}
                                </div>
                              ) : null}
                            </TableCell>
                            <TableCell className="text-right font-mono text-xs font-medium tabular-nums">
                              {formatCurrencyAmount(log.amount, log.currency, {
                                minDecimals: 2,
                                maxDecimals: 8,
                              })}
                            </TableCell>
                            <TableCell>
                              <StatusBadge label={retentionMeta.label} tone={retentionMeta.tone} />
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

          <PaginationBar
            offset={offset}
            limit={PAGE_SIZE}
            hasMore={logsQuery.data?.has_more ?? false}
            isFetching={logsQuery.isFetching}
            onOffsetChange={(nextOffset) => setFilters({ offset: String(nextOffset) })}
          />
        </>
      )}

      <Sheet
        open={Boolean(selectedLog)}
        onOpenChange={(open) => {
          if (!open) setSelectedLog(null)
        }}
      >
        <SheetContent>
          <SheetHeader>
            <SheetTitle>请求遥测详情</SheetTitle>
            <SheetDescription className="font-mono text-xs">
              {selectedLog
                ? `${selectedLog.model} · ${middleTruncate(selectedLog.request_id, 12, 8)}`
                : ''}
            </SheetDescription>
          </SheetHeader>

          {selectedLog ? (
            <div className="space-y-5 px-6 py-4">
              <dl className="grid grid-cols-2 gap-3 rounded-[14px] bg-(--bg-grouped) p-4 text-xs">
                <div>
                  <dt className="text-muted-foreground">请求时间</dt>
                  <dd className="mt-0.5 tabular-nums font-medium">
                    {formatLocalDateTime(selectedLog.occurred_at)}
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">状态码 / 结果</dt>
                  <dd className="mt-0.5 font-medium">
                    {selectedLog.status_code} · {formatRequestOutcome(selectedLog.outcome).label}
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">入站协议</dt>
                  <dd className="mt-0.5 font-medium">
                    {formatProtocol(selectedLog.inbound_protocol).label}
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">TTFT / 端到端延迟</dt>
                  <dd className="mt-0.5 font-mono tabular-nums font-medium">
                    {formatDurationMs(selectedLog.ttft_ms)} /{' '}
                    {formatDurationMs(selectedLog.duration_ms)}
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">输入 / 输出 Tokens</dt>
                  <dd className="mt-0.5 font-mono tabular-nums font-medium">
                    {selectedLog.input_tokens.toLocaleString()} /{' '}
                    {selectedLog.output_tokens.toLocaleString()}
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">缓存读 / 写 Tokens</dt>
                  <dd className="mt-0.5 font-mono tabular-nums font-medium">
                    {selectedLog.cache_read_tokens.toLocaleString()} /{' '}
                    {selectedLog.cache_write_tokens.toLocaleString()}
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">本次计费金额</dt>
                  <dd className="mt-0.5 font-mono tabular-nums font-semibold">
                    {formatCurrencyAmount(selectedLog.amount, selectedLog.currency, {
                      minDecimals: 2,
                      maxDecimals: 8,
                    })}
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">用量来源</dt>
                  <dd className="mt-0.5 font-mono">{selectedLog.usage_source ?? '—'}</dd>
                </div>
                {selectedLog.error_type ? (
                  <div className="col-span-2">
                    <dt className="text-muted-foreground">错误分类</dt>
                    <dd className="mt-0.5 font-mono text-(--status-danger-fg)">
                      {selectedLog.error_type}
                    </dd>
                  </div>
                ) : null}
              </dl>

              <DiagnosticSection
                defaultOpen
                fields={[
                  { label: 'request_id', value: selectedLog.request_id },
                  { label: 'workspace_id', value: selectedLog.workspace_id },
                  { label: 'project_id', value: selectedLog.project_id },
                  { label: 'api_key_id', value: selectedLog.api_key_id },
                  { label: 'retention_tier', value: selectedLog.retention_tier },
                ]}
                rawJson={selectedLog}
              />
            </div>
          ) : null}
        </SheetContent>
      </Sheet>
    </div>
  )
}
