import { useEffect, useRef, useState } from 'react'
import { CheckIcon, CopyIcon } from 'lucide-react'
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
  const [copied, setCopied] = useState(false)
  const timer = useRef<number | null>(null)

  useEffect(() => {
    return () => {
      if (timer.current !== null) {
        window.clearTimeout(timer.current)
      }
    }
  }, [])

  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      if (timer.current !== null) {
        window.clearTimeout(timer.current)
      }
      timer.current = window.setTimeout(() => setCopied(false), 1500)
    } catch {
      setCopied(false)
    }
  }

  return (
    <Button
      type="button"
      variant="ghost"
      size={size}
      className={className}
      aria-label={copied ? '已复制' : `复制${label ?? ''}`}
      onClick={copy}
    >
      {copied ? <CheckIcon /> : <CopyIcon />}
      {label ? <span>{copied ? '已复制' : label}</span> : null}
    </Button>
  )
}
