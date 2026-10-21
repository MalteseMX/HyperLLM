import { ArrowLeftIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { Button } from '@/components/ui/button'

export function PageHeader({
  title,
  description,
  actions,
  backTo,
}: {
  title: string
  description?: string | null
  actions?: ReactNode
  backTo?: string
}) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-4">
      <div className="flex min-w-0 items-start gap-2">
        {backTo ? (
          <Button
            variant="ghost"
            size="icon-sm"
            className="mt-0.5"
            aria-label="返回"
            render={<Link to={backTo} />}
          >
            <ArrowLeftIcon />
          </Button>
        ) : null}
        <div className="min-w-0">
          <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
          {description ? (
            <p className="mt-1 text-sm text-muted-foreground">{description}</p>
          ) : null}
        </div>
      </div>
      {actions ? (
        <div className="flex shrink-0 items-center gap-2">{actions}</div>
      ) : null}
    </div>
  )
}
