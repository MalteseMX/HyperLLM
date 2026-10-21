import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { PencilIcon, PlusIcon } from 'lucide-react'
import { Controller, useForm } from 'react-hook-form'
import { z } from 'zod'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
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
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  createProject,
  listProjects,
  updateProject,
} from '@/lib/api/endpoints'
import type { Project } from '@/lib/api/types'
import { formatDateTime } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'
import { PROJECT_STATUSES } from '@/lib/labels'

const projectSchema = z.object({
  name: z.string().trim().min(1, '请输入名称').max(120, '名称最多 120 个字符'),
  slug: z
    .string()
    .trim()
    .regex(/^[a-z0-9-]{1,64}$/, '仅允许小写字母、数字和连字符'),
  status: z.enum(['active', 'archived']),
})

type ProjectValues = z.infer<typeof projectSchema>

export function ProjectsTab({ workspaceId }: { workspaceId: string }) {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<Project | null>(null)

  const projectsQuery = useQuery({
    queryKey: ['workspace', workspaceId, 'projects'],
    queryFn: () => listProjects(workspaceId),
  })

  const form = useForm<ProjectValues>({
    resolver: zodResolver(projectSchema),
    defaultValues: { name: '', slug: '', status: 'active' },
  })

  const saveMutation = useMutation({
    mutationFn: (values: ProjectValues) =>
      editing
        ? updateProject(editing.id, {
            name: values.name,
            slug: values.slug,
            status: values.status,
          })
        : createProject(workspaceId, {
            name: values.name,
            slug: values.slug,
          }),
    onSuccess: () => {
      setOpen(false)
      setEditing(null)
      form.reset()
      void queryClient.invalidateQueries({
        queryKey: ['workspace', workspaceId, 'projects'],
      })
    },
    onError: (error) => applyServerErrors(form.setError, error),
  })

  function openCreate() {
    setEditing(null)
    form.reset({ name: '', slug: '', status: 'active' })
    setOpen(true)
  }

  function openEdit(project: Project) {
    setEditing(project)
    form.reset({
      name: project.name,
      slug: project.slug,
      status: project.status === 'archived' ? 'archived' : 'active',
    })
    setOpen(true)
  }

  function closeSheet(next: boolean) {
    setOpen(next)
    if (!next) {
      setEditing(null)
      form.reset()
      saveMutation.reset()
    }
  }

  const projects = projectsQuery.data ?? []

  return (
    <section className="flex flex-col gap-4">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-base font-medium">项目</h2>
        <Button size="sm" onClick={openCreate}>
          <PlusIcon />
          新建项目
        </Button>
      </div>

      {projectsQuery.isPending ? (
        <TableSkeleton rows={3} />
      ) : projectsQuery.isError ? (
        <ErrorState
          error={projectsQuery.error}
          onRetry={() => void projectsQuery.refetch()}
        />
      ) : projects.length === 0 ? (
        <EmptyState
          title="还没有项目"
          description="项目用于隔离工作区内的 API Key。"
          action={<Button onClick={openCreate}>新建项目</Button>}
        />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>名称</TableHead>
              <TableHead>slug</TableHead>
              <TableHead>状态</TableHead>
              <TableHead>创建时间</TableHead>
              <TableHead>更新时间</TableHead>
              <TableHead className="text-right">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {projects.map((project) => (
              <TableRow key={project.id}>
                <TableCell className="font-medium">{project.name}</TableCell>
                <TableCell className="font-mono text-xs">{project.slug}</TableCell>
                <TableCell>
                  <StatusBadge status={project.status} />
                </TableCell>
                <TableCell className="tabular-nums">
                  {formatDateTime(project.createdAt)}
                </TableCell>
                <TableCell className="tabular-nums">
                  {formatDateTime(project.updatedAt)}
                </TableCell>
                <TableCell className="text-right">
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`编辑 ${project.name}`}
                    onClick={() => openEdit(project)}
                  >
                    <PencilIcon />
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <Sheet open={open} onOpenChange={closeSheet}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>{editing ? '编辑项目' : '新建项目'}</SheetTitle>
            <SheetDescription>
              {editing ? editing.name : '创建后可以继续修改名称和状态。'}
            </SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={form.handleSubmit((values) => saveMutation.mutate(values))}
            noValidate
          >
            {saveMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>{editing ? '保存失败' : '创建失败'}</AlertTitle>
                <AlertDescription>{saveMutation.error.message}</AlertDescription>
              </Alert>
            ) : null}

            <FieldGroup>
              <Field data-invalid={!!form.formState.errors.name}>
                <FieldLabel htmlFor="project-name">名称</FieldLabel>
                <Input
                  id="project-name"
                  aria-invalid={!!form.formState.errors.name}
                  {...form.register('name')}
                />
                <FieldError errors={[form.formState.errors.name]} />
              </Field>

              <Field data-invalid={!!form.formState.errors.slug}>
                <FieldLabel htmlFor="project-slug">slug</FieldLabel>
                <Input
                  id="project-slug"
                  className="font-mono"
                  aria-invalid={!!form.formState.errors.slug}
                  {...form.register('slug')}
                />
                <FieldDescription>小写字母、数字和连字符。</FieldDescription>
                <FieldError errors={[form.formState.errors.slug]} />
              </Field>

              {editing ? (
                <Field>
                  <FieldLabel htmlFor="project-status">状态</FieldLabel>
                  <Controller
                    control={form.control}
                    name="status"
                    render={({ field }) => (
                      <SelectField
                        id="project-status"
                        value={field.value}
                        onValueChange={field.onChange}
                        options={PROJECT_STATUSES}
                      />
                    )}
                  />
                </Field>
              ) : null}
            </FieldGroup>

            <SheetFooter className="px-0">
              <Button type="submit" disabled={saveMutation.isPending}>
                {saveMutation.isPending ? '保存中…' : editing ? '保存' : '创建'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>
    </section>
  )
}
