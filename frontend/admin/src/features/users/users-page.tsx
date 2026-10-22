import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { PencilIcon, PlusIcon } from 'lucide-react'
import { Controller, useForm } from 'react-hook-form'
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
  createUser,
  listUsers,
  updateUser,
} from '@/lib/api/endpoints'
import type { UserAccount } from '@/lib/api/types'
import { formatDateTime } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'
import { ACCOUNT_STATUSES } from '@/lib/labels'

const PAGE_SIZE = 25

const createSchema = z.object({
  email: z.email('请输入有效邮箱'),
  displayName: z.string().trim().max(120, '名称最多 120 个字符'),
  password: z.string().min(12, '密码至少 12 个字符').max(512),
})

const editSchema = z.object({
  email: z.email('请输入有效邮箱'),
  displayName: z.string().trim().max(120, '名称最多 120 个字符'),
  status: z.enum(['active', 'suspended', 'closed']),
})

type CreateValues = z.infer<typeof createSchema>
type EditValues = z.infer<typeof editSchema>

export function UsersPage() {
  const queryClient = useQueryClient()
  const [offset, setOffset] = useState(0)
  const [createOpen, setCreateOpen] = useState(false)
  const [editing, setEditing] = useState<UserAccount | null>(null)

  const listQuery = useQuery({
    queryKey: ['users', { limit: PAGE_SIZE, offset }],
    queryFn: () => listUsers({ limit: PAGE_SIZE, offset }),
    placeholderData: keepPreviousData,
  })

  const createForm = useForm<CreateValues>({
    resolver: zodResolver(createSchema),
    defaultValues: { email: '', displayName: '', password: '' },
  })

  const editForm = useForm<EditValues>({
    resolver: zodResolver(editSchema),
    defaultValues: { email: '', displayName: '', status: 'active' },
  })

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['users'] })
  }

  const createMutation = useMutation({
    mutationFn: (values: CreateValues) =>
      createUser({
        email: values.email,
        displayName: values.displayName || undefined,
        password: values.password,
      }),
    onSuccess: () => {
      setCreateOpen(false)
      createForm.reset()
      invalidate()
    },
    onError: (error) => applyServerErrors(createForm.setError, error),
  })

  const updateMutation = useMutation({
    mutationFn: (values: EditValues) => {
      if (!editing) {
        throw new Error('missing user')
      }
      return updateUser(editing.id, {
        email: values.email,
        displayName: values.displayName,
        status: values.status,
      })
    },
    onSuccess: () => {
      setEditing(null)
      editForm.reset()
      invalidate()
    },
    onError: (error) => applyServerErrors(editForm.setError, error),
  })

  function closeCreate(next: boolean) {
    setCreateOpen(next)
    if (!next) {
      createForm.reset()
      createMutation.reset()
    }
  }

  function openEdit(user: UserAccount) {
    setEditing(user)
    editForm.reset({
      email: user.email,
      displayName: user.displayName ?? '',
      status:
        user.status === 'suspended' || user.status === 'closed'
          ? user.status
          : 'active',
    })
  }

  function closeEdit(next: boolean) {
    if (!next) {
      setEditing(null)
      editForm.reset()
      updateMutation.reset()
    }
  }

  const items = listQuery.data?.items ?? []

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="用户"
        actions={
          <Button onClick={() => setCreateOpen(true)}>
            <PlusIcon />
            新建用户
          </Button>
        }
      />

      {listQuery.isPending ? (
        <TableSkeleton />
      ) : listQuery.isError ? (
        <ErrorState error={listQuery.error} onRetry={() => void listQuery.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          title={offset > 0 ? '这一页没有记录' : '还没有用户'}
          description="创建用户后即可加入工作区。"
          action={<Button onClick={() => setCreateOpen(true)}>新建用户</Button>}
        />
      ) : (
        <>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>邮箱</TableHead>
                <TableHead>名称</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>创建时间</TableHead>
                <TableHead>更新时间</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((user) => (
                <TableRow key={user.id}>
                  <TableCell className="font-medium">{user.email}</TableCell>
                  <TableCell>{user.displayName || '—'}</TableCell>
                  <TableCell>
                    <StatusBadge status={user.status} />
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {formatDateTime(user.createdAt)}
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {formatDateTime(user.updatedAt)}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`编辑 ${user.email}`}
                      onClick={() => openEdit(user)}
                    >
                      <PencilIcon />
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

      <Sheet open={createOpen} onOpenChange={closeCreate}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>新建用户</SheetTitle>
            <SheetDescription>用户使用邮箱和初始密码登录控制台。</SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={createForm.handleSubmit((values) =>
              createMutation.mutate(values),
            )}
            noValidate
          >
            {createMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>创建失败</AlertTitle>
                <AlertDescription>{createMutation.error.message}</AlertDescription>
              </Alert>
            ) : null}
            <FieldGroup>
              <Field data-invalid={!!createForm.formState.errors.email}>
                <FieldLabel htmlFor="user-email">邮箱</FieldLabel>
                <Input
                  id="user-email"
                  type="email"
                  autoComplete="off"
                  aria-invalid={!!createForm.formState.errors.email}
                  {...createForm.register('email')}
                />
                <FieldError errors={[createForm.formState.errors.email]} />
              </Field>
              <Field data-invalid={!!createForm.formState.errors.displayName}>
                <FieldLabel htmlFor="user-name">名称</FieldLabel>
                <Input
                  id="user-name"
                  aria-invalid={!!createForm.formState.errors.displayName}
                  {...createForm.register('displayName')}
                />
                <FieldError errors={[createForm.formState.errors.displayName]} />
              </Field>
              <Field data-invalid={!!createForm.formState.errors.password}>
                <FieldLabel htmlFor="user-password">初始密码</FieldLabel>
                <Input
                  id="user-password"
                  type="password"
                  autoComplete="new-password"
                  aria-invalid={!!createForm.formState.errors.password}
                  {...createForm.register('password')}
                />
                <FieldDescription>至少 12 个字符。</FieldDescription>
                <FieldError errors={[createForm.formState.errors.password]} />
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

      <Sheet
        open={editing !== null}
        onOpenChange={closeEdit}
      >
        <SheetContent>
          <SheetHeader>
            <SheetTitle>编辑用户</SheetTitle>
            <SheetDescription>{editing?.email ?? ''}</SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={editForm.handleSubmit((values) =>
              updateMutation.mutate(values),
            )}
            noValidate
          >
            {updateMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>保存失败</AlertTitle>
                <AlertDescription>{updateMutation.error.message}</AlertDescription>
              </Alert>
            ) : null}
            <FieldGroup>
              <Field data-invalid={!!editForm.formState.errors.email}>
                <FieldLabel htmlFor="edit-user-email">邮箱</FieldLabel>
                <Input
                  id="edit-user-email"
                  type="email"
                  aria-invalid={!!editForm.formState.errors.email}
                  {...editForm.register('email')}
                />
                <FieldError errors={[editForm.formState.errors.email]} />
              </Field>
              <Field data-invalid={!!editForm.formState.errors.displayName}>
                <FieldLabel htmlFor="edit-user-name">名称</FieldLabel>
                <Input
                  id="edit-user-name"
                  aria-invalid={!!editForm.formState.errors.displayName}
                  {...editForm.register('displayName')}
                />
                <FieldError errors={[editForm.formState.errors.displayName]} />
              </Field>
              <Field>
                <FieldLabel htmlFor="edit-user-status">状态</FieldLabel>
                <Controller
                  control={editForm.control}
                  name="status"
                  render={({ field }) => (
                    <SelectField
                      id="edit-user-status"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={ACCOUNT_STATUSES}
                    />
                  )}
                />
              </Field>
            </FieldGroup>
            <SheetFooter className="px-0">
              <Button type="submit" disabled={updateMutation.isPending}>
                {updateMutation.isPending ? '保存中…' : '保存'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>
    </div>
  )
}
