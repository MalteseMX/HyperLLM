import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Check, Copy, FileSearch } from 'lucide-react'
import {
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  DiagnosticSection,
  EmptyState,
  FormField,
  Input,
  PageHeader,
  PaginationBar,
  QueryErrorCard,
  SegmentedControl,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  Skeleton,
  StatusBadge,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  formatAuditAction,
  formatLocalDateTime,
  middleTruncate,
  useClipboard,
  useUrlFilters,
} from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import { adminQueryKeys } from '@/lib/api/query-keys'
import type { AuditLogDTO } from '@/lib/types/admin'

const PAGE_SIZE = 50
const FILTER_DEFAULTS = {
  mode: 'all',
  workspace_id: '',
  actor_type: 'admin',
  actor_id: '',
  offset: '0',
}

type AuditMode = 'all' | 'workspace' | 'actor'

function prettyJson(value: unknown): string {
  if (value === null || value === undefined) {
    return '— 无快照数据 —'
  }
  try {
    return JSON.stringify(value, null, 2)
  } catch {
    return String(value)
  }
}

export function AuditLogsPage() {
  const { values, setFilters } = useUrlFilters(FILTER_DEFAULTS)
  const [selectedLog, setSelectedLog] = useState<AuditLogDTO | null>(null)
  const { copiedKey, copy } = useClipboard()

  const mode: AuditMode =
    values.mode === 'workspace' || values.mode === 'actor' ? values.mode : 'all'
  const actorType: 'admin' | 'user' = values.actor_type === 'user' ? 'user' : 'admin'
  const offset = Math.max(0, Number.parseInt(values.offset, 10) || 0)

  const workspacesQuery = useQuery({
    queryKey: adminQueryKeys.workspaces.list(0, 100),
    queryFn: () => adminApi.listWorkspaces({ limit: 100, offset: 0 }),
  })

  const adminsQuery = useQuery({
    queryKey: adminQueryKeys.admins.list(0, 100),
    queryFn: () => adminApi.listAdmins({ limit: 100, offset: 0 }),
    enabled: mode === 'actor' && actorType === 'admin',
  })

  const usersQuery = useQuery({
    queryKey: adminQueryKeys.users.list(0, 100),
    queryFn: () => adminApi.listUsers({ limit: 100, offset: 0 }),
    enabled: mode === 'actor' && actorType === 'user',
  })

  const workspaces = useMemo(() => workspacesQuery.data?.items ?? [], [workspacesQuery.data?.items])

  const effectiveWorkspaceId = useMemo(() => {
    if (values.workspace_id) return values.workspace_id
    return mode === 'workspace' ? (workspaces[0]?.id ?? '') : ''
  }, [mode, values.workspace_id, workspaces])

  const queryReady =
    mode === 'all' ||
    (mode === 'workspace' && Boolean(effectiveWorkspaceId.trim())) ||
    (mode === 'actor' && Boolean(values.actor_id.trim()))

  const queryParams = useMemo(() => {
    if (mode === 'workspace') {
      return {
        workspace_id: effectiveWorkspaceId.trim(),
        limit: PAGE_SIZE,
        offset,
      }
    }
    if (mode === 'actor') {
      return {
        actor_type: actorType,
        actor_id: values.actor_id.trim(),
        limit: PAGE_SIZE,
        offset,
      }
    }
    return {
      limit: PAGE_SIZE,
      offset,
    }
  }, [actorType, effectiveWorkspaceId, mode, offset, values.actor_id])

  const auditQuery = useQuery({
    queryKey: adminQueryKeys.auditLogs.list(queryParams),
    queryFn: () => adminApi.listAuditLogs(queryParams),
    enabled: queryReady,
  })

  const items = auditQuery.data?.items ?? []

  return (
    <div className="space-y-6">
      <PageHeader
        title="安全审计日志"
        subtitle="回溯 PostgreSQL 不可变审计记录、调账动作与原文查阅 (view_payload) 痕迹。"
      />

      <Card>
        <CardHeader className="pb-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <CardTitle className="text-base">检索模式</CardTitle>
              <CardDescription>
                后端严格互斥支持三种索引路径：全局最近、按工作区、或按特定操作者（不可混合传参）。
              </CardDescription>
            </div>
            <SegmentedControl
              ariaLabel="审计检索模式"
              value={mode}
              onValueChange={(next) =>
                setFilters({
                  mode: next,
                  offset: '0',
                })
              }
              options={[
                { value: 'all', label: '全部近期审计' },
                { value: 'workspace', label: '按工作区' },
                { value: 'actor', label: '按操作者' },
              ]}
            />
          </div>
        </CardHeader>

        {mode === 'workspace' ? (
          <CardContent className="flex flex-wrap items-end gap-3 pt-0">
            <FormField htmlFor="audit-ws-select" label="目标工作区" className="min-w-[260px] flex-1">
              <Select
                value={effectiveWorkspaceId || undefined}
                onValueChange={(next) => {
                  if (next) setFilters({ workspace_id: next, offset: '0' })
                }}
              >
                <SelectTrigger id="audit-ws-select">
                  <SelectValue placeholder="选择工作区…" />
                </SelectTrigger>
                <SelectContent>
                  {workspaces.map((ws) => (
                    <SelectItem key={ws.id} value={ws.id}>
                      {ws.name} ({ws.slug})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </FormField>
            <FormField htmlFor="audit-ws-manual" label="或直接输入 Workspace UUID" className="min-w-[260px] flex-1">
              <Input
                id="audit-ws-manual"
                placeholder="UUID"
                value={effectiveWorkspaceId}
                onChange={(e) => setFilters({ workspace_id: e.target.value, offset: '0' })}
              />
            </FormField>
          </CardContent>
        ) : mode === 'actor' ? (
          <CardContent className="flex flex-wrap items-end gap-3 pt-0">
            <div className="space-y-1.5">
              <div className="text-[13px] font-medium text-foreground">操作者类型 (actor_type)</div>
              <SegmentedControl
                ariaLabel="操作者类型"
                value={actorType}
                onValueChange={(next) =>
                  setFilters({
                    actor_type: next,
                    actor_id: '',
                    offset: '0',
                  })
                }
                options={[
                  { value: 'admin', label: '平台管理员 (admin)' },
                  { value: 'user', label: '控制台用户 (user)' },
                ]}
              />
            </div>

            <FormField
              htmlFor="audit-actor-select"
              label={actorType === 'admin' ? '快捷选择管理员' : '快捷选择用户'}
              className="min-w-[240px] flex-1"
            >
              <Select
                value={values.actor_id || undefined}
                onValueChange={(next) => {
                  if (next) setFilters({ actor_id: next, offset: '0' })
                }}
              >
                <SelectTrigger id="audit-actor-select">
                  <SelectValue placeholder="选择账号或在右侧粘贴 UUID…" />
                </SelectTrigger>
                <SelectContent>
                  {actorType === 'admin'
                    ? (adminsQuery.data?.items ?? []).map((adm) => (
                        <SelectItem key={adm.id} value={adm.id}>
                          {adm.email} ({adm.role})
                        </SelectItem>
                      ))
                    : (usersQuery.data?.items ?? []).map((usr) => (
                        <SelectItem key={usr.id} value={usr.id}>
                          {usr.email}
                        </SelectItem>
                      ))}
                </SelectContent>
              </Select>
            </FormField>

            <FormField htmlFor="audit-actor-id" label="操作者 UUID (actor_id)" className="min-w-[260px] flex-1">
              <Input
                id="audit-actor-id"
                placeholder="输入精确 actor_id UUID…"
                value={values.actor_id}
                onChange={(e) => setFilters({ actor_id: e.target.value, offset: '0' })}
              />
            </FormField>
          </CardContent>
        ) : null}
      </Card>

      {!queryReady ? (
        <Card>
          <CardContent className="p-0">
            <EmptyState
              icon={<FileSearch />}
              title="请完善查询条件"
              description={
                mode === 'workspace'
                  ? '请选择或输入目标工作区 ID 以检索审计事件。'
                  : '请选择操作者账号或输入精确的 actor_id UUID。'
              }
            />
          </CardContent>
        </Card>
      ) : auditQuery.isError ? (
        <QueryErrorCard error={auditQuery.error} onRetry={() => void auditQuery.refetch()} />
      ) : (
        <Card>
          <CardContent className="p-0">
            {auditQuery.isLoading ? (
              <div className="space-y-3 p-6">
                <Skeleton className="h-10 w-full rounded-[10px]" />
                <Skeleton className="h-10 w-full rounded-[10px]" />
                <Skeleton className="h-10 w-full rounded-[10px]" />
              </div>
            ) : items.length === 0 ? (
              <EmptyState
                icon={<FileSearch />}
                title="暂无匹配的安全审计事件"
                description="尝试切换其他工作区、操作者或全部模式。"
              />
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>发生时间</TableHead>
                    <TableHead>动作</TableHead>
                    <TableHead>对象类型与 ID</TableHead>
                    <TableHead>操作者</TableHead>
                    <TableHead>所属工作区</TableHead>
                    <TableHead>来源 IP</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((log) => {
                    const actionMeta = formatAuditAction(log.action)
                    const actorLabel = log.actor_admin_id
                      ? `Admin · ${middleTruncate(log.actor_admin_id, 8, 4)}`
                      : log.actor_user_id
                        ? `User · ${middleTruncate(log.actor_user_id, 8, 4)}`
                        : 'System / Bootstrap'
                    return (
                      <TableRow
                        key={log.id}
                        className="cursor-pointer"
                        onClick={() => setSelectedLog(log)}
                      >
                        <TableCell className="text-xs tabular-nums text-muted-foreground">
                          {formatLocalDateTime(log.created_at)}
                        </TableCell>
                        <TableCell>
                          <StatusBadge label={actionMeta.label} tone={actionMeta.tone} />
                        </TableCell>
                        <TableCell>
                          <div className="text-xs font-medium text-foreground">{log.object_type}</div>
                          <div className="font-mono text-[11px] text-muted-foreground">
                            {middleTruncate(log.object_id, 10, 6)}
                          </div>
                        </TableCell>
                        <TableCell className="font-mono text-xs text-muted-foreground">
                          {actorLabel}
                        </TableCell>
                        <TableCell className="font-mono text-xs text-muted-foreground">
                          {log.workspace_id ? middleTruncate(log.workspace_id, 8, 4) : '平台级'}
                        </TableCell>
                        <TableCell className="font-mono text-xs text-muted-foreground">
                          {log.ip ?? '—'}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      )}

      {queryReady ? (
        <PaginationBar
          offset={offset}
          limit={PAGE_SIZE}
          hasMore={auditQuery.data?.has_more ?? false}
          isFetching={auditQuery.isFetching}
          onOffsetChange={(nextOffset) => setFilters({ offset: String(nextOffset) })}
        />
      ) : null}

      <Sheet
        open={Boolean(selectedLog)}
        onOpenChange={(open) => {
          if (!open) setSelectedLog(null)
        }}
      >
        <SheetContent className="flex flex-col sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle className="flex items-center gap-2">
              <span>审计变更前后快照</span>
              {selectedLog ? (
                <StatusBadge
                  label={formatAuditAction(selectedLog.action).label}
                  tone={formatAuditAction(selectedLog.action).tone}
                />
              ) : null}
            </SheetTitle>
            <SheetDescription className="font-mono text-xs">
              {selectedLog
                ? `${selectedLog.object_type} · ${middleTruncate(selectedLog.object_id, 12, 8)} · ${formatLocalDateTime(selectedLog.created_at)}`
                : ''}
            </SheetDescription>
          </SheetHeader>

          {selectedLog ? (
            <div className="flex-1 space-y-5 overflow-y-auto px-6 py-4">
              <div className="grid gap-4 md:grid-cols-2">
                <div className="space-y-1.5">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-muted-foreground">
                      变更前 (before_json)
                    </span>
                    <Button
                      type="button"
                      variant="ghost"
                      size="xs"
                      onClick={() =>
                        void copy(prettyJson(selectedLog.before_json), { key: 'before' })
                      }
                    >
                      {copiedKey === 'before' ? (
                        <Check className="size-3 text-(--status-success-fg)" />
                      ) : (
                        <Copy className="size-3" />
                      )}
                      复制
                    </Button>
                  </div>
                  <pre className="max-h-72 overflow-auto rounded-[12px] bg-(--bg-grouped) p-3 font-mono text-[11px] leading-relaxed text-foreground">
                    {prettyJson(selectedLog.before_json)}
                  </pre>
                </div>

                <div className="space-y-1.5">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-muted-foreground">
                      变更后 (after_json)
                    </span>
                    <Button
                      type="button"
                      variant="ghost"
                      size="xs"
                      onClick={() =>
                        void copy(prettyJson(selectedLog.after_json), { key: 'after' })
                      }
                    >
                      {copiedKey === 'after' ? (
                        <Check className="size-3 text-(--status-success-fg)" />
                      ) : (
                        <Copy className="size-3" />
                      )}
                      复制
                    </Button>
                  </div>
                  <pre className="max-h-72 overflow-auto rounded-[12px] bg-(--bg-grouped) p-3 font-mono text-[11px] leading-relaxed text-foreground">
                    {prettyJson(selectedLog.after_json)}
                  </pre>
                </div>
              </div>

              <DiagnosticSection
                defaultOpen
                fields={[
                  { label: 'Audit ID', value: selectedLog.id },
                  { label: 'Action', value: selectedLog.action },
                  { label: 'Object Type', value: selectedLog.object_type },
                  { label: 'Object ID', value: selectedLog.object_id },
                  { label: 'Workspace ID', value: selectedLog.workspace_id },
                  { label: 'Actor Admin ID', value: selectedLog.actor_admin_id },
                  { label: 'Actor User ID', value: selectedLog.actor_user_id },
                  { label: 'Source IP', value: selectedLog.ip },
                ]}
                rawJson={selectedLog}
              />
            </div>
          ) : null}
        </SheetContent>
      </Sheet>
    </div>
  )
}
