import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { PencilIcon } from 'lucide-react'
import { Navigate, useParams } from 'react-router'
import { CopyButton } from '@/components/common/copy-button'
import { ErrorState } from '@/components/common/error-state'
import { JsonBlock } from '@/components/common/json-block'
import { PageHeader } from '@/components/common/page-header'
import { StatusBadge } from '@/components/common/status-badge'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import { getProviderModel } from '@/lib/api/endpoints'
import { formatDateTime } from '@/lib/format'
import { protocolLabel } from '@/lib/labels'
import { PriceVersionsSection } from '@/features/pricing/price-versions-section'
import { ProviderModelDialog } from '@/features/providers/provider-model-dialog'

export function ProviderModelPage() {
  const params = useParams()
  const modelId = params.providerModelId ?? ''
  const [editOpen, setEditOpen] = useState(false)

  const modelQuery = useQuery({
    queryKey: ['provider-model', modelId],
    queryFn: () => getProviderModel(modelId),
    enabled: modelId !== '',
  })

  if (!modelId) {
    return <Navigate to="/providers" replace />
  }

  if (modelQuery.isPending) {
    return <TableSkeleton rows={4} />
  }

  if (modelQuery.isError) {
    return (
      <ErrorState
        error={modelQuery.error}
        onRetry={() => void modelQuery.refetch()}
      />
    )
  }

  const model = modelQuery.data
  if (!model) {
    return null
  }

  return (
    <div className="flex min-w-0 flex-col gap-6">
      <PageHeader
        title={model.upstreamModel}
        description={protocolLabel(model.protocol)}
        backTo={`/providers/${model.providerId}`}
        actions={
          <>
            <StatusBadge status={model.status} />
            <Button variant="outline" onClick={() => setEditOpen(true)}>
              <PencilIcon />
              编辑
            </Button>
          </>
        }
      />

      <section className="flex flex-col gap-4">
        <h2 className="text-base font-medium">设置</h2>
        <dl className="grid gap-4 text-sm sm:grid-cols-2">
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">上游模型名</dt>
            <dd className="font-mono text-xs">{model.upstreamModel}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">协议</dt>
            <dd>{protocolLabel(model.protocol)}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">供应商模型 ID</dt>
            <dd className="flex items-center gap-1 font-mono text-xs">
              {model.id}
              <CopyButton value={model.id} />
            </dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">更新时间</dt>
            <dd className="tabular-nums">{formatDateTime(model.updatedAt)}</dd>
          </div>
        </dl>
      </section>

      <Separator />

      <section className="flex flex-col gap-3">
        <h2 className="text-base font-medium">能力</h2>
        <JsonBlock value={model.capabilities} empty="未配置能力。" />
      </section>

      <Separator />

      <PriceVersionsSection scope="provider" targetId={model.id} />

      <ProviderModelDialog
        open={editOpen}
        onOpenChange={setEditOpen}
        providerId={model.providerId}
        model={model}
      />
    </div>
  )
}
