import { AlertTriangleIcon } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ApiError } from '@/lib/api/client'

export function ErrorState({
  error,
  onRetry,
  title = '加载失败',
}: {
  error: unknown
  onRetry?: () => void
  title?: string
}) {
  const apiError = error instanceof ApiError ? error : null
  const message =
    error instanceof Error && error.message ? error.message : '请求失败，请稍后重试。'

  return (
    <Alert variant="destructive">
      <AlertTriangleIcon />
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription>
        <p>{apiError?.message ?? message}</p>
        {apiError?.requestId ? (
          <p className="mt-1 font-mono text-xs">requestId: {apiError.requestId}</p>
        ) : null}
        {onRetry ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="mt-3"
            onClick={onRetry}
          >
            重试
          </Button>
        ) : null}
      </AlertDescription>
    </Alert>
  )
}
