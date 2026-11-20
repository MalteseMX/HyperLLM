import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ArrowLeft,
  FolderKanban,
  KeyRound,
  Loader2,
  Plus,
  PlusCircle,
  RefreshCw,
  Trash2,
  UserPlus,
  Users,
  Wallet,
} from 'lucide-react'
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
  Label,
  PageHeader,
  PaginationBar,
  QueryErrorCard,
  SegmentedControl,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  Skeleton,
  StatusBadge,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  UnsavedChangesDialog,
  formatAPIKeyStatus,
  formatCurrencyAmount,
  formatLocalDateTime,
  formatMemberRole,
  formatProjectStatus,
  formatSignedAdjustmentAmount,
  formatWalletStatus,
  formatWorkspaceStatus,
  getErrorMessage,
  middleTruncate,
  useUnsavedGuard,
  useUrlFilters,
  ApiError,
} from '@hyperllm/shared'
import { adminApi as api } from '@/lib/api/admin'
import { adminQueryKeys } from '@/lib/api/query-keys'
import type {
  APIKeyDTO,
  MemberRole,
  ProjectStatus,
  WalletStatus,
  WorkspaceDTO,
  WorkspaceMemberDTO,
  WorkspaceStatus,
} from '@/lib/types/admin'
import { WalletAdjustDialog } from './wallet-adjust-dialog'
import { WorkspaceRequestLogsPanel } from './workspace-request-logs-panel'

type DetailTab = 'overview' | 'members' | 'projects' | 'wallet' | 'logs'
const TAB_DEFAULTS = { tab: 'overview' }

export function WorkspaceDetailPage() {
  const { id = '' } = useParams()
  const { values, setFilters } = useUrlFilters(TAB_DEFAULTS)
  const activeTab: DetailTab =
    values.tab === 'members' ||
    values.tab === 'projects' ||
    values.tab === 'wallet' ||
    values.tab === 'logs'
      ? values.tab
      : 'overview'

  const wsQuery = useQuery({
    queryKey: adminQueryKeys.workspaces.detail(id),
    queryFn: () => api.getWorkspace(id),
    enabled: Boolean(id),
  })

  const ws = wsQuery.data
  const st = ws ? formatWorkspaceStatus(ws.status) : null

  return (
    <div className="mx-auto max-w-7xl space-y-5">
      <div>
        <Link
          to="/workspaces"
          className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground hover:text-foreground"
        >
          <ArrowLeft className="size-3.5" strokeWidth={1.75} />
          返回工作区列表
        </Link>
      </div>

      <PageHeader
        title={ws?.name ?? '工作区详情'}
        subtitle={ws ? `${ws.slug} · ID: ${ws.id}` : id}
        badge={
          st ? (
            <div className="flex items-center gap-2">
              <StatusBadge label={st.label} tone={st.tone} />
              <StatusBadge
                label={ws?.zdr_enabled ? 'ZDR 7天/30天' : '标准 90天'}
                tone={ws?.zdr_enabled ? 'default' : 'secondary'}
              />
            </div>
          ) : undefined
        }
        actions={
          <SegmentedControl
            ariaLabel="工作区详情分区"
            value={activeTab}
            onValueChange={(next) => setFilters({ tab: next })}
            options={[
              { value: 'overview', label: '概览与合规' },
              { value: 'members', label: '成员管理' },
              { value: 'projects', label: '项目与 Key' },
              { value: 'wallet', label: '钱包与调账' },
              { value: 'logs', label: '请求日志' },
            ]}
          />
        }
      />

      {wsQuery.isLoading ? (
        <Skeleton className="h-56 w-full rounded-[18px]" />
      ) : wsQuery.isError ? (
        <QueryErrorCard error={wsQuery.error} onRetry={() => void wsQuery.refetch()} />
      ) : ws ? (
        activeTab === 'overview' ? (
          <WorkspaceOverviewPanel key={`${ws.id}-${ws.updated_at}`} workspace={ws} />
        ) : activeTab === 'members' ? (
          <WorkspaceMembersPanel workspaceId={ws.id} />
        ) : activeTab === 'projects' ? (
          <WorkspaceProjectsPanel workspaceId={ws.id} />
        ) : activeTab === 'wallet' ? (
          <WorkspaceWalletPanel workspaceId={ws.id} />
        ) : (
          <WorkspaceRequestLogsPanel workspaceId={ws.id} />
        )
      ) : null}
    </div>
  )
}

function WorkspaceOverviewPanel({ workspace }: { workspace: WorkspaceDTO }) {
  const queryClient = useQueryClient()
  const [name, setName] = useState(workspace.name)
  const [slug, setSlug] = useState(workspace.slug)
  const [status, setStatus] = useState<WorkspaceStatus>(workspace.status)
  const [zdrEnabled, setZdrEnabled] = useState(workspace.zdr_enabled)

  const isDirty =
    name !== workspace.name ||
    slug !== workspace.slug ||
    status !== workspace.status ||
    zdrEnabled !== workspace.zdr_enabled

  const blocker = useUnsavedGuard(isDirty)

  const mutation = useMutation({
    mutationFn: () =>
      api.updateWorkspace(workspace.id, {
        name: name.trim(),
        slug: slug.trim(),
        status,
        zdr_enabled: zdrEnabled,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.workspaces.all })
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.workspaces.detail(workspace.id) })
      toast.success('工作区配置已更新（如变更状态或 ZDR，已批量失效 Redis Key 缓存）')
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle>工作区基础信息与 ZDR 合规设置</CardTitle>
          <CardDescription>
            修改工作区状态或 ZDR 策略时，后端将同步批量清理该工作区全部活跃 API Key 的 Redis 鉴权缓存。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={(e) => {
              e.preventDefault()
              mutation.mutate()
            }}
            className="max-w-xl space-y-4"
          >
            <FormField htmlFor="ws-edit-name" label="工作区名称" required>
              <Input
                id="ws-edit-name"
                type="text"
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </FormField>

            <FormField htmlFor="ws-edit-slug" label="Slug" required>
              <Input
                id="ws-edit-slug"
                type="text"
                required
                spellCheck={false}
                value={slug}
                onChange={(e) => setSlug(e.target.value)}
              />
            </FormField>

            <FormField htmlFor="ws-edit-status" label="运行状态">
              <Select value={status} onValueChange={(v) => v && setStatus(v as WorkspaceStatus)}>
                <SelectTrigger id="ws-edit-status">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="active">正常 (active)</SelectItem>
                  <SelectItem value="suspended">已暂停 (suspended)</SelectItem>
                  <SelectItem value="closed">已关闭 (closed)</SelectItem>
                </SelectContent>
              </Select>
            </FormField>

            <div className="flex items-center justify-between gap-3 rounded-[14px] bg-(--bg-grouped) px-4 py-3">
              <div>
                <Label htmlFor="ws-edit-zdr" className="text-[13px] font-medium">
                  ZDR 零数据留存策略 (zdr_enabled)
                </Label>
                <p className="mt-0.5 text-xs text-muted-foreground">
                  仅限平台管理员变更；开启后普通请求留存 7 天，风控命中保留 30 天。
                </p>
              </div>
              <Switch id="ws-edit-zdr" checked={zdrEnabled} onCheckedChange={setZdrEnabled} />
            </div>

            <div className="flex items-center gap-2 pt-2">
              <Button type="submit" disabled={!isDirty || mutation.isPending}>
                {mutation.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
                保存工作区设置
              </Button>
              {isDirty ? (
                <Button
                  type="button"
                  variant="ghost"
                  onClick={() => {
                    setName(workspace.name)
                    setSlug(workspace.slug)
                    setStatus(workspace.status)
                    setZdrEnabled(workspace.zdr_enabled)
                  }}
                >
                  还原更改
                </Button>
              ) : null}
            </div>
          </form>
        </CardContent>
      </Card>
      <UnsavedChangesDialog blocker={blocker} />
    </>
  )
}

function WorkspaceMembersPanel({ workspaceId }: { workspaceId: string }) {
  const queryClient = useQueryClient()
  const [addOpen, setAddOpen] = useState(false)
  const [removeTarget, setRemoveTarget] = useState<WorkspaceMemberDTO | null>(null)

  const membersQuery = useQuery({
    queryKey: adminQueryKeys.workspaces.members(workspaceId),
    queryFn: () => api.listMembers(workspaceId),
  })

  const roleMutation = useMutation({
    mutationFn: (vars: { userId: string; role: MemberRole }) =>
      api.updateMemberRole(workspaceId, vars.userId, vars.role),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.workspaces.members(workspaceId) })
      toast.success('成员角色已调整')
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const removeMutation = useMutation({
    mutationFn: (userId: string) => api.deleteMember(workspaceId, userId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.workspaces.members(workspaceId) })
      toast.success('已移除工作区成员')
      setRemoveTarget(null)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const members = membersQuery.data ?? []

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2">
        <p className="text-xs text-muted-foreground">
          每个工作区在任何时刻至少保留 1 名 owner（降级或移除最后一名 owner 将被 422 拦截）。
        </p>
        <Button type="button" size="sm" onClick={() => setAddOpen(true)}>
          <UserPlus className="size-4" strokeWidth={1.75} />
          添加成员
        </Button>
      </div>

      {membersQuery.isError ? (
        <QueryErrorCard error={membersQuery.error} onRetry={() => void membersQuery.refetch()} />
      ) : null}

      <Card flush>
        <CardContent className="p-0">
          {membersQuery.isLoading ? (
            <div className="space-y-2.5 p-5">
              <Skeleton className="h-11 w-full rounded-[10px]" />
              <Skeleton className="h-11 w-full rounded-[10px]" />
            </div>
          ) : members.length === 0 ? (
            <EmptyState icon={<Users className="size-5" />} title="暂无成员" />
          ) : (
            <Table caption="工作区成员列表">
              <TableHeader>
                <TableRow>
                  <TableHead>成员账号</TableHead>
                  <TableHead>角色</TableHead>
                  <TableHead>加入时间</TableHead>
                  <TableHead className="text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {members.map((m) => {
                  const roleMeta = formatMemberRole(m.role)
                  return (
                    <TableRow key={m.user_account_id}>
                      <TableCell>
                        <div className="font-medium text-foreground">{m.email}</div>
                        <div className="font-mono text-xs text-muted-foreground">
                          {m.display_name ? `${m.display_name} · ` : ''}
                          {middleTruncate(m.user_account_id)}
                        </div>
                      </TableCell>
                      <TableCell>
                        <div className="flex items-center gap-2">
                          <StatusBadge label={roleMeta.label} tone={roleMeta.tone} />
                          <Select
                            value={m.role}
                            onValueChange={(nextRole) => {
                              if (nextRole && nextRole !== m.role) {
                                roleMutation.mutate({
                                  userId: m.user_account_id,
                                  role: nextRole as MemberRole,
                                })
                              }
                            }}
                          >
                            <SelectTrigger aria-label={`修改 ${m.email} 角色`} size="sm" className="w-32">
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              <SelectItem value="owner">owner</SelectItem>
                              <SelectItem value="admin">admin</SelectItem>
                              <SelectItem value="member">member</SelectItem>
                            </SelectContent>
                          </Select>
                        </div>
                      </TableCell>
                      <TableCell className="font-mono text-xs text-muted-foreground">
                        {formatLocalDateTime(m.created_at)}
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-xs"
                          aria-label={`移除成员 ${m.email}`}
                          className="text-(--status-danger-fg) hover:bg-(--status-danger-bg)"
                          onClick={() => setRemoveTarget(m)}
                        >
                          <Trash2 className="size-3.5" strokeWidth={1.75} />
                        </Button>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <AddMemberDialog workspaceId={workspaceId} open={addOpen} onOpenChange={setAddOpen} />

      <ConfirmDialog
        open={Boolean(removeTarget)}
        onOpenChange={(open) => !open && setRemoveTarget(null)}
        title="移除工作区成员？"
        description={removeTarget ? `确定将 ${removeTarget.email} 移出该工作区吗？` : ''}
        confirmLabel="确认移除"
        destructive
        loading={removeMutation.isPending}
        onConfirm={async () => {
          if (removeTarget) await removeMutation.mutateAsync(removeTarget.user_account_id)
        }}
      />
    </div>
  )
}

function AddMemberDialog({
  workspaceId,
  open,
  onOpenChange,
}: {
  workspaceId: string
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const queryClient = useQueryClient()
  const [userId, setUserId] = useState('')
  const [role, setRole] = useState<MemberRole>('member')

  const usersQuery = useQuery({
    queryKey: adminQueryKeys.users.list(0, 100),
    queryFn: () => api.listUsers({ limit: 100, offset: 0 }),
    enabled: open,
  })

  const mutation = useMutation({
    mutationFn: () => api.addMember(workspaceId, { user_id: userId.trim(), role }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.workspaces.members(workspaceId) })
      toast.success('已添加工作区成员')
      setUserId('')
      setRole('member')
      onOpenChange(false)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>添加工作区成员</DialogTitle>
          <DialogDescription>选择已有租户用户并授予工作区角色。</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <FormField htmlFor="am-user-select" label="选择租户用户" required>
            <Select value={userId} onValueChange={(v) => v && setUserId(v)}>
              <SelectTrigger id="am-user-select">
                <SelectValue placeholder="请选择用户…" />
              </SelectTrigger>
              <SelectContent>
                {(usersQuery.data?.items ?? []).map((u) => (
                  <SelectItem key={u.id} value={u.id}>
                    {u.email}
                    {u.display_name ? ` (${u.display_name})` : ''}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </FormField>
          <FormField htmlFor="am-user-id" label="或直接输入 user_id (UUID)">
            <Input
              id="am-user-id"
              type="text"
              spellCheck={false}
              placeholder="0195..."
              value={userId}
              onChange={(e) => setUserId(e.target.value)}
            />
          </FormField>
          <FormField htmlFor="am-role" label="分配角色">
            <Select value={role} onValueChange={(v) => v && setRole(v as MemberRole)}>
              <SelectTrigger id="am-role">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="member">member</SelectItem>
                <SelectItem value="admin">admin</SelectItem>
                <SelectItem value="owner">owner</SelectItem>
              </SelectContent>
            </Select>
          </FormField>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={!userId.trim() || mutation.isPending}>
              {mutation.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
              确认添加
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function WorkspaceProjectsPanel({ workspaceId }: { workspaceId: string }) {
  const queryClient = useQueryClient()
  const [createOpen, setCreateOpen] = useState(false)
  const [selectedProjectId, setSelectedProjectId] = useState<string | null>(null)

  const projectsQuery = useQuery({
    queryKey: adminQueryKeys.workspaces.projects(workspaceId),
    queryFn: () => api.listProjects(workspaceId),
  })

  const projects = projectsQuery.data ?? []

  return (
    <div className="space-y-4">
      <div className="flex justify-end">
        <Button type="button" size="sm" onClick={() => setCreateOpen(true)}>
          <Plus className="size-4" strokeWidth={1.75} />
          新建项目
        </Button>
      </div>

      {projectsQuery.isError ? (
        <QueryErrorCard error={projectsQuery.error} onRetry={() => void projectsQuery.refetch()} />
      ) : null}

      <Card flush>
        <CardContent className="p-0">
          {projectsQuery.isLoading ? (
            <div className="space-y-2.5 p-5">
              <Skeleton className="h-11 w-full rounded-[10px]" />
            </div>
          ) : projects.length === 0 ? (
            <EmptyState
              icon={<FolderKanban className="size-5" />}
              title="暂无项目"
              description="先创建项目后即可管理其下的 API Key 列表。"
            />
          ) : (
            <Table caption="工作区项目列表">
              <TableHeader>
                <TableRow>
                  <TableHead>项目名称与 Slug</TableHead>
                  <TableHead>项目 ID</TableHead>
                  <TableHead>状态</TableHead>
                  <TableHead>创建时间</TableHead>
                  <TableHead className="text-right">API Key 与管理</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {projects.map((p) => {
                  const st = formatProjectStatus(p.status)
                  return (
                    <TableRow
                      key={p.id}
                      selected={selectedProjectId === p.id}
                      className="cursor-pointer"
                      onClick={() => setSelectedProjectId(p.id)}
                    >
                      <TableCell>
                        <div className="font-medium text-foreground">{p.name}</div>
                        <div className="font-mono text-xs text-muted-foreground">{p.slug}</div>
                      </TableCell>
                      <TableCell className="font-mono text-xs text-muted-foreground">
                        {middleTruncate(p.id)}
                      </TableCell>
                      <TableCell>
                        <StatusBadge label={st.label} tone={st.tone} />
                      </TableCell>
                      <TableCell className="font-mono text-xs text-muted-foreground">
                        {formatLocalDateTime(p.created_at)}
                      </TableCell>
                      <TableCell className="text-right">
                        <Button type="button" variant="tinted" size="xs">
                          查看详情与 Key
                        </Button>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <CreateProjectDialog
        workspaceId={workspaceId}
        open={createOpen}
        onOpenChange={setCreateOpen}
      />

      <ProjectInspectorSheet
        projectId={selectedProjectId}
        workspaceId={workspaceId}
        onClose={() => setSelectedProjectId(null)}
        onUpdated={() => {
          void queryClient.invalidateQueries({
            queryKey: adminQueryKeys.workspaces.projects(workspaceId),
          })
        }}
      />
    </div>
  )
}

function CreateProjectDialog({
  workspaceId,
  open,
  onOpenChange,
}: {
  workspaceId: string
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [slug, setSlug] = useState('')

  const mutation = useMutation({
    mutationFn: () => api.createProject(workspaceId, { name: name.trim(), slug: slug.trim() }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.workspaces.projects(workspaceId) })
      toast.success('已创建项目')
      setName('')
      setSlug('')
      onOpenChange(false)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>新建项目</DialogTitle>
          <DialogDescription>同工作区内项目 Slug 必须唯一。</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <FormField htmlFor="cp-name" label="项目名称" required>
            <Input
              id="cp-name"
              type="text"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </FormField>
          <FormField htmlFor="cp-slug" label="Slug" required>
            <Input
              id="cp-slug"
              type="text"
              required
              spellCheck={false}
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
            />
          </FormField>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              创建项目
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function ProjectEditForm({
  name: initName,
  slug: initSlug,
  status: initStatus,
  projectId,
  onSaved,
}: {
  name: string
  slug: string
  status: ProjectStatus
  projectId: string
  onSaved: () => void
}) {
  const [name, setName] = useState(initName)
  const [slug, setSlug] = useState(initSlug)
  const [status, setStatus] = useState<ProjectStatus>(initStatus)

  const mutation = useMutation({
    mutationFn: () =>
      api.updateProject(projectId, {
        name: name.trim(),
        slug: slug.trim(),
        status,
      }),
    onSuccess: () => {
      toast.success('项目设置已更新（归档状态已批量失效该项目 Key 缓存）')
      onSaved()
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        mutation.mutate()
      }}
      className="space-y-3 rounded-[14px] bg-(--bg-grouped) p-4"
    >
      <FormField htmlFor="pe-name" label="项目名称" required>
        <Input id="pe-name" value={name} onChange={(e) => setName(e.target.value)} required />
      </FormField>
      <FormField htmlFor="pe-slug" label="Slug" required>
        <Input id="pe-slug" value={slug} onChange={(e) => setSlug(e.target.value)} required />
      </FormField>
      <FormField htmlFor="pe-status" label="状态">
        <Select value={status} onValueChange={(v) => v && setStatus(v as ProjectStatus)}>
          <SelectTrigger id="pe-status">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="active">正常 (active)</SelectItem>
            <SelectItem value="archived">已归档 (archived)</SelectItem>
          </SelectContent>
        </Select>
      </FormField>
      <Button type="submit" size="sm" disabled={mutation.isPending}>
        保存项目设置
      </Button>
    </form>
  )
}

function ProjectInspectorSheet({
  projectId,
  onClose,
  onUpdated,
}: {
  projectId: string | null
  workspaceId: string
  onClose: () => void
  onUpdated: () => void
}) {
  const queryClient = useQueryClient()
  const [revokeTarget, setRevokeTarget] = useState<APIKeyDTO | null>(null)

  const projQuery = useQuery({
    queryKey: adminQueryKeys.projects.detail(projectId ?? ''),
    queryFn: () => api.getProject(projectId!),
    enabled: Boolean(projectId),
  })

  const keysQuery = useQuery({
    queryKey: adminQueryKeys.projects.apiKeys(projectId ?? ''),
    queryFn: () => api.listAPIKeys(projectId!),
    enabled: Boolean(projectId),
  })

  const revokeMutation = useMutation({
    mutationFn: (keyId: string) => api.revokeAPIKey(keyId),
    onSuccess: () => {
      if (projectId) {
        void queryClient.invalidateQueries({ queryKey: adminQueryKeys.projects.apiKeys(projectId) })
      }
      toast.success('已强制吊销 API Key 并立即删除 Redis 鉴权缓存')
      setRevokeTarget(null)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const project = projQuery.data
  const keys = keysQuery.data ?? []

  return (
    <>
      <Sheet open={Boolean(projectId)} onOpenChange={(open) => !open && onClose()}>
        <SheetContent className="flex flex-col sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>项目详情与 API Key 管理</SheetTitle>
            <SheetDescription className="font-mono text-xs">{projectId}</SheetDescription>
          </SheetHeader>

          <div className="flex-1 space-y-6 overflow-y-auto px-6 py-4">
            {projQuery.isLoading ? (
              <Skeleton className="h-36 w-full rounded-[14px]" />
            ) : projQuery.isError ? (
              <QueryErrorCard error={projQuery.error} onRetry={() => void projQuery.refetch()} />
            ) : project ? (
              <ProjectEditForm
                key={`${project.id}-${project.updated_at}`}
                name={project.name}
                slug={project.slug}
                status={project.status}
                projectId={project.id}
                onSaved={() => {
                  void queryClient.invalidateQueries({
                    queryKey: adminQueryKeys.projects.detail(project.id),
                  })
                  onUpdated()
                }}
              />
            ) : null}

            <section className="space-y-2.5">
              <div className="flex items-center justify-between">
                <h3 className="flex items-center gap-1.5 text-[13px] font-semibold">
                  <KeyRound className="size-4 text-muted-foreground" strokeWidth={1.75} />
                  <span>项目 API Key（仅展示安全前缀）</span>
                </h3>
                <Button
                  type="button"
                  variant="ghost"
                  size="xs"
                  onClick={() => void keysQuery.refetch()}
                >
                  <RefreshCw className="size-3.5" />
                  刷新
                </Button>
              </div>

              {keysQuery.isLoading ? (
                <Skeleton className="h-24 w-full rounded-[12px]" />
              ) : keysQuery.isError ? (
                <QueryErrorCard error={keysQuery.error} onRetry={() => void keysQuery.refetch()} />
              ) : keys.length === 0 ? (
                <p className="rounded-[12px] bg-(--bg-grouped) px-4 py-3 text-xs text-muted-foreground">
                  该项目下尚未生成 API Key（需由租户成员在 Console 创建）。
                </p>
              ) : (
                <ul className="space-y-2">
                  {keys.map((k) => {
                    const st = formatAPIKeyStatus(k.status)
                    return (
                      <li
                        key={k.id}
                        className="flex items-center justify-between gap-3 rounded-[14px] bg-(--bg-grouped) px-4 py-3 text-xs"
                      >
                        <div className="min-w-0 space-y-0.5">
                          <div className="flex items-center gap-2">
                            <span className="font-semibold text-foreground">{k.name}</span>
                            <StatusBadge label={st.label} tone={st.tone} />
                          </div>
                          <div className="font-mono text-[11px] text-muted-foreground">
                            {k.key_prefix}… · 创建于 {formatLocalDateTime(k.created_at)}
                          </div>
                        </div>
                        {k.status === 'active' ? (
                          <Button
                            type="button"
                            variant="destructive-tinted"
                            size="xs"
                            onClick={() => setRevokeTarget(k)}
                          >
                            吊销…
                          </Button>
                        ) : null}
                      </li>
                    )
                  })}
                </ul>
              )}
            </section>
          </div>
        </SheetContent>
      </Sheet>

      <ConfirmDialog
        open={Boolean(revokeTarget)}
        onOpenChange={(open) => !open && setRevokeTarget(null)}
        title="运营侧强制吊销 API Key？"
        description={
          revokeTarget
            ? `吊销「${revokeTarget.name}」(${revokeTarget.key_prefix}…) 将立即从 Redis 移除缓存并记录审计日志。`
            : ''
        }
        confirmLabel="确认吊销"
        destructive
        loading={revokeMutation.isPending}
        onConfirm={async () => {
          if (revokeTarget) await revokeMutation.mutateAsync(revokeTarget.id)
        }}
      />
    </>
  )
}

function WorkspaceWalletPanel({ workspaceId }: { workspaceId: string }) {
  const queryClient = useQueryClient()
  const [currencyInput, setCurrencyInput] = useState('USD')
  const [adjustOpen, setAdjustOpen] = useState(false)
  const [offset, setOffset] = useState(0)

  const walletQuery = useQuery({
    queryKey: adminQueryKeys.workspaces.wallet(workspaceId),
    queryFn: () => api.getWallet(workspaceId),
  })

  const adjustmentsQuery = useQuery({
    queryKey: adminQueryKeys.workspaces.adjustments(workspaceId, offset, 50),
    queryFn: () => api.listWalletAdjustments(workspaceId, { limit: 50, offset }),
    enabled: Boolean(walletQuery.data),
  })

  const createMutation = useMutation({
    mutationFn: () => api.createWallet(workspaceId, currencyInput.trim().toUpperCase()),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.workspaces.wallet(workspaceId) })
      toast.success('已为工作区开通钱包')
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const statusMutation = useMutation({
    mutationFn: (status: WalletStatus) => api.updateWalletStatus(workspaceId, status),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.workspaces.wallet(workspaceId) })
      toast.success('钱包状态已更新并刷新 Redis 鉴权缓存')
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  if (walletQuery.isLoading) {
    return <Skeleton className="h-48 w-full rounded-[18px]" />
  }

  const isWalletMissing =
    walletQuery.error instanceof ApiError && walletQuery.error.status === 404

  if (walletQuery.isError && !isWalletMissing) {
    return <QueryErrorCard error={walletQuery.error} onRetry={() => void walletQuery.refetch()} />
  }

  if (isWalletMissing || !walletQuery.data) {
    return (
      <Card>
        <CardContent className="py-12">
          <EmptyState
            icon={<Wallet className="size-5" />}
            title="该工作区尚未开通钱包"
            description="请指定 3 位大写 ISO 货币码后开通实时钱包账户（初始余额 0）。"
            action={
              <form
                onSubmit={(e) => {
                  e.preventDefault()
                  createMutation.mutate()
                }}
                className="flex items-center gap-2"
              >
                <Input
                  aria-label="货币代码"
                  value={currencyInput}
                  maxLength={3}
                  onChange={(e) => setCurrencyInput(e.target.value.toUpperCase())}
                  className="w-24 font-mono uppercase"
                />
                <Button type="submit" disabled={createMutation.isPending}>
                  {createMutation.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
                  开通钱包
                </Button>
              </form>
            }
          />
        </CardContent>
      </Card>
    )
  }

  const wallet = walletQuery.data
  const walletStatusMeta = formatWalletStatus(wallet.status)
  const adjustments = adjustmentsQuery.data?.items ?? []

  return (
    <div className="space-y-5">
      <div className="grid gap-4 md:grid-cols-3">
        <Card className="md:col-span-2">
          <CardHeader>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <CardTitle className="flex items-center gap-2">
                <span>实时可用余额 ({wallet.currency})</span>
                <StatusBadge label={walletStatusMeta.label} tone={walletStatusMeta.tone} />
              </CardTitle>
              <Button type="button" size="sm" onClick={() => setAdjustOpen(true)}>
                <PlusCircle className="size-4" strokeWidth={1.75} />
                人工调账
              </Button>
            </div>
            <CardDescription>
              优先读取 Redis 实时可用余额；乐观版本 v{wallet.version} · 更新于{' '}
              {formatLocalDateTime(wallet.updated_at)}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="font-mono text-[32px] font-bold tracking-tight tabular-nums text-foreground">
              {formatCurrencyAmount(wallet.balance, wallet.currency)}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>钱包状态控制</CardTitle>
            <CardDescription>状态变更将同步清除工作区 API Key 缓存。</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <Select
              value={wallet.status}
              disabled={statusMutation.isPending}
              onValueChange={(next) => {
                if (next && next !== wallet.status) {
                  statusMutation.mutate(next as WalletStatus)
                }
              }}
            >
              <SelectTrigger aria-label="调整钱包状态">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="active">正常 (active)</SelectItem>
                <SelectItem value="suspended">已冻结 (suspended)</SelectItem>
                <SelectItem value="closed">已关闭 (closed)</SelectItem>
              </SelectContent>
            </Select>
          </CardContent>
        </Card>
      </div>

      {adjustmentsQuery.isError ? (
        <QueryErrorCard
          error={adjustmentsQuery.error}
          onRetry={() => void adjustmentsQuery.refetch()}
        />
      ) : null}

      <Card flush>
        <CardHeader className="py-4">
          <CardTitle>人工调账流水（wallet_adjustment）</CardTitle>
        </CardHeader>
        <CardContent className="p-0">
          {adjustmentsQuery.isLoading ? (
            <div className="space-y-2.5 p-5">
              <Skeleton className="h-10 w-full rounded-[10px]" />
            </div>
          ) : adjustments.length === 0 ? (
            <EmptyState icon={<Wallet className="size-5" />} title="暂无人工调账流水" />
          ) : (
            <Table caption="钱包人工调账流水列表">
              <TableHeader>
                <TableRow>
                  <TableHead>时间</TableHead>
                  <TableHead>方向与金额</TableHead>
                  <TableHead className="text-right">调账后主账余额</TableHead>
                  <TableHead>原因说明</TableHead>
                  <TableHead>幂等键</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {adjustments.map((adj) => (
                  <TableRow key={adj.id}>
                    <TableCell className="font-mono text-xs text-muted-foreground">
                      {formatLocalDateTime(adj.created_at)}
                    </TableCell>
                    <TableCell>
                      <StatusBadge
                        label={formatSignedAdjustmentAmount(adj.direction, adj.amount, wallet.currency)}
                        tone={adj.direction === 'credit' ? 'success' : 'destructive'}
                      />
                    </TableCell>
                    <TableCell className="text-right font-mono text-xs font-medium tabular-nums">
                      {formatCurrencyAmount(adj.balance_after, wallet.currency)}
                    </TableCell>
                    <TableCell className="max-w-xs truncate text-xs text-foreground">
                      {adj.reason || '—'}
                    </TableCell>
                    <TableCell className="font-mono text-[11px] text-muted-foreground">
                      {adj.idempotency_key ? middleTruncate(adj.idempotency_key) : '—'}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <PaginationBar
        offset={offset}
        limit={adjustmentsQuery.data?.limit ?? 50}
        hasMore={adjustmentsQuery.data?.has_more ?? false}
        isFetching={adjustmentsQuery.isFetching}
        onOffsetChange={setOffset}
      />

      <WalletAdjustDialog wallet={wallet} open={adjustOpen} onOpenChange={setAdjustOpen} />
    </div>
  )
}
