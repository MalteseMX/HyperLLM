import { Skeleton } from '@/components/ui/skeleton'

export function AuthSplash() {
  return (
    <main className="grid min-h-svh place-items-center px-4">
      <div className="flex w-full max-w-sm flex-col gap-3" aria-busy="true">
        <Skeleton className="h-5 w-32" />
        <Skeleton className="h-px w-full" />
        <Skeleton className="h-8 w-full" />
        <Skeleton className="h-8 w-full" />
        <Skeleton className="h-8 w-full" />
      </div>
    </main>
  )
}
