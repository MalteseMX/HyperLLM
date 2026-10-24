import { notifyError } from '@/lib/notify'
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
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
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
  const [roleTarget, setRoleTarget] = useState<WorkspaceMember | null>(null)
  const [selectedRole, setSelectedRole] = useState('member')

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
      invalidate()
    },
    onError: (error) => {
      applyServerErrors(form.setError, error)
      notifyError('操作失败', error)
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
      setRoleTarget(null)
      invalidate()
    },
    onError: (error) => {
      notifyError('操作失败', error)
      invalidate()
    },
  })

  const removeMutation = useMutation({
    mutationFn: (userId: string) => removeWorkspaceMember(workspaceId, userId),
    onSuccess: () => {
      setRemoveTarget(null)
      invalidate()
    },
    onError: (error) => notifyError('操作失败', error),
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
    }
  }

  return (
    <section className="flex flex-col gap-4">
      <h2 className="sr-only">成员</h2>
      {members.length > 0 && (
        <div className="flex justify-end">
          <Button size="sm" onClick={() => setAddOpen(true)}>
            <PlusIcon />
            添加成员
          </Button>
        </div>
      )}

      {usersQuery.isError && <ErrorState error={usersQuery.error} onRetry={() => void usersQuery.refetch()} />}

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
                  <Button variant="ghost" size="sm" disabled={usersQuery.isPending || usersQuery.isError || !users.has(member.userId)} onClick={() => { setRoleTarget(member); setSelectedRole(member.role) }}>
                    {MEMBER_ROLES.find((option) => option.value === member.role)?.label ?? member.role}
                  </Button>
                </TableCell>
                <TableCell className="tabular-nums">
                  {formatDateTime(member.createdAt)}
                </TableCell>
                <TableCell className="text-right">
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`移除 ${memberLabel(member, users)}`}
                    disabled={removeMutation.isPending || usersQuery.isPending || usersQuery.isError || !users.has(member.userId)}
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

      <Dialog open={addOpen} onOpenChange={closeAdd}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>添加成员</DialogTitle>
            <DialogDescription>选择已存在的终端用户。</DialogDescription>
          </DialogHeader>
          <form
            className="flex flex-col gap-4"
            onSubmit={form.handleSubmit((values) => addMutation.mutate(values))}
            noValidate
          >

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

            <DialogFooter>
              <Button type="submit" disabled={addMutation.isPending}>
                {addMutation.isPending ? '添加中…' : '添加'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={roleTarget !== null} onOpenChange={(open) => { if (!open && !roleMutation.isPending) setRoleTarget(null) }}>
        <DialogContent>
          <DialogHeader><DialogTitle>修改成员角色</DialogTitle><DialogDescription>{roleTarget ? memberLabel(roleTarget, users) : ''}</DialogDescription></DialogHeader>
          <Field><FieldLabel htmlFor="edit-member-role">角色</FieldLabel><SelectField id="edit-member-role" value={selectedRole} onValueChange={setSelectedRole} options={MEMBER_ROLES} /></Field>
          <DialogFooter><Button disabled={roleMutation.isPending || selectedRole === roleTarget?.role} onClick={() => roleTarget && roleMutation.mutate({ userId: roleTarget.userId, role: selectedRole })}>保存</Button></DialogFooter>
        </DialogContent>
      </Dialog>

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
