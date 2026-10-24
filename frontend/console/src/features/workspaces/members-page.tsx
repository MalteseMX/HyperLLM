import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { useAuth } from '@/features/auth/auth-context'
import { canManageMember, canRemoveMember } from '@/features/workspaces/member-permissions'
import { useWorkspace } from '@/features/workspaces/workspace-context'
import { addMember, removeMember, updateMember } from '@/lib/api/endpoints'
import type { WorkspaceMember } from '@/lib/api/types'
import { formatDateTime } from '@/lib/format'
import { notifyError } from '@/lib/notify'

const roleLabels = { owner: '所有者', admin: '管理员', member: '成员' }
type Role = WorkspaceMember['role']
type Action = { kind: 'add' } | { kind: 'edit' | 'remove'; member: WorkspaceMember }

export function MembersPage() {
  const { workspace, members, role, membersPending, membersError } = useWorkspace()
  const { user } = useAuth()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [action, setAction] = useState<Action | null>(null)
  const [email, setEmail] = useState('')
  const [selectedRole, setSelectedRole] = useState<Role>('member')
  const manager = role === 'owner' || role === 'admin'
  const owners = members.filter((member) => member.role === 'owner').length
  const mutation = useMutation({
    mutationFn: async () => {
      if (!action) return
      if (action.kind === 'add') return addMember(workspace.id, { email: email.trim(), role: selectedRole })
      if (action.kind === 'edit') return updateMember(workspace.id, action.member.userId, selectedRole)
      return removeMember(workspace.id, action.member.userId)
    },
    onSuccess: () => {
      const removedSelf = action?.kind === 'remove' && action.member.userId === user?.id
      setAction(null)
      void queryClient.invalidateQueries({ queryKey: ['workspace-members', workspace.id] })
      void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
      if (removedSelf) navigate('/workspaces')
    },
    onError: (error) => notifyError('操作失败', error),
  })
  function open(next: Action) {
    mutation.reset()
    setEmail('')
    setSelectedRole(next.kind === 'edit' ? next.member.role : 'member')
    setAction(next)
  }
  function submit(event: FormEvent) { event.preventDefault(); mutation.mutate() }
  const lastOwner = action?.kind === 'edit' && action.member.role === 'owner' && owners === 1
  if (membersPending) return <p>加载中…</p>
  if (membersError) return null
  return <section className="space-y-4"><div className="flex items-center justify-between"><h2 className="text-lg font-semibold">成员</h2>{manager && <Button onClick={() => open({ kind: 'add' })}>添加成员</Button>}</div>
    <div className="overflow-x-auto rounded-lg border"><table className="w-full text-left text-sm"><thead className="bg-muted"><tr><th className="p-3">用户</th><th className="p-3">角色</th><th className="p-3">加入时间</th><th className="p-3"><span className="sr-only">操作</span></th></tr></thead><tbody>{members.map((member) => {
      const canChange = canManageMember(role, member.role)
      const canRemove = canRemoveMember(role, member.role, owners)
      return <tr className="border-t" key={member.userId}><td className="p-3"><div>{member.displayName || member.email || member.userId}{member.userId === user?.id && <span className="ml-2 text-muted-foreground">（你）</span>}</div>{member.displayName && <div className="text-muted-foreground">{member.email}</div>}</td><td className="p-3">{roleLabels[member.role] ?? member.role}</td><td className="p-3">{formatDateTime(member.createdAt)}</td><td className="space-x-2 p-3 text-right">{canChange && <Button size="sm" variant="outline" onClick={() => open({ kind: 'edit', member })}>修改角色</Button>}{canRemove && <Button size="sm" variant="ghost" onClick={() => open({ kind: 'remove', member })}>移除</Button>}</td></tr>
    })}</tbody></table></div>
    <Dialog open={action !== null} onOpenChange={(open) => { if (!open && !mutation.isPending) setAction(null) }}><DialogContent><DialogHeader><DialogTitle>{action?.kind === 'add' ? '添加成员' : action?.kind === 'edit' ? '修改角色' : '移除成员'}</DialogTitle><DialogDescription>{action?.kind === 'add' ? '输入已有用户的邮箱。' : action?.kind === 'edit' ? `修改用户 ${action.member.displayName || action.member.email || action.member.userId} 的角色。` : action?.kind === 'remove' ? `移除用户 ${action.member.displayName || action.member.email || action.member.userId} 的工作区访问权限。` : ''}</DialogDescription></DialogHeader>
      <form className="space-y-4" onSubmit={submit}>
        {action?.kind === 'add' && <div className="space-y-2"><label htmlFor="member-email">邮箱</label><Input id="member-email" type="email" value={email} onChange={(event) => setEmail(event.target.value)} required maxLength={320} /></div>}
        {action?.kind !== 'remove' && <div className="space-y-2"><label htmlFor="member-role">角色</label><select id="member-role" className="border-input bg-background h-9 w-full rounded-md border px-3" value={selectedRole} onChange={(event) => setSelectedRole(event.target.value as Role)}><option value="member" disabled={lastOwner}>成员</option><option value="admin" disabled={lastOwner}>管理员</option>{role === 'owner' && <option value="owner">所有者</option>}</select>{lastOwner && <p className="text-sm text-muted-foreground">工作区至少需要一位所有者。</p>}</div>}
        <Button type="submit" variant={action?.kind === 'remove' ? 'destructive' : 'default'} disabled={mutation.isPending || (action?.kind === 'edit' && selectedRole === action.member.role)}>{mutation.isPending ? '处理中…' : action?.kind === 'remove' ? '确认移除' : '保存'}</Button>
      </form>
    </DialogContent></Dialog>
  </section>
}
