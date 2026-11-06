import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useWorkspace } from '@/features/workspaces/workspace-context'
import { listRequestLogs } from '@/lib/api/endpoints'
import { formatCount, formatDateTime } from '@/lib/format'
import { protocolLabel } from '@/lib/labels'
import { formatDecimalAmount } from '@/lib/money'

const PAGE_SIZE = 50

function toIsoOrUndefined(localValue: string): string | undefined {
  if (!localValue) return undefined
  const date = new Date(localValue)
  if (Number.isNaN(date.getTime())) return undefined
  return date.toISOString()
}

function outcomeText(outcome: string): string {
  if (outcome === 'success') return '成功'
  if (outcome === 'error') return '错误'
  if (outcome === 'canceled') return '已取消'
  return outcome
}

function retentionLabel(tier: string): string {
  if (tier === 'zdr') return 'ZDR 7天'
  if (tier === 'zdr_flagged') return 'ZDR 30天'
  return '标准 90天'
}

export function RequestLogsPage() {
  const { workspace } = useWorkspace()
  const [fromInput, setFromInput] = useState('')
  const [toInput, setToInput] = useState('')
  const [modelInput, setModelInput] = useState('')
  const [outcomeInput, setOutcomeInput] = useState('')
  const [applied, setApplied] = useState<{
    from?: string
    to?: string
    model?: string
    outcome?: string
  }>({})
  const [offset, setOffset] = useState(0)

  const logs = useQuery({
    queryKey: ['request-logs', workspace.id, applied, offset],
    queryFn: () =>
      listRequestLogs(workspace.id, {
        ...applied,
        limit: PAGE_SIZE,
        offset,
      }),
  })

  function handleSearch(event: React.FormEvent) {
    event.preventDefault()
    setOffset(0)
    setApplied({
      from: toIsoOrUndefined(fromInput),
      to: toIsoOrUndefined(toInput),
      model: modelInput.trim() || undefined,
      outcome: outcomeInput || undefined,
    })
  }

  function handleReset() {
    setFromInput('')
    setToInput('')
    setModelInput('')
    setOutcomeInput('')
    setOffset(0)
    setApplied({})
  }

  const items = logs.data?.items ?? []
  const hasMore = logs.data?.hasMore ?? false

  return (
    <section className="space-y-6">
      <h2 className="text-lg font-semibold">请求日志</h2>

      <form className="flex flex-wrap items-end gap-3 rounded-lg border p-3" onSubmit={handleSearch}>
        <div className="flex flex-col gap-1">
          <label htmlFor="console-log-from" className="text-xs text-muted-foreground">起始时间</label>
          <Input
            id="console-log-from"
            type="datetime-local"
            value={fromInput}
            onChange={(event) => setFromInput(event.target.value)}
            className="w-48"
          />
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor="console-log-to" className="text-xs text-muted-foreground">结束时间</label>
          <Input
            id="console-log-to"
            type="datetime-local"
            value={toInput}
            onChange={(event) => setToInput(event.target.value)}
            className="w-48"
          />
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor="console-log-model" className="text-xs text-muted-foreground">模型</label>
          <Input
            id="console-log-model"
            placeholder="例如 gpt-5"
            value={modelInput}
            onChange={(event) => setModelInput(event.target.value)}
            className="w-40"
          />
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor="console-log-outcome" className="text-xs text-muted-foreground">结果</label>
          <select
            id="console-log-outcome"
            value={outcomeInput}
            onChange={(event) => setOutcomeInput(event.target.value)}
            className="border-input bg-background h-9 rounded-md border px-2 text-sm"
          >
            <option value="">全部状态</option>
            <option value="success">成功</option>
            <option value="error">错误</option>
            <option value="canceled">已取消</option>
          </select>
        </div>
        <div className="flex items-center gap-2">
          <Button type="submit" size="sm" disabled={logs.isFetching}>查询</Button>
          <Button type="button" variant="outline" size="sm" onClick={handleReset}>重置</Button>
        </div>
      </form>

      {logs.isPending ? (
        <p>加载中…</p>
      ) : logs.isError ? (
        <ErrorState error={logs.error} onRetry={() => void logs.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState title="暂无符合条件的请求日志" />
      ) : (
        <div className="space-y-4">
          <div className="divide-y rounded-lg border">
            {items.map((item) => (
              <div key={item.requestId} className="grid gap-2 p-4 text-sm sm:grid-cols-6 sm:items-center">
                <div className="sm:col-span-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{item.model}</span>
                    <Badge variant="outline">{item.stream ? '流式' : '非流式'}</Badge>
                    <Badge variant={item.zdr ? 'secondary' : 'outline'}>
                      {retentionLabel(item.retentionTier)}
                    </Badge>
                    <Badge variant={item.outcome === 'error' ? 'destructive' : 'secondary'}>
                      {outcomeText(item.outcome)} {item.statusCode}
                    </Badge>
                  </div>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {formatDateTime(item.occurredAt)} · {protocolLabel(item.inboundProtocol)}
                    {item.errorType ? ` · ${item.errorType}` : ''}
                  </p>
                </div>
                <div className="font-mono text-xs tabular-nums">
                  <div>TTFT {formatCount(item.ttftMs)} ms</div>
                  <div className="text-muted-foreground">总计 {formatCount(item.durationMs)} ms</div>
                </div>
                <div className="text-xs text-muted-foreground tabular-nums sm:col-span-2">
                  <div>入 {formatCount(item.usage.inputTokens)} · 出 {formatCount(item.usage.outputTokens)}</div>
                  {item.usage.cacheReadTokens > 0 || item.usage.cacheWriteTokens > 0 ? (
                    <div>
                      缓存读 {formatCount(item.usage.cacheReadTokens)} · 写 {formatCount(item.usage.cacheWriteTokens)}
                    </div>
                  ) : null}
                </div>
                <div className="text-right font-medium tabular-nums">
                  {formatDecimalAmount(item.amount, item.currency ?? 'USD')}
                </div>
              </div>
            ))}
          </div>

          <div className="flex items-center justify-between text-sm">
            <span className="text-muted-foreground tabular-nums">
              第 {Math.floor(offset / PAGE_SIZE) + 1} 页（本页 {items.length} 条）
            </span>
            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                disabled={offset === 0 || logs.isFetching}
                onClick={() => setOffset((prev) => Math.max(0, prev - PAGE_SIZE))}
              >
                上一页
              </Button>
              <Button
                variant="outline"
                size="sm"
                disabled={!hasMore || logs.isFetching}
                onClick={() => setOffset((prev) => prev + PAGE_SIZE)}
              >
                下一页
              </Button>
            </div>
          </div>
        </div>
      )}
    </section>
  )
}
