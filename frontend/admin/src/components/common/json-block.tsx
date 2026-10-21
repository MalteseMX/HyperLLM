import { formatJson } from '@/lib/format'

export function JsonBlock({
  value,
  empty = '—',
}: {
  value: unknown
  empty?: string
}) {
  if (value === null || value === undefined) {
    return <p className="text-sm text-muted-foreground">{empty}</p>
  }
  return (
    <pre className="max-h-80 overflow-auto rounded-lg bg-muted p-3 font-mono text-xs leading-relaxed">
      {formatJson(value)}
    </pre>
  )
}
