import { useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ArrowRight,
  Building2,
  FolderKanban,
  Pencil,
  Plus,
  ShieldCheck,
  Sparkles,
  Users,
  Wallet,
} from 'lucide-react'
import { toast } from 'sonner'
import {
  ApiError,
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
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
  Skeleton,
  StatusBadge,
  formatCurrencyAmount,
  formatLocalDateTime,
  formatMemberRole,
  formatWalletStatus,
  formatWorkspaceStatus,
  getErrorMessage,
  middleTruncate,
} from '@hyperllm/shared'
import { consoleApi } from '@/lib/api/console'
import { consoleQueryKeys } from '@/lib/api/query-keys'
import type { WorkspaceDTO } from '@/lib/types/console'
import { useWorkspace } from '@/stores/workspace-store'

export function OverviewPage() {
  const queryClient = useQueryClient()
  const {
    workspaces,
    isLoading,
    isError,
    error,
    refetchWorkspaces,
    activeWorkspace,
    activeWorkspaceId,
    setActiveWorkspaceId,
    myRole,
    canManage,
  } = useWorkspace()

  const [createOpen, setCreateOpen] = useState(false)
  const [editOpen, setEditOpen] = useState(false)

  const walletQuery = useQuery({
    queryKey: consoleQueryKeys.workspaces.wallet(activeWorkspaceId),
    queryFn: () => consoleApi.getWallet(activeWorkspaceId),
    enabled: Boolean(activeWorkspaceId),
  })

  const projectsQuery = useQuery({
    queryKey: consoleQueryKeys.workspaces.projects(activeWorkspaceId),
    queryFn: () => consoleApi.listProjects(activeWorkspaceId),
    enabled: Boolean(activeWorkspaceId),
  })

  const membersQuery = useQuery({
    queryKey: consoleQueryKeys.workspaces.members(activeWorkspaceId),
    queryFn: () => consoleApi.listMembers(activeWorkspaceId),
    enabled: Boolean(activeWorkspaceId),
  })

  const modelsQuery = useQuery({
    queryKey: consoleQueryKeys.models.all,
    queryFn: () => consoleApi.listModels(),
  })

  if (isLoading) {
    return (
      <div className="space-y-6">
        <Skeleton className="h-10 w-64 rounded-[12px]" />
        <Skeleton className="h-44 w-full rounded-[20px]" />
        <div className="grid gap-4 sm:grid-cols-3">
          <Skeleton className="h-32 rounded-[20px]" />
          <Skeleton className="h-32 rounded-[20px]" />
          <Skeleton className="h-32 rounded-[20px]" />
        </div>
      </div>
    )
  }

  if (isError) {
    return <QueryErrorCard error={error} onRetry={() => void refetchWorkspaces()} />
  }

  if (!activeWorkspace || workspaces.length === 0) {
    return (
      <div className="space-y-6">
        <PageHeader
          title="概览与钱包"
          subtitle="创建你的第一个工作区以管理项目 API Key、预算钱包与模型调用。"
        />
        <Card>
          <CardContent className="p-0">
            <EmptyState
              icon={<Building2 />}
              title="尚未加入任何工作区"
              description="你可以立即创建一个归属于自己的工作区，或联系工作区管理员将你邀请加入。"
              action={
                <Button type="button" onClick={() => setCreateOpen(true)}>
                  <Plus className="size-4" />
                  新建首个工作区
                </Button>
              }
            />
          </CardContent>
        </Card>
        <CreateWorkspaceModal
          open={createOpen}
          onOpenChange={setCreateOpen}
          onCreated={(ws) => {
            void queryClient.invalidateQueries({ queryKey: consoleQueryKeys.workspaces.all })
            setActiveWorkspaceId(ws.id)
          }}
        />
      </div>
    )
  }

  const wsStatus = formatWorkspaceStatus(activeWorkspace.status)
  const roleMeta = myRole ? formatMemberRole(myRole) : null
  const wallet = walletQuery.data
  const walletNotFound =
    walletQuery.isError && walletQuery.error instanceof ApiError && walletQuery.error.status === 404

  return (
    <div className="space-y-6">
      <PageHeader
        title={activeWorkspace.name}
        subtitle={`唯一标识 ${activeWorkspace.slug} · ${activeWorkspace.zdr_enabled ? '零数据留存 (ZDR) 已开启，仅支持运营侧变更' : '标准 90 天留存策略'}`}
        badge={
          <div className="flex flex-wrap items-center gap-1.5">
            <StatusBadge label={wsStatus.label} tone={wsStatus.tone} />
            {activeWorkspace.zdr_enabled ? (
              <StatusBadge label="ZDR 隐私模式" tone="default" />
            ) : null}
            {roleMeta ? <StatusBadge label={`我的角色：${roleMeta.label}`} tone={roleMeta.tone} /> : null}
          </div>
        }
        actions={
          canManage ? (
            <Button type="button" variant="outline" onClick={() => setEditOpen(true)}>
              <Pencil className="size-4" strokeWidth={1.75} />
              编辑工作区资料
            </Button>
          ) : null
        }
      />

      {!canManage ? (
        <ReadonlyNotice
          title="当前以普通成员 (member) 身份浏览此工作区"
          description="你可以查看工作区余额、脱敏请求日志与可用模型目录；修改工作区资料、管理项目/API Key 或成员需要 admin 或 owner 权限。"
        />
      ) : null}

      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Wallet className="size-4 text-(--accent-text)" strokeWidth={1.75} />
              <CardTitle>工作区预付钱包</CardTitle>
            </div>
            {wallet ? (
              <StatusBadge
                label={formatWalletStatus(wallet.status).label}
                tone={formatWalletStatus(wallet.status).tone}
              />
            ) : null}
          </div>
          <CardDescription>
            高精度 10⁻⁸ 账户余额视图；如需充值或额度调整，请联系平台运营人员。
          </CardDescription>
        </CardHeader>
        <CardContent>
          {walletQuery.isLoading ? (
            <Skeleton className="h-20 w-full rounded-[14px]" />
          ) : walletNotFound ? (
            <EmptyState
              icon={<Wallet />}
              title="尚未开通结算钱包"
              description="当前工作区还没有关联的钱包账户；请联系平台管理员为该工作区开立钱包后发起请求。"
            />
          ) : walletQuery.isError ? (
            <QueryErrorCard error={walletQuery.error} onRetry={() => void walletQuery.refetch()} />
          ) : wallet ? (
            <div className="flex flex-wrap items-end justify-between gap-6">
              <div>
                <div className="text-xs font-medium text-muted-foreground">
                  可用余额 ({wallet.currency})
                </div>
                <div className="mt-1 font-mono text-3xl font-bold tracking-tight tabular-nums text-foreground">
                  {formatCurrencyAmount(wallet.balance, wallet.currency, {
                    minDecimals: 2,
                    maxDecimals: 8,
                  })}
                </div>
              </div>
              <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-xs sm:flex sm:items-center sm:gap-8">
                <div>
                  <dt className="text-muted-foreground">结算货币</dt>
                  <dd className="mt-0.5 font-mono font-medium text-foreground">{wallet.currency}</dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">账本版本</dt>
                  <dd className="mt-0.5 font-mono tabular-nums text-foreground">v{wallet.version}</dd>
                </div>
                <div className="col-span-2 sm:col-span-1">
                  <dt className="text-muted-foreground">最近校准时间</dt>
                  <dd className="mt-0.5 tabular-nums text-foreground">
                    {formatLocalDateTime(wallet.updated_at)}
                  </dd>
                </div>
              </dl>
            </div>
          ) : null}
        </CardContent>
      </Card>

      <div className="grid gap-4 sm:grid-cols-3">
        <Card>
          <CardHeader className="pb-2">
            <div className="flex items-center justify-between">
              <CardTitle className="text-[15px]">项目与密钥</CardTitle>
              <FolderKanban className="size-4 text-muted-foreground" strokeWidth={1.75} />
            </div>
            <CardDescription>按业务环境隔离 API Key</CardDescription>
          </CardHeader>
          <CardContent className="flex items-end justify-between">
            <div className="text-2xl font-bold tabular-nums text-foreground">
              {projectsQuery.isLoading ? '…' : (projectsQuery.data?.length ?? 0)}
            </div>
            <Link to="/projects">
              <Button type="button" variant="ghost" size="sm">
                进入管理
                <ArrowRight className="size-3.5" />
              </Button>
            </Link>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <div className="flex items-center justify-between">
              <CardTitle className="text-[15px]">工作区成员</CardTitle>
              <Users className="size-4 text-muted-foreground" strokeWidth={1.75} />
            </div>
            <CardDescription>协同开发与最小权限控制</CardDescription>
          </CardHeader>
          <CardContent className="flex items-end justify-between">
            <div className="text-2xl font-bold tabular-nums text-foreground">
              {membersQuery.isLoading ? '…' : (membersQuery.data?.length ?? 0)}
            </div>
            <Link to="/members">
              <Button type="button" variant="ghost" size="sm">
                查看成员
                <ArrowRight className="size-3.5" />
              </Button>
            </Link>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <div className="flex items-center justify-between">
              <CardTitle className="text-[15px]">可用模型能力</CardTitle>
              <Sparkles className="size-4 text-muted-foreground" strokeWidth={1.75} />
            </div>
            <CardDescription>平台当前激活开放的路由模型</CardDescription>
          </CardHeader>
          <CardContent className="flex items-end justify-between">
            <div className="text-2xl font-bold tabular-nums text-foreground">
              {modelsQuery.isLoading ? '…' : (modelsQuery.data?.length ?? 0)}
            </div>
            <Link to="/models">
              <Button type="button" variant="ghost" size="sm">
                浏览目录
                <ArrowRight className="size-3.5" />
              </Button>
            </Link>
          </CardContent>
        </Card>
      </div>

      {activeWorkspace.zdr_enabled ? (
        <div
          role="status"
          className="flex items-start gap-3 rounded-[16px] bg-(--status-info-bg) px-4 py-3.5 text-xs text-(--status-info-fg)"
        >
          <ShieldCheck className="mt-0.5 size-4 shrink-0" strokeWidth={1.75} aria-hidden="true" />
          <div className="space-y-0.5">
            <div className="font-semibold">当前工作区启用了 ZDR (Zero Data Retention) 合规模式</div>
            <div className="opacity-90">
              常规网关请求仅记录脱敏用量账务指标，默认执行最短留存周期；如确需变更为标准留存，请工单联系运营管理员。
            </div>
          </div>
        </div>
      ) : null}

      <DiagnosticSection
        fields={[
          { label: 'Workspace ID', value: activeWorkspace.id },
          { label: 'Workspace ID (简写)', value: middleTruncate(activeWorkspace.id, 10, 6) },
          { label: 'Wallet ID', value: wallet?.id },
          { label: '创建时间', value: formatLocalDateTime(activeWorkspace.created_at) },
          { label: '更新时间', value: formatLocalDateTime(activeWorkspace.updated_at) },
        ]}
        rawJson={{ workspace: activeWorkspace, wallet: wallet ?? null }}
      />

      <EditWorkspaceModal
        workspace={activeWorkspace}
        open={editOpen}
        onOpenChange={setEditOpen}
      />
    </div>
  )
}

function CreateWorkspaceModal({
  open,
  onOpenChange,
  onCreated,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (ws: WorkspaceDTO) => void
}) {
  const [name, setName] = useState('')
  const [slug, setSlug] = useState('')

  const mutation = useMutation({
    mutationFn: () => consoleApi.createWorkspace({ name: name.trim(), slug: slug.trim() }),
    onSuccess: (created) => {
      toast.success(`已创建工作区「${created.name}」`)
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
          <DialogTitle>新建工作区</DialogTitle>
          <DialogDescription>创建后你会自动成为工作区 Owner。</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (!name.trim() || !slug.trim()) {
              toast.error('请填写工作区名称和 Slug')
              return
            }
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <FormField htmlFor="ov-create-ws-name" label="工作区名称" required>
            <Input
              id="ov-create-ws-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </FormField>
          <FormField htmlFor="ov-create-ws-slug" label="Slug" required>
            <Input
              id="ov-create-ws-slug"
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
            />
          </FormField>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '创建中…' : '确认创建'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function EditWorkspaceModal({
  workspace,
  open,
  onOpenChange,
}: {
  workspace: WorkspaceDTO
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[420px]">
        <DialogHeader>
          <DialogTitle>编辑工作区资料</DialogTitle>
          <DialogDescription>
            修改名称与 Slug；工作区状态与 ZDR 留存等级仅平台运营控制面可修改。
          </DialogDescription>
        </DialogHeader>
        {open ? (
          <EditWorkspaceFormInner
            key={`${workspace.id}-${workspace.updated_at}`}
            workspace={workspace}
            onClose={() => onOpenChange(false)}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function EditWorkspaceFormInner({
  workspace,
  onClose,
}: {
  workspace: WorkspaceDTO
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState(workspace.name)
  const [slug, setSlug] = useState(workspace.slug)

  const mutation = useMutation({
    mutationFn: () =>
      consoleApi.updateWorkspace(workspace.id, {
        name: name.trim(),
        slug: slug.trim(),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: consoleQueryKeys.workspaces.all })
      void queryClient.invalidateQueries({
        queryKey: consoleQueryKeys.workspaces.detail(workspace.id),
      })
      toast.success('工作区资料已更新')
      onClose()
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        if (!name.trim() || !slug.trim()) {
          toast.error('工作区名称与 Slug 不能为空')
          return
        }
        mutation.mutate()
      }}
      className="space-y-4"
    >
      <FormField htmlFor="edit-ws-name" label="工作区名称" required>
        <Input id="edit-ws-name" value={name} onChange={(e) => setName(e.target.value)} />
      </FormField>
      <FormField htmlFor="edit-ws-slug" label="Slug" required>
        <Input id="edit-ws-slug" value={slug} onChange={(e) => setSlug(e.target.value)} />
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
