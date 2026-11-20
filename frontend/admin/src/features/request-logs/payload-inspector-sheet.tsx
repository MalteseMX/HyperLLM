import { useQuery } from '@tanstack/react-query'
import { FileText, ShieldAlert } from 'lucide-react'
import {
  DiagnosticSection,
  EmptyState,
  QueryErrorCard,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  Skeleton,
  StatusBadge,
  formatProtocol,
  formatRetentionTier,
  middleTruncate,
} from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import { adminQueryKeys } from '@/lib/api/query-keys'
import type { AdminRequestLogDTO } from '@/lib/types/admin'

interface PayloadInspectorSheetProps {
  workspaceId: string
  log: AdminRequestLogDTO | null
  onClose: () => void
}

export function PayloadInspectorSheet({
  workspaceId,
  log,
  onClose,
}: PayloadInspectorSheetProps) {
  const requestId = log?.request_id ?? ''

  const payloadQuery = useQuery({
    queryKey: adminQueryKeys.payloads.detail(workspaceId, requestId),
    queryFn: () => adminApi.getRequestPayload(workspaceId, requestId),
    enabled: Boolean(workspaceId && log && log.has_archive),
  })

  const payload = payloadQuery.data
  const retentionMeta = log ? formatRetentionTier(log.retention_tier) : null
  const inProto = formatProtocol(log?.inbound_protocol)
  const upProto = formatProtocol(log?.upstream_protocol)

  return (
    <Sheet
      open={Boolean(log)}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <SheetContent className="flex flex-col sm:max-w-2xl">
        <SheetHeader>
          <SheetTitle className="flex flex-wrap items-center gap-2">
            <span>归档原文抽查</span>
            {retentionMeta ? <StatusBadge label={retentionMeta.label} tone={retentionMeta.tone} /> : null}
          </SheetTitle>
          <SheetDescription className="font-mono text-xs">
            {log ? `${log.model} · ${middleTruncate(log.request_id, 12, 8)}` : ''}
          </SheetDescription>
        </SheetHeader>

        <div className="flex-1 space-y-5 overflow-y-auto px-6 py-4">
          {log ? (
            <div
              role="status"
              className="flex items-start gap-2.5 rounded-[14px] bg-(--status-info-bg) px-4 py-3 text-xs text-(--status-info-fg)"
            >
              <ShieldAlert className="mt-0.5 size-4 shrink-0" strokeWidth={1.75} aria-hidden="true" />
              <div className="space-y-0.5">
                <div className="font-semibold">强审计保护声明</div>
                <div>
                  {log.has_archive
                    ? '调阅此条归档原文将强制在 PostgreSQL 写入一条 action="view_payload" 审计日志。'
                    : '此请求未产生对象存储归档（例如首包前失败或已关闭归档），未触发原文读取。'}
                </div>
              </div>
            </div>
          ) : null}

          {log ? (
            <dl className="grid grid-cols-2 gap-3 rounded-[14px] bg-(--bg-grouped) p-4 text-xs sm:grid-cols-3">
              <div>
                <dt className="text-muted-foreground">入站协议</dt>
                <dd className="mt-0.5 font-medium text-foreground">{inProto.label}</dd>
              </div>
              <div>
                <dt className="text-muted-foreground">出站协议</dt>
                <dd className="mt-0.5 font-medium text-foreground">{upProto.label}</dd>
              </div>
              <div>
                <dt className="text-muted-foreground">ZDR / 风控</dt>
                <dd className="mt-0.5 font-medium text-foreground">
                  {log.zdr ? 'ZDR 开启' : '标准'} / {log.risk_flagged ? '命中风控' : '未命中'}
                </dd>
              </div>
            </dl>
          ) : null}

          {!log?.has_archive ? (
            <EmptyState
              icon={<FileText className="size-5" />}
              title="无可用归档段"
              description="该条请求未关联 RustFS .seg 微块归档指针。"
            />
          ) : payloadQuery.isLoading ? (
            <div className="space-y-3">
              <Skeleton className="h-28 w-full rounded-[14px]" />
              <Skeleton className="h-44 w-full rounded-[14px]" />
            </div>
          ) : payloadQuery.isError ? (
            <QueryErrorCard
              error={payloadQuery.error}
              onRetry={() => void payloadQuery.refetch()}
            />
          ) : payload ? (
            <div className="space-y-4">
              <section className="space-y-2">
                <div className="flex items-center justify-between">
                  <h3 className="text-[13px] font-semibold text-foreground">入站请求体原文</h3>
                  {payload.request_body_expired ? (
                    <StatusBadge label="已按 ZDR 7 天策略清理" tone="warning" />
                  ) : null}
                </div>
                {payload.request_body_expired || payload.request_body === null ? (
                  <div className="rounded-[14px] bg-(--status-warning-bg) px-4 py-3 text-xs text-(--status-warning-fg)">
                    该工作区开启了 ZDR 且触发了 30 天风控元数据保留；第 8~30 天内请求体已随 7 天生命周期物理过期清理，响应元数据仍可正常查阅。
                  </div>
                ) : (
                  <pre className="max-h-64 overflow-auto rounded-[14px] bg-(--bg-grouped) p-4 font-mono text-xs leading-relaxed text-foreground">
                    {prettyPrintMaybeJson(payload.request_body)}
                  </pre>
                )}
              </section>

              <section className="space-y-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h3 className="text-[13px] font-semibold text-foreground">流式重组响应</h3>
                  <div className="flex items-center gap-1.5">
                    {payload.response.finish_reason ? (
                      <StatusBadge
                        label={`finish: ${payload.response.finish_reason}`}
                        tone="secondary"
                      />
                    ) : null}
                    {payload.response.truncated ? (
                      <StatusBadge label="已截断 (>4MiB)" tone="warning" />
                    ) : null}
                  </div>
                </div>

                {payload.response.error ? (
                  <div className="rounded-[14px] bg-(--status-danger-bg) px-4 py-3 text-xs text-(--status-danger-fg)">
                    上游错误信息：{payload.response.error}
                  </div>
                ) : null}

                {payload.response.thinking ? (
                  <div className="space-y-1">
                    <div className="text-xs font-medium text-muted-foreground">思考内容 (Thinking)</div>
                    <pre className="max-h-48 overflow-auto whitespace-pre-wrap rounded-[14px] bg-(--bg-grouped) p-4 font-mono text-xs leading-relaxed text-foreground">
                      {payload.response.thinking}
                    </pre>
                  </div>
                ) : null}

                <div className="space-y-1">
                  <div className="text-xs font-medium text-muted-foreground">助手文本输出</div>
                  <pre className="max-h-64 overflow-auto whitespace-pre-wrap rounded-[14px] bg-(--bg-grouped) p-4 font-mono text-xs leading-relaxed text-foreground">
                    {payload.response.text || '（无文本输出）'}
                  </pre>
                </div>

                {payload.response.tool_calls && payload.response.tool_calls.length > 0 ? (
                  <div className="space-y-2">
                    <div className="text-xs font-medium text-muted-foreground">
                      工具调用（{payload.response.tool_calls.length}）
                    </div>
                    <div className="space-y-2">
                      {payload.response.tool_calls.map((tc) => (
                        <div key={tc.id} className="rounded-[14px] bg-(--bg-grouped) p-3.5 text-xs">
                          <div className="flex items-center justify-between gap-2">
                            <span className="font-mono font-semibold text-foreground">{tc.name}</span>
                            <span className="font-mono text-[11px] text-muted-foreground">{tc.id}</span>
                          </div>
                          <pre className="mt-2 overflow-auto font-mono text-[11px] text-foreground">
                            {prettyPrintMaybeJson(tc.arguments)}
                          </pre>
                        </div>
                      ))}
                    </div>
                  </div>
                ) : null}
              </section>

              <DiagnosticSection
                fields={[
                  { label: 'request_id', value: log.request_id },
                  { label: 'workspace_id', value: log.workspace_id },
                  { label: 'project_id', value: log.project_id },
                  { label: 'provider_id', value: log.provider_id },
                  { label: 'provider_model', value: log.provider_model },
                  { label: 'wallet_id', value: log.wallet_id },
                ]}
                rawJson={payload}
              />
            </div>
          ) : null}
        </div>
      </SheetContent>
    </Sheet>
  )
}

function prettyPrintMaybeJson(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}
