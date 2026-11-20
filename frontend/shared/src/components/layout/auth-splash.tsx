import { Loader2 } from 'lucide-react'

export function AuthSplash({
  title = 'HyperLLM',
  subtitle = '正在恢复安全会话…',
}: {
  title?: string
  subtitle?: string
}) {
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center bg-(--bg-grouped) px-4">
      <div className="apple-surface flex w-full max-w-[320px] flex-col items-center gap-3 rounded-[22px] p-7 text-center">
        <div className="flex size-12 items-center justify-center rounded-[14px] bg-(--accent-fill) text-lg font-bold text-white shadow-xs">
          H
        </div>
        <div className="space-y-1">
          <div className="text-[16px] font-semibold tracking-tight text-foreground">{title}</div>
          <p className="flex items-center justify-center gap-2 text-xs text-muted-foreground">
            <Loader2 className="size-3.5 animate-spin text-(--accent-text)" aria-hidden="true" />
            <span>{subtitle}</span>
          </p>
        </div>
      </div>
    </main>
  )
}
