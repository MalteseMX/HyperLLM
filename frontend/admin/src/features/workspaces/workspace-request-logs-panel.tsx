import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { RefreshCw, ScrollText } from 'lucide-react'
import {
  Button,
  Card,
  CardContent,
  EmptyState,
  FilterBar,
  Input,
  PaginationBar,
  QueryErrorCard,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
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
} from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import { adminQueryKeys } from '@/lib/api/query-keys'
import type { AdminRequestLogDTO } from '@/lib/types/admin'
import { PayloadInspectorSheet } from '../request-logs/payload-inspector-sheet'

const PAGE_SIZE = 50

export function WorkspaceRequestLogsPanel({ workspaceId }: { workspaceId: string }) {
  const [modelDraft, setModelDraft] = useState('')
  const [modelFilter, setModelFilter] = useState('')
  const [outcome, setOutcome] = useState<string>('all')
  const [fromLocal, setFromLocal] = useState('')
  const [toLocal, setToLocal] = useState('')
  const [offset, setOffset] = useState(0)
  const [selectedLog, setSelectedLog] = useState<AdminRequestLogDTO | null>(null)

  const fromIso = fromDatetimeLocalToUtcIso(fromLocal)
  const toIso = fromDatetimeLocalToUtcIso(toLocal)

  const query = useQuery({
    queryKey: adminQueryKeys.workspaces.requestLogs(workspaceId, {
      model: modelFilter,
      outcome,
      from: fromIso,
      to: toIso,
      offset,
    }),
    queryFn: () =>
      adminApi.listRequestLogs(workspaceId, {
        model: modelFilter || undefined,
        outcome: outcome === 'all' ? undefined : outcome,
        from: fromIso,
        to: toIso,
        limit: PAGE_SIZE,
        offset,
      }),
    enabled: Boolean(workspaceId),
  })

  const items = query.data?.items ?? []

  return (
    <div className="space-y-4">
      <FilterBar
        searchValue={modelDraft}
        onSearchChange={setModelDraft}
        onSearchSubmit={() => {
          setModelFilter(modelDraft.trim())
          setOffset(0)
        }}
        searchPlaceholder="按对外模型名称精确筛选，例如 claude-sonnet-4-5"
        searchAriaLabel="筛选模型名称"
        hasActiveFilters={Boolean(modelFilter || outcome !== 'all' || fromLocal || toLocal)}
        onReset={() => {
          setModelDraft('')
          setModelFilter('')
          setOutcome('all')
          setFromLocal('')
          setToLocal('')
          setOffset(0)
        }}
      >
        <Select
          value={outcome}
          onValueChange={(v) => {
            if (v) {
              setOutcome(v)
              setOffset(0)
            }
          }}
        >
          <SelectTrigger aria-label="按请求结果筛选" className="w-36 rounded-[12px] bg-card shadow-(--shadow-control)">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">全部结果</SelectItem>
            <SelectItem value="success">成功 (success)</SelectItem>
            <SelectItem value="error">失败 (error)</SelectItem>
            <SelectItem value="timeout">超时 (timeout)</SelectItem>
            <SelectItem value="canceled">取消 (canceled)</SelectItem>
          </SelectContent>
        </Select>

        <Input
          type="datetime-local"
          aria-label="起始时间（本地时区）"
          value={fromLocal}
          onChange={(e) => {
            setFromLocal(e.target.value)
            setOffset(0)
          }}
          className="w-48 rounded-[12px] bg-card shadow-(--shadow-control)"
        />
        <Input
          type="datetime-local"
          aria-label="截止时间（本地时区）"
          value={toLocal}
          onChange={(e) => {
            setToLocal(e.target.value)
            setOffset(0)
          }}
          className="w-48 rounded-[12px] bg-card shadow-(--shadow-control)"
        />

        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          <RefreshCw
            className={`size-3.5 ${query.isFetching ? 'animate-spin' : ''}`}
            strokeWidth={1.75}
          />
          刷新
        </Button>
      </FilterBar>

      {query.isError ? (
        <QueryErrorCard error={query.error} onRetry={() => void query.refetch()} />
      ) : null}

      <Card flush>
        <CardContent className="p-0">
          {query.isLoading ? (
            <div className="space-y-2.5 p-5">
              <Skeleton className="h-11 w-full rounded-[10px]" />
              <Skeleton className="h-11 w-full rounded-[10px]" />
              <Skeleton className="h-11 w-full rounded-[10px]" />
            </div>
          ) : items.length === 0 ? (
            <EmptyState
              icon={<ScrollText className="size-5" />}
              title="暂无匹配的请求日志"
              description="调整时间范围或筛选条件后重试。"
            />
          ) : (
            <Table caption="Admin 请求日志与归档列表">
              <TableHeader>
                <TableRow>
                  <TableHead>发生时间</TableHead>
                  <TableHead>模型与协议</TableHead>
                  <TableHead>结果与留存层</TableHead>
                  <TableHead className="text-right">TTFT / 总耗时</TableHead>
                  <TableHead className="text-right">Tokens (In / Out)</TableHead>
                  <TableHead className="text-right">费用</TableHead>
                  <TableHead className="text-right">原文抽查</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((row) => {
                  const outMeta = formatRequestOutcome(row.outcome)
                  const tierMeta = formatRetentionTier(row.retention_tier)
                  const inProto = formatProtocol(row.inbound_protocol)
                  return (
                    <TableRow
                      key={row.request_id}
                      selected={selectedLog?.request_id === row.request_id}
                      className="cursor-pointer"
                      onClick={() => setSelectedLog(row)}
                    >
                      <TableCell className="font-mono text-xs text-muted-foreground">
                        {formatLocalDateTime(row.occurred_at)}
                      </TableCell>
                      <TableCell>
                        <div className="font-mono font-medium text-foreground">{row.model}</div>
                        <div className="text-xs text-muted-foreground">
                          {inProto.label}
                          {row.upstream_protocol ? ` → ${row.upstream_protocol}` : ''}
                        </div>
                      </TableCell>
                      <TableCell>
                        <div className="flex flex-wrap items-center gap-1.5">
                          <StatusBadge label={`${outMeta.label} · ${row.status_code}`} tone={outMeta.tone} />
                          <StatusBadge label={tierMeta.label} tone={tierMeta.tone} />
                        </div>
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs tabular-nums">
                        {formatDurationMs(row.ttft_ms)} / {formatDurationMs(row.duration_ms)}
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs tabular-nums">
                        {formatCompactCount(row.input_tokens)} / {formatCompactCount(row.output_tokens)}
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs font-medium tabular-nums">
                        {formatCurrencyAmount(row.amount, row.currency)}
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          type="button"
                          variant={row.has_archive ? 'tinted' : 'ghost'}
                          size="xs"
                          onClick={(e) => {
                            e.stopPropagation()
                            setSelectedLog(row)
                          }}
                        >
                          {row.has_archive ? '抽查原文…' : '无归档'}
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

      <PaginationBar
        offset={offset}
        limit={query.data?.limit ?? PAGE_SIZE}
        hasMore={query.data?.has_more ?? false}
        isFetching={query.isFetching}
        onOffsetChange={setOffset}
      />

      <PayloadInspectorSheet
        workspaceId={workspaceId}
        log={selectedLog}
        onClose={() => setSelectedLog(null)}
      />
    </div>
  )
}
