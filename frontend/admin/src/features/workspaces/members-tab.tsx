import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { PlusIcon, Trash2Icon } from 'lucide-react'
import { Controller, useForm } from 'react-hook-form'
import { z } from 'zod'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { CopyButton } from '@/components/common/copy-button'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { ResourceSelectField } from '@/components/common/resource-select-field'
import { SelectField } from '@/components/common/select-field'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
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
  addWorkspaceMember,
  listUsers,
  listWorkspaceMembers,
  removeWorkspaceMember,
  updateWorkspaceMember,
} from '@/lib/api/endpoints'
import { loadAllOptions } from '@/lib/api/pagination'
import type { UserAccount, WorkspaceMember } from '@/lib/api/types'
import { formatDateTime, shortId } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'
import { MEMBER_ROLES } from '@/lib/labels'

const memberSchema = z.object({
  userId: z.string().min(1, '请选择用户'),
  role: z.enum(['owner', 'admin', 'member']),
})

type MemberValues = z.infer<typeof memberSchema>

function memberLabel(member: WorkspaceMember, users: Map<string, UserAccount>): string {
  const user = users.get(member.userId)
  return user ? user.email : shortId(member.userId)
}

export function MembersTab({ workspaceId }: { workspaceId: string }) {
  const queryClient = useQueryClient()
  const [addOpen, setAddOpen] = useState(false)
  const [removeTarget, setRemoveTarget] = useState<WorkspaceMember | null>(null)
  const [actionError, setActionError] = useState<unknown>(null)

  const membersQuery = useQuery({
    queryKey: ['workspace', workspaceId, 'members'],
    queryFn: () => listWorkspaceMembers(workspaceId),
  })

  const usersQuery = useQuery({
    queryKey: ['users', 'options'],
    queryFn: ({ signal }) => loadAllOptions(listUsers, signal),
    staleTime: 60_000,
  })

  const users = new Map(
    (usersQuery.data ?? []).map((user) => [user.id, user]),
  )

  const form = useForm<MemberValues>({
    resolver: zodResolver(memberSchema),
    defaultValues: { userId: '', role: 'member' },
  })

  const invalidate = () => {
    void queryClient.invalidateQueries({
      queryKey: ['workspace', workspaceId, 'members'],
    })
  }

  const addMutation = useMutation({
    mutationFn: (values: MemberValues) =>
      addWorkspaceMember(workspaceId, values),
    onSuccess: () => {
      setAddOpen(false)
      form.reset()
      setActionError(null)
      invalidate()
    },
    onError: (error) => {
      applyServerErrors(form.setError, error)
      setActionError(error)
    },
  })

  const roleMutation = useMutation({
    mutationFn: ({
      userId,
      role,
    }: {
      userId: string
      role: string
    }) => updateWorkspaceMember(workspaceId, userId, role),
    onSuccess: () => {
      setActionError(null)
      invalidate()
    },
    onError: (error) => {
      setActionError(error)
      invalidate()
    },
  })

  const removeMutation = useMutation({
    mutationFn: (userId: string) => removeWorkspaceMember(workspaceId, userId),
    onSuccess: () => {
      setRemoveTarget(null)
      setActionError(null)
      invalidate()
    },
    onError: (error) => setActionError(error),
  })

  const members = membersQuery.data ?? []
  const existingIds = new Set(members.map((member) => member.userId))
  const userOptions = (usersQuery.data ?? [])
    .filter((user) => !existingIds.has(user.id))
    .map((user) => ({ value: user.id, label: user.email }))

  function closeAdd(next: boolean) {
    setAddOpen(next)
    if (!next) {
      form.reset()
      addMutation.reset()
      setActionError(null)
    }
  }

  return (
    <section className="flex flex-col gap-4">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-base font-medium">成员</h2>
        <Button size="sm" onClick={() => setAddOpen(true)}>
          <PlusIcon />
          添加成员
        </Button>
      </div>

      {actionError ? <ErrorState error={actionError} title="操作失败" /> : null}

      {membersQuery.isPending ? (
        <TableSkeleton rows={3} />
      ) : membersQuery.isError ? (
        <ErrorState
          error={membersQuery.error}
          onRetry={() => void membersQuery.refetch()}
        />
      ) : members.length === 0 ? (
        <EmptyState
          title="还没有成员"
          description="添加成员后，该用户才能访问工作区。"
          action={<Button onClick={() => setAddOpen(true)}>添加成员</Button>}
        />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>用户</TableHead>
              <TableHead>角色</TableHead>
              <TableHead>加入时间</TableHead>
              <TableHead className="text-right">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {members.map((member) => (
              <TableRow key={member.userId}>
                <TableCell>
                  <div className="flex items-center gap-1">
                    <span className="truncate">{memberLabel(member, users)}</span>
                    {!users.has(member.userId) ? (
                      <CopyButton value={member.userId} />
                    ) : null}
                  </div>
                </TableCell>
                <TableCell>
                  <SelectField
                    value={member.role}
                    onValueChange={(role) =>
                      roleMutation.mutate({ userId: member.userId, role })
                    }
                    options={MEMBER_ROLES}
                    disabled={roleMutation.isPending}
                    className="w-28"
                  />
                </TableCell>
                <TableCell className="tabular-nums">
                  {formatDateTime(member.createdAt)}
                </TableCell>
                <TableCell className="text-right">
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`移除 ${memberLabel(member, users)}`}
                    disabled={removeMutation.isPending}
                    onClick={() => setRemoveTarget(member)}
                  >
                    <Trash2Icon />
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <Sheet open={addOpen} onOpenChange={closeAdd}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>添加成员</SheetTitle>
            <SheetDescription>选择已存在的终端用户。</SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={form.handleSubmit((values) => addMutation.mutate(values))}
            noValidate
          >
            {addMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>添加失败</AlertTitle>
                <AlertDescription>{addMutation.error.message}</AlertDescription>
              </Alert>
            ) : null}

            <FieldGroup>
              <Field data-invalid={!!form.formState.errors.userId}>
                <FieldLabel htmlFor="member-user">用户</FieldLabel>
                <Controller
                  control={form.control}
                  name="userId"
                  render={({ field }) => (
                    <ResourceSelectField
                      id="member-user"
                      loading={usersQuery.isPending}
                      error={usersQuery.error}
                      onRetry={() => void usersQuery.refetch()}
                      value={field.value}
                      onValueChange={field.onChange}
                      options={userOptions}
                      placeholder={
                        userOptions.length === 0 ? '没有可添加的用户' : '选择用户'
                      }
                      ariaInvalid={!!form.formState.errors.userId}
                      disabled={userOptions.length === 0}
                    />
                  )}
                />
                <FieldError errors={[form.formState.errors.userId]} />
              </Field>

              <Field>
                <FieldLabel htmlFor="member-role">角色</FieldLabel>
                <Controller
                  control={form.control}
                  name="role"
                  render={({ field }) => (
                    <SelectField
                      id="member-role"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={MEMBER_ROLES}
                    />
                  )}
                />
              </Field>
            </FieldGroup>

            <SheetFooter className="px-0">
              <Button type="submit" disabled={addMutation.isPending}>
                {addMutation.isPending ? '添加中…' : '添加'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      <ConfirmDialog
        open={removeTarget !== null}
        onOpenChange={(next) => {
          if (!next) {
            setRemoveTarget(null)
          }
        }}
        title="移除成员"
        description={
          removeTarget
            ? `将 ${memberLabel(removeTarget, users)} 从工作区移除。`
            : ''
        }
        confirmLabel="移除"
        destructive
        pending={removeMutation.isPending}
        onConfirm={() => {
          if (removeTarget) {
            removeMutation.mutate(removeTarget.userId)
          }
        }}
      />
    </section>
  )
}
