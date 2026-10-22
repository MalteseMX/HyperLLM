import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { useForm } from 'react-hook-form'
import { Link, useNavigate } from 'react-router'
import { z } from 'zod'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { PageHeader } from '@/components/common/page-header'
import { Pagination } from '@/components/common/pagination'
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
  createProvider,
  listProviders,
} from '@/lib/api/endpoints'
import { formatDateTime } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'

const PAGE_SIZE = 25

const providerSchema = z.object({
  name: z.string().trim().min(1, '请输入名称').max(120, '名称最多 120 个字符'),
  baseUrl: z.url('请输入有效 URL').max(2048, 'URL 最多 2048 个字符'),
  credential: z.string().max(8192, '凭据最多 8192 个字符'),
})

type ProviderValues = z.infer<typeof providerSchema>

export function ProvidersPage() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [offset, setOffset] = useState(0)
  const [open, setOpen] = useState(false)

  const listQuery = useQuery({
    queryKey: ['providers', { limit: PAGE_SIZE, offset }],
    queryFn: () => listProviders({ limit: PAGE_SIZE, offset }),
    placeholderData: keepPreviousData,
  })

  const form = useForm<ProviderValues>({
    resolver: zodResolver(providerSchema),
    defaultValues: { name: '', baseUrl: '', credential: '' },
  })

  const createMutation = useMutation({
    mutationFn: (values: ProviderValues) =>
      createProvider({
        name: values.name,
        baseUrl: values.baseUrl,
        credential: values.credential || undefined,
      }),
    onSuccess: (provider) => {
      setOpen(false)
      form.reset()
      queryClient.setQueryData(['provider', provider.id], provider)
      void queryClient.invalidateQueries({ queryKey: ['providers'] })
      void navigate(`/providers/${provider.id}`)
    },
    onError: (error) => applyServerErrors(form.setError, error),
  })

  function close(next: boolean) {
    setOpen(next)
    if (!next) {
      form.reset()
      createMutation.reset()
    }
  }

  const items = listQuery.data?.items ?? []

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="供应商"
        actions={
          <Button onClick={() => setOpen(true)}>
            <PlusIcon />
            新建供应商
          </Button>
        }
      />

      {listQuery.isPending ? (
        <TableSkeleton />
      ) : listQuery.isError ? (
        <ErrorState error={listQuery.error} onRetry={() => void listQuery.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          title={offset > 0 ? '这一页没有记录' : '还没有供应商'}
          description="供应商提供上游模型和凭据。"
          action={<Button onClick={() => setOpen(true)}>新建供应商</Button>}
        />
      ) : (
        <>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>名称</TableHead>
                <TableHead>Base URL</TableHead>
                <TableHead>凭据</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>更新时间</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((provider) => (
                <TableRow key={provider.id}>
                  <TableCell className="font-medium">
                    <Link
                      to={`/providers/${provider.id}`}
                      className="hover:underline"
                    >
                      {provider.name}
                    </Link>
                  </TableCell>
                  <TableCell className="max-w-72 truncate font-mono text-xs">
                    {provider.baseUrl}
                  </TableCell>
                  <TableCell>
                    <Badge variant="outline">
                      {provider.hasCredential ? '已配置' : '未配置'}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={provider.status} />
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {formatDateTime(provider.updatedAt)}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      variant="ghost"
                      size="sm"
                      render={<Link to={`/providers/${provider.id}`} />}
                    >
                      查看
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>

        </>
      )}
      {listQuery.isSuccess && (items.length > 0 || offset > 0) ? (
        <Pagination
          limit={PAGE_SIZE}
          offset={offset}
          itemCount={items.length}
          total={listQuery.data?.total ?? null}
          onOffsetChange={setOffset}
          disabled={listQuery.isFetching}
        />
      ) : null}

      <Sheet open={open} onOpenChange={close}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>新建供应商</SheetTitle>
            <SheetDescription>Base URL 需要包含 /v1。</SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={form.handleSubmit((values) => createMutation.mutate(values))}
            noValidate
          >
            {createMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>创建失败</AlertTitle>
                <AlertDescription>{createMutation.error.message}</AlertDescription>
              </Alert>
            ) : null}

            <FieldGroup>
              <Field data-invalid={!!form.formState.errors.name}>
                <FieldLabel htmlFor="provider-name">名称</FieldLabel>
                <Input
                  id="provider-name"
                  aria-invalid={!!form.formState.errors.name}
                  {...form.register('name')}
                />
                <FieldError errors={[form.formState.errors.name]} />
              </Field>

              <Field data-invalid={!!form.formState.errors.baseUrl}>
                <FieldLabel htmlFor="provider-base-url">Base URL</FieldLabel>
                <Input
                  id="provider-base-url"
                  className="font-mono"
                  placeholder="https://api.example.com/v1"
                  aria-invalid={!!form.formState.errors.baseUrl}
                  {...form.register('baseUrl')}
                />
                <FieldDescription>
                  网关只追加 /chat/completions、/responses、/messages。
                </FieldDescription>
                <FieldError errors={[form.formState.errors.baseUrl]} />
              </Field>

              <Field data-invalid={!!form.formState.errors.credential}>
                <FieldLabel htmlFor="provider-credential">凭据</FieldLabel>
                <Input
                  id="provider-credential"
                  type="password"
                  autoComplete="off"
                  aria-invalid={!!form.formState.errors.credential}
                  {...form.register('credential')}
                />
                <FieldDescription>可留空，创建后单独设置。</FieldDescription>
                <FieldError errors={[form.formState.errors.credential]} />
              </Field>
            </FieldGroup>

            <SheetFooter className="px-0">
              <Button type="submit" disabled={createMutation.isPending}>
                {createMutation.isPending ? '创建中…' : '创建'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>
    </div>
  )
}
