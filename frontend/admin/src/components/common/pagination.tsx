import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react'
import { Button } from '@/components/ui/button'

export function Pagination({
  limit,
  offset,
  itemCount,
  total,
  onOffsetChange,
  disabled = false,
}: {
  limit: number
  offset: number
  itemCount: number
  total: number | null
  onOffsetChange: (offset: number) => void
  disabled?: boolean
}) {
  const hasPrevious = offset > 0
  const hasNext = total !== null ? offset + itemCount < total : itemCount >= limit
  const first = itemCount === 0 ? 0 : offset + 1
  const last = offset + itemCount

  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <p className="text-sm text-muted-foreground tabular-nums">
        {itemCount === 0
          ? '没有记录'
          : total !== null
            ? `第 ${first}–${last} 条，共 ${total.toLocaleString('zh-CN')} 条`
            : `第 ${first}–${last} 条`}
      </p>
      <div className="flex items-center gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={disabled || !hasPrevious}
          onClick={() => onOffsetChange(Math.max(0, offset - limit))}
        >
          <ChevronLeftIcon />
          上一页
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={disabled || !hasNext}
          onClick={() => onOffsetChange(offset + limit)}
        >
          下一页
          <ChevronRightIcon />
        </Button>
      </div>
    </div>
  )
}
