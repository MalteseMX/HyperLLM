import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Ban,
  Check,
  Copy,
  FolderKanban,
  KeyRound,
  Loader2,
  Pencil,
  Plus,
  ShieldAlert,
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
  DiagnosticSection,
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
  cn,
  formatAPIKeyStatus,
  formatLocalDateTime,
  formatProjectStatus,
  fromDatetimeLocalToUtcIso,
  getErrorMessage,
  middleTruncate,
  useClipboard,
  useUrlFilters,
} from '@hyperllm/shared'
import { consoleApi } from '@/lib/api/console'
import { consoleQueryKeys } from '@/lib/api/query-keys'
import type {
  APIKeyCreateResultDTO,
  APIKeyDTO,
  ProjectDTO,
  ProjectStatus,
} from '@/lib/types/console'
import { useWorkspace } from '@/stores/workspace-store'

const FILTER_DEFAULTS = {
  project_id: '',
}

export function ProjectsPage() {
  const { activeWorkspaceId, canManage } = useWorkspace()
  const { values, setFilters } = useUrlFilters(FILTER_DEFAULTS)

  const [createProjectOpen, setCreateProjectOpen] = useState(false)
  const [editProjectOpen, setEditProjectOpen] = useState(false)
  const [createKeyOpen, setCreateKeyOpen] = useState(false)
  const [createdKeyResult, setCreatedKeyResult] = useState<APIKeyCreateResultDTO | null>(null)
  const [revokeTarget, setRevokeTarget] = useState<APIKeyDTO | null>(null)

  const projectsQuery = useQuery({
    queryKey: consoleQueryKeys.workspaces.projects(activeWorkspaceId),
    queryFn: () => consoleApi.listProjects(activeWorkspaceId),
    enabled: Boolean(activeWorkspaceId),
  })

  const projects = useMemo(() => projectsQuery.data ?? [], [projectsQuery.data])

  const selectedProjectId = useMemo(() => {
    if (values.project_id && projects.some((p) => p.id === values.project_id)) {
      return values.project_id
    }
    return projects[0]?.id ?? ''
  }, [projects, values.project_id])

  const projectDetailQuery = useQuery({
    queryKey: consoleQueryKeys.projects.detail(selectedProjectId),
    queryFn: () => consoleApi.getProject(selectedProjectId),
    enabled: Boolean(selectedProjectId),
  })

  const apiKeysQuery = useQuery({
    queryKey: consoleQueryKeys.projects.apiKeys(selectedProjectId),
    queryFn: () => consoleApi.listAPIKeys(selectedProjectId),
    enabled: Boolean(selectedProjectId) && canManage,
  })

  const queryClient = useQueryClient()
  const revokeMutation = useMutation({
    mutationFn: (keyId: string) => consoleApi.revokeAPIKey(keyId),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: consoleQueryKeys.projects.apiKeys(selectedProjectId),
      })
      toast.success('API Key 已立即吊销并从网关鉴权缓存失效')
      setRevokeTarget(null)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const activeProject =
    projectDetailQuery.data ?? projects.find((p) => p.id === selectedProjectId) ?? null

  return (
    <div className="space-y-6">
      <PageHeader
        title="项目与 API Key"
        subtitle="按项目划分研发/生产密钥池；签发的 API Key 明文仅在创建瞬间展示一次。"
        actions={
          canManage && activeWorkspaceId ? (
            <Button type="button" onClick={() => setCreateProjectOpen(true)}>
              <Plus className="size-4" strokeWidth={1.75} />
              新建项目
            </Button>
          ) : null
        }
      />

      {!activeWorkspaceId ? (
        <Card>
          <CardContent className="p-0">
            <EmptyState
              icon={<FolderKanban />}
              title="请先创建或选择工作区"
              description="工作区下的项目用于统一归集 API Key 与请求日志。"
            />
          </CardContent>
        </Card>
      ) : projectsQuery.isError ? (
        <QueryErrorCard error={projectsQuery.error} onRetry={() => void projectsQuery.refetch()} />
      ) : projectsQuery.isLoading ? (
        <div className="grid gap-5 lg:grid-cols-[280px_1fr]">
          <Skeleton className="h-80 rounded-[20px]" />
          <Skeleton className="h-80 rounded-[20px]" />
        </div>
      ) : projects.length === 0 ? (
        <Card>
          <CardContent className="p-0">
            <EmptyState
              icon={<FolderKanban />}
              title="当前工作区尚未创建项目"
              description="每个工作区至少需要一个项目（如 production）用于生成网关调用凭证。"
              action={
                canManage ? (
                  <Button type="button" onClick={() => setCreateProjectOpen(true)}>
                    <Plus className="size-4" />
                    新建首个项目
                  </Button>
                ) : null
              }
            />
          </CardContent>
        </Card>
      ) : (
        <div className="grid items-start gap-5 lg:grid-cols-[280px_1fr]">
          <Card>
            <CardHeader className="pb-2">
              <CardTitle className="text-[15px]">项目列表</CardTitle>
              <CardDescription>点击选择项目以管理其密钥。</CardDescription>
            </CardHeader>
            <CardContent className="space-y-1.5 p-3 pt-1">
              {projects.map((proj) => {
                const selected = proj.id === selectedProjectId
                const statusMeta = formatProjectStatus(proj.status)
                return (
                  <button
                    key={proj.id}
                    type="button"
                    onClick={() => setFilters({ project_id: proj.id })}
                    className={cn(
                      'w-full rounded-[12px] px-3 py-2.5 text-left transition-colors',
                      selected
                        ? 'bg-(--sidebar-selected-bg) text-(--sidebar-selected-fg)'
                        : 'hover:bg-(--fill-2)',
                    )}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="truncate text-[13.5px] font-semibold">{proj.name}</span>
                      <StatusBadge label={statusMeta.label} tone={statusMeta.tone} />
                    </div>
                    <div
                      className={cn(
                        'mt-1 truncate font-mono text-[11px]',
                        selected ? 'text-(--sidebar-selected-fg)/80' : 'text-muted-foreground',
                      )}
                    >
                      {proj.slug}
                    </div>
                  </button>
                )
              })}
            </CardContent>
          </Card>

          {activeProject ? (
            <div className="space-y-4">
              <Card>
                <CardHeader>
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="space-y-1">
                      <div className="flex items-center gap-2">
                        <CardTitle>{activeProject.name}</CardTitle>
                        <StatusBadge
                          label={formatProjectStatus(activeProject.status).label}
                          tone={formatProjectStatus(activeProject.status).tone}
                        />
                      </div>
                      <CardDescription className="font-mono text-xs">
                        slug: {activeProject.slug} · 更新于 {formatLocalDateTime(activeProject.updated_at)}
                      </CardDescription>
                    </div>
                    {canManage ? (
                      <div className="flex flex-wrap gap-2">
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          onClick={() => setEditProjectOpen(true)}
                        >
                          <Pencil className="size-3.5" />
                          编辑项目
                        </Button>
                        <Button
                          type="button"
                          size="sm"
                          disabled={activeProject.status !== 'active'}
                          onClick={() => setCreateKeyOpen(true)}
                        >
                          <Plus className="size-3.5" />
                          创建 API Key
                        </Button>
                      </div>
                    ) : null}
                  </div>
                </CardHeader>
              </Card>

              {!canManage ? (
                <ReadonlyNotice
                  title="当前为只读成员角色 (member)"
                  description="查看、创建及吊销项目 API Key 需要工作区 admin 或 owner 权限。"
                />
              ) : apiKeysQuery.isError ? (
                <QueryErrorCard
                  error={apiKeysQuery.error}
                  onRetry={() => void apiKeysQuery.refetch()}
                />
              ) : (
                <Card>
                  <CardHeader>
                    <CardTitle className="text-base">API Key 凭据池</CardTitle>
                    <CardDescription>
                      密钥以哈希形式安全落库；列表仅展示前缀摘要，无法找回既有密钥明文。
                    </CardDescription>
                  </CardHeader>
                  <CardContent className="p-0">
                    {apiKeysQuery.isLoading ? (
                      <div className="space-y-3 p-6">
                        <Skeleton className="h-10 w-full rounded-[10px]" />
                        <Skeleton className="h-10 w-full rounded-[10px]" />
                      </div>
                    ) : (apiKeysQuery.data?.length ?? 0) === 0 ? (
                      <EmptyState
                        icon={<KeyRound />}
                        title="该项目暂无 API Key"
                        description="签发第一把 API Key 即可通过 OpenAI / Anthropic 兼容端点接入 HyperLLM 网关。"
                        action={
                          activeProject.status === 'active' ? (
                            <Button type="button" onClick={() => setCreateKeyOpen(true)}>
                              <Plus className="size-4" />
                              创建 API Key
                            </Button>
                          ) : null
                        }
                      />
                    ) : (
                      <Table>
                        <TableHeader>
                          <TableRow>
                            <TableHead>名称</TableHead>
                            <TableHead>前缀标识</TableHead>
                            <TableHead>状态</TableHead>
                            <TableHead>过期时间</TableHead>
                            <TableHead>最近使用</TableHead>
                            <TableHead className="text-right">操作</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {apiKeysQuery.data?.map((keyItem) => {
                            const statusMeta = formatAPIKeyStatus(keyItem.status)
                            return (
                              <TableRow key={keyItem.id}>
                                <TableCell className="font-medium text-foreground">
                                  {keyItem.name}
                                </TableCell>
                                <TableCell className="font-mono text-xs text-muted-foreground">
                                  {keyItem.key_prefix}…
                                </TableCell>
                                <TableCell>
                                  <StatusBadge label={statusMeta.label} tone={statusMeta.tone} />
                                </TableCell>
                                <TableCell className="text-xs tabular-nums text-muted-foreground">
                                  {keyItem.expires_at
                                    ? formatLocalDateTime(keyItem.expires_at)
                                    : '永不过期'}
                                </TableCell>
                                <TableCell className="text-xs tabular-nums text-muted-foreground">
                                  {formatLocalDateTime(keyItem.last_used_at)}
                                </TableCell>
                                <TableCell className="text-right">
                                  {keyItem.status === 'active' ? (
                                    <Button
                                      type="button"
                                      variant="ghost"
                                      size="xs"
                                      className="text-(--status-danger-fg)"
                                      onClick={() => setRevokeTarget(keyItem)}
                                    >
                                      <Ban className="size-3.5" />
                                      吊销
                                    </Button>
                                  ) : (
                                    <span className="text-xs text-muted-foreground">
                                      {formatLocalDateTime(keyItem.revoked_at)}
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

              <DiagnosticSection
                fields={[
                  { label: 'Project ID', value: activeProject.id },
                  { label: 'Workspace ID', value: activeProject.workspace_id },
                  { label: '创建时间', value: formatLocalDateTime(activeProject.created_at) },
                ]}
                rawJson={activeProject}
              />
            </div>
          ) : null}
        </div>
      )}

      <CreateProjectDialog
        workspaceId={activeWorkspaceId}
        open={createProjectOpen}
        onOpenChange={setCreateProjectOpen}
        onCreated={(proj) => setFilters({ project_id: proj.id })}
      />

      {activeProject ? (
        <EditProjectDialog
          project={activeProject}
          open={editProjectOpen}
          onOpenChange={setEditProjectOpen}
        />
      ) : null}

      {activeProject ? (
        <CreateAPIKeyDialog
          project={activeProject}
          open={createKeyOpen}
          onOpenChange={setCreateKeyOpen}
          onCreated={(res) => setCreatedKeyResult(res)}
        />
      ) : null}

      <OneTimeKeyRevealDialog
        result={createdKeyResult}
        onClose={() => setCreatedKeyResult(null)}
      />

      <ConfirmDialog
        open={Boolean(revokeTarget)}
        onOpenChange={(open) => {
          if (!open) setRevokeTarget(null)
        }}
        title="立即吊销此 API Key？"
        description={
          revokeTarget
            ? `吊销「${revokeTarget.name}」(${revokeTarget.key_prefix}…) 后不可恢复，网关会立即拒绝使用此凭证的后续请求。`
            : ''
        }
        confirmLabel="确认吊销"
        destructive
        loading={revokeMutation.isPending}
        onConfirm={async () => {
          if (revokeTarget) {
            await revokeMutation.mutateAsync(revokeTarget.id)
          }
        }}
      />
    </div>
  )
}

function CreateProjectDialog({
  workspaceId,
  open,
  onOpenChange,
  onCreated,
}: {
  workspaceId: string
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (project: ProjectDTO) => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [slug, setSlug] = useState('')

  const mutation = useMutation({
    mutationFn: () => consoleApi.createProject(workspaceId, { name: name.trim(), slug: slug.trim() }),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({
        queryKey: consoleQueryKeys.workspaces.projects(workspaceId),
      })
      toast.success(`已创建项目「${created.name}」`)
      setName('')
      setSlug('')
      onOpenChange(false)
      onCreated(created)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[420px]">
        <DialogHeader>
          <DialogTitle>新建项目</DialogTitle>
          <DialogDescription>按环境或应用线隔离 API Key 与调用计量维度。</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (!name.trim() || !slug.trim()) {
              toast.error('请填写项目名称和 Slug')
              return
            }
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <FormField htmlFor="create-proj-name" label="项目名称" required>
            <Input
              id="create-proj-name"
              placeholder="例如 Production API"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </FormField>
          <FormField htmlFor="create-proj-slug" label="Slug" required>
            <Input
              id="create-proj-slug"
              placeholder="production"
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
            />
          </FormField>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '创建中…' : '创建项目'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function EditProjectDialog({
  project,
  open,
  onOpenChange,
}: {
  project: ProjectDTO
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[420px]">
        <DialogHeader>
          <DialogTitle>编辑项目设置</DialogTitle>
          <DialogDescription className="font-mono text-xs">
            {middleTruncate(project.id, 12, 8)}
          </DialogDescription>
        </DialogHeader>
        {open ? (
          <EditProjectFormInner
            key={`${project.id}-${project.updated_at}`}
            project={project}
            onClose={() => onOpenChange(false)}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function EditProjectFormInner({
  project,
  onClose,
}: {
  project: ProjectDTO
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState(project.name)
  const [slug, setSlug] = useState(project.slug)
  const [status, setStatus] = useState<ProjectStatus>(project.status)

  const mutation = useMutation({
    mutationFn: () =>
      consoleApi.updateProject(project.id, {
        name: name.trim(),
        slug: slug.trim(),
        status,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: consoleQueryKeys.workspaces.projects(project.workspace_id),
      })
      void queryClient.invalidateQueries({
        queryKey: consoleQueryKeys.projects.detail(project.id),
      })
      toast.success('项目设置已更新')
      onClose()
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        if (!name.trim() || !slug.trim()) {
          toast.error('项目名称与 Slug 不能为空')
          return
        }
        mutation.mutate()
      }}
      className="space-y-4"
    >
      <FormField htmlFor="edit-proj-name" label="项目名称" required>
        <Input id="edit-proj-name" value={name} onChange={(e) => setName(e.target.value)} />
      </FormField>
      <FormField htmlFor="edit-proj-slug" label="Slug" required>
        <Input id="edit-proj-slug" value={slug} onChange={(e) => setSlug(e.target.value)} />
      </FormField>
      <FormField htmlFor="edit-proj-status" label="状态">
        <Select
          value={status}
          onValueChange={(next) => {
            if (next) setStatus(next as ProjectStatus)
          }}
        >
          <SelectTrigger id="edit-proj-status">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="active">正常 (active)</SelectItem>
            <SelectItem value="archived">已归档 (archived)</SelectItem>
          </SelectContent>
        </Select>
      </FormField>
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onClose}>
          取消
        </Button>
        <Button type="submit" disabled={mutation.isPending}>
          {mutation.isPending ? '保存中…' : '保存修改'}
        </Button>
      </DialogFooter>
    </form>
  )
}

function CreateAPIKeyDialog({
  project,
  open,
  onOpenChange,
  onCreated,
}: {
  project: ProjectDTO
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (result: APIKeyCreateResultDTO) => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [expiresAtLocal, setExpiresAtLocal] = useState('')

  const mutation = useMutation({
    mutationFn: () => {
      const expiresIso = expiresAtLocal.trim() ? fromDatetimeLocalToUtcIso(expiresAtLocal) : null
      if (expiresAtLocal.trim() && !expiresIso) {
        throw new Error('请选择合法的过期时间')
      }
      return consoleApi.createAPIKey(project.id, {
        name: name.trim(),
        expires_at: expiresIso ?? null,
      })
    },
    onSuccess: (res) => {
      void queryClient.invalidateQueries({
        queryKey: consoleQueryKeys.projects.apiKeys(project.id),
      })
      setName('')
      setExpiresAtLocal('')
      onOpenChange(false)
      onCreated(res)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[440px]">
        <DialogHeader>
          <DialogTitle>创建 API Key</DialogTitle>
          <DialogDescription>
            签发用于「{project.name}」的网关调用密钥；生成后完整密钥明文仅显示一次。
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (!name.trim()) {
              toast.error('请为 API Key 指定描述名称')
              return
            }
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <FormField htmlFor="create-key-name" label="密钥用途名称" required>
            <Input
              id="create-key-name"
              placeholder="例如 prod-backend-01"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </FormField>
          <FormField
            htmlFor="create-key-exp"
            label="自动过期时间（可选）"
            hint="留空表示长期有效（直到手动吊销）。"
          >
            <Input
              id="create-key-exp"
              type="datetime-local"
              value={expiresAtLocal}
              onChange={(e) => setExpiresAtLocal(e.target.value)}
            />
          </FormField>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? (
                <>
                  <Loader2 className="size-4 animate-spin" />
                  签发中…
                </>
              ) : (
                '签发 API Key'
              )}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function OneTimeKeyRevealDialog({
  result,
  onClose,
}: {
  result: APIKeyCreateResultDTO | null
  onClose: () => void
}) {
  return (
    <Dialog
      open={Boolean(result)}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="sm:max-w-[520px]">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <KeyRound className="size-4 text-(--accent-text)" />
            <span>请立即复制并妥善保存新 API Key</span>
          </DialogTitle>
          <DialogDescription>
            密钥名称：<span className="font-medium text-foreground">{result?.key.name}</span>
          </DialogDescription>
        </DialogHeader>
        {result ? (
          <OneTimeKeyRevealInner key={result.key.id} result={result} onClose={onClose} />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function OneTimeKeyRevealInner({
  result,
  onClose,
}: {
  result: APIKeyCreateResultDTO
  onClose: () => void
}) {
  const { copiedKey, copy } = useClipboard()
  const [acknowledged, setAcknowledged] = useState(false)

  return (
    <div className="space-y-4">
      <div
        role="alert"
        className="flex items-start gap-2.5 rounded-[14px] bg-(--status-warning-bg) px-4 py-3 text-xs text-(--status-warning-fg)"
      >
        <ShieldAlert className="mt-0.5 size-4 shrink-0" strokeWidth={1.75} aria-hidden="true" />
        <div>
          此明文密钥<strong>仅在此窗口展示一次</strong>
          。关闭后，服务器和控制台均不再存储亦无法再次查看完整明文；如遗失请吊销旧密钥并重新签发。
        </div>
      </div>

      <div className="flex items-center justify-between gap-2 rounded-[14px] bg-(--bg-grouped) px-3.5 py-3">
        <code className="min-w-0 flex-1 break-all font-mono text-xs font-semibold text-foreground select-all">
          {result.plaintext}
        </code>
        <Button
          type="button"
          size="sm"
          onClick={() =>
            void copy(result.plaintext, {
              key: 'api-key',
              successMessage: '已复制完整 API Key',
            })
          }
        >
          {copiedKey === 'api-key' ? (
            <>
              <Check className="size-3.5" />
              已复制
            </>
          ) : (
            <>
              <Copy className="size-3.5" />
              复制密钥
            </>
          )}
        </Button>
      </div>

      <label className="flex cursor-pointer items-center gap-2 text-xs text-muted-foreground">
        <input
          type="checkbox"
          checked={acknowledged}
          onChange={(e) => setAcknowledged(e.target.checked)}
          className="size-4 rounded accent-(--accent-fill)"
        />
        <span>我已复制并安全保管该 API Key 明文</span>
      </label>

      <DialogFooter>
        <Button type="button" disabled={!acknowledged} onClick={onClose}>
          完成并关闭
        </Button>
      </DialogFooter>
    </div>
  )
}
