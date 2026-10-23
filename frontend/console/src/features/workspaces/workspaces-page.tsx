import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, NavLink, Outlet, useNavigate, useParams } from 'react-router'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { ErrorState } from '@/components/common/error-state'
import { EmptyState } from '@/components/common/empty-state'
import { useWorkspace } from '@/features/workspaces/workspace-context'
import { useAuth } from '@/features/auth/auth-context'
import { getWorkspace, listMembers, listWorkspaces, saveWorkspace } from '@/lib/api/endpoints'
import type { Workspace } from '@/lib/api/types'
import { formatDateTime } from '@/lib/format'

export function WorkspaceForm({ workspace, onDone }: { workspace?: Workspace; onDone: (workspace: Workspace) => void }) {
  const [name, setName] = useState(workspace?.name ?? '')
  const [slug, setSlug] = useState(workspace?.slug ?? '')
  const mutation = useMutation({ mutationFn: () => saveWorkspace(workspace?.id ?? null, { name: name.trim(), slug }), onSuccess: onDone })
  function submit(event: FormEvent) {
    event.preventDefault()
    mutation.mutate()
  }
  return <form className="space-y-4" onSubmit={submit}>
    <div className="space-y-2"><label htmlFor="workspace-name">名称</label><Input id="workspace-name" value={name} onChange={(event) => setName(event.target.value)} required maxLength={120} /></div>
    <div className="space-y-2"><label htmlFor="workspace-slug">标识</label><Input id="workspace-slug" value={slug} onChange={(event) => setSlug(event.target.value)} required maxLength={64} pattern="[a-z0-9-]+" /><p className="text-muted-foreground text-sm">使用小写字母、数字或连字符。</p></div>
    {mutation.error && <ErrorState error={mutation.error} title="保存失败" />}
    <Button disabled={mutation.isPending || !name.trim()} type="submit">{mutation.isPending ? '保存中…' : '保存'}</Button>
  </form>
}

export function WorkspacesPage() {
  const [open, setOpen] = useState(false)
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const query = useQuery({ queryKey: ['workspaces'], queryFn: listWorkspaces })
  return <div className="space-y-6">
    <div className="flex items-center justify-between gap-4"><div><h1 className="text-2xl font-semibold">工作区</h1><p className="text-muted-foreground text-sm">管理工作区及其项目。</p></div><Button onClick={() => setOpen(true)}>创建工作区</Button></div>
    {query.isPending ? <p>加载中…</p> : query.error ? <ErrorState error={query.error} onRetry={() => void query.refetch()} /> : query.data.length === 0 ? <EmptyState title="暂无工作区" description="创建工作区以开始管理项目。" /> : <div className="divide-y rounded-lg border">{query.data.map((workspace) => <Link className="block p-4 hover:bg-muted" key={workspace.id} to={`/workspaces/${workspace.id}`}><div className="font-medium">{workspace.name}</div><div className="text-muted-foreground text-sm">{workspace.slug}</div></Link>)}</div>}
    <Dialog open={open} onOpenChange={setOpen}><DialogContent><DialogHeader><DialogTitle>创建工作区</DialogTitle><DialogDescription>创建后你将成为工作区所有者。</DialogDescription></DialogHeader><WorkspaceForm onDone={(workspace) => { setOpen(false); void queryClient.invalidateQueries({ queryKey: ['workspaces'] }); navigate(`/workspaces/${workspace.id}`) }} /></DialogContent></Dialog>
  </div>
}

export function WorkspaceLayout() {
  const { workspaceId = '' } = useParams()
  const { user } = useAuth()
  const workspace = useQuery({ queryKey: ['workspace', workspaceId], queryFn: () => getWorkspace(workspaceId) })
  const members = useQuery({ queryKey: ['workspace-members', workspaceId], queryFn: () => listMembers(workspaceId) })
  if (workspace.isPending || members.isPending) return <p>加载中…</p>
  if (workspace.error || members.error) return <ErrorState error={workspace.error ?? members.error} onRetry={() => { void workspace.refetch(); void members.refetch() }} />
  const role = members.data.find((member) => member.userId === user?.id)?.role
  return <div className="space-y-6"><div><Link to="/workspaces" className="text-muted-foreground text-sm hover:underline">工作区</Link><h1 className="text-2xl font-semibold">{workspace.data.name}</h1><p className="text-muted-foreground text-sm">{workspace.data.slug}</p></div>
    <nav className="flex gap-4 border-b text-sm" aria-label="工作区导航"><NavLink end to={`/workspaces/${workspaceId}`} className={({ isActive }) => `pb-2 ${isActive ? 'border-b-2 border-primary font-medium' : 'text-muted-foreground'}`}>概览</NavLink><NavLink to={`/workspaces/${workspaceId}/members`} className={({ isActive }) => `pb-2 ${isActive ? 'border-b-2 border-primary font-medium' : 'text-muted-foreground'}`}>成员</NavLink><NavLink to={`/workspaces/${workspaceId}/projects`} className={({ isActive }) => `pb-2 ${isActive ? 'border-b-2 border-primary font-medium' : 'text-muted-foreground'}`}>项目</NavLink><NavLink to={`/workspaces/${workspaceId}/wallet`} className={({ isActive }) => `pb-2 ${isActive ? 'border-b-2 border-primary font-medium' : 'text-muted-foreground'}`}>钱包</NavLink></nav>
    <Outlet context={{ workspace: workspace.data, members: members.data, role }} />
  </div>
}

export function WorkspaceOverview() {
  const { workspace, role } = useWorkspace()
  const [open, setOpen] = useState(false)
  const queryClient = useQueryClient()
  return <section className="space-y-4"><div className="flex justify-between"><h2 className="text-lg font-semibold">工作区信息</h2>{(role === 'owner' || role === 'admin') && <Button variant="outline" onClick={() => setOpen(true)}>编辑</Button>}</div><dl className="grid gap-4 text-sm sm:grid-cols-2"><div><dt className="text-muted-foreground">工作区 ID</dt><dd className="break-all">{workspace.id}</dd></div><div><dt className="text-muted-foreground">创建时间</dt><dd>{formatDateTime(workspace.createdAt)}</dd></div><div><dt className="text-muted-foreground">状态</dt><dd>{workspace.status}</dd></div></dl>
    <Dialog open={open} onOpenChange={setOpen}><DialogContent><DialogHeader><DialogTitle>编辑工作区</DialogTitle><DialogDescription>修改工作区名称和标识。</DialogDescription></DialogHeader><WorkspaceForm workspace={workspace} onDone={(updated) => { setOpen(false); queryClient.setQueryData(['workspace', workspace.id], updated); void queryClient.invalidateQueries({ queryKey: ['workspaces'] }) }} /></DialogContent></Dialog>
  </section>
}
