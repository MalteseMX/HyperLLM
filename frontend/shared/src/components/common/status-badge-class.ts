import type { SemanticTone } from '../../lib/formatters'

export function toneBadgeClass(tone: SemanticTone): string {
  switch (tone) {
    case 'default':
      return 'bg-(--status-info-bg) text-(--status-info-fg)'
    case 'success':
      return 'bg-(--status-success-bg) text-(--status-success-fg)'
    case 'warning':
      return 'bg-(--status-warning-bg) text-(--status-warning-fg)'
    case 'destructive':
      return 'bg-(--status-danger-bg) text-(--status-danger-fg)'
    case 'secondary':
      return 'bg-(--fill-2) text-foreground'
    case 'outline':
      return 'bg-(--fill-2) text-muted-foreground'
  }
}
