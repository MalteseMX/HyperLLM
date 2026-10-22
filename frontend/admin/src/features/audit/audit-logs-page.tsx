import { useState } from 'react'
import {
  keepPreviousData,
  useQuery,
} from '@tanstack/react-query'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { JsonBlock } from '@/components/common/json-block'
import { PageHeader } from '@/components/common/page-header'
import { Pagination } from '@/components/common/pagination'
import { ResourceSelectField } from '@/components/common/resource-select-field'
import { SelectField } from '@/components/common/select-field'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Button } from '@/components/ui/button'
import { Field, FieldLabel } from '@/components/ui/field'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  listAdmins,
  listAuditLogs,
  listUsers,
  listWorkspaces,
} from '@/lib/api/endpoints'
import { loadAllOptions } from '@/lib/api/pagination'
import type { AuditLog } from '@/lib/api/types'
import { formatDateTime, shortId } from '@/lib/format'
import { actionLabel, actorTypeLabel } from '@/lib/labels'

const PAGE_SIZE = 25

const ACTOR_TYPE_OPTIONS = [
  { value: 'all', label: '全部操作者' },
  { value: 'admin', label: '管理员' },
  { value: 'user', label: '用户' },
]

export function AuditLogsPage() {
  const [workspaceValue, setWorkspaceValue] = useState('all')
  const [actorTypeValue, setActorTypeValue] = useState('all')
  const [actorId, setActorId] = useState('')
  const [offset, setOffset] = useState(0)
  const [selected, setSelected] = useState<AuditLog | null>(null)

  const workspacesQuery = useQuery({
    queryKey: ['workspaces', 'options'],
    queryFn: ({ signal }) => loadAllOptions(listWorkspaces, signal),
    staleTime: 60_000,
  })

  const adminsQuery = useQuery({
    queryKey: ['admins', 'options'],
    queryFn: ({ signal }) => loadAllOptions(listAdmins, signal),
    staleTime: 60_000,
  })

  const usersQuery = useQuery({
    queryKey: ['users', 'options'],
    queryFn: ({ signal }) => loadAllOptions(listUsers, signal),
    staleTime: 60_000,
  })

  const workspaceId = workspaceValue === 'all' ? '' : workspaceValue
  const actorType = actorTypeValue === 'all' ? '' : actorTypeValue
  const actorOptionsQuery = actorTypeValue === 'admin' ? adminsQuery : usersQuery
  const actorFilterIncomplete = actorType !== '' && actorId === ''

  const logsQuery = useQuery({
    queryKey: [
      'audit-logs',
      { workspaceId, actorType, actorId, limit: PAGE_SIZE, offset },
    ],
    queryFn: () =>
      listAuditLogs({
        workspaceId: workspaceId || undefined,
        actorType: actorType || undefined,
        actorId: actorId || undefined,
        limit: PAGE_SIZE,
        offset,
      }),
    placeholderData: keepPreviousData,
    enabled: !actorFilterIncomplete,
  })

  const workspaceNames = new Map(
    (workspacesQuery.data ?? []).map((workspace) => [
      workspace.id,
      workspace.name,
    ]),
  )
  const adminNames = new Map(
    (adminsQuery.data ?? []).map((admin) => [admin.id, admin.email]),
  )
  const userNames = new Map(
    (usersQuery.data ?? []).map((user) => [user.id, user.email]),
  )

  function actorName(log: AuditLog): string {
    if (!log.actorId) {
      return actorTypeLabel(log.actorType)
    }
    const name =
      log.actorType === 'admin'
        ? adminNames.get(log.actorId)
        : userNames.get(log.actorId)
    return name ?? `${actorTypeLabel(log.actorType)} ${shortId(log.actorId)}`
  }

  const workspaceOptions = [
    { value: 'all', label: '全部工作区' },
    ...(workspacesQuery.data?.map((workspace) => ({
      value: workspace.id,
      label: workspace.name,
    })) ?? []),
  ]

  const actorOptions =
    actorType === 'admin'
      ? (adminsQuery.data ?? []).map((admin) => ({
          value: admin.id,
          label: admin.email,
        }))
      : actorType === 'user'
        ? (usersQuery.data ?? []).map((user) => ({
            value: user.id,
            label: user.email,
          }))
        : []

  function changeWorkspace(value: string) {
    setWorkspaceValue(value)
    setOffset(0)
    if (value !== 'all') {
      setActorTypeValue('all')
      setActorId('')
    }
  }

  function changeActorType(value: string) {
    setActorTypeValue(value)
    setActorId('')
    setOffset(0)
    if (value !== 'all') {
      setWorkspaceValue('all')
    }
  }

  function resetFilters() {
    setWorkspaceValue('all')
    setActorTypeValue('all')
    setActorId('')
    setOffset(0)
  }

  const items = logsQuery.data?.items ?? []
  const hasFilters = workspaceId !== '' || actorType !== '' || actorId !== ''

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title="审计日志" />

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Field>
          <FieldLabel htmlFor="audit-workspace">工作区</FieldLabel>
          <ResourceSelectField
            id="audit-workspace"
            loading={workspacesQuery.isPending}
            error={workspacesQuery.error}
            onRetry={() => void workspacesQuery.refetch()}
            value={workspaceValue}
            onValueChange={changeWorkspace}
            options={workspaceOptions}
            disabled={actorType !== ''}
            className="w-full"
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="audit-actor-type">操作者类型</FieldLabel>
          <SelectField
            id="audit-actor-type"
            value={actorTypeValue}
            onValueChange={changeActorType}
            options={ACTOR_TYPE_OPTIONS}
            disabled={workspaceId !== ''}
            className="w-full"
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="audit-actor">操作者</FieldLabel>
          <ResourceSelectField
            id="audit-actor"
            loading={actorOptionsQuery.isPending}
            error={actorOptionsQuery.error}
            onRetry={() => void actorOptionsQuery.refetch()}
            value={actorId}
            onValueChange={(value) => {
              setActorId(value)
              setOffset(0)
            }}
            options={actorOptions}
            placeholder={
              actorType === '' ? '先选择操作者类型' : '选择操作者'
            }
            disabled={actorType === '' || actorOptions.length === 0}
            className="w-full"
          />
        </Field>
        <div className="flex items-end">
          <Button
            variant="outline"
            disabled={!hasFilters && actorTypeValue === 'all'}
            onClick={resetFilters}
          >
            重置筛选
          </Button>
        </div>
      </div>

      {actorFilterIncomplete ? (
        <EmptyState
          title={offset > 0 ? '这一页没有记录' : '请选择操作者'}
          description="按操作者筛选时需要指定具体账号。"
          action={<Button onClick={resetFilters}>重置筛选</Button>}
        />
      ) : logsQuery.isPending ? (
        <TableSkeleton />
      ) : logsQuery.isError ? (
        <ErrorState
          error={logsQuery.error}
          onRetry={() => void logsQuery.refetch()}
        />
      ) : items.length === 0 ? (
        <EmptyState
          title={offset > 0 ? '这一页没有记录' : '没有审计记录'}
          description={hasFilters ? '当前筛选条件下没有记录。' : '操作发生后会记录在这里。'}
          action={
            hasFilters ? <Button onClick={resetFilters}>重置筛选</Button> : undefined
          }
        />
      ) : (
        <>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>时间</TableHead>
                <TableHead>操作者</TableHead>
                <TableHead>动作</TableHead>
                <TableHead>对象</TableHead>
                <TableHead>工作区</TableHead>
                <TableHead>IP</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((log) => (
                <TableRow key={log.id}>
                  <TableCell className="tabular-nums">
                    {formatDateTime(log.createdAt)}
                  </TableCell>
                  <TableCell>{actorName(log)}</TableCell>
                  <TableCell>{actionLabel(log.action)}</TableCell>
                  <TableCell className="font-mono text-xs">
                    {log.objectType}
                    {log.objectId ? ` · ${shortId(log.objectId)}` : ''}
                  </TableCell>
                  <TableCell>
                    {log.workspaceId
                      ? (workspaceNames.get(log.workspaceId) ??
                        shortId(log.workspaceId))
                      : '—'}
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {log.ip ?? '—'}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setSelected(log)}
                    >
                      查看
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>

        </>
      )}
      {!actorFilterIncomplete && logsQuery.isSuccess && (items.length > 0 || offset > 0) ? (
        <Pagination
          limit={PAGE_SIZE}
          offset={offset}
          itemCount={items.length}
          total={logsQuery.data?.total ?? null}
          onOffsetChange={setOffset}
          disabled={logsQuery.isFetching}
        />
      ) : null}

      <Sheet
        open={selected !== null}
        onOpenChange={(next) => {
          if (!next) {
            setSelected(null)
          }
        }}
      >
        <SheetContent className="data-[side=right]:sm:max-w-2xl">
          {selected ? (
            <>
              <SheetHeader>
                <SheetTitle>
                  {actionLabel(selected.action)} · {selected.objectType}
                </SheetTitle>
                <SheetDescription>
                  {formatDateTime(selected.createdAt)}
                </SheetDescription>
              </SheetHeader>
              <div className="flex flex-1 flex-col gap-6 overflow-y-auto px-6 pb-6">
                <dl className="grid gap-4 text-sm sm:grid-cols-2">
                  <div className="flex flex-col gap-1">
                    <dt className="text-xs text-muted-foreground">操作者</dt>
                    <dd>{actorName(selected)}</dd>
                  </div>
                  <div className="flex flex-col gap-1">
                    <dt className="text-xs text-muted-foreground">工作区</dt>
                    <dd>
                      {selected.workspaceId
                        ? (workspaceNames.get(selected.workspaceId) ??
                          selected.workspaceId)
                        : '—'}
                    </dd>
                  </div>
                  <div className="flex flex-col gap-1">
                    <dt className="text-xs text-muted-foreground">对象</dt>
                    <dd className="font-mono text-xs">
                      {selected.objectType}
                      {selected.objectId ? ` · ${selected.objectId}` : ''}
                    </dd>
                  </div>
                  <div className="flex flex-col gap-1">
                    <dt className="text-xs text-muted-foreground">IP</dt>
                    <dd className="font-mono text-xs">{selected.ip ?? '—'}</dd>
                  </div>
                  <div className="flex flex-col gap-1 sm:col-span-2">
                    <dt className="text-xs text-muted-foreground">记录 ID</dt>
                    <dd className="break-all font-mono text-xs">{selected.id}</dd>
                  </div>
                </dl>

                <div className="grid gap-4 md:grid-cols-2">
                  <section className="flex flex-col gap-2">
                    <h3 className="text-sm font-medium">变更前</h3>
                    <JsonBlock value={selected.before} empty="无变更前数据。" />
                  </section>
                  <section className="flex flex-col gap-2">
                    <h3 className="text-sm font-medium">变更后</h3>
                    <JsonBlock value={selected.after} empty="无变更后数据。" />
                  </section>
                </div>
              </div>
            </>
          ) : null}
        </SheetContent>
      </Sheet>
    </div>
  )
}
