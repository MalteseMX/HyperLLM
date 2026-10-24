import { notifyError } from '@/lib/notify'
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
import { Link } from 'react-router'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { PageHeader } from '@/components/common/page-header'
import { Pagination } from '@/components/common/pagination'
import { SelectField } from '@/components/common/select-field'
import { StatusBadge } from '@/components/common/status-badge'
import { TableSkeleton } from '@/components/common/table-skeleton'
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
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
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
  listUserWorkspaces,
  updateUser,
} from '@/lib/api/endpoints'
import type { UserAccount } from '@/lib/api/types'
import { loadAllOptions } from '@/lib/api/pagination'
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
  const [search, setSearch] = useState('')
  const [createOpen, setCreateOpen] = useState(false)
  const [editing, setEditing] = useState<UserAccount | null>(null)
  const [workspaceUser, setWorkspaceUser] = useState<UserAccount | null>(null)
  const userWorkspaces = useQuery({
    queryKey: ['user-workspaces', workspaceUser?.id],
    queryFn: () => listUserWorkspaces(workspaceUser!.id),
    enabled: workspaceUser !== null,
  })

  const searchTerm = search.trim().toLowerCase()
  const searchQuery = useQuery({
    queryKey: ['users', 'search-options'],
    queryFn: ({ signal }) => loadAllOptions(listUsers, signal),
    enabled: searchTerm.length > 0,
    staleTime: 60_000,
  })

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
    onError: (error) => {
      applyServerErrors(createForm.setError, error)
      notifyError('创建失败', error)
    },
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
    onError: (error) => {
      applyServerErrors(editForm.setError, error)
      notifyError('保存失败', error)
    },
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

  const matches = searchQuery.data?.filter((item) => `${item.email} ${item.displayName ?? ""} ${item.id}`.toLowerCase().includes(searchTerm)) ?? []
  const items = searchTerm ? matches.slice(offset, offset + PAGE_SIZE) : listQuery.data?.items ?? []
  const activeQuery = searchTerm ? searchQuery : listQuery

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

      <div className="max-w-sm"><label htmlFor="users-search" className="sr-only">搜索邮箱、名称或 ID</label><Input id="users-search" placeholder="搜索邮箱、名称或 ID" value={search} onChange={(event) => { setSearch(event.target.value); setOffset(0) }} /></div>

      {activeQuery.isPending ? (
        <TableSkeleton />
      ) : activeQuery.isError ? (
        <ErrorState error={activeQuery.error} onRetry={() => void activeQuery.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          title={searchTerm ? '没有匹配的用户' : offset > 0 ? '这一页没有记录' : '还没有用户'}
          action={searchTerm ? undefined : <Button onClick={() => setCreateOpen(true)}>新建用户</Button>}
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
                    <Button variant="ghost" size="sm" onClick={() => setWorkspaceUser(user)}>工作区</Button>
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
      {activeQuery.isSuccess && (items.length > 0 || offset > 0) ? (
        <Pagination
          limit={PAGE_SIZE}
          offset={offset}
          itemCount={items.length}
          total={searchTerm ? matches.length : listQuery.data?.total ?? null}
          onOffsetChange={setOffset}
          disabled={activeQuery.isFetching}
        />
      ) : null}

      <Dialog open={workspaceUser !== null} onOpenChange={(open) => { if (!open) setWorkspaceUser(null) }}>
        <DialogContent>
          <DialogHeader><DialogTitle>用户的工作区</DialogTitle><DialogDescription>{workspaceUser?.email}</DialogDescription></DialogHeader>
          {userWorkspaces.isPending ? <TableSkeleton rows={3} /> : userWorkspaces.isError ? <ErrorState error={userWorkspaces.error} onRetry={() => void userWorkspaces.refetch()} /> : userWorkspaces.data.length === 0 ? <EmptyState title="该用户尚未加入工作区" /> : <div className="divide-y rounded-lg border">{userWorkspaces.data.map((workspace) => <Link key={workspace.id} to={`/workspaces/${workspace.id}`} className="block p-3 hover:bg-muted"><div>{workspace.name}</div><div className="text-sm text-muted-foreground">{workspace.slug}</div></Link>)}</div>}
        </DialogContent>
      </Dialog>

      <Dialog open={createOpen} onOpenChange={closeCreate}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>新建用户</DialogTitle>
            <DialogDescription>用户使用邮箱和初始密码登录控制台。</DialogDescription>
          </DialogHeader>
          <form
            className="flex flex-col gap-4"
            onSubmit={createForm.handleSubmit((values) =>
              createMutation.mutate(values),
            )}
            noValidate
          >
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
            <DialogFooter>
              <Button type="submit" disabled={createMutation.isPending}>
                {createMutation.isPending ? '创建中…' : '创建'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog
        open={editing !== null}
        onOpenChange={closeEdit}
      >
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>编辑用户</DialogTitle>
            <DialogDescription>{editing?.email ?? ''}</DialogDescription>
          </DialogHeader>
          <form
            className="flex flex-col gap-4"
            onSubmit={editForm.handleSubmit((values) =>
              updateMutation.mutate(values),
            )}
            noValidate
          >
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
            <DialogFooter>
              <Button type="submit" disabled={updateMutation.isPending}>
                {updateMutation.isPending ? '保存中…' : '保存'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}
