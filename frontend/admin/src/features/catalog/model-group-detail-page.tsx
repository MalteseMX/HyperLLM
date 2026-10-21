import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { PencilIcon, PlusIcon } from 'lucide-react'
import { Controller, useForm } from 'react-hook-form'
import { Link, Navigate, useParams } from 'react-router'
import { z } from 'zod'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { PageHeader } from '@/components/common/page-header'
import { SelectField } from '@/components/common/select-field'
import { StatusBadge } from '@/components/common/status-badge'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Separator } from '@/components/ui/separator'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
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
import { Textarea } from '@/components/ui/textarea'
import {
  getModelGroup,
  listDownstreamModels,
  updateModelGroup,
} from '@/lib/api/endpoints'
import { formatDateTime } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'
import {
  CATALOG_STATUSES,
  ROUTING_STRATEGIES,
  routingStrategyLabel,
} from '@/lib/labels'
import { DownstreamModelSheet } from '@/features/catalog/downstream-model-sheet'

const groupSchema = z.object({
  name: z.string().trim().min(1, '请输入名称').max(120, '名称最多 120 个字符'),
  description: z.string().trim().max(500, '描述最多 500 个字符'),
  routingStrategy: z.enum([
    'priority_weighted',
    'least_inflight',
    'least_latency',
    'cost_first',
    'sticky_cache',
  ]),
  status: z.enum(['active', 'disabled']),
})

type GroupValues = z.infer<typeof groupSchema>

export function ModelGroupDetailPage() {
  const params = useParams()
  const groupId = params.groupId ?? ''
  const queryClient = useQueryClient()
  const [editOpen, setEditOpen] = useState(false)
  const [modelOpen, setModelOpen] = useState(false)

  const groupQuery = useQuery({
    queryKey: ['model-group', groupId],
    queryFn: () => getModelGroup(groupId),
    enabled: groupId !== '',
  })

  const modelsQuery = useQuery({
    queryKey: ['model-group', groupId, 'downstream-models'],
    queryFn: () => listDownstreamModels(groupId),
    enabled: groupId !== '',
  })

  const group = groupQuery.data

  const form = useForm<GroupValues>({
    resolver: zodResolver(groupSchema),
    defaultValues: {
      name: '',
      description: '',
      routingStrategy: 'priority_weighted',
      status: 'active',
    },
  })

  const mutation = useMutation({
    mutationFn: (values: GroupValues) => updateModelGroup(groupId, values),
    onSuccess: () => {
      setEditOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['model-group', groupId] })
      void queryClient.invalidateQueries({ queryKey: ['model-groups'] })
    },
    onError: (error) => applyServerErrors(form.setError, error),
  })

  if (!groupId) {
    return <Navigate to="/catalog/model-groups" replace />
  }

  if (groupQuery.isPending) {
    return <TableSkeleton rows={4} />
  }

  if (groupQuery.isError) {
    return (
      <ErrorState
        error={groupQuery.error}
        onRetry={() => void groupQuery.refetch()}
      />
    )
  }

  if (!group) {
    return null
  }

  const current = group

  function openEdit() {
    form.reset({
      name: current.name,
      description: current.description ?? '',
      routingStrategy: current.routingStrategy as GroupValues['routingStrategy'],
      status: current.status === 'disabled' ? 'disabled' : 'active',
    })
    setEditOpen(true)
  }

  function closeEdit(next: boolean) {
    setEditOpen(next)
    if (!next) {
      form.reset()
      mutation.reset()
    }
  }

  const models = modelsQuery.data ?? []

  return (
    <div className="flex min-w-0 flex-col gap-6">
      <PageHeader
        title={current.name}
        description={current.description}
        backTo="/catalog/model-groups"
        actions={
          <>
            <StatusBadge status={current.status} />
            <Button variant="outline" onClick={openEdit}>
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
            <dt className="text-xs text-muted-foreground">路由策略</dt>
            <dd>{routingStrategyLabel(current.routingStrategy)}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">更新时间</dt>
            <dd className="tabular-nums">{formatDateTime(current.updatedAt)}</dd>
          </div>
        </dl>
      </section>

      <Separator />

      <section className="flex flex-col gap-4">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-base font-medium">下游模型</h2>
          <Button size="sm" onClick={() => setModelOpen(true)}>
            <PlusIcon />
            新建下游模型
          </Button>
        </div>

        {modelsQuery.isPending ? (
          <TableSkeleton rows={3} />
        ) : modelsQuery.isError ? (
          <ErrorState
            error={modelsQuery.error}
            onRetry={() => void modelsQuery.refetch()}
          />
        ) : models.length === 0 ? (
          <EmptyState
            title="还没有下游模型"
            description="下游模型是调用方请求的模型名。"
            action={<Button onClick={() => setModelOpen(true)}>新建下游模型</Button>}
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>名称</TableHead>
                <TableHead>展示名</TableHead>
                <TableHead>能力</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>更新时间</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {models.map((model) => {
                const keys = model.capabilities
                  ? Object.keys(model.capabilities)
                  : []
                return (
                  <TableRow key={model.id}>
                    <TableCell className="font-mono text-xs">
                      <Link
                        to={`/catalog/downstream-models/${model.id}`}
                        className="hover:underline"
                      >
                        {model.name}
                      </Link>
                    </TableCell>
                    <TableCell>{model.displayName || '—'}</TableCell>
                    <TableCell className="max-w-48 truncate text-xs text-muted-foreground">
                      {keys.length > 0 ? keys.join(', ') : '—'}
                    </TableCell>
                    <TableCell>
                      <StatusBadge status={model.status} />
                    </TableCell>
                    <TableCell className="tabular-nums">
                      {formatDateTime(model.updatedAt)}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost"
                        size="sm"
                        render={
                          <Link to={`/catalog/downstream-models/${model.id}`} />
                        }
                      >
                        查看
                      </Button>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        )}
      </section>

      <Sheet open={editOpen} onOpenChange={closeEdit}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>编辑模型组</SheetTitle>
            <SheetDescription>{current.name}</SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={form.handleSubmit((values) => mutation.mutate(values))}
            noValidate
          >
            {mutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>保存失败</AlertTitle>
                <AlertDescription>{mutation.error.message}</AlertDescription>
              </Alert>
            ) : null}
            <FieldGroup>
              <Field data-invalid={!!form.formState.errors.name}>
                <FieldLabel htmlFor="edit-group-name">名称</FieldLabel>
                <Input
                  id="edit-group-name"
                  aria-invalid={!!form.formState.errors.name}
                  {...form.register('name')}
                />
                <FieldError errors={[form.formState.errors.name]} />
              </Field>
              <Field data-invalid={!!form.formState.errors.description}>
                <FieldLabel htmlFor="edit-group-description">描述</FieldLabel>
                <Textarea
                  id="edit-group-description"
                  rows={3}
                  aria-invalid={!!form.formState.errors.description}
                  {...form.register('description')}
                />
                <FieldError errors={[form.formState.errors.description]} />
              </Field>
              <Field>
                <FieldLabel htmlFor="edit-group-strategy">路由策略</FieldLabel>
                <Controller
                  control={form.control}
                  name="routingStrategy"
                  render={({ field }) => (
                    <SelectField
                      id="edit-group-strategy"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={ROUTING_STRATEGIES}
                    />
                  )}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="edit-group-status">状态</FieldLabel>
                <Controller
                  control={form.control}
                  name="status"
                  render={({ field }) => (
                    <SelectField
                      id="edit-group-status"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={CATALOG_STATUSES}
                    />
                  )}
                />
              </Field>
            </FieldGroup>
            <SheetFooter className="px-0">
              <Button type="submit" disabled={mutation.isPending}>
                {mutation.isPending ? '保存中…' : '保存'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      <DownstreamModelSheet
        open={modelOpen}
        onOpenChange={setModelOpen}
        groupId={groupId}
        model={null}
      />
    </div>
  )
}
