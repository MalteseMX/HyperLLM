import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { Controller, useForm } from 'react-hook-form'
import { Link } from 'react-router'
import { z } from 'zod'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { PageHeader } from '@/components/common/page-header'
import { Pagination } from '@/components/common/pagination'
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
  createModelGroup,
  listModelGroups,
} from '@/lib/api/endpoints'
import { formatDateTime } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'
import { ROUTING_STRATEGIES, routingStrategyLabel } from '@/lib/labels'

const PAGE_SIZE = 25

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
})

type GroupValues = z.infer<typeof groupSchema>

export function ModelGroupsPage() {
  const queryClient = useQueryClient()
  const [offset, setOffset] = useState(0)
  const [open, setOpen] = useState(false)

  const listQuery = useQuery({
    queryKey: ['model-groups', { limit: PAGE_SIZE, offset }],
    queryFn: () => listModelGroups({ limit: PAGE_SIZE, offset }),
    placeholderData: keepPreviousData,
  })

  const form = useForm<GroupValues>({
    resolver: zodResolver(groupSchema),
    defaultValues: {
      name: '',
      description: '',
      routingStrategy: 'priority_weighted',
    },
  })

  const createMutation = useMutation({
    mutationFn: (values: GroupValues) =>
      createModelGroup({
        name: values.name,
        description: values.description || undefined,
        routingStrategy: values.routingStrategy,
      }),
    onSuccess: () => {
      setOpen(false)
      form.reset()
      void queryClient.invalidateQueries({ queryKey: ['model-groups'] })
    },
    onError: (error) => applyServerErrors(form.setError, error),
  })

  function close(next: boolean) {
    setOpen(next)
    if (!next) {
      form.reset()
      createMutation.reset()
    }
  }

  const items = listQuery.data?.items ?? []

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="模型组"
        actions={
          <Button onClick={() => setOpen(true)}>
            <PlusIcon />
            新建模型组
          </Button>
        }
      />

      {listQuery.isPending ? (
        <TableSkeleton />
      ) : listQuery.isError ? (
        <ErrorState error={listQuery.error} onRetry={() => void listQuery.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          title={offset > 0 ? '这一页没有记录' : '还没有模型组'}
          description="模型组承载对外暴露的模型。"
          action={<Button onClick={() => setOpen(true)}>新建模型组</Button>}
        />
      ) : (
        <>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>名称</TableHead>
                <TableHead>描述</TableHead>
                <TableHead>路由策略</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>更新时间</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((group) => (
                <TableRow key={group.id}>
                  <TableCell className="font-medium">
                    <Link
                      to={`/catalog/model-groups/${group.id}`}
                      className="hover:underline"
                    >
                      {group.name}
                    </Link>
                  </TableCell>
                  <TableCell className="max-w-72 truncate text-muted-foreground">
                    {group.description || '—'}
                  </TableCell>
                  <TableCell>{routingStrategyLabel(group.routingStrategy)}</TableCell>
                  <TableCell>
                    <StatusBadge status={group.status} />
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {formatDateTime(group.updatedAt)}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      variant="ghost"
                      size="sm"
                      render={<Link to={`/catalog/model-groups/${group.id}`} />}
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
      {listQuery.isSuccess && (items.length > 0 || offset > 0) ? (
        <Pagination
          limit={PAGE_SIZE}
          offset={offset}
          itemCount={items.length}
          total={listQuery.data?.total ?? null}
          onOffsetChange={setOffset}
          disabled={listQuery.isFetching}
        />
      ) : null}

      <Sheet open={open} onOpenChange={close}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>新建模型组</SheetTitle>
            <SheetDescription>路由策略决定请求如何选择下游模型。</SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={form.handleSubmit((values) => createMutation.mutate(values))}
            noValidate
          >
            {createMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>创建失败</AlertTitle>
                <AlertDescription>{createMutation.error.message}</AlertDescription>
              </Alert>
            ) : null}
            <FieldGroup>
              <Field data-invalid={!!form.formState.errors.name}>
                <FieldLabel htmlFor="group-name">名称</FieldLabel>
                <Input
                  id="group-name"
                  aria-invalid={!!form.formState.errors.name}
                  {...form.register('name')}
                />
                <FieldError errors={[form.formState.errors.name]} />
              </Field>
              <Field data-invalid={!!form.formState.errors.description}>
                <FieldLabel htmlFor="group-description">描述</FieldLabel>
                <Textarea
                  id="group-description"
                  rows={3}
                  aria-invalid={!!form.formState.errors.description}
                  {...form.register('description')}
                />
                <FieldError errors={[form.formState.errors.description]} />
              </Field>
              <Field>
                <FieldLabel htmlFor="group-strategy">路由策略</FieldLabel>
                <Controller
                  control={form.control}
                  name="routingStrategy"
                  render={({ field }) => (
                    <SelectField
                      id="group-strategy"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={ROUTING_STRATEGIES}
                    />
                  )}
                />
              </Field>
            </FieldGroup>
            <SheetFooter className="px-0">
              <Button type="submit" disabled={createMutation.isPending}>
                {createMutation.isPending ? '创建中…' : '创建'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>
    </div>
  )
}
