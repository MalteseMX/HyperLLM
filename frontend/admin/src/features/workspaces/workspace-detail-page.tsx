import { notifyError } from '@/lib/notify'
import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeftIcon, PencilIcon } from 'lucide-react'
import { Controller, useForm } from 'react-hook-form'
import { Link, Navigate, useParams, useSearchParams } from 'react-router'
import { z } from 'zod'
import { ErrorState } from '@/components/common/error-state'
import { SelectField } from '@/components/common/select-field'
import { StatusBadge } from '@/components/common/status-badge'
import { TableSkeleton } from '@/components/common/table-skeleton'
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
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getWorkspace, updateWorkspace } from '@/lib/api/endpoints'
import { applyServerErrors } from '@/lib/form-errors'
import { WORKSPACE_STATUSES } from '@/lib/labels'
import { MembersTab } from '@/features/workspaces/members-tab'
import { ProjectsTab } from '@/features/workspaces/projects-tab'
import { RequestLogsTab } from '@/features/workspaces/request-logs-tab'
import { WalletTab } from '@/features/workspaces/wallet-tab'

const ZDR_OPTIONS = [
  { value: 'false', label: '标准留档（默认保留 90 天）' },
  { value: 'true', label: 'ZDR 零留存（默认保留 7 天，风控命中 30 天）' },
]

const workspaceSchema = z.object({
  name: z.string().trim().min(1, '请输入名称').max(120, '名称最多 120 个字符'),
  slug: z
    .string()
    .trim()
    .regex(/^[a-z0-9-]{1,64}$/, '仅允许小写字母、数字和连字符'),
  status: z.enum(['active', 'suspended', 'closed']),
  zdrEnabled: z.enum(['true', 'false']),
})

type WorkspaceValues = z.infer<typeof workspaceSchema>

const TABS = ['members', 'projects', 'wallet', 'request-logs'] as const
type TabValue = (typeof TABS)[number]

export function WorkspaceDetailPage() {
  const params = useParams()
  const workspaceId = params.workspaceId ?? ''
  const queryClient = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const [editOpen, setEditOpen] = useState(false)

  const tabParam = searchParams.get('tab')
  const tab: TabValue = TABS.includes(tabParam as TabValue)
    ? (tabParam as TabValue)
    : 'members'

  const workspaceQuery = useQuery({
    queryKey: ['workspace', workspaceId],
    queryFn: () => getWorkspace(workspaceId),
    enabled: workspaceId !== '',
  })

  const workspace = workspaceQuery.data

  const form = useForm<WorkspaceValues>({
    resolver: zodResolver(workspaceSchema),
    defaultValues: { name: '', slug: '', status: 'active', zdrEnabled: 'false' },
  })

  const updateMutation = useMutation({
    mutationFn: (values: WorkspaceValues) =>
      updateWorkspace(workspaceId, {
        name: values.name,
        slug: values.slug,
        status: values.status,
        zdrEnabled: values.zdrEnabled === 'true',
      }),
    onSuccess: () => {
      setEditOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['workspace', workspaceId] })
      void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
    },
    onError: (error) => {
      applyServerErrors(form.setError, error)
      notifyError('保存失败', error)
    },
  })

  if (!workspaceId) {
    return <Navigate to="/workspaces" replace />
  }

  if (workspaceQuery.isPending) {
    return <TableSkeleton rows={4} />
  }

  if (workspaceQuery.isError) {
    return (
      <ErrorState
        error={workspaceQuery.error}
        onRetry={() => void workspaceQuery.refetch()}
      />
    )
  }

  if (!workspace) {
    return null
  }

  const current = workspace

  function openEdit() {
    form.reset({
      name: current.name,
      slug: current.slug,
      status:
        current.status === 'suspended' || current.status === 'closed'
          ? current.status
          : 'active',
      zdrEnabled: current.zdrEnabled ? 'true' : 'false',
    })
    setEditOpen(true)
  }

  function closeEdit(next: boolean) {
    setEditOpen(next)
    if (!next) {
      form.reset()
      updateMutation.reset()
    }
  }

  function changeTab(next: string) {
    const params = new URLSearchParams(searchParams)
    params.set('tab', next)
    setSearchParams(params, { replace: true })
  }

  return (
    <div className="min-w-0">
      <Tabs value={tab} onValueChange={(value) => value && changeTab(String(value))}>
        <div className="flex flex-wrap items-center gap-3">
          <Button variant="ghost" size="icon-sm" aria-label="返回工作区" render={<Link to="/workspaces" />}>
            <ArrowLeftIcon />
          </Button>
          <h1 className="min-w-0 break-all text-xl font-semibold tracking-tight">{workspace.name}</h1>
          <div className="flex items-center gap-2">
            <StatusBadge status={workspace.status} />
            {workspace.zdrEnabled ? <Badge variant="secondary">ZDR</Badge> : null}
          </div>
          <TabsList>
            <TabsTrigger value="members">成员</TabsTrigger>
            <TabsTrigger value="projects">项目</TabsTrigger>
            <TabsTrigger value="wallet">钱包</TabsTrigger>
            <TabsTrigger value="request-logs">请求日志</TabsTrigger>
          </TabsList>
          <Button className="ml-auto" variant="outline" size="sm" onClick={openEdit}>
            <PencilIcon />
            编辑
          </Button>
        </div>
        <TabsContent value="members" className="mt-4">
          <MembersTab workspaceId={workspaceId} />
        </TabsContent>
        <TabsContent value="projects" className="mt-4">
          <ProjectsTab workspaceId={workspaceId} />
        </TabsContent>
        <TabsContent value="wallet" className="mt-4">
          <WalletTab workspaceId={workspaceId} workspaceName={workspace.name} />
        </TabsContent>
        <TabsContent value="request-logs" className="mt-4">
          <RequestLogsTab workspaceId={workspaceId} />
        </TabsContent>
      </Tabs>

      <Dialog open={editOpen} onOpenChange={closeEdit}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>编辑工作区</DialogTitle>
            <DialogDescription>{workspace.name}</DialogDescription>
          </DialogHeader>
          <form
            className="flex flex-col gap-4"
            onSubmit={form.handleSubmit((values) => updateMutation.mutate(values))}
            noValidate
          >

            <FieldGroup>
              <Field data-invalid={!!form.formState.errors.name}>
                <FieldLabel htmlFor="edit-workspace-name">名称</FieldLabel>
                <Input
                  id="edit-workspace-name"
                  aria-invalid={!!form.formState.errors.name}
                  {...form.register('name')}
                />
                <FieldError errors={[form.formState.errors.name]} />
              </Field>

              <Field data-invalid={!!form.formState.errors.slug}>
                <FieldLabel htmlFor="edit-workspace-slug">slug</FieldLabel>
                <Input
                  id="edit-workspace-slug"
                  className="font-mono"
                  aria-invalid={!!form.formState.errors.slug}
                  {...form.register('slug')}
                />
                <FieldDescription>小写字母、数字和连字符。</FieldDescription>
                <FieldError errors={[form.formState.errors.slug]} />
              </Field>

              <Field>
                <FieldLabel htmlFor="edit-workspace-status">状态</FieldLabel>
                <Controller
                  control={form.control}
                  name="status"
                  render={({ field }) => (
                    <SelectField
                      id="edit-workspace-status"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={WORKSPACE_STATUSES}
                    />
                  )}
                />
              </Field>

              <Field>
                <FieldLabel htmlFor="edit-workspace-zdr">留档策略</FieldLabel>
                <Controller
                  control={form.control}
                  name="zdrEnabled"
                  render={({ field }) => (
                    <SelectField
                      id="edit-workspace-zdr"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={ZDR_OPTIONS}
                    />
                  )}
                />
                <FieldDescription>
                  开启 ZDR 后请求与响应仍供风控留档，默认 7 天过期。
                </FieldDescription>
              </Field>
            </FieldGroup>

            <DialogFooter>
              <Button type="submit" disabled={updateMutation.isPending}>
                {updateMutation.isPending ? '保存中…' : '保存'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}
