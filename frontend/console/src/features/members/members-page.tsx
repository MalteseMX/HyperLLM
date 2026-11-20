import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2, Trash2, UserPlus, Users } from 'lucide-react'
import { toast } from 'sonner'
import {
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  EmptyState,
  FormField,
  Input,
  PageHeader,
  QueryErrorCard,
  ReadonlyNotice,
  SegmentedControl,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Skeleton,
  StatusBadge,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  formatLocalDateTime,
  formatMemberRole,
  getErrorMessage,
  useAuth,
} from '@hyperllm/shared'
import { consoleApi } from '@/lib/api/console'
import { consoleQueryKeys } from '@/lib/api/query-keys'
import type { MemberRole, UserAccountDTO, WorkspaceMemberDTO } from '@/lib/types/console'
import { useWorkspace } from '@/stores/workspace-store'

export function MembersPage() {
  const queryClient = useQueryClient()
  const { principal } = useAuth<UserAccountDTO>()
  const { activeWorkspace, activeWorkspaceId, isOwner, canManage } = useWorkspace()

  const [inviteOpen, setInviteOpen] = useState(false)
  const [removeTarget, setRemoveTarget] = useState<WorkspaceMemberDTO | null>(null)

  const membersQuery = useQuery({
    queryKey: consoleQueryKeys.workspaces.members(activeWorkspaceId),
    queryFn: () => consoleApi.listMembers(activeWorkspaceId),
    enabled: Boolean(activeWorkspaceId),
  })

  const refreshMembers = () => {
    void queryClient.invalidateQueries({
      queryKey: consoleQueryKeys.workspaces.members(activeWorkspaceId),
    })
  }

  const updateRoleMutation = useMutation({
    mutationFn: ({ userId, role }: { userId: string; role: MemberRole }) =>
      consoleApi.updateMemberRole(activeWorkspaceId, userId, role),
    onSuccess: (updated) => {
      refreshMembers()
      toast.success(`已调整 ${updated.email} 的角色为 ${formatMemberRole(updated.role).label}`)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const removeMutation = useMutation({
    mutationFn: (userId: string) => consoleApi.deleteMember(activeWorkspaceId, userId),
    onSuccess: () => {
      refreshMembers()
      toast.success('已移出该工作区成员')
      setRemoveTarget(null)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const members = membersQuery.data ?? []

  return (
    <div className="space-y-6">
      <PageHeader
        title="成员管理"
        subtitle={
          activeWorkspace
            ? `管理工作区「${activeWorkspace.name}」的协同角色与访问边界。`
            : '管理当前工作区成员与权限。'
        }
        actions={
          canManage && activeWorkspaceId ? (
            <Button type="button" onClick={() => setInviteOpen(true)}>
              <UserPlus className="size-4" strokeWidth={1.75} />
              邀请成员
            </Button>
          ) : null
        }
      />

      {!canManage && activeWorkspaceId ? (
        <ReadonlyNotice
          title="当前以普通成员 (member) 身份浏览"
          description="新增成员、调整成员角色或移出成员需要工作区 admin 或 owner 权限；涉及所有者 (owner) 的变更仅 owner 可操作。"
        />
      ) : null}

      {!activeWorkspaceId ? (
        <Card>
          <CardContent className="p-0">
            <EmptyState
              icon={<Users />}
              title="请先选择工作区"
              description="选择工作区后可管理其协作成员角色。"
            />
          </CardContent>
        </Card>
      ) : membersQuery.isError ? (
        <QueryErrorCard error={membersQuery.error} onRetry={() => void membersQuery.refetch()} />
      ) : (
        <Card>
          <CardHeader>
            <CardTitle>成员名单</CardTitle>
            <CardDescription>
              Owner 拥有全部权限且工作区至少保留一位 Owner；Admin 可管理项目、密钥和常规成员，不可增改或移出 Owner。
            </CardDescription>
          </CardHeader>
          <CardContent className="p-0">
            {membersQuery.isLoading ? (
              <div className="space-y-3 p-6">
                <Skeleton className="h-10 w-full rounded-[10px]" />
                <Skeleton className="h-10 w-full rounded-[10px]" />
              </div>
            ) : members.length === 0 ? (
              <EmptyState icon={<Users />} title="暂无成员记录" />
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>成员姓名与邮箱</TableHead>
                    <TableHead>工作区角色</TableHead>
                    <TableHead>加入时间</TableHead>
                    <TableHead className="text-right">操作</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {members.map((member) => {
                    const roleMeta = formatMemberRole(member.role)
                    const isSelf = principal?.id === member.user_account_id
                    const targetIsOwner = member.role === 'owner'
                    const canMutateTarget = canManage && (!targetIsOwner || isOwner)
                    return (
                      <TableRow key={member.user_account_id}>
                        <TableCell>
                          <div className="flex items-center gap-2 font-medium text-foreground">
                            <span>{member.display_name || member.email}</span>
                            {isSelf ? <StatusBadge label="我" tone="outline" /> : null}
                          </div>
                          <div className="font-mono text-xs text-muted-foreground">
                            {member.email}
                          </div>
                        </TableCell>
                        <TableCell>
                          {canMutateTarget ? (
                            <Select
                              value={member.role}
                              disabled={updateRoleMutation.isPending}
                              onValueChange={(nextRole) => {
                                if (nextRole && nextRole !== member.role) {
                                  updateRoleMutation.mutate({
                                    userId: member.user_account_id,
                                    role: nextRole as MemberRole,
                                  })
                                }
                              }}
                            >
                              <SelectTrigger
                                aria-label={`调整 ${member.email} 角色`}
                                className="w-[145px]"
                                size="sm"
                              >
                                <SelectValue />
                              </SelectTrigger>
                              <SelectContent>
                                <SelectItem value="member">成员 (member)</SelectItem>
                                <SelectItem value="admin">管理员 (admin)</SelectItem>
                                {isOwner ? (
                                  <SelectItem value="owner">所有者 (owner)</SelectItem>
                                ) : null}
                              </SelectContent>
                            </Select>
                          ) : (
                            <StatusBadge label={roleMeta.label} tone={roleMeta.tone} />
                          )}
                        </TableCell>
                        <TableCell className="text-xs tabular-nums text-muted-foreground">
                          {formatLocalDateTime(member.created_at)}
                        </TableCell>
                        <TableCell className="text-right">
                          {canMutateTarget ? (
                            <Button
                              type="button"
                              variant="ghost"
                              size="xs"
                              className="text-(--status-danger-fg)"
                              onClick={() => setRemoveTarget(member)}
                            >
                              <Trash2 className="size-3.5" />
                              移除
                            </Button>
                          ) : (
                            <span className="text-xs text-muted-foreground">
                              {targetIsOwner && !isOwner ? '仅 Owner 可操作' : '只读'}
                            </span>
                          )}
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

      {activeWorkspaceId ? (
        <InviteMemberDialog
          workspaceId={activeWorkspaceId}
          isOwner={isOwner}
          open={inviteOpen}
          onOpenChange={setInviteOpen}
        />
      ) : null}

      <ConfirmDialog
        open={Boolean(removeTarget)}
        onOpenChange={(open) => {
          if (!open) setRemoveTarget(null)
        }}
        title="移出工作区成员？"
        description={
          removeTarget
            ? `确定将 ${removeTarget.email} (${formatMemberRole(removeTarget.role).label}) 移出当前工作区吗？如果对方是最后一位 Owner，操作将被服务端保护拒绝。`
            : ''
        }
        confirmLabel="确认移除"
        destructive
        loading={removeMutation.isPending}
        onConfirm={async () => {
          if (removeTarget) {
            await removeMutation.mutateAsync(removeTarget.user_account_id)
          }
        }}
      />
    </div>
  )
}

function InviteMemberDialog({
  workspaceId,
  isOwner,
  open,
  onOpenChange,
}: {
  workspaceId: string
  isOwner: boolean
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const queryClient = useQueryClient()
  const [lookupMode, setLookupMode] = useState<'email' | 'user_id'>('email')
  const [identifier, setIdentifier] = useState('')
  const [role, setRole] = useState<MemberRole>('member')

  const mutation = useMutation({
    mutationFn: () =>
      consoleApi.addMember(workspaceId, {
        ...(lookupMode === 'email'
          ? { email: identifier.trim() }
          : { user_id: identifier.trim() }),
        role,
      }),
    onSuccess: (added) => {
      void queryClient.invalidateQueries({
        queryKey: consoleQueryKeys.workspaces.members(workspaceId),
      })
      toast.success(`已添加成员 ${added.email}`)
      setIdentifier('')
      setRole('member')
      onOpenChange(false)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[440px]">
        <DialogHeader>
          <DialogTitle>邀请成员加入工作区</DialogTitle>
          <DialogDescription>
            支持通过已注册用户的邮箱或精确 User ID 加入当前工作区。
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (!identifier.trim()) {
              toast.error(lookupMode === 'email' ? '请输入成员邮箱' : '请输入成员 User ID')
              return
            }
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <SegmentedControl
            ariaLabel="成员定位方式"
            value={lookupMode}
            onValueChange={(next) => {
              setLookupMode(next)
              setIdentifier('')
            }}
            options={[
              { value: 'email', label: '按注册邮箱' },
              { value: 'user_id', label: '按 User UUID' },
            ]}
          />

          <FormField
            htmlFor="invite-identifier"
            label={lookupMode === 'email' ? '成员邮箱' : '成员 User ID'}
            required
          >
            <Input
              id="invite-identifier"
              type={lookupMode === 'email' ? 'email' : 'text'}
              placeholder={lookupMode === 'email' ? 'colleague@company.com' : 'UUID'}
              value={identifier}
              onChange={(e) => setIdentifier(e.target.value)}
            />
          </FormField>

          <FormField
            htmlFor="invite-role"
            label="赋予角色"
            hint={isOwner ? undefined : '仅工作区 Owner 可授予 owner 角色。'}
          >
            <Select
              value={role}
              onValueChange={(next) => {
                if (next) setRole(next as MemberRole)
              }}
            >
              <SelectTrigger id="invite-role">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="member">成员 (member)</SelectItem>
                <SelectItem value="admin">管理员 (admin)</SelectItem>
                {isOwner ? <SelectItem value="owner">所有者 (owner)</SelectItem> : null}
              </SelectContent>
            </Select>
          </FormField>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? (
                <>
                  <Loader2 className="size-4 animate-spin" />
                  添加中…
                </>
              ) : (
                '确认添加'
              )}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
