import { AlertCircle, Check, Copy, RotateCcw } from 'lucide-react'
import { useClipboard } from '../../hooks/use-clipboard'
import { getErrorMessage, getRequestIDFromError } from '../../lib/api-client'
import { middleTruncate } from '../../lib/formatters'
import { Button } from '../ui/button'

interface QueryErrorCardProps {
  error: unknown
  onRetry: () => void
}

export function QueryErrorCard({ error, onRetry }: QueryErrorCardProps) {
  const requestId = getRequestIDFromError(error)
  const { copiedKey, copy } = useClipboard()

  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-3 rounded-[14px] bg-(--status-danger-bg) px-4 py-3 text-sm text-(--status-danger-fg)"
    >
      <div className="flex min-w-0 flex-wrap items-center gap-2.5">
        <AlertCircle className="size-4 shrink-0" strokeWidth={1.75} aria-hidden="true" />
        <span className="font-medium">{getErrorMessage(error)}</span>
        {requestId ? (
          <button
            type="button"
            title={`点击复制完整 request_id: ${requestId}`}
            onClick={() => void copy(requestId, { key: 'req-id', successMessage: '已复制 request_id' })}
            className="inline-flex items-center gap-1 rounded-full bg-card/80 px-2 py-0.5 font-mono text-[11px] text-(--status-danger-fg) transition-colors hover:bg-card"
          >
            <span>request_id: {middleTruncate(requestId, 10, 6)}</span>
            {copiedKey === 'req-id' ? (
              <Check className="size-3 text-(--status-success-fg)" />
            ) : (
              <Copy className="size-3 opacity-80" />
            )}
          </button>
        ) : null}
      </div>
      <Button type="button" variant="outline" size="sm" onClick={onRetry}>
        <RotateCcw className="size-3.5" strokeWidth={1.75} />
        重试
      </Button>
    </div>
  )
}
