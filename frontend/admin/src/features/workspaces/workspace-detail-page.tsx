import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { PencilIcon } from 'lucide-react'
import { Controller, useForm } from 'react-hook-form'
import { Navigate, useParams, useSearchParams } from 'react-router'
import { z } from 'zod'
import { ErrorState } from '@/components/common/error-state'
import { PageHeader } from '@/components/common/page-header'
import { SelectField } from '@/components/common/select-field'
import { StatusBadge } from '@/components/common/status-badge'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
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
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getWorkspace, updateWorkspace } from '@/lib/api/endpoints'
import { applyServerErrors } from '@/lib/form-errors'
import { WORKSPACE_STATUSES } from '@/lib/labels'
import { MembersTab } from '@/features/workspaces/members-tab'
import { ProjectsTab } from '@/features/workspaces/projects-tab'
import { WalletTab } from '@/features/workspaces/wallet-tab'

const workspaceSchema = z.object({
  name: z.string().trim().min(1, '请输入名称').max(120, '名称最多 120 个字符'),
  slug: z
    .string()
    .trim()
    .regex(/^[a-z0-9-]{1,64}$/, '仅允许小写字母、数字和连字符'),
  status: z.enum(['active', 'suspended', 'closed']),
})

type WorkspaceValues = z.infer<typeof workspaceSchema>

const TABS = ['members', 'projects', 'wallet'] as const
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
    defaultValues: { name: '', slug: '', status: 'active' },
  })

  const updateMutation = useMutation({
    mutationFn: (values: WorkspaceValues) => updateWorkspace(workspaceId, values),
    onSuccess: () => {
      setEditOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['workspace', workspaceId] })
      void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
    },
    onError: (error) => applyServerErrors(form.setError, error),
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
    <div className="flex min-w-0 flex-col gap-6">
      <PageHeader
        title={workspace.name}
        description={workspace.slug}
        backTo="/workspaces"
        actions={
          <>
            <StatusBadge status={workspace.status} />
            <Button variant="outline" onClick={openEdit}>
              <PencilIcon />
              编辑
            </Button>
          </>
        }
      />

      <Tabs value={tab} onValueChange={(value) => value && changeTab(String(value))}>
        <TabsList>
          <TabsTrigger value="members">成员</TabsTrigger>
          <TabsTrigger value="projects">项目</TabsTrigger>
          <TabsTrigger value="wallet">钱包</TabsTrigger>
        </TabsList>
        <TabsContent value="members" className="mt-6">
          <MembersTab workspaceId={workspaceId} />
        </TabsContent>
        <TabsContent value="projects" className="mt-6">
          <ProjectsTab workspaceId={workspaceId} />
        </TabsContent>
        <TabsContent value="wallet" className="mt-6">
          <WalletTab workspaceId={workspaceId} workspaceName={workspace.name} />
        </TabsContent>
      </Tabs>

      <Sheet open={editOpen} onOpenChange={closeEdit}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>编辑工作区</SheetTitle>
            <SheetDescription>{workspace.name}</SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={form.handleSubmit((values) => updateMutation.mutate(values))}
            noValidate
          >
            {updateMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>保存失败</AlertTitle>
                <AlertDescription>{updateMutation.error.message}</AlertDescription>
              </Alert>
            ) : null}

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
            </FieldGroup>

            <SheetFooter className="px-0">
              <Button type="submit" disabled={updateMutation.isPending}>
                {updateMutation.isPending ? '保存中…' : '保存'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>
    </div>
  )
}
