import { CopyIcon } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'

export function CopyButton({
  value,
  label,
  className,
  size = 'icon-sm',
}: {
  value: string
  label?: string
  className?: string
  size?: 'xs' | 'sm' | 'icon-xs' | 'icon-sm'
}) {
  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      toast.success('已复制')
    } catch {
      toast.error('复制失败，请手动复制')
    }
  }

  return (
    <Button
      type="button"
      variant="ghost"
      size={size}
      className={className}
      aria-label={`复制${label ?? ''}`}
      onClick={copy}
    >
      <CopyIcon />
      {label ? <span>{label}</span> : null}
    </Button>
  )
}
