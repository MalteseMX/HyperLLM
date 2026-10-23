import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { useWorkspace } from '@/features/workspaces/workspace-context'
import { ApiError } from '@/lib/api/client'
import { getWallet, listLedger } from '@/lib/api/endpoints'
import { formatCount, formatDateTime } from '@/lib/format'
import { formatDecimalAmount } from '@/lib/money'
import { notifyError } from '@/lib/notify'

export function WalletPage() {
  const { workspace } = useWorkspace()
  const wallet = useQuery({ queryKey: ['wallet', workspace.id], queryFn: () => getWallet(workspace.id) })
  const ledger = useInfiniteQuery({ queryKey: ['ledger', workspace.id], queryFn: ({ pageParam }) => listLedger(workspace.id, pageParam), initialPageParam: null as number | null, getNextPageParam: (page) => page.nextAfterSeq ?? undefined })
  async function loadMore() {
    try {
      await ledger.fetchNextPage({ throwOnError: true })
    } catch (error) {
      notifyError('加载更多失败', error)
    }
  }
  if (wallet.isPending) return <p>加载中…</p>
  if (wallet.error instanceof ApiError && wallet.error.status === 404) return <EmptyState title="钱包尚未配置" description="请联系管理员配置工作区钱包。" />
  if (wallet.error) return <ErrorState error={wallet.error} onRetry={() => void wallet.refetch()} />
  const entries = ledger.data?.pages.flatMap((page) => page.items) ?? []
  const currency = wallet.data.currency
  const statuses: Record<string, string> = { active: '正常', frozen: '冻结', closed: '关闭' }
  return <section className="space-y-6"><div><h2 className="text-lg font-semibold">钱包</h2><div className="mt-3 rounded-lg border p-4"><p className="text-sm text-muted-foreground">余额</p><p className="mt-1 text-2xl font-semibold">{formatDecimalAmount(wallet.data.balance, currency)}</p><p className="mt-2 text-sm text-muted-foreground">状态 {statuses[wallet.data.status] ?? wallet.data.status} · 更新于 {formatDateTime(wallet.data.updatedAt)}</p></div></div>
    <div className="space-y-4"><h3 className="text-lg font-semibold">账本记录</h3>
      {ledger.isPending ? <p>加载中…</p> : ledger.error && !ledger.data ? <ErrorState error={ledger.error} onRetry={() => void ledger.refetch()} /> : entries.length === 0 ? <EmptyState title="暂无账本记录" /> : <div className="divide-y rounded-lg border">{entries.map((entry) => <details key={entry.id} className="p-4 text-sm"><summary className="flex cursor-pointer flex-wrap justify-between gap-3"><span>{entry.kind === 'request' ? '请求' : entry.kind === 'adjustment' ? '调整' : entry.kind} · {entry.direction === 'debit' ? '支出' : entry.direction === 'credit' ? '收入' : entry.direction} · {formatDateTime(entry.createdAt)}</span><span className="font-medium">{formatDecimalAmount(entry.amount, currency)}</span></summary><dl className="mt-4 grid gap-3 sm:grid-cols-2"><div><dt className="text-muted-foreground">请求 ID</dt><dd className="break-all">{entry.requestId ?? '—'}</dd></div><div><dt className="text-muted-foreground">预留金额</dt><dd>{formatDecimalAmount(entry.heldAmount, currency)}</dd></div><div><dt className="text-muted-foreground">输入 / 输出 Token</dt><dd>{formatCount(entry.usage.inputTokens)} / {formatCount(entry.usage.outputTokens)}</dd></div><div><dt className="text-muted-foreground">缓存读取 / 写入 Token</dt><dd>{formatCount(entry.usage.cacheReadTokens)} / {formatCount(entry.usage.cacheWriteTokens)}</dd></div><div><dt className="text-muted-foreground">用量来源</dt><dd>{entry.usageSource}</dd></div><div><dt className="text-muted-foreground">序号</dt><dd>{entry.seq}</dd></div></dl></details>)}</div>}
      {ledger.hasNextPage && <Button variant="outline" disabled={ledger.isFetchingNextPage} onClick={() => void loadMore()}>{ledger.isFetchingNextPage ? '加载中…' : '加载更多'}</Button>}
    </div>
  </section>
}
