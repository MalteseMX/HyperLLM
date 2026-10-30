import { useQuery } from '@tanstack/react-query'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { useWorkspace } from '@/features/workspaces/workspace-context'
import { ApiError } from '@/lib/api/client'
import { getWallet } from '@/lib/api/endpoints'
import { formatDateTime } from '@/lib/format'
import { formatDecimalAmount } from '@/lib/money'

export function WalletPage() {
  const { workspace } = useWorkspace()
  const wallet = useQuery({ queryKey: ['wallet', workspace.id], queryFn: () => getWallet(workspace.id) })
  if (wallet.isPending) return <p>加载中…</p>
  if (wallet.error instanceof ApiError && wallet.error.status === 404) return <EmptyState title="钱包尚未配置" description="请联系管理员配置工作区钱包。" />
  if (wallet.error) return <ErrorState error={wallet.error} onRetry={() => void wallet.refetch()} />
  const currency = wallet.data.currency
  const statuses: Record<string, string> = { active: '正常', frozen: '冻结', closed: '关闭' }
  return (
    <section className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold">钱包</h2>
        <div className="mt-3 rounded-lg border p-4">
          <p className="text-sm text-muted-foreground">实时可用余额</p>
          <p className="mt-1 text-2xl font-semibold">{formatDecimalAmount(wallet.data.balance, currency)}</p>
          <p className="mt-2 text-sm text-muted-foreground">
            状态 {statuses[wallet.data.status] ?? wallet.data.status} · 更新于 {formatDateTime(wallet.data.updatedAt)}
          </p>
        </div>
      </div>
    </section>
  )
}
