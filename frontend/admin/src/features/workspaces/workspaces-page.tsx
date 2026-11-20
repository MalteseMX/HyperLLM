import { useState } from 'react'
import { useNavigate } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Building2, Loader2, Plus, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import {
  Button,
  Card,
  CardContent,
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
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Skeleton,
  StatusBadge,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  formatLocalDateTime,
  formatWorkspaceStatus,
  getErrorMessage,
  middleTruncate,
  useUrlFilters,
} from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import { adminQueryKeys } from '@/lib/api/query-keys'

const PAGE_SIZE = 50
const FILTER_DEFAULTS = { offset: '0' }

export function WorkspacesPage() {
  const navigate = useNavigate()
  const { values, setFilters } = useUrlFilters(FILTER_DEFAULTS)
  const offset = Math.max(0, Number.parseInt(values.offset, 10) || 0)

  const [createOpen, setCreateOpen] = useState(false)

  const wsQuery = useQuery({
    queryKey: adminQueryKeys.workspaces.list(offset, PAGE_SIZE),
    queryFn: () => adminApi.listWorkspaces({ limit: PAGE_SIZE, offset }),
  })

  const items = wsQuery.data?.items ?? []

  return (
    <div className="mx-auto max-w-7xl space-y-5">
      <PageHeader
        title="工作区与账务"
        subtitle="管理多租户工作区、ZDR 数据保留合规策略、成员、项目 API Key 与 Redis 实时钱包"
        actions={
          <>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={wsQuery.isFetching}
              onClick={() => void wsQuery.refetch()}
            >
              <RefreshCw
                className={`size-3.5 ${wsQuery.isFetching ? 'animate-spin' : ''}`}
                strokeWidth={1.75}
              />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="size-4" strokeWidth={1.75} />
              创建工作区
            </Button>
          </>
        }
      />

      {wsQuery.isError ? (
        <QueryErrorCard error={wsQuery.error} onRetry={() => void wsQuery.refetch()} />
      ) : null}

      <Card flush>
        <CardContent className="p-0">
          {wsQuery.isLoading ? (
            <div className="space-y-2.5 p-5">
              <Skeleton className="h-11 w-full rounded-[10px]" />
              <Skeleton className="h-11 w-full rounded-[10px]" />
              <Skeleton className="h-11 w-full rounded-[10px]" />
            </div>
          ) : items.length === 0 ? (
            <EmptyState
              icon={<Building2 className="size-5" />}
              title="暂无工作区"
              description="先创建一个工作区，随后即可配置所有者、开通钱包与项目 API Key。"
              action={
                <Button type="button" size="sm" onClick={() => setCreateOpen(true)}>
                  <Plus className="size-4" strokeWidth={1.75} />
                  创建工作区
                </Button>
              }
            />
          ) : (
            <Table caption="租户工作区列表">
              <TableHeader>
                <TableRow>
                  <TableHead>工作区名称与标识</TableHead>
                  <TableHead>Workspace ID</TableHead>
                  <TableHead>状态</TableHead>
                  <TableHead>ZDR 隐私策略</TableHead>
                  <TableHead>创建时间</TableHead>
                  <TableHead className="text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((ws) => {
                  const st = formatWorkspaceStatus(ws.status)
                  return (
                    <TableRow
                      key={ws.id}
                      className="cursor-pointer"
                      onClick={() => void navigate(`/workspaces/${ws.id}`)}
                    >
                      <TableCell>
                        <div className="font-medium text-foreground">{ws.name}</div>
                        <div className="font-mono text-xs text-muted-foreground">{ws.slug}</div>
                      </TableCell>
                      <TableCell className="font-mono text-xs text-muted-foreground">
                        {middleTruncate(ws.id)}
                      </TableCell>
                      <TableCell>
                        <StatusBadge label={st.label} tone={st.tone} />
                      </TableCell>
                      <TableCell>
                        <StatusBadge
                          label={ws.zdr_enabled ? 'ZDR 已开启 (7天)' : '标准归档 (90天)'}
                          tone={ws.zdr_enabled ? 'default' : 'secondary'}
                        />
                      </TableCell>
                      <TableCell className="font-mono text-xs text-muted-foreground">
                        {formatLocalDateTime(ws.created_at)}
                      </TableCell>
                      <TableCell className="text-right">
                        <Button type="button" variant="ghost" size="xs" className="text-(--accent-text)">
                          管理工作区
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

      <PaginationBar
        offset={offset}
        limit={wsQuery.data?.limit ?? PAGE_SIZE}
        hasMore={wsQuery.data?.has_more ?? false}
        isFetching={wsQuery.isFetching}
        onOffsetChange={(next) => setFilters({ offset: String(next) })}
      />

      <CreateWorkspaceDialog open={createOpen} onOpenChange={setCreateOpen} />
    </div>
  )
}

function CreateWorkspaceDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const [name, setName] = useState('')
  const [slug, setSlug] = useState('')
  const [ownerUserId, setOwnerUserId] = useState<string>('__none__')
  const [zdrEnabled, setZdrEnabled] = useState(false)

  const usersQuery = useQuery({
    queryKey: adminQueryKeys.users.list(0, 100),
    queryFn: () => adminApi.listUsers({ limit: 100, offset: 0 }),
    enabled: open,
  })

  const mutation = useMutation({
    mutationFn: () =>
      adminApi.createWorkspace({
        name: name.trim(),
        slug: slug.trim(),
        owner_user_id: ownerUserId === '__none__' ? null : ownerUserId,
        zdr_enabled: zdrEnabled,
      }),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.workspaces.all })
      toast.success('工作区创建成功')
      setName('')
      setSlug('')
      setOwnerUserId('__none__')
      setZdrEnabled(false)
      onOpenChange(false)
      void navigate(`/workspaces/${created.id}`)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>创建租户工作区</DialogTitle>
          <DialogDescription>创建工作区并可选同事务指定初始所有者及 ZDR 策略。</DialogDescription>
        </DialogHeader>

        <form
          onSubmit={(e) => {
            e.preventDefault()
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <FormField htmlFor="cw-name" label="工作区名称" required>
            <Input
              id="cw-name"
              type="text"
              required
              placeholder="例如 Acme AI Prod"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </FormField>

          <FormField htmlFor="cw-slug" label="唯一 Slug" hint="全局唯一 URL 标识，建议使用小写字母与连字符。" required>
            <Input
              id="cw-slug"
              type="text"
              required
              spellCheck={false}
              placeholder="例如 acme-prod"
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
            />
          </FormField>

          <FormField htmlFor="cw-owner" label="初始所有者（可选）">
            <Select value={ownerUserId} onValueChange={(v) => v && setOwnerUserId(v)}>
              <SelectTrigger id="cw-owner">
                <SelectValue placeholder="不指定初始所有者" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="__none__">暂不绑定初始所有者</SelectItem>
                {(usersQuery.data?.items ?? []).map((u) => (
                  <SelectItem key={u.id} value={u.id}>
                    {u.email}
                    {u.display_name ? ` (${u.display_name})` : ''}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </FormField>

          <div className="flex items-center justify-between gap-3 rounded-[14px] bg-(--bg-grouped) px-4 py-3">
            <div>
              <Label htmlFor="cw-zdr" className="text-[13px] font-medium">
                开启 ZDR 零数据留存策略
              </Label>
              <p className="mt-0.5 text-xs text-muted-foreground">
                开启后普通归档仅保留 7 天，触发风控保留 30 天。
              </p>
            </div>
            <Switch id="cw-zdr" checked={zdrEnabled} onCheckedChange={setZdrEnabled} />
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
              创建工作区
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
