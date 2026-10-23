import { Badge } from '@/components/ui/badge'
import { statusLabel } from '@/lib/labels'

export function StatusBadge({ status }: { status: string | null | undefined }) {
  return <Badge variant="outline">{statusLabel(status)}</Badge>
}
