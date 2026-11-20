import { ChevronLeft, ChevronRight } from 'lucide-react'
import { Button } from '../ui/button'

interface PaginationBarProps {
  offset: number
  limit: number
  hasMore: boolean
  isFetching?: boolean
  onOffsetChange: (nextOffset: number) => void
}

/**
 * Pagination bar backed by COUNT(*)-free `LIMIT + 1` `has_more` flag.
 */
export function PaginationBar({
  offset,
  limit,
  hasMore,
  isFetching = false,
  onOffsetChange,
}: PaginationBarProps) {
  const safeLimit = limit > 0 ? limit : 50
  const currentPage = Math.floor(offset / safeLimit) + 1
  const hasPrev = offset > 0

  if (!hasPrev && !hasMore) {
    return null
  }

  return (
    <nav aria-label="列表分页" className="flex items-center justify-end gap-2">
      <span className="text-xs tabular-nums text-muted-foreground">第 {currentPage} 页</span>
      <Button
        type="button"
        variant="outline"
        size="sm"
        disabled={!hasPrev || isFetching}
        onClick={() => onOffsetChange(Math.max(0, offset - safeLimit))}
      >
        <ChevronLeft className="size-4" strokeWidth={1.75} />
        上一页
      </Button>
      <Button
        type="button"
        variant="outline"
        size="sm"
        disabled={!hasMore || isFetching}
        onClick={() => onOffsetChange(offset + safeLimit)}
      >
        下一页
        <ChevronRight className="size-4" strokeWidth={1.75} />
      </Button>
    </nav>
  )
}
