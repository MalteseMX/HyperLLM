import { useMemo, useState } from 'react'
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Coins,
  Cpu,
  KeyRound,
  Loader2,
  Pencil,
  Plus,
  ShieldCheck,
  Trash2,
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
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  UnsavedChangesDialog,
  formatCatalogStatus,
  formatCurrencyAmount,
  formatLocalDateTime,
  formatProtocol,
  fromDatetimeLocalToUtcIso,
  getErrorMessage,
  isValidMoneyInput,
  listEnabledCapabilities,
  middleTruncate,
  toDatetimeLocalInput,
  useUnsavedGuard,
  useUrlFilters,
} from '@hyperllm/shared'
import { CapabilitiesEditor } from '@/components/catalog/capabilities-editor'
import { adminApi } from '@/lib/api/admin'
import { adminQueryKeys } from '@/lib/api/query-keys'
import type {
  CatalogStatus,
  DownstreamModelDTO,
  ModelGroupDTO,
  PriceScope,
  PriceVersionDTO,
  ProtocolType,
  ProviderDTO,
  ProviderModelDTO,
} from '@/lib/types/admin'

const PAGE_SIZE = 50
const FILTER_DEFAULTS = {
  tab: 'providers',
  scope: 'downstream',
  target_id: '',
  offset: '0',
}

type ProvidersTab = 'providers' | 'prices'

export function ProvidersPage() {
  const queryClient = useQueryClient()
  const { values: filters, setFilters } = useUrlFilters(FILTER_DEFAULTS)

  const activeTab: ProvidersTab = filters.tab === 'prices' ? 'prices' : 'providers'
  const offset = Math.max(0, Number.parseInt(filters.offset, 10) || 0)

  const [createOpen, setCreateOpen] = useState(false)
  const [selectedProviderId, setSelectedProviderId] = useState<string | null>(null)
  const [detailDirty, setDetailDirty] = useState(false)
  const [createPriceOpen, setCreatePriceOpen] = useState(false)

  const blocker = useUnsavedGuard(detailDirty)

  const providersQuery = useQuery({
    queryKey: adminQueryKeys.catalog.providers(offset, PAGE_SIZE),
    queryFn: () => adminApi.listProviders({ limit: PAGE_SIZE, offset }),
  })

  const items = providersQuery.data?.items ?? []

  return (
    <div className="space-y-6">
      <PageHeader
        title="供应商与价格"
        subtitle="维护上游接入商、加密 API 凭据、上游模型能力清单，以及 10⁻⁸ 精度多维定价版本。"
        actions={
          <div className="flex flex-wrap items-center gap-2.5">
            <SegmentedControl
              ariaLabel="供应商与价格模块切换"
              value={activeTab}
              onValueChange={(next) => setFilters({ tab: next, offset: '0' })}
              options={[
                { value: 'providers', label: '供应商与凭据' },
                { value: 'prices', label: '价格版本 (10⁻⁸)' },
              ]}
            />
            {activeTab === 'providers' ? (
              <Button type="button" onClick={() => setCreateOpen(true)}>
                <Plus className="size-4" strokeWidth={1.75} />
                新建供应商
              </Button>
            ) : null}
          </div>
        }
      />

      {activeTab === 'providers' ? (
        <>
          {providersQuery.isError ? (
            <QueryErrorCard error={providersQuery.error} onRetry={() => void providersQuery.refetch()} />
          ) : (
            <Card>
              <CardHeader>
                <CardTitle>上游供应商目录</CardTitle>
                <CardDescription>
                  点击任意供应商可打开右侧抽屉，配置独立凭据、修改协议地址并管理下属 ProviderModel。
                </CardDescription>
              </CardHeader>
              <CardContent className="p-0">
                {providersQuery.isLoading ? (
                  <div className="space-y-3 p-6">
                    <Skeleton className="h-10 w-full rounded-[10px]" />
                    <Skeleton className="h-10 w-full rounded-[10px]" />
                    <Skeleton className="h-10 w-full rounded-[10px]" />
                  </div>
                ) : items.length === 0 ? (
                  <EmptyState
                    icon={<Cpu />}
                    title="暂无上游供应商"
                    description="先添加如 OpenAI、Anthropic 或自定义兼容网关等上游供应商，再录入其上游模型与路由。"
                    action={
                      <Button type="button" onClick={() => setCreateOpen(true)}>
                        <Plus className="size-4" />
                        新建供应商
                      </Button>
                    }
                  />
                ) : (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>供应商名称</TableHead>
                        <TableHead>Base URL</TableHead>
                        <TableHead>凭据状态</TableHead>
                        <TableHead>目录状态</TableHead>
                        <TableHead>更新时间</TableHead>
                        <TableHead className="text-right">操作</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {items.map((provider) => {
                        const statusMeta = formatCatalogStatus(provider.status)
                        return (
                          <TableRow
                            key={provider.id}
                            className="cursor-pointer"
                            onClick={() => setSelectedProviderId(provider.id)}
                          >
                            <TableCell className="font-medium text-foreground">
                              {provider.name}
                            </TableCell>
                            <TableCell className="font-mono text-xs text-muted-foreground">
                              {provider.base_url}
                            </TableCell>
                            <TableCell>
                              <StatusBadge
                                label={provider.has_credential ? '已配置密钥' : '未配置'}
                                tone={provider.has_credential ? 'success' : 'warning'}
                              />
                            </TableCell>
                            <TableCell>
                              <StatusBadge label={statusMeta.label} tone={statusMeta.tone} />
                            </TableCell>
                            <TableCell className="text-xs tabular-nums text-muted-foreground">
                              {formatLocalDateTime(provider.updated_at)}
                            </TableCell>
                            <TableCell className="text-right">
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                onClick={(e) => {
                                  e.stopPropagation()
                                  setSelectedProviderId(provider.id)
                                }}
                              >
                                管理详情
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
          )}

          <PaginationBar
            offset={offset}
            limit={PAGE_SIZE}
            hasMore={providersQuery.data?.has_more ?? false}
            isFetching={providersQuery.isFetching}
            onOffsetChange={(nextOffset) => setFilters({ offset: String(nextOffset) })}
          />
        </>
      ) : (
        <PriceVersionsPanel
          scope={filters.scope === 'provider' ? 'provider' : 'downstream'}
          targetId={filters.target_id}
          createOpen={createPriceOpen}
          onOpenCreate={setCreatePriceOpen}
          onChangeScope={(nextScope) => setFilters({ scope: nextScope, target_id: '' })}
          onChangeTarget={(nextTargetId) => setFilters({ target_id: nextTargetId })}
        />
      )}

      <CreateProviderDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        onCreated={(created) => {
          void queryClient.invalidateQueries({ queryKey: adminQueryKeys.catalog.providersAll })
          setSelectedProviderId(created.id)
        }}
      />

      <ProviderDetailSheet
        providerId={selectedProviderId}
        onClose={() => {
          setSelectedProviderId(null)
          setDetailDirty(false)
        }}
        onDirtyChange={setDetailDirty}
        onInspectPrice={(providerModelId) => {
          setSelectedProviderId(null)
          setDetailDirty(false)
          setFilters({
            tab: 'prices',
            scope: 'provider',
            target_id: providerModelId,
          })
        }}
      />

      <UnsavedChangesDialog blocker={blocker} />
    </div>
  )
}

function CreateProviderDialog({
  open,
  onOpenChange,
  onCreated,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (provider: ProviderDTO) => void
}) {
  const [name, setName] = useState('')
  const [baseUrl, setBaseUrl] = useState('')
  const [credential, setCredential] = useState('')
  const [nameError, setNameError] = useState('')
  const [urlError, setUrlError] = useState('')

  const mutation = useMutation({
    mutationFn: () =>
      adminApi.createProvider({
        name: name.trim(),
        base_url: baseUrl.trim(),
        credential: credential.trim() ? credential.trim() : null,
      }),
    onSuccess: (created) => {
      toast.success(`已创建供应商 ${created.name}`)
      setName('')
      setBaseUrl('')
      setCredential('')
      setNameError('')
      setUrlError('')
      onOpenChange(false)
      onCreated(created)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const handleOpenChange = (next: boolean) => {
    if (!next) {
      setName('')
      setBaseUrl('')
      setCredential('')
      setNameError('')
      setUrlError('')
    }
    onOpenChange(next)
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    const cleanName = name.trim()
    const cleanUrl = baseUrl.trim()
    setNameError(cleanName ? '' : '请输入供应商名称')
    let validUrl = true
    if (!cleanUrl) {
      setUrlError('请输入 Base URL')
      validUrl = false
    } else {
      try {
        const parsed = new URL(cleanUrl)
        if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
          setUrlError('Base URL 必须以 http:// 或 https:// 开头')
          validUrl = false
        } else {
          setUrlError('')
        }
      } catch {
        setUrlError('请输入合法的完整 URL（含 http:// 或 https://）')
        validUrl = false
      }
    }
    if (!cleanName || !validUrl) return
    mutation.mutate()
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="sm:max-w-[460px]">
        <DialogHeader>
          <DialogTitle>新建上游供应商</DialogTitle>
          <DialogDescription>
            服务端会自动规范化 Base URL（去除尾部斜杠与冗余的 /v1）。API 凭据可稍后在详情抽屉单独写入。
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit} className="space-y-4">
          <FormField htmlFor="create-provider-name" label="供应商名称" required error={nameError}>
            <Input
              id="create-provider-name"
              placeholder="例如 openai-primary 或 anthropic-us"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </FormField>
          <FormField
            htmlFor="create-provider-url"
            label="Base URL"
            required
            hint="系统将自动规范化路径；请填写完整协议与主机名，例如 https://api.openai.com"
            error={urlError}
          >
            <Input
              id="create-provider-url"
              type="url"
              placeholder="https://api.openai.com"
              value={baseUrl}
              onChange={(e) => setBaseUrl(e.target.value)}
            />
          </FormField>
          <FormField
            htmlFor="create-provider-cred"
            label="初始 API 凭据（可选）"
            hint="密文落库存储；保存后页面仅显示“已配置密钥”状态，不会明文回显。"
          >
            <Input
              id="create-provider-cred"
              type="password"
              autoComplete="new-password"
              placeholder="sk-..."
              value={credential}
              onChange={(e) => setCredential(e.target.value)}
            />
          </FormField>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => handleOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? (
                <>
                  <Loader2 className="size-4 animate-spin" />
                  创建中…
                </>
              ) : (
                '创建供应商'
              )}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function ProviderDetailSheet({
  providerId,
  onClose,
  onDirtyChange,
  onInspectPrice,
}: {
  providerId: string | null
  onClose: () => void
  onDirtyChange: (dirty: boolean) => void
  onInspectPrice: (providerModelId: string) => void
}) {
  const providerQuery = useQuery({
    queryKey: adminQueryKeys.catalog.providerDetail(providerId ?? ''),
    queryFn: () => adminApi.getProvider(providerId ?? ''),
    enabled: Boolean(providerId),
  })

  return (
    <Sheet
      open={Boolean(providerId)}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <SheetContent className="flex flex-col sm:max-w-2xl">
        <SheetHeader>
          <SheetTitle>{providerQuery.data?.name ?? '供应商详情'}</SheetTitle>
          <SheetDescription className="font-mono text-xs">
            {providerId ? `Provider ID: ${middleTruncate(providerId, 12, 8)}` : ''}
          </SheetDescription>
        </SheetHeader>

        <div className="flex-1 overflow-y-auto px-6 py-4">
          {providerQuery.isLoading ? (
            <div className="space-y-4">
              <Skeleton className="h-32 w-full rounded-[16px]" />
              <Skeleton className="h-28 w-full rounded-[16px]" />
              <Skeleton className="h-44 w-full rounded-[16px]" />
            </div>
          ) : providerQuery.isError ? (
            <QueryErrorCard error={providerQuery.error} onRetry={() => void providerQuery.refetch()} />
          ) : providerQuery.data ? (
            <ProviderDetailBody
              key={`${providerQuery.data.id}-${providerQuery.data.updated_at}`}
              provider={providerQuery.data}
              onDirtyChange={onDirtyChange}
              onInspectPrice={onInspectPrice}
            />
          ) : null}
        </div>
      </SheetContent>
    </Sheet>
  )
}

function ProviderDetailBody({
  provider,
  onDirtyChange,
  onInspectPrice,
}: {
  provider: ProviderDTO
  onDirtyChange: (dirty: boolean) => void
  onInspectPrice: (providerModelId: string) => void
}) {
  const queryClient = useQueryClient()

  const [name, setName] = useState(provider.name)
  const [baseUrl, setBaseUrl] = useState(provider.base_url)
  const [status, setStatus] = useState<CatalogStatus>(provider.status)
  const [newCredential, setNewCredential] = useState('')
  const [confirmDeleteCredOpen, setConfirmDeleteCredOpen] = useState(false)
  const [pmDialogState, setPmDialogState] = useState<
    { mode: 'create' } | { mode: 'edit'; modelId: string } | null
  >(null)

  const dirty =
    name !== provider.name ||
    baseUrl !== provider.base_url ||
    status !== provider.status ||
    newCredential.trim().length > 0

  const modelsQuery = useQuery({
    queryKey: adminQueryKeys.catalog.providerModels(provider.id),
    queryFn: () => adminApi.listProviderModels(provider.id),
  })

  const refreshProvider = () => {
    void queryClient.invalidateQueries({ queryKey: adminQueryKeys.catalog.providersAll })
    void queryClient.invalidateQueries({ queryKey: adminQueryKeys.catalog.providerDetail(provider.id) })
  }

  const updateMutation = useMutation({
    mutationFn: () =>
      adminApi.updateProvider(provider.id, {
        name: name.trim(),
        base_url: baseUrl.trim(),
        status,
      }),
    onSuccess: () => {
      onDirtyChange(false)
      refreshProvider()
      toast.success('供应商基本配置已更新')
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const putCredentialMutation = useMutation({
    mutationFn: () => adminApi.putProviderCredential(provider.id, newCredential.trim()),
    onSuccess: () => {
      setNewCredential('')
      onDirtyChange(false)
      refreshProvider()
      toast.success('供应商加密凭据已写入/轮换')
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const deleteCredentialMutation = useMutation({
    mutationFn: () => adminApi.deleteProviderCredential(provider.id),
    onSuccess: () => {
      setConfirmDeleteCredOpen(false)
      refreshProvider()
      toast.success('供应商凭据已清空')
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const handleSaveBasic = (e: React.FormEvent) => {
    e.preventDefault()
    if (!name.trim() || !baseUrl.trim()) {
      toast.error('供应商名称与 Base URL 不能为空')
      return
    }
    updateMutation.mutate()
  }

  return (
    <div className="space-y-5">
      <Card className="bg-(--bg-grouped) shadow-none dark:shadow-none">
        <CardHeader className="pb-3">
          <CardTitle className="text-[15px]">基本信息与接入点</CardTitle>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSaveBasic} className="space-y-3.5">
            <FormField htmlFor="edit-provider-name" label="供应商名称" required>
              <Input
                id="edit-provider-name"
                value={name}
                onChange={(e) => {
                  setName(e.target.value)
                  onDirtyChange(true)
                }}
              />
            </FormField>
            <FormField
              htmlFor="edit-provider-url"
              label="Base URL"
              required
              hint="服务端会自动去掉末尾 / 与 /v1 后缀。"
            >
              <Input
                id="edit-provider-url"
                value={baseUrl}
                onChange={(e) => {
                  setBaseUrl(e.target.value)
                  onDirtyChange(true)
                }}
              />
            </FormField>
            <FormField htmlFor="edit-provider-status" label="目录状态">
              <Select
                value={status}
                onValueChange={(next) => {
                  if (next) {
                    setStatus(next as CatalogStatus)
                    onDirtyChange(true)
                  }
                }}
              >
                <SelectTrigger id="edit-provider-status">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="active">启用 (active)</SelectItem>
                  <SelectItem value="disabled">已停用 (disabled)</SelectItem>
                  <SelectItem value="archived">已归档 (archived)</SelectItem>
                </SelectContent>
              </Select>
            </FormField>
            <div className="flex justify-end">
              <Button type="submit" disabled={!dirty || updateMutation.isPending}>
                {updateMutation.isPending ? '保存中…' : '保存基本信息'}
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>

      <Card className="bg-(--bg-grouped) shadow-none dark:shadow-none">
        <CardHeader className="pb-3">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <KeyRound className="size-4 text-(--accent-text)" strokeWidth={1.75} />
              <CardTitle className="text-[15px]">API 凭据管理</CardTitle>
            </div>
            <StatusBadge
              label={provider.has_credential ? '已配置密钥' : '未配置密钥'}
              tone={provider.has_credential ? 'success' : 'warning'}
            />
          </div>
          <CardDescription>
            遵循最小可见原则，系统从不向前端回传已存储的凭据明文；仅支持写入轮换或整体清空。
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          <div className="flex flex-col gap-2 sm:flex-row">
            <Input
              type="password"
              autoComplete="new-password"
              placeholder={provider.has_credential ? '输入新密钥以覆盖轮换…' : '输入上游 API Key…'}
              value={newCredential}
              onChange={(e) => {
                setNewCredential(e.target.value)
                onDirtyChange(e.target.value.trim().length > 0)
              }}
            />
            <Button
              type="button"
              disabled={!newCredential.trim() || putCredentialMutation.isPending}
              onClick={() => putCredentialMutation.mutate()}
            >
              <ShieldCheck className="size-4" />
              {putCredentialMutation.isPending ? '写入中…' : provider.has_credential ? '轮换密钥' : '写入密钥'}
            </Button>
            {provider.has_credential ? (
              <Button
                type="button"
                variant="destructive"
                disabled={deleteCredentialMutation.isPending}
                onClick={() => setConfirmDeleteCredOpen(true)}
              >
                <Trash2 className="size-4" />
                清空
              </Button>
            ) : null}
          </div>
        </CardContent>
      </Card>

      <Card className="bg-(--bg-grouped) shadow-none dark:shadow-none">
        <CardHeader className="pb-3">
          <div className="flex items-center justify-between gap-2">
            <div>
              <CardTitle className="text-[15px]">上游模型 (ProviderModel)</CardTitle>
              <CardDescription>声明该供应商实际承接的上游模型名、协议与能力支持矩阵。</CardDescription>
            </div>
            <Button type="button" size="sm" onClick={() => setPmDialogState({ mode: 'create' })}>
              <Plus className="size-3.5" />
              添加模型
            </Button>
          </div>
        </CardHeader>
        <CardContent className="p-0">
          {modelsQuery.isLoading ? (
            <div className="space-y-2 p-4">
              <Skeleton className="h-9 w-full rounded-[10px]" />
              <Skeleton className="h-9 w-full rounded-[10px]" />
            </div>
          ) : modelsQuery.isError ? (
            <div className="p-4">
              <QueryErrorCard error={modelsQuery.error} onRetry={() => void modelsQuery.refetch()} />
            </div>
          ) : (modelsQuery.data?.length ?? 0) === 0 ? (
            <div className="px-4 py-8 text-center text-xs text-muted-foreground">
              尚未添加上游模型，点击右上角“添加模型”即可声明并绑定路由。
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>上游模型</TableHead>
                  <TableHead>协议</TableHead>
                  <TableHead>能力</TableHead>
                  <TableHead>状态</TableHead>
                  <TableHead className="text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {modelsQuery.data?.map((pm) => {
                  const protoMeta = formatProtocol(pm.protocol)
                  const statusMeta = formatCatalogStatus(pm.status)
                  const capCount = listEnabledCapabilities(pm.capabilities).length
                  return (
                    <TableRow key={pm.id}>
                      <TableCell className="font-mono text-xs font-medium text-foreground">
                        {pm.upstream_model}
                      </TableCell>
                      <TableCell>
                        <StatusBadge label={protoMeta.label} tone={protoMeta.tone} />
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground tabular-nums">
                        {capCount} 项启用
                      </TableCell>
                      <TableCell>
                        <StatusBadge label={statusMeta.label} tone={statusMeta.tone} />
                      </TableCell>
                      <TableCell className="space-x-1 text-right">
                        <Button
                          type="button"
                          variant="ghost"
                          size="xs"
                          onClick={() => onInspectPrice(pm.id)}
                        >
                          <Coins className="size-3.5" />
                          成本价
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="xs"
                          onClick={() => setPmDialogState({ mode: 'edit', modelId: pm.id })}
                        >
                          <Pencil className="size-3.5" />
                          编辑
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

      <DiagnosticSection
        fields={[
          { label: 'Provider ID', value: provider.id },
          { label: '创建时间', value: formatLocalDateTime(provider.created_at) },
          { label: '更新时间', value: formatLocalDateTime(provider.updated_at) },
        ]}
        rawJson={provider}
      />

      <ConfirmDialog
        open={confirmDeleteCredOpen}
        onOpenChange={setConfirmDeleteCredOpen}
        title="清空此供应商的 API 凭据？"
        description={`清空后，所有路由到「${provider.name}」的网关转发请求将因缺少凭据而无法鉴权，请谨慎确认。`}
        confirmLabel="确认清空"
        loading={deleteCredentialMutation.isPending}
        onConfirm={() => deleteCredentialMutation.mutate()}
      />

      <ProviderModelDialog
        providerId={provider.id}
        state={pmDialogState}
        onClose={() => setPmDialogState(null)}
      />
    </div>
  )
}

function ProviderModelDialog({
  providerId,
  state,
  onClose,
}: {
  providerId: string
  state: { mode: 'create' } | { mode: 'edit'; modelId: string } | null
  onClose: () => void
}) {
  const editModelId = state?.mode === 'edit' ? state.modelId : null

  const detailQuery = useQuery({
    queryKey: adminQueryKeys.catalog.providerModelDetail(editModelId ?? ''),
    queryFn: () => adminApi.getProviderModel(editModelId ?? ''),
    enabled: Boolean(editModelId),
  })

  return (
    <Dialog
      open={Boolean(state)}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{state?.mode === 'edit' ? '编辑上游模型' : '新增上游模型'}</DialogTitle>
          <DialogDescription>
            声明上游真实接受的 model 字符串、协议类型以及网关可安全透传/降级的能力集。
          </DialogDescription>
        </DialogHeader>

        {state?.mode === 'edit' ? (
          detailQuery.isLoading ? (
            <div className="space-y-3 py-4">
              <Skeleton className="h-10 w-full rounded-[10px]" />
              <Skeleton className="h-44 w-full rounded-[16px]" />
            </div>
          ) : detailQuery.isError ? (
            <QueryErrorCard error={detailQuery.error} onRetry={() => void detailQuery.refetch()} />
          ) : detailQuery.data ? (
            <ProviderModelFormInner
              key={`${detailQuery.data.id}-${detailQuery.data.updated_at}`}
              mode="edit"
              providerId={providerId}
              initial={detailQuery.data}
              onClose={onClose}
            />
          ) : null
        ) : state?.mode === 'create' ? (
          <ProviderModelFormInner
            key="create-pm"
            mode="create"
            providerId={providerId}
            onClose={onClose}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function ProviderModelFormInner({
  mode,
  providerId,
  initial,
  onClose,
}: {
  mode: 'create' | 'edit'
  providerId: string
  initial?: ProviderModelDTO
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [upstreamModel, setUpstreamModel] = useState(initial?.upstream_model ?? '')
  const [protocol, setProtocol] = useState<ProtocolType>(initial?.protocol ?? 'openai_chat')
  const [status, setStatus] = useState<CatalogStatus>(initial?.status ?? 'active')
  const [capabilities, setCapabilities] = useState<Record<string, boolean>>(
    initial?.capabilities ?? { text: true, streaming: true, usage: true },
  )

  const mutation = useMutation({
    mutationFn: () => {
      if (mode === 'create') {
        return adminApi.createProviderModel(providerId, {
          upstream_model: upstreamModel.trim(),
          protocol,
          capabilities,
        })
      }
      return adminApi.updateProviderModel(initial!.id, {
        upstream_model: upstreamModel.trim(),
        protocol,
        status,
        capabilities,
      })
    },
    onSuccess: (saved) => {
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.catalog.providerModels(providerId),
      })
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.catalog.providerModelDetail(saved.id),
      })
      toast.success(mode === 'create' ? '已添加上游模型' : '已更新上游模型配置')
      onClose()
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (!upstreamModel.trim()) {
      toast.error('请填写上游模型名')
      return
    }
    mutation.mutate()
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-2">
        <FormField htmlFor="pm-upstream-model" label="上游模型名 (upstream_model)" required>
          <Input
            id="pm-upstream-model"
            placeholder="例如 gpt-4o 或 claude-3-7-sonnet-20250219"
            value={upstreamModel}
            onChange={(e) => setUpstreamModel(e.target.value)}
          />
        </FormField>

        <FormField htmlFor="pm-protocol" label="出站协议 (protocol)" required>
          <Select
            value={protocol}
            onValueChange={(next) => {
              if (next) setProtocol(next as ProtocolType)
            }}
          >
            <SelectTrigger id="pm-protocol">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="openai_chat">OpenAI Chat Completions</SelectItem>
              <SelectItem value="openai_responses">OpenAI Responses API</SelectItem>
              <SelectItem value="anthropic_messages">Anthropic Messages</SelectItem>
            </SelectContent>
          </Select>
        </FormField>
      </div>

      {mode === 'edit' ? (
        <FormField htmlFor="pm-status" label="模型状态">
          <Select
            value={status}
            onValueChange={(next) => {
              if (next) setStatus(next as CatalogStatus)
            }}
          >
            <SelectTrigger id="pm-status">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="active">启用 (active)</SelectItem>
              <SelectItem value="disabled">已停用 (disabled)</SelectItem>
              <SelectItem value="archived">已归档 (archived)</SelectItem>
            </SelectContent>
          </Select>
        </FormField>
      ) : null}

      <div className="space-y-1.5">
        <div className="text-[13px] font-medium text-foreground">协议能力支持矩阵 (19 项)</div>
        <CapabilitiesEditor value={capabilities} onChange={setCapabilities} />
      </div>

      {initial ? (
        <DiagnosticSection
          fields={[{ label: 'ProviderModel ID', value: initial.id }]}
          rawJson={initial}
        />
      ) : null}

      <DialogFooter>
        <Button type="button" variant="outline" onClick={onClose}>
          取消
        </Button>
        <Button type="submit" disabled={mutation.isPending}>
          {mutation.isPending ? '保存中…' : mode === 'create' ? '添加上游模型' : '保存修改'}
        </Button>
      </DialogFooter>
    </form>
  )
}

function PriceVersionsPanel({
  scope,
  targetId,
  createOpen,
  onOpenCreate,
  onChangeScope,
  onChangeTarget,
}: {
  scope: PriceScope
  targetId: string
  createOpen: boolean
  onOpenCreate: (open: boolean) => void
  onChangeScope: (scope: PriceScope) => void
  onChangeTarget: (targetId: string) => void
}) {
  const [selectedPriceId, setSelectedPriceId] = useState<string | null>(null)

  const groupsQuery = useQuery({
    queryKey: adminQueryKeys.catalog.modelGroups(0, 100),
    queryFn: () => adminApi.listModelGroups({ limit: 100, offset: 0 }),
    enabled: scope === 'downstream',
  })

  const providersQuery = useQuery({
    queryKey: adminQueryKeys.catalog.providers(0, 100),
    queryFn: () => adminApi.listProviders({ limit: 100, offset: 0 }),
    enabled: scope === 'provider',
  })

  const groupItems = useMemo(() => groupsQuery.data?.items ?? [], [groupsQuery.data?.items])
  const providerItems = useMemo(() => providersQuery.data?.items ?? [], [providersQuery.data?.items])

  const downstreamQueries = useQueries({
    queries:
      scope === 'downstream'
        ? groupItems.map((group: ModelGroupDTO) => ({
            queryKey: adminQueryKeys.catalog.downstreamModels(group.id),
            queryFn: () => adminApi.listDownstreamModels(group.id),
          }))
        : [],
  })

  const providerModelQueries = useQueries({
    queries:
      scope === 'provider'
        ? providerItems.map((provider: ProviderDTO) => ({
            queryKey: adminQueryKeys.catalog.providerModels(provider.id),
            queryFn: () => adminApi.listProviderModels(provider.id),
          }))
        : [],
  })

  const targetOptions = useMemo(() => {
    if (scope === 'downstream') {
      const opts: Array<{ id: string; label: string }> = []
      groupItems.forEach((group, idx) => {
        const list = (downstreamQueries[idx]?.data ?? []) as DownstreamModelDTO[]
        for (const dm of list) {
          opts.push({ id: dm.id, label: `${dm.name} (${group.name})` })
        }
      })
      return opts
    }
    const opts: Array<{ id: string; label: string }> = []
    providerItems.forEach((provider, idx) => {
      const list = (providerModelQueries[idx]?.data ?? []) as ProviderModelDTO[]
      for (const pm of list) {
        opts.push({ id: pm.id, label: `${provider.name} · ${pm.upstream_model} [${pm.protocol}]` })
      }
    })
    return opts
  }, [downstreamQueries, groupItems, providerItems, providerModelQueries, scope])

  const effectiveTargetId = useMemo(() => {
    if (targetId && targetOptions.some((o) => o.id === targetId)) {
      return targetId
    }
    return targetOptions[0]?.id ?? ''
  }, [targetId, targetOptions])

  const selectedTargetLabel =
    targetOptions.find((o) => o.id === effectiveTargetId)?.label ?? effectiveTargetId

  const pricesQuery = useQuery({
    queryKey: adminQueryKeys.catalog.prices(scope, effectiveTargetId),
    queryFn: () => adminApi.listPriceVersions(scope, effectiveTargetId),
    enabled: Boolean(effectiveTargetId),
  })

  const priceDetailQuery = useQuery({
    queryKey: adminQueryKeys.catalog.priceDetail(selectedPriceId ?? ''),
    queryFn: () => adminApi.getPriceVersion(selectedPriceId ?? ''),
    enabled: Boolean(selectedPriceId),
  })

  const prices = pricesQuery.data ?? []

  return (
    <div className="space-y-4">
      <Card>
        <CardContent className="flex flex-wrap items-end justify-between gap-4 pt-5">
          <div className="flex flex-wrap items-end gap-4">
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-muted-foreground">计费作用域 (scope)</div>
              <SegmentedControl
                ariaLabel="价格作用域"
                value={scope}
                onValueChange={(next) => onChangeScope(next)}
                options={[
                  { value: 'downstream', label: '下游售卖定价 (downstream)' },
                  { value: 'provider', label: '上游渠道成本 (provider)' },
                ]}
              />
            </div>

            <div className="min-w-[260px] flex-1 space-y-1.5">
              <div className="text-xs font-medium text-muted-foreground">
                {scope === 'downstream' ? '目标下游模型' : '目标上游模型'}
              </div>
              <Select
                value={effectiveTargetId || undefined}
                onValueChange={(next) => {
                  if (next) onChangeTarget(next)
                }}
              >
                <SelectTrigger aria-label="选择计价目标模型">
                  <SelectValue placeholder={targetOptions.length ? '选择模型…' : '暂无可选模型'} />
                </SelectTrigger>
                <SelectContent>
                  {targetOptions.map((opt) => (
                    <SelectItem key={opt.id} value={opt.id}>
                      {opt.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>

          <Button
            type="button"
            disabled={!effectiveTargetId}
            onClick={() => onOpenCreate(true)}
          >
            <Plus className="size-4" />
            发布新价格版本
          </Button>
        </CardContent>
      </Card>

      {!effectiveTargetId ? (
        <Card>
          <CardContent className="p-0">
            <EmptyState
              icon={<Coins />}
              title="当前作用域暂无可选模型"
              description={
                scope === 'downstream'
                  ? '请先在「模型组与路由」中创建至少一个下游对外模型，再发布定价版本。'
                  : '请先在「供应商与凭据」中为任意供应商添加上游 ProviderModel。'
              }
            />
          </CardContent>
        </Card>
      ) : pricesQuery.isError ? (
        <QueryErrorCard error={pricesQuery.error} onRetry={() => void pricesQuery.refetch()} />
      ) : (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{selectedTargetLabel}</CardTitle>
            <CardDescription>
              所有单价均以百万 Token (per 1M tokens) 十进制固定小数存储，支持最多 8 位小数，按 effective_at 倒序匹配生效。
            </CardDescription>
          </CardHeader>
          <CardContent className="p-0">
            {pricesQuery.isLoading ? (
              <div className="space-y-3 p-6">
                <Skeleton className="h-10 w-full rounded-[10px]" />
                <Skeleton className="h-10 w-full rounded-[10px]" />
              </div>
            ) : prices.length === 0 ? (
              <EmptyState
                icon={<Coins />}
                title="尚未发布价格版本"
                description="没有有效价格版本的模型在网关计费时将无法完成准确扣费；点击右上角立即发布。"
                action={
                  <Button type="button" onClick={() => onOpenCreate(true)}>
                    <Plus className="size-4" />
                    发布首个价格版本
                  </Button>
                }
              />
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>生效时间 (effective_at)</TableHead>
                    <TableHead>货币</TableHead>
                    <TableHead className="text-right">输入 / 1M</TableHead>
                    <TableHead className="text-right">输出 / 1M</TableHead>
                    <TableHead className="text-right">缓存读 / 1M</TableHead>
                    <TableHead className="text-right">缓存写 / 1M</TableHead>
                    <TableHead>发布时间</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {prices.map((price) => (
                    <TableRow
                      key={price.id}
                      className="cursor-pointer"
                      onClick={() => setSelectedPriceId(price.id)}
                    >
                      <TableCell className="text-xs font-medium tabular-nums text-foreground">
                        {formatLocalDateTime(price.effective_at)}
                      </TableCell>
                      <TableCell className="font-mono text-xs">{price.currency}</TableCell>
                      <TableCell className="text-right font-mono text-xs tabular-nums">
                        {formatCurrencyAmount(price.input_per_million, price.currency, {
                          minDecimals: 2,
                          maxDecimals: 8,
                        })}
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs tabular-nums">
                        {formatCurrencyAmount(price.output_per_million, price.currency, {
                          minDecimals: 2,
                          maxDecimals: 8,
                        })}
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs tabular-nums">
                        {formatCurrencyAmount(price.cache_read_per_million, price.currency, {
                          minDecimals: 2,
                          maxDecimals: 8,
                        })}
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs tabular-nums">
                        {formatCurrencyAmount(price.cache_write_per_million, price.currency, {
                          minDecimals: 2,
                          maxDecimals: 8,
                        })}
                      </TableCell>
                      <TableCell className="text-xs tabular-nums text-muted-foreground">
                        {formatLocalDateTime(price.created_at)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      )}

      {effectiveTargetId ? (
        <CreatePriceVersionDialog
          open={createOpen}
          onOpenChange={onOpenCreate}
          scope={scope}
          targetId={effectiveTargetId}
          targetLabel={selectedTargetLabel}
        />
      ) : null}

      <PriceDetailDialog
        priceId={selectedPriceId}
        queryData={priceDetailQuery.data}
        isLoading={priceDetailQuery.isLoading}
        isError={priceDetailQuery.isError}
        error={priceDetailQuery.error}
        onRetry={() => void priceDetailQuery.refetch()}
        onClose={() => setSelectedPriceId(null)}
      />
    </div>
  )
}

function CreatePriceVersionDialog({
  open,
  onOpenChange,
  scope,
  targetId,
  targetLabel,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  scope: PriceScope
  targetId: string
  targetLabel: string
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[500px]">
        <DialogHeader>
          <DialogTitle>发布新价格版本</DialogTitle>
          <DialogDescription>
            目标模型：{targetLabel}（{scope === 'downstream' ? '下游对外定价' : '上游渠道成本'}）。
          </DialogDescription>
        </DialogHeader>
        {open ? (
          <CreatePriceFormInner
            key={`${scope}-${targetId}`}
            scope={scope}
            targetId={targetId}
            onClose={() => onOpenChange(false)}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function CreatePriceFormInner({
  scope,
  targetId,
  onClose,
}: {
  scope: PriceScope
  targetId: string
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [currency, setCurrency] = useState('USD')
  const [inputPerMillion, setInputPerMillion] = useState('2.50')
  const [outputPerMillion, setOutputPerMillion] = useState('10.00')
  const [cacheReadPerMillion, setCacheReadPerMillion] = useState('1.25')
  const [cacheWritePerMillion, setCacheWritePerMillion] = useState('0')
  const [effectiveAtLocal, setEffectiveAtLocal] = useState(() => toDatetimeLocalInput(new Date()))
  const [fieldError, setFieldError] = useState('')

  const mutation = useMutation({
    mutationFn: () => {
      const effectiveIso = fromDatetimeLocalToUtcIso(effectiveAtLocal)
      if (!effectiveIso) {
        throw new Error('请选择合法的生效时间')
      }
      return adminApi.createPriceVersion({
        scope,
        downstream_model_id: scope === 'downstream' ? targetId : null,
        provider_model_id: scope === 'provider' ? targetId : null,
        currency: currency.trim().toUpperCase(),
        input_per_million: inputPerMillion.trim(),
        output_per_million: outputPerMillion.trim(),
        cache_read_per_million: cacheReadPerMillion.trim(),
        cache_write_per_million: cacheWritePerMillion.trim(),
        effective_at: effectiveIso,
      })
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.catalog.prices(scope, targetId),
      })
      toast.success('新价格版本已发布并纳入目录缓存')
      onClose()
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (!currency.trim()) {
      setFieldError('请输入结算货币代码（如 USD）')
      return
    }
    const fields = [inputPerMillion, outputPerMillion, cacheReadPerMillion, cacheWritePerMillion]
    if (fields.some((f) => !isValidMoneyInput(f, { allowZero: true }))) {
      setFieldError('所有单价必须为非负十进制数字，最多 8 位小数')
      return
    }
    if (!fromDatetimeLocalToUtcIso(effectiveAtLocal)) {
      setFieldError('请选择合法的生效时间')
      return
    }
    setFieldError('')
    mutation.mutate()
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-2">
        <FormField htmlFor="price-currency" label="货币代码" required>
          <Input
            id="price-currency"
            value={currency}
            onChange={(e) => setCurrency(e.target.value)}
            placeholder="USD"
          />
        </FormField>
        <FormField htmlFor="price-effective-at" label="本地生效时间" required>
          <Input
            id="price-effective-at"
            type="datetime-local"
            value={effectiveAtLocal}
            onChange={(e) => setEffectiveAtLocal(e.target.value)}
          />
        </FormField>
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <FormField htmlFor="price-input" label="输入单价 (/ 1M tokens)" required>
          <Input
            id="price-input"
            inputMode="decimal"
            value={inputPerMillion}
            onChange={(e) => setInputPerMillion(e.target.value)}
          />
        </FormField>
        <FormField htmlFor="price-output" label="输出单价 (/ 1M tokens)" required>
          <Input
            id="price-output"
            inputMode="decimal"
            value={outputPerMillion}
            onChange={(e) => setOutputPerMillion(e.target.value)}
          />
        </FormField>
        <FormField htmlFor="price-cache-read" label="缓存读单价 (/ 1M tokens)" required>
          <Input
            id="price-cache-read"
            inputMode="decimal"
            value={cacheReadPerMillion}
            onChange={(e) => setCacheReadPerMillion(e.target.value)}
          />
        </FormField>
        <FormField htmlFor="price-cache-write" label="缓存写单价 (/ 1M tokens)" required>
          <Input
            id="price-cache-write"
            inputMode="decimal"
            value={cacheWritePerMillion}
            onChange={(e) => setCacheWritePerMillion(e.target.value)}
          />
        </FormField>
      </div>

      {fieldError ? (
        <p role="alert" className="text-xs font-medium text-(--status-danger-fg)">
          {fieldError}
        </p>
      ) : null}

      <DialogFooter>
        <Button type="button" variant="outline" onClick={onClose}>
          取消
        </Button>
        <Button type="submit" disabled={mutation.isPending}>
          {mutation.isPending ? '发布中…' : '发布价格版本'}
        </Button>
      </DialogFooter>
    </form>
  )
}

function PriceDetailDialog({
  priceId,
  queryData,
  isLoading,
  isError,
  error,
  onRetry,
  onClose,
}: {
  priceId: string | null
  queryData: PriceVersionDTO | undefined
  isLoading: boolean
  isError: boolean
  error: unknown
  onRetry: () => void
  onClose: () => void
}) {
  return (
    <Dialog
      open={Boolean(priceId)}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="sm:max-w-[480px]">
        <DialogHeader>
          <DialogTitle>价格版本详情</DialogTitle>
          <DialogDescription>10⁻⁸ 精度不可变历史价格快照。</DialogDescription>
        </DialogHeader>
        {isLoading ? (
          <Skeleton className="h-32 w-full rounded-[14px]" />
        ) : isError ? (
          <QueryErrorCard error={error} onRetry={onRetry} />
        ) : queryData ? (
          <div className="space-y-4">
            <dl className="grid grid-cols-2 gap-3 rounded-[14px] bg-(--bg-grouped) p-4 text-xs">
              <div>
                <dt className="text-muted-foreground">作用域</dt>
                <dd className="mt-0.5 font-medium">{queryData.scope}</dd>
              </div>
              <div>
                <dt className="text-muted-foreground">货币</dt>
                <dd className="mt-0.5 font-mono font-medium">{queryData.currency}</dd>
              </div>
              <div>
                <dt className="text-muted-foreground">输入 (/ 1M)</dt>
                <dd className="mt-0.5 font-mono font-semibold tabular-nums">
                  {queryData.input_per_million}
                </dd>
              </div>
              <div>
                <dt className="text-muted-foreground">输出 (/ 1M)</dt>
                <dd className="mt-0.5 font-mono font-semibold tabular-nums">
                  {queryData.output_per_million}
                </dd>
              </div>
              <div>
                <dt className="text-muted-foreground">缓存读 (/ 1M)</dt>
                <dd className="mt-0.5 font-mono tabular-nums">{queryData.cache_read_per_million}</dd>
              </div>
              <div>
                <dt className="text-muted-foreground">缓存写 (/ 1M)</dt>
                <dd className="mt-0.5 font-mono tabular-nums">{queryData.cache_write_per_million}</dd>
              </div>
              <div className="col-span-2">
                <dt className="text-muted-foreground">生效时间</dt>
                <dd className="mt-0.5 font-mono">{formatLocalDateTime(queryData.effective_at)}</dd>
              </div>
            </dl>
            <DiagnosticSection
              fields={[
                { label: 'PriceVersion ID', value: queryData.id },
                { label: 'DownstreamModel ID', value: queryData.downstream_model_id },
                { label: 'ProviderModel ID', value: queryData.provider_model_id },
                { label: '创建时间', value: formatLocalDateTime(queryData.created_at) },
              ]}
              rawJson={queryData}
            />
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}
