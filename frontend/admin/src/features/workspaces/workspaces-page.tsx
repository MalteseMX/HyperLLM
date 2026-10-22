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
import { ResourceSelectField } from '@/components/common/resource-select-field'
import { StatusBadge } from '@/components/common/status-badge'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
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
import {
  createWorkspace,
  listUsers,
  listWorkspaces,
} from '@/lib/api/endpoints'
import { loadAllOptions } from '@/lib/api/pagination'
import { formatDateTime } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'

const PAGE_SIZE = 25

const workspaceSchema = z.object({
  name: z.string().trim().min(1, '请输入名称').max(120, '名称最多 120 个字符'),
  slug: z
    .string()
    .trim()
    .regex(/^[a-z0-9-]{1,64}$/, '仅允许小写字母、数字和连字符'),
  owner: z.string(),
})

type WorkspaceValues = z.infer<typeof workspaceSchema>

export function WorkspacesPage() {
  const queryClient = useQueryClient()
  const [offset, setOffset] = useState(0)
  const [open, setOpen] = useState(false)

  const listQuery = useQuery({
    queryKey: ['workspaces', { limit: PAGE_SIZE, offset }],
    queryFn: () => listWorkspaces({ limit: PAGE_SIZE, offset }),
    placeholderData: keepPreviousData,
  })

  const usersQuery = useQuery({
    queryKey: ['users', 'options'],
    queryFn: ({ signal }) => loadAllOptions(listUsers, signal),
    enabled: open,
    staleTime: 60_000,
  })

  const form = useForm<WorkspaceValues>({
    resolver: zodResolver(workspaceSchema),
    defaultValues: { name: '', slug: '', owner: 'none' },
  })

  const createMutation = useMutation({
    mutationFn: (values: WorkspaceValues) =>
      createWorkspace({
        name: values.name,
        slug: values.slug,
        ownerUserId: values.owner === 'none' ? undefined : values.owner,
      }),
    onSuccess: () => {
      setOpen(false)
      form.reset()
      void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
    },
    onError: (error) => applyServerErrors(form.setError, error),
  })

  function closeSheet(next: boolean) {
    setOpen(next)
    if (!next) {
      form.reset()
      createMutation.reset()
    }
  }

  const ownerOptions = [
    { value: 'none', label: '不指定' },
    ...(usersQuery.data?.map((user) => ({
      value: user.id,
      label: user.email,
    })) ?? []),
  ]

  const items = listQuery.data?.items ?? []

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="工作区"
        actions={
          <Button onClick={() => setOpen(true)}>
            <PlusIcon />
            新建工作区
          </Button>
        }
      />

      {listQuery.isPending ? (
        <TableSkeleton />
      ) : listQuery.isError ? (
        <ErrorState error={listQuery.error} onRetry={() => void listQuery.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          title={offset > 0 ? '这一页没有记录' : '还没有工作区'}
          description="创建工作区后即可添加成员、项目和钱包。"
          action={<Button onClick={() => setOpen(true)}>新建工作区</Button>}
        />
      ) : (
        <>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>名称</TableHead>
                <TableHead>slug</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>创建时间</TableHead>
                <TableHead>更新时间</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((workspace) => (
                <TableRow key={workspace.id}>
                  <TableCell className="font-medium">
                    <Link
                      to={`/workspaces/${workspace.id}`}
                      className="hover:underline"
                    >
                      {workspace.name}
                    </Link>
                  </TableCell>
                  <TableCell className="font-mono text-xs">{workspace.slug}</TableCell>
                  <TableCell>
                    <StatusBadge status={workspace.status} />
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {formatDateTime(workspace.createdAt)}
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {formatDateTime(workspace.updatedAt)}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      variant="ghost"
                      size="sm"
                      render={<Link to={`/workspaces/${workspace.id}`} />}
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

      <Sheet open={open} onOpenChange={closeSheet}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>新建工作区</SheetTitle>
            <SheetDescription>名称和 slug 创建后可修改。</SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={form.handleSubmit((values) => createMutation.mutate(values))}
            noValidate
          >
            {createMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>创建失败</AlertTitle>
                <AlertDescription>
                  {createMutation.error.message}
                </AlertDescription>
              </Alert>
            ) : null}

            <FieldGroup>
              <Field data-invalid={!!form.formState.errors.name}>
                <FieldLabel htmlFor="workspace-name">名称</FieldLabel>
                <Input
                  id="workspace-name"
                  aria-invalid={!!form.formState.errors.name}
                  {...form.register('name')}
                />
                <FieldError errors={[form.formState.errors.name]} />
              </Field>

              <Field data-invalid={!!form.formState.errors.slug}>
                <FieldLabel htmlFor="workspace-slug">slug</FieldLabel>
                <Input
                  id="workspace-slug"
                  className="font-mono"
                  aria-invalid={!!form.formState.errors.slug}
                  {...form.register('slug')}
                />
                <FieldDescription>小写字母、数字和连字符。</FieldDescription>
                <FieldError errors={[form.formState.errors.slug]} />
              </Field>

              <Field>
                <FieldLabel htmlFor="workspace-owner">所有者</FieldLabel>
                <Controller
                  control={form.control}
                  name="owner"
                  render={({ field }) => (
                    <ResourceSelectField
                      id="workspace-owner"
                      loading={usersQuery.isPending}
                      error={usersQuery.error}
                      onRetry={() => void usersQuery.refetch()}
                      value={field.value}
                      onValueChange={field.onChange}
                      options={ownerOptions}
                      placeholder="不指定"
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
