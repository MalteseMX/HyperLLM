import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { SelectField } from '@/components/common/select-field'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { getRequestLogPayload, listRequestLogs } from '@/lib/api/endpoints'
import type { RequestLogItem } from '@/lib/api/types'
import { formatCount, formatDateTime, formatMoney } from '@/lib/format'
import { protocolLabel } from '@/lib/labels'

const PAGE_SIZE = 50

const OUTCOME_OPTIONS = [
  { value: 'all', label: '全部状态' },
  { value: 'success', label: '成功' },
  { value: 'error', label: '错误' },
  { value: 'canceled', label: '已取消' },
]

function outcomeLabel(outcome: string): string {
  if (outcome === 'success') return '成功'
  if (outcome === 'error') return '错误'
  if (outcome === 'canceled') return '已取消'
  return outcome
}

function outcomeVariant(outcome: string): 'default' | 'secondary' | 'destructive' | 'outline' {
  if (outcome === 'success') return 'secondary'
  if (outcome === 'error') return 'destructive'
  return 'outline'
}

function retentionLabel(tier: string): string {
  if (tier === 'zdr') return 'ZDR 7天'
  if (tier === 'zdr_flagged') return 'ZDR 风控 30天'
  return '标准 90天'
}

function formatJsonText(raw: string | null): string {
  if (!raw) return '（空）'
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

function toIsoOrUndefined(localValue: string): string | undefined {
  if (!localValue) return undefined
  const date = new Date(localValue)
  if (Number.isNaN(date.getTime())) return undefined
  return date.toISOString()
}

export function RequestLogsTab({ workspaceId }: { workspaceId: string }) {
  const [fromInput, setFromInput] = useState('')
  const [toInput, setToInput] = useState('')
  const [modelInput, setModelInput] = useState('')
  const [outcomeInput, setOutcomeInput] = useState('all')
  const [selectedLog, setSelectedLog] = useState<RequestLogItem | null>(null)

  const [applied, setApplied] = useState<{
    from?: string
    to?: string
    model?: string
    outcome?: string
  }>({})
  const [offset, setOffset] = useState(0)

  const logsQuery = useQuery({
    queryKey: ['workspace', workspaceId, 'request-logs', applied, offset],
    queryFn: () =>
      listRequestLogs(workspaceId, {
        ...applied,
        limit: PAGE_SIZE,
        offset,
      }),
  })

  const payloadQuery = useQuery({
    queryKey: ['workspace', workspaceId, 'request-log-payload', selectedLog?.requestId ?? ''],
    queryFn: () => getRequestLogPayload(workspaceId, selectedLog!.requestId),
    enabled: selectedLog !== null,
    gcTime: 0,
  })

  function applyFilters(event: React.FormEvent) {
    event.preventDefault()
    setOffset(0)
    setApplied({
      from: toIsoOrUndefined(fromInput),
      to: toIsoOrUndefined(toInput),
      model: modelInput.trim() || undefined,
      outcome: outcomeInput === 'all' ? undefined : outcomeInput,
    })
  }

  function resetFilters() {
    setFromInput('')
    setToInput('')
    setModelInput('')
    setOutcomeInput('all')
    setOffset(0)
    setApplied({})
  }

  const items = logsQuery.data?.items ?? []
  const hasMore = logsQuery.data?.hasMore ?? false

  return (
    <section className="flex flex-col gap-4">
      <form
        className="flex flex-wrap items-end gap-3 rounded-lg border p-3"
        onSubmit={applyFilters}
      >
        <div className="flex flex-col gap-1">
          <label htmlFor="admin-log-from" className="text-xs text-muted-foreground">
            起始时间
          </label>
          <Input
            id="admin-log-from"
            type="datetime-local"
            value={fromInput}
            onChange={(event) => setFromInput(event.target.value)}
            className="w-48"
          />
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor="admin-log-to" className="text-xs text-muted-foreground">
            结束时间
          </label>
          <Input
            id="admin-log-to"
            type="datetime-local"
            value={toInput}
            onChange={(event) => setToInput(event.target.value)}
            className="w-48"
          />
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor="admin-log-model" className="text-xs text-muted-foreground">
            模型
          </label>
          <Input
            id="admin-log-model"
            placeholder="例如 gpt-5"
            value={modelInput}
            onChange={(event) => setModelInput(event.target.value)}
            className="w-40"
          />
        </div>
        <div className="flex w-32 flex-col gap-1">
          <label htmlFor="admin-log-outcome" className="text-xs text-muted-foreground">
            结果
          </label>
          <SelectField
            id="admin-log-outcome"
            value={outcomeInput}
            onValueChange={setOutcomeInput}
            options={OUTCOME_OPTIONS}
          />
        </div>
        <div className="flex items-center gap-2">
          <Button type="submit" size="sm" disabled={logsQuery.isFetching}>
            查询
          </Button>
          <Button type="button" variant="outline" size="sm" onClick={resetFilters}>
            重置
          </Button>
        </div>
      </form>

      {logsQuery.isPending ? (
        <TableSkeleton rows={6} />
      ) : logsQuery.isError ? (
        <ErrorState error={logsQuery.error} onRetry={() => void logsQuery.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState title="暂无符合条件的请求日志" />
      ) : (
        <>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>时间 / 请求 ID</TableHead>
                <TableHead>模型 / 协议</TableHead>
                <TableHead>结果</TableHead>
                <TableHead className="text-right">TTFT / 总耗时</TableHead>
                <TableHead>Tokens</TableHead>
                <TableHead className="text-right">费用</TableHead>
                <TableHead className="text-right">留档</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((item) => (
                <TableRow key={item.requestId}>
                  <TableCell className="tabular-nums">
                    <div>{formatDateTime(item.occurredAt)}</div>
                    <div className="font-mono text-xs text-muted-foreground" title={item.requestId}>
                      {item.requestId.slice(0, 8)}…
                    </div>
                  </TableCell>
                  <TableCell>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-medium">{item.model}</span>
                      <Badge variant="outline">{item.stream ? '流式' : '非流式'}</Badge>
                      <Badge variant={item.zdr ? 'secondary' : 'outline'}>
                        {retentionLabel(item.retentionTier)}
                      </Badge>
                    </div>
                    <div className="text-xs text-muted-foreground">
                      {protocolLabel(item.inboundProtocol)}
                      {item.upstreamProtocol ? ` → ${protocolLabel(item.upstreamProtocol)}` : ''}
                      {item.providerModel ? ` (${item.providerModel})` : ''}
                    </div>
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center gap-1.5">
                      <Badge variant={outcomeVariant(item.outcome)}>
                        {outcomeLabel(item.outcome)}
                      </Badge>
                      <span className="font-mono text-xs text-muted-foreground">
                        {item.statusCode}
                      </span>
                    </div>
                    {item.errorType ? (
                      <div className="font-mono text-xs text-destructive">{item.errorType}</div>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-right font-mono text-xs tabular-nums">
                    <div>TTFT {formatCount(item.ttftMs)} ms</div>
                    <div className="text-muted-foreground">
                      总计 {formatCount(item.durationMs)} ms
                    </div>
                  </TableCell>
                  <TableCell className="text-xs text-muted-foreground tabular-nums">
                    <div>
                      入 {formatCount(item.usage.inputTokens)} · 出{' '}
                      {formatCount(item.usage.outputTokens)}
                    </div>
                    {item.usage.cacheReadTokens > 0 || item.usage.cacheWriteTokens > 0 ? (
                      <div>
                        缓存读 {formatCount(item.usage.cacheReadTokens)} · 写{' '}
                        {formatCount(item.usage.cacheWriteTokens)}
                      </div>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-right tabular-nums">
                    {formatMoney(item.amount, item.currency ?? 'USD')}
                  </TableCell>
                  <TableCell className="text-right">
                    {item.hasArchive ? (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => setSelectedLog(item)}
                      >
                        查看原文
                      </Button>
                    ) : (
                      <span className="text-xs text-muted-foreground">无存档</span>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          <div className="flex items-center justify-between text-sm">
            <span className="text-muted-foreground tabular-nums">
              第 {Math.floor(offset / PAGE_SIZE) + 1} 页（本页 {items.length} 条）
            </span>
            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                disabled={offset === 0 || logsQuery.isFetching}
                onClick={() => setOffset((prev) => Math.max(0, prev - PAGE_SIZE))}
              >
                上一页
              </Button>
              <Button
                variant="outline"
                size="sm"
                disabled={!hasMore || logsQuery.isFetching}
                onClick={() => setOffset((prev) => prev + PAGE_SIZE)}
              >
                下一页
              </Button>
            </div>
          </div>
        </>
      )}

      <Sheet
        open={selectedLog !== null}
        onOpenChange={(open) => {
          if (!open) setSelectedLog(null)
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>请求与响应留档</SheetTitle>
            <SheetDescription>
              {selectedLog ? (
                <span className="flex flex-wrap items-center gap-2">
                  <span className="font-mono text-xs">{selectedLog.requestId}</span>
                  <Badge variant={selectedLog.zdr ? 'secondary' : 'outline'}>
                    {retentionLabel(selectedLog.retentionTier)}
                  </Badge>
                  <span>查看操作已记入审计日志</span>
                </span>
              ) : null}
            </SheetDescription>
          </SheetHeader>

          <div className="flex flex-col gap-4 px-6 pb-6">
            {payloadQuery.isPending ? (
              <TableSkeleton rows={4} />
            ) : payloadQuery.isError ? (
              <ErrorState
                error={payloadQuery.error}
                onRetry={() => void payloadQuery.refetch()}
              />
            ) : payloadQuery.data ? (
              <>
                <div className="flex flex-col gap-1.5">
                  <h3 className="text-xs font-medium text-muted-foreground">请求报文</h3>
                  <pre className="max-h-80 overflow-auto rounded-md border bg-muted/40 p-3 font-mono text-xs whitespace-pre-wrap break-all">
                    {formatJsonText(payloadQuery.data.requestBody)}
                  </pre>
                </div>

                {payloadQuery.data.response?.thinking ? (
                  <div className="flex flex-col gap-1.5">
                    <h3 className="text-xs font-medium text-muted-foreground">思考过程</h3>
                    <pre className="max-h-60 overflow-auto rounded-md border bg-muted/40 p-3 font-mono text-xs whitespace-pre-wrap break-words">
                      {payloadQuery.data.response.thinking}
                    </pre>
                  </div>
                ) : null}

                <div className="flex flex-col gap-1.5">
                  <h3 className="text-xs font-medium text-muted-foreground">
                    {payloadQuery.data.stream ? '响应文本（流式重构）' : '响应文本'}
                  </h3>
                  <pre className="max-h-80 overflow-auto rounded-md border bg-muted/40 p-3 font-mono text-xs whitespace-pre-wrap break-words">
                    {payloadQuery.data.response?.text ?? '（无文本内容）'}
                  </pre>
                </div>

                {payloadQuery.data.response && payloadQuery.data.response.toolCalls.length > 0 ? (
                  <div className="flex flex-col gap-2">
                    <h3 className="text-xs font-medium text-muted-foreground">工具调用</h3>
                    {payloadQuery.data.response.toolCalls.map((call) => (
                      <div key={call.id} className="rounded-md border p-3">
                        <div className="flex items-center justify-between text-xs">
                          <span className="font-mono font-medium">{call.name}</span>
                          <span className="font-mono text-muted-foreground">{call.id}</span>
                        </div>
                        <pre className="mt-2 max-h-48 overflow-auto rounded bg-muted/40 p-2 font-mono text-xs whitespace-pre-wrap break-all">
                          {formatJsonText(call.arguments)}
                        </pre>
                      </div>
                    ))}
                  </div>
                ) : null}

                {payloadQuery.data.response?.error ? (
                  <div className="flex flex-col gap-1.5">
                    <h3 className="text-xs font-medium text-destructive">错误信息</h3>
                    <pre className="rounded-md border border-destructive/40 bg-destructive/5 p-3 font-mono text-xs text-destructive whitespace-pre-wrap">
                      {payloadQuery.data.response.error}
                    </pre>
                  </div>
                ) : null}

                {payloadQuery.data.response?.rawBody ? (
                  <details className="rounded-md border p-3">
                    <summary className="cursor-pointer text-xs font-medium text-muted-foreground">
                      原始响应 JSON
                    </summary>
                    <pre className="mt-2 max-h-80 overflow-auto rounded bg-muted/40 p-2 font-mono text-xs whitespace-pre-wrap break-all">
                      {formatJsonText(payloadQuery.data.response.rawBody)}
                    </pre>
                  </details>
                ) : null}
              </>
            ) : null}
          </div>
        </SheetContent>
      </Sheet>
    </section>
  )
}
