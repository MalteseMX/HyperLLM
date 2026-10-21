import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react'
import { Controller, useForm } from 'react-hook-form'
import { Link, Navigate, useParams } from 'react-router'
import { z } from 'zod'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { PageHeader } from '@/components/common/page-header'
import { SelectField } from '@/components/common/select-field'
import { StatusBadge } from '@/components/common/status-badge'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Separator } from '@/components/ui/separator'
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
  deleteProviderCredential,
  getProvider,
  listProviderModels,
  setProviderCredential,
  updateProvider,
} from '@/lib/api/endpoints'
import { formatDateTime } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'
import { PROVIDER_STATUSES, protocolLabel } from '@/lib/labels'
import { ProviderModelSheet } from '@/features/providers/provider-model-sheet'

const providerSchema = z.object({
  name: z.string().trim().min(1, '请输入名称').max(120, '名称最多 120 个字符'),
  baseUrl: z.url('请输入有效 URL').max(2048, 'URL 最多 2048 个字符'),
  status: z.enum(['active', 'disabled']),
})

const credentialSchema = z.object({
  credential: z
    .string()
    .min(1, '请输入凭据')
    .max(8192, '凭据最多 8192 个字符'),
})

type ProviderValues = z.infer<typeof providerSchema>
type CredentialValues = z.infer<typeof credentialSchema>

export function ProviderDetailPage() {
  const params = useParams()
  const providerId = params.providerId ?? ''
  const queryClient = useQueryClient()
  const [editOpen, setEditOpen] = useState(false)
  const [credentialOpen, setCredentialOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [modelOpen, setModelOpen] = useState(false)

  const providerQuery = useQuery({
    queryKey: ['provider', providerId],
    queryFn: () => getProvider(providerId),
    enabled: providerId !== '',
  })

  const modelsQuery = useQuery({
    queryKey: ['provider', providerId, 'models'],
    queryFn: () => listProviderModels(providerId),
    enabled: providerId !== '',
  })

  const provider = providerQuery.data

  const editForm = useForm<ProviderValues>({
    resolver: zodResolver(providerSchema),
    defaultValues: { name: '', baseUrl: '', status: 'active' },
  })

  const credentialForm = useForm<CredentialValues>({
    resolver: zodResolver(credentialSchema),
    defaultValues: { credential: '' },
  })

  const editMutation = useMutation({
    mutationFn: (values: ProviderValues) => updateProvider(providerId, values),
    onSuccess: () => {
      setEditOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['provider', providerId] })
      void queryClient.invalidateQueries({ queryKey: ['providers'] })
    },
    onError: (error) => applyServerErrors(editForm.setError, error),
  })

  const credentialMutation = useMutation({
    mutationFn: (values: CredentialValues) =>
      setProviderCredential(providerId, values.credential),
    onSuccess: () => {
      setCredentialOpen(false)
      credentialForm.reset()
      void queryClient.invalidateQueries({ queryKey: ['provider', providerId] })
      void queryClient.invalidateQueries({ queryKey: ['providers'] })
    },
    onError: (error) => applyServerErrors(credentialForm.setError, error),
  })

  const deleteCredentialMutation = useMutation({
    mutationFn: () => deleteProviderCredential(providerId),
    onSuccess: () => {
      setDeleteOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['provider', providerId] })
      void queryClient.invalidateQueries({ queryKey: ['providers'] })
    },
  })

  if (!providerId) {
    return <Navigate to="/providers" replace />
  }

  if (providerQuery.isPending) {
    return <TableSkeleton rows={4} />
  }

  if (providerQuery.isError) {
    return (
      <ErrorState
        error={providerQuery.error}
        onRetry={() => void providerQuery.refetch()}
      />
    )
  }

  if (!provider) {
    return null
  }

  const current = provider

  function openEdit() {
    editForm.reset({
      name: current.name,
      baseUrl: current.baseUrl,
      status: current.status === 'disabled' ? 'disabled' : 'active',
    })
    setEditOpen(true)
  }

  function closeEdit(next: boolean) {
    setEditOpen(next)
    if (!next) {
      editForm.reset()
      editMutation.reset()
    }
  }

  function closeCredential(next: boolean) {
    setCredentialOpen(next)
    if (!next) {
      credentialForm.reset()
      credentialMutation.reset()
    }
  }

  const models = modelsQuery.data ?? []

  return (
    <div className="flex min-w-0 flex-col gap-6">
      <PageHeader
        title={current.name}
        description={current.baseUrl}
        backTo="/providers"
        actions={
          <>
            <StatusBadge status={current.status} />
            <Button variant="outline" onClick={openEdit}>
              <PencilIcon />
              编辑
            </Button>
          </>
        }
      />

      <section className="flex flex-col gap-4">
        <h2 className="text-base font-medium">设置</h2>
        <dl className="grid gap-4 text-sm sm:grid-cols-2">
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">名称</dt>
            <dd>{current.name}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">Base URL</dt>
            <dd className="break-all font-mono text-xs">{current.baseUrl}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">状态</dt>
            <dd>
              <StatusBadge status={current.status} />
            </dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">更新时间</dt>
            <dd className="tabular-nums">{formatDateTime(current.updatedAt)}</dd>
          </div>
        </dl>
      </section>

      <Separator />

      <section className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <h2 className="text-base font-medium">凭据</h2>
            <Badge variant="outline">
              {current.hasCredential ? '已配置' : '未配置'}
            </Badge>
          </div>
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => setCredentialOpen(true)}
            >
              {current.hasCredential ? '替换凭据' : '设置凭据'}
            </Button>
            {current.hasCredential ? (
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label="删除凭据"
                onClick={() => setDeleteOpen(true)}
              >
                <Trash2Icon />
              </Button>
            ) : null}
          </div>
        </div>
        <p className="text-sm text-muted-foreground">凭据只写不读。</p>
      </section>

      <Separator />

      <section className="flex flex-col gap-4">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-base font-medium">模型</h2>
          <Button size="sm" onClick={() => setModelOpen(true)}>
            <PlusIcon />
            新建模型
          </Button>
        </div>

        {modelsQuery.isPending ? (
          <TableSkeleton rows={3} />
        ) : modelsQuery.isError ? (
          <ErrorState
            error={modelsQuery.error}
            onRetry={() => void modelsQuery.refetch()}
          />
        ) : models.length === 0 ? (
          <EmptyState
            title="还没有供应商模型"
            description="供应商模型是路由的上游目标。"
            action={<Button onClick={() => setModelOpen(true)}>新建模型</Button>}
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>上游模型</TableHead>
                <TableHead>协议</TableHead>
                <TableHead>能力</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>更新时间</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {models.map((model) => {
                const capabilityKeys = model.capabilities
                  ? Object.keys(model.capabilities)
                  : []
                return (
                  <TableRow key={model.id}>
                    <TableCell className="font-mono text-xs">
                      {model.upstreamModel}
                    </TableCell>
                    <TableCell>{protocolLabel(model.protocol)}</TableCell>
                    <TableCell className="max-w-48 truncate text-xs text-muted-foreground">
                      {capabilityKeys.length > 0 ? capabilityKeys.join(', ') : '—'}
                    </TableCell>
                    <TableCell>
                      <StatusBadge status={model.status} />
                    </TableCell>
                    <TableCell className="tabular-nums">
                      {formatDateTime(model.updatedAt)}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost"
                        size="sm"
                        render={<Link to={`/provider-models/${model.id}`} />}
                      >
                        查看
                      </Button>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        )}
      </section>

      <Sheet open={editOpen} onOpenChange={closeEdit}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>编辑供应商</SheetTitle>
            <SheetDescription>{current.name}</SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={editForm.handleSubmit((values) =>
              editMutation.mutate(values),
            )}
            noValidate
          >
            {editMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>保存失败</AlertTitle>
                <AlertDescription>{editMutation.error.message}</AlertDescription>
              </Alert>
            ) : null}
            <FieldGroup>
              <Field data-invalid={!!editForm.formState.errors.name}>
                <FieldLabel htmlFor="edit-provider-name">名称</FieldLabel>
                <Input
                  id="edit-provider-name"
                  aria-invalid={!!editForm.formState.errors.name}
                  {...editForm.register('name')}
                />
                <FieldError errors={[editForm.formState.errors.name]} />
              </Field>
              <Field data-invalid={!!editForm.formState.errors.baseUrl}>
                <FieldLabel htmlFor="edit-provider-base-url">Base URL</FieldLabel>
                <Input
                  id="edit-provider-base-url"
                  className="font-mono"
                  aria-invalid={!!editForm.formState.errors.baseUrl}
                  {...editForm.register('baseUrl')}
                />
                <FieldDescription>需要包含 /v1。</FieldDescription>
                <FieldError errors={[editForm.formState.errors.baseUrl]} />
              </Field>
              <Field>
                <FieldLabel htmlFor="edit-provider-status">状态</FieldLabel>
                <Controller
                  control={editForm.control}
                  name="status"
                  render={({ field }) => (
                    <SelectField
                      id="edit-provider-status"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={PROVIDER_STATUSES}
                    />
                  )}
                />
              </Field>
            </FieldGroup>
            <SheetFooter className="px-0">
              <Button type="submit" disabled={editMutation.isPending}>
                {editMutation.isPending ? '保存中…' : '保存'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      <Sheet open={credentialOpen} onOpenChange={closeCredential}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>
              {current.hasCredential ? '替换凭据' : '设置凭据'}
            </SheetTitle>
            <SheetDescription>凭据保存后不再返回。</SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={credentialForm.handleSubmit((values) =>
              credentialMutation.mutate(values),
            )}
            noValidate
          >
            {credentialMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>保存失败</AlertTitle>
                <AlertDescription>
                  {credentialMutation.error.message}
                </AlertDescription>
              </Alert>
            ) : null}
            <Field data-invalid={!!credentialForm.formState.errors.credential}>
              <FieldLabel htmlFor="provider-credential-value">凭据</FieldLabel>
              <Input
                id="provider-credential-value"
                type="password"
                autoComplete="off"
                aria-invalid={!!credentialForm.formState.errors.credential}
                {...credentialForm.register('credential')}
              />
              <FieldError errors={[credentialForm.formState.errors.credential]} />
            </Field>
            <SheetFooter className="px-0">
              <Button type="submit" disabled={credentialMutation.isPending}>
                {credentialMutation.isPending ? '保存中…' : '保存'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      <ProviderModelSheet
        open={modelOpen}
        onOpenChange={setModelOpen}
        providerId={providerId}
        model={null}
      />

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title="删除凭据"
        description="删除后，使用该供应商的请求会失败。"
        confirmLabel="删除"
        destructive
        pending={deleteCredentialMutation.isPending}
        onConfirm={() => deleteCredentialMutation.mutate()}
      />
    </div>
  )
}
