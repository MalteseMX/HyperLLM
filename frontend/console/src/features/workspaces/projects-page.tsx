import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useParams } from 'react-router'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { ApiKeys } from '@/features/workspaces/api-keys'
import { useWorkspace } from '@/features/workspaces/workspace-context'
import { createProject, getProject, listProjects, updateProject } from '@/lib/api/endpoints'
import type { Project } from '@/lib/api/types'
import { formatDateTime } from '@/lib/format'

function ProjectForm({ workspaceId, project, onDone }: { workspaceId: string; project?: Project; onDone: (project: Project) => void }) {
  const [name, setName] = useState(project?.name ?? '')
  const [slug, setSlug] = useState(project?.slug ?? '')
  const [status, setStatus] = useState(project?.status ?? 'active')
  const mutation = useMutation({ mutationFn: () => project ? updateProject(project.id, { name: name.trim(), slug, status }) : createProject(workspaceId, { name: name.trim(), slug }), onSuccess: onDone })
  function submit(event: FormEvent) { event.preventDefault(); mutation.mutate() }
  return <form className="space-y-4" onSubmit={submit}>
    <div className="space-y-2"><label htmlFor="project-name">名称</label><Input id="project-name" value={name} onChange={(event) => setName(event.target.value)} required maxLength={120} /></div>
    <div className="space-y-2"><label htmlFor="project-slug">标识</label><Input id="project-slug" value={slug} onChange={(event) => setSlug(event.target.value)} required pattern="[a-z0-9-]+" maxLength={64} /><p className="text-sm text-muted-foreground">使用小写字母、数字或连字符。</p></div>
    {project && <div className="space-y-2"><label htmlFor="project-status">状态</label><select id="project-status" className="border-input bg-background h-9 w-full rounded-md border px-3" value={status} onChange={(event) => setStatus(event.target.value as Project['status'])}><option value="active">启用</option><option value="archived">已归档</option></select></div>}
    {mutation.error && <ErrorState error={mutation.error} title="保存失败" />}
    <Button type="submit" disabled={mutation.isPending || !name.trim()}>{mutation.isPending ? '保存中…' : '保存'}</Button>
  </form>
}

export function ProjectsPage() {
  const { workspace, role } = useWorkspace()
  const [open, setOpen] = useState(false)
  const navigate = useNavigate()
  const client = useQueryClient()
  const query = useQuery({ queryKey: ['projects', workspace.id], queryFn: () => listProjects(workspace.id) })
  return <section className="space-y-4"><div className="flex justify-between"><h2 className="text-lg font-semibold">项目</h2>{(role === 'owner' || role === 'admin') && <Button onClick={() => setOpen(true)}>创建项目</Button>}</div>
    {query.isPending ? <p>加载中…</p> : query.error ? <ErrorState error={query.error} onRetry={() => void query.refetch()} /> : query.data.length === 0 ? <EmptyState title="暂无项目" /> : <div className="divide-y rounded-lg border">{query.data.map((project) => <Link className="flex justify-between gap-4 p-4 hover:bg-muted" to={`/workspaces/${workspace.id}/projects/${project.id}`} key={project.id}><div><div className="font-medium">{project.name}</div><div className="text-sm text-muted-foreground">{project.slug}</div></div><span className="text-sm">{project.status === 'active' ? '启用' : '已归档'}</span></Link>)}</div>}
    <Dialog open={open} onOpenChange={setOpen}><DialogContent><DialogHeader><DialogTitle>创建项目</DialogTitle><DialogDescription>项目属于当前工作区。</DialogDescription></DialogHeader><ProjectForm workspaceId={workspace.id} onDone={(project) => { setOpen(false); void client.invalidateQueries({ queryKey: ['projects', workspace.id] }); navigate(`/workspaces/${workspace.id}/projects/${project.id}`) }} /></DialogContent></Dialog>
  </section>
}

export function ProjectPage() {
  const { projectId = '' } = useParams()
  const { workspace, role } = useWorkspace()
  const [open, setOpen] = useState(false)
  const client = useQueryClient()
  const query = useQuery({ queryKey: ['project', projectId], queryFn: () => getProject(projectId) })
  if (query.isPending) return <p>加载中…</p>
  if (query.error) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  const project = query.data
  if (project.workspaceId !== workspace.id) return <p>该项目不属于当前工作区。</p>
  return <section className="space-y-5"><Link className="text-sm text-muted-foreground hover:underline" to={`/workspaces/${workspace.id}/projects`}>返回项目</Link><div className="flex justify-between"><h2 className="text-lg font-semibold">{project.name}</h2>{(role === 'owner' || role === 'admin') && <Button variant="outline" onClick={() => setOpen(true)}>编辑项目</Button>}</div>
    <dl className="grid gap-4 text-sm sm:grid-cols-2"><div><dt className="text-muted-foreground">项目 ID</dt><dd className="break-all">{project.id}</dd></div><div><dt className="text-muted-foreground">标识</dt><dd>{project.slug}</dd></div><div><dt className="text-muted-foreground">状态</dt><dd>{project.status === 'active' ? '启用' : '已归档'}</dd></div><div><dt className="text-muted-foreground">创建时间</dt><dd>{formatDateTime(project.createdAt)}</dd></div></dl>
    {(role === 'owner' || role === 'admin') && <ApiKeys projectId={project.id} />}
    <Dialog open={open} onOpenChange={setOpen}><DialogContent><DialogHeader><DialogTitle>编辑项目</DialogTitle><DialogDescription>修改项目资料或状态。</DialogDescription></DialogHeader><ProjectForm workspaceId={workspace.id} project={project} onDone={(updated) => { setOpen(false); client.setQueryData(['project', project.id], updated); void client.invalidateQueries({ queryKey: ['projects', workspace.id] }) }} /></DialogContent></Dialog>
  </section>
}
