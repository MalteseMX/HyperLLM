import { useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Building2, Loader2, Plus, RefreshCw, ShieldCheck, UserPlus, Users } from 'lucide-react'
import { toast } from 'sonner'
import {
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
  PageHeader,
  PaginationBar,
  QueryErrorCard,
  ReadonlyNotice,
  SegmentedControl,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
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
  formatAccountStatus,
  formatAdminRole,
  formatLocalDateTime,
  formatWorkspaceStatus,
  getErrorMessage,
  middleTruncate,
  useAuth,
  useUrlFilters,
} from '@hyperllm/shared'
import { Button } from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import { adminQueryKeys } from '@/lib/api/query-keys'
import type { AccountStatus, AdminAccountDTO, AdminRole, UserAccountDTO } from '@/lib/types/admin'

const PAGE_SIZE = 50
const FILTER_DEFAULTS = { tab: 'users', offset: '0' }

export function AccountsPage() {
  const { principal } = useAuth<AdminAccountDTO>()
  const isSuperAdmin = principal?.role === 'super_admin'
  const { values, setFilters } = useUrlFilters(FILTER_DEFAULTS)

  const activeTab = values.tab === 'admins' ? 'admins' : 'users'
  const offset = Math.max(0, Number.parseInt(values.offset, 10) || 0)

  const [createUserOpen, setCreateUserOpen] = useState(false)
  const [createAdminOpen, setCreateAdminOpen] = useState(false)
  const [selectedUserId, setSelectedUserId] = useState<string | null>(null)
  const [selectedAdminId, setSelectedAdminId] = useState<string | null>(null)

  const usersQuery = useQuery({
    queryKey: adminQueryKeys.users.list(offset, PAGE_SIZE),
    queryFn: () => adminApi.listUsers({ limit: PAGE_SIZE, offset }),
    enabled: activeTab === 'users',
  })

  const adminsQuery = useQuery({
    queryKey: adminQueryKeys.admins.list(offset, PAGE_SIZE),
    queryFn: () => adminApi.listAdmins({ limit: PAGE_SIZE, offset }),
    enabled: activeTab === 'admins',
  })

  const activeQuery = activeTab === 'users' ? usersQuery : adminsQuery

  return (
    <div className="mx-auto max-w-7xl space-y-5">
      <PageHeader
        title="用户与管理员"
        subtitle="管理 Console 租户用户账号与 Admin 平台运营管理员；停用账号将同步吊销活跃会话"
        actions={
          <>
            <SegmentedControl
              ariaLabel="切换账号类型"
              value={activeTab}
              onValueChange={(next) => setFilters({ tab: next, offset: '0' })}
              options={[
                { value: 'users', label: '租户用户' },
                { value: 'admins', label: '平台管理员' },
              ]}
            />
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={activeQuery.isFetching}
              onClick={() => void activeQuery.refetch()}
            >
              <RefreshCw
                className={`size-3.5 ${activeQuery.isFetching ? 'animate-spin' : ''}`}
                strokeWidth={1.75}
              />
              刷新
            </Button>
            {activeTab === 'users' ? (
              <Button type="button" size="sm" onClick={() => setCreateUserOpen(true)}>
                <UserPlus className="size-4" strokeWidth={1.75} />
                创建租户用户
              </Button>
            ) : isSuperAdmin ? (
              <Button type="button" size="sm" onClick={() => setCreateAdminOpen(true)}>
                <Plus className="size-4" strokeWidth={1.75} />
                创建管理员
              </Button>
            ) : null}
          </>
        }
      />

      {activeTab === 'admins' && !isSuperAdmin ? (
        <ReadonlyNotice
          title="管理员写操作限 super_admin"
          description="当前登录账号为普通 admin，仅可查看管理员列表与详情，无权新增管理员或变更管理员角色/状态。"
        />
      ) : null}

      {activeQuery.isError ? (
        <QueryErrorCard error={activeQuery.error} onRetry={() => void activeQuery.refetch()} />
      ) : null}

      {activeTab === 'users' ? (
        <UsersTableCard
          items={usersQuery.data?.items ?? []}
          isLoading={usersQuery.isLoading}
          selectedId={selectedUserId}
          onSelect={(u) => setSelectedUserId(u.id)}
          onCreate={() => setCreateUserOpen(true)}
        />
      ) : (
        <AdminsTableCard
          items={adminsQuery.data?.items ?? []}
          isLoading={adminsQuery.isLoading}
          selectedId={selectedAdminId}
          onSelect={(a) => setSelectedAdminId(a.id)}
        />
      )}

      <PaginationBar
        offset={offset}
        limit={activeQuery.data?.limit ?? PAGE_SIZE}
        hasMore={activeQuery.data?.has_more ?? false}
        isFetching={activeQuery.isFetching}
        onOffsetChange={(nextOffset) => setFilters({ offset: String(nextOffset) })}
      />

      <CreateUserDialog open={createUserOpen} onOpenChange={setCreateUserOpen} />
      <CreateAdminDialog open={createAdminOpen} onOpenChange={setCreateAdminOpen} />

      <UserDetailSheet userId={selectedUserId} onClose={() => setSelectedUserId(null)} />
      <AdminDetailSheet
        adminId={selectedAdminId}
        isSuperAdmin={isSuperAdmin}
        onClose={() => setSelectedAdminId(null)}
      />
    </div>
  )
}

function UsersTableCard({
  items,
  isLoading,
  selectedId,
  onSelect,
  onCreate,
}: {
  items: UserAccountDTO[]
  isLoading: boolean
  selectedId: string | null
  onSelect: (u: UserAccountDTO) => void
  onCreate: () => void
}) {
  return (
    <Card flush>
      <CardContent className="p-0">
        {isLoading ? (
          <div className="space-y-2.5 p-5">
            <Skeleton className="h-11 w-full rounded-[10px]" />
            <Skeleton className="h-11 w-full rounded-[10px]" />
          </div>
        ) : items.length === 0 ? (
          <EmptyState
            icon={<Users className="size-5" />}
            title="暂无租户用户"
            description="点击右上角创建租户用户后，即可将其分配至工作区。"
            action={
              <Button type="button" size="sm" onClick={onCreate}>
                <UserPlus className="size-4" strokeWidth={1.75} />
                创建租户用户
              </Button>
            }
          />
        ) : (
          <Table caption="租户用户列表">
            <TableHeader>
              <TableRow>
                <TableHead>邮箱与显示名称</TableHead>
                <TableHead>用户 ID</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>二步验证</TableHead>
                <TableHead>创建时间</TableHead>
                <TableHead className="text-right">详情</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((u) => {
                const st = formatAccountStatus(u.status)
                return (
                  <TableRow
                    key={u.id}
                    selected={selectedId === u.id}
                    className="cursor-pointer"
                    onClick={() => onSelect(u)}
                  >
                    <TableCell>
                      <div className="font-medium text-foreground">{u.email}</div>
                      {u.display_name ? (
                        <div className="text-xs text-muted-foreground">{u.display_name}</div>
                      ) : null}
                    </TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">
                      {middleTruncate(u.id)}
                    </TableCell>
                    <TableCell>
                      <StatusBadge label={st.label} tone={st.tone} />
                    </TableCell>
                    <TableCell>
                      <StatusBadge
                        label={u.totp_enabled ? '已开启' : '未开启'}
                        tone={u.totp_enabled ? 'success' : 'outline'}
                      />
                    </TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">
                      {formatLocalDateTime(u.created_at)}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button type="button" variant="ghost" size="xs" className="text-(--accent-text)">
                        查看与编辑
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
  )
}

function AdminsTableCard({
  items,
  isLoading,
  selectedId,
  onSelect,
}: {
  items: AdminAccountDTO[]
  isLoading: boolean
  selectedId: string | null
  onSelect: (a: AdminAccountDTO) => void
}) {
  return (
    <Card flush>
      <CardContent className="p-0">
        {isLoading ? (
          <div className="space-y-2.5 p-5">
            <Skeleton className="h-11 w-full rounded-[10px]" />
            <Skeleton className="h-11 w-full rounded-[10px]" />
          </div>
        ) : items.length === 0 ? (
          <EmptyState icon={<ShieldCheck className="size-5" />} title="暂无管理员记录" />
        ) : (
          <Table caption="平台管理员列表">
            <TableHeader>
              <TableRow>
                <TableHead>管理员账号</TableHead>
                <TableHead>角色</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>二步验证</TableHead>
                <TableHead>创建时间</TableHead>
                <TableHead className="text-right">详情</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((a) => {
                const roleMeta = formatAdminRole(a.role)
                const stMeta = formatAccountStatus(a.status)
                return (
                  <TableRow
                    key={a.id}
                    selected={selectedId === a.id}
                    className="cursor-pointer"
                    onClick={() => onSelect(a)}
                  >
                    <TableCell>
                      <div className="font-medium text-foreground">{a.email}</div>
                      {a.display_name ? (
                        <div className="text-xs text-muted-foreground">{a.display_name}</div>
                      ) : null}
                    </TableCell>
                    <TableCell>
                      <StatusBadge label={roleMeta.label} tone={roleMeta.tone} />
                    </TableCell>
                    <TableCell>
                      <StatusBadge label={stMeta.label} tone={stMeta.tone} />
                    </TableCell>
                    <TableCell>
                      <StatusBadge
                        label={a.totp_enabled ? '已开启' : '未开启'}
                        tone={a.totp_enabled ? 'success' : 'outline'}
                      />
                    </TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">
                      {formatLocalDateTime(a.created_at)}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button type="button" variant="ghost" size="xs" className="text-(--accent-text)">
                        详情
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
  )
}

function CreateUserDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const queryClient = useQueryClient()
  const [email, setEmail] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')

  const mutation = useMutation({
    mutationFn: () =>
      adminApi.createUser({
        email: email.trim(),
        display_name: displayName.trim() || null,
        password,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.users.all })
      toast.success('已创建租户用户')
      setEmail('')
      setDisplayName('')
      setPassword('')
      onOpenChange(false)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>创建 Console 租户用户</DialogTitle>
          <DialogDescription>创建后可通过「工作区」为其分配所属工作区成员权限。</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <FormField htmlFor="cu-email" label="邮箱" required>
            <Input
              id="cu-email"
              type="email"
              required
              spellCheck={false}
              placeholder="user@company.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </FormField>
          <FormField htmlFor="cu-name" label="显示名称">
            <Input
              id="cu-name"
              type="text"
              placeholder="可选"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
            />
          </FormField>
          <FormField htmlFor="cu-pass" label="初始密码" required>
            <Input
              id="cu-pass"
              type="password"
              required
              minLength={8}
              autoComplete="new-password"
              placeholder="至少 8 位"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </FormField>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
              创建用户
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function CreateAdminDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const queryClient = useQueryClient()
  const [email, setEmail] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [role, setRole] = useState<AdminRole>('admin')
  const [password, setPassword] = useState('')

  const mutation = useMutation({
    mutationFn: () =>
      adminApi.createAdmin({
        email: email.trim(),
        display_name: displayName.trim() || null,
        role,
        password,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.admins.all })
      toast.success('已创建平台管理员')
      setEmail('')
      setDisplayName('')
      setRole('admin')
      setPassword('')
      onOpenChange(false)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>创建平台管理员</DialogTitle>
          <DialogDescription>仅活跃的 super_admin 可创建新管理员。</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <FormField htmlFor="ca-email" label="邮箱" required>
            <Input
              id="ca-email"
              type="email"
              required
              spellCheck={false}
              placeholder="ops@hyperllm.dev"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </FormField>
          <FormField htmlFor="ca-name" label="显示名称">
            <Input
              id="ca-name"
              type="text"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
            />
          </FormField>
          <FormField htmlFor="ca-role" label="角色">
            <Select value={role} onValueChange={(v) => v && setRole(v as AdminRole)}>
              <SelectTrigger id="ca-role">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="admin">平台管理员 (admin)</SelectItem>
                <SelectItem value="super_admin">超级管理员 (super_admin)</SelectItem>
              </SelectContent>
            </Select>
          </FormField>
          <FormField htmlFor="ca-pass" label="初始密码" required>
            <Input
              id="ca-pass"
              type="password"
              required
              minLength={8}
              autoComplete="new-password"
              placeholder="至少 8 位"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </FormField>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
              创建管理员
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function UserDetailForm({ user, onSaved }: { user: UserAccountDTO; onSaved: () => void }) {
  const [email, setEmail] = useState(user.email)
  const [displayName, setDisplayName] = useState(user.display_name ?? '')
  const [status, setStatus] = useState<AccountStatus>(user.status)

  const mutation = useMutation({
    mutationFn: () =>
      adminApi.updateUser(user.id, {
        email: email.trim(),
        display_name: displayName.trim() || null,
        status,
      }),
    onSuccess: () => {
      toast.success('已更新租户用户（非活跃状态已同步吊销会话）')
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
      className="space-y-4"
    >
      <FormField htmlFor="du-email" label="邮箱" required>
        <Input
          id="du-email"
          type="email"
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
      </FormField>
      <FormField htmlFor="du-name" label="显示名称">
        <Input
          id="du-name"
          type="text"
          value={displayName}
          onChange={(e) => setDisplayName(e.target.value)}
        />
      </FormField>
      <FormField
        htmlFor="du-status"
        label="账号状态"
        hint="切换为停用或关闭将立即吊销该用户所有 Console 活跃会话。"
      >
        <Select value={status} onValueChange={(v) => v && setStatus(v as AccountStatus)}>
          <SelectTrigger id="du-status">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="active">正常 (active)</SelectItem>
            <SelectItem value="suspended">已停用 (suspended)</SelectItem>
            <SelectItem value="closed">已关闭 (closed)</SelectItem>
          </SelectContent>
        </Select>
      </FormField>
      <SheetFooter className="bg-transparent px-0">
        <Button type="submit" disabled={mutation.isPending}>
          {mutation.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
          保存修改
        </Button>
      </SheetFooter>
    </form>
  )
}

function UserDetailSheet({ userId, onClose }: { userId: string | null; onClose: () => void }) {
  const queryClient = useQueryClient()

  const userQuery = useQuery({
    queryKey: adminQueryKeys.users.detail(userId ?? ''),
    queryFn: () => adminApi.getUser(userId!),
    enabled: Boolean(userId),
  })

  const workspacesQuery = useQuery({
    queryKey: adminQueryKeys.users.workspaces(userId ?? ''),
    queryFn: () => adminApi.listWorkspacesByUser(userId!),
    enabled: Boolean(userId),
  })

  const user = userQuery.data
  const workspaces = workspacesQuery.data ?? []

  return (
    <Sheet open={Boolean(userId)} onOpenChange={(open) => !open && onClose()}>
      <SheetContent className="flex flex-col sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>租户用户详情</SheetTitle>
          <SheetDescription className="font-mono text-xs">{user?.id ?? userId}</SheetDescription>
        </SheetHeader>

        <div className="flex-1 space-y-6 overflow-y-auto px-6 py-4">
          {userQuery.isLoading ? (
            <Skeleton className="h-44 w-full rounded-[14px]" />
          ) : userQuery.isError ? (
            <QueryErrorCard error={userQuery.error} onRetry={() => void userQuery.refetch()} />
          ) : user ? (
            <>
              <UserDetailForm
                key={`${user.id}-${user.updated_at}`}
                user={user}
                onSaved={() => {
                  void queryClient.invalidateQueries({ queryKey: adminQueryKeys.users.all })
                }}
              />

              <section className="space-y-2.5">
                <h3 className="flex items-center gap-1.5 text-[13px] font-semibold text-foreground">
                  <Building2 className="size-4 text-muted-foreground" strokeWidth={1.75} />
                  <span>所属工作区（{workspaces.length}）</span>
                </h3>
                {workspacesQuery.isLoading ? (
                  <Skeleton className="h-20 w-full rounded-[12px]" />
                ) : workspaces.length === 0 ? (
                  <p className="rounded-[12px] bg-(--bg-grouped) px-4 py-3 text-xs text-muted-foreground">
                    该用户尚未加入任何工作区。
                  </p>
                ) : (
                  <ul className="space-y-2">
                    {workspaces.map((ws) => {
                      const wst = formatWorkspaceStatus(ws.status)
                      return (
                        <li key={ws.id}>
                          <Link
                            to={`/workspaces/${ws.id}`}
                            onClick={onClose}
                            className="flex items-center justify-between gap-2 rounded-[12px] bg-(--bg-grouped) px-3.5 py-2.5 text-xs transition-colors hover:bg-(--fill-2)"
                          >
                            <div className="min-w-0">
                              <div className="truncate font-medium text-foreground">{ws.name}</div>
                              <div className="font-mono text-[11px] text-muted-foreground">
                                {ws.slug}
                              </div>
                            </div>
                            <StatusBadge label={wst.label} tone={wst.tone} />
                          </Link>
                        </li>
                      )
                    })}
                  </ul>
                )}
              </section>
            </>
          ) : null}
        </div>
      </SheetContent>
    </Sheet>
  )
}

function AdminDetailForm({
  admin,
  isSuperAdmin,
  onSaved,
}: {
  admin: AdminAccountDTO
  isSuperAdmin: boolean
  onSaved: () => void
}) {
  const [email, setEmail] = useState(admin.email)
  const [displayName, setDisplayName] = useState(admin.display_name ?? '')
  const [role, setRole] = useState<AdminRole>(admin.role)
  const [status, setStatus] = useState<AccountStatus>(admin.status)

  const mutation = useMutation({
    mutationFn: () =>
      adminApi.updateAdmin(admin.id, {
        email: email.trim(),
        display_name: displayName.trim() || null,
        role,
        status,
      }),
    onSuccess: () => {
      toast.success('管理员信息已更新')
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
      className="space-y-4"
    >
      <FormField htmlFor="da-email" label="邮箱" required>
        <Input
          id="da-email"
          type="email"
          required
          disabled={!isSuperAdmin}
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
      </FormField>
      <FormField htmlFor="da-name" label="显示名称">
        <Input
          id="da-name"
          type="text"
          disabled={!isSuperAdmin}
          value={displayName}
          onChange={(e) => setDisplayName(e.target.value)}
        />
      </FormField>
      <FormField
        htmlFor="da-role"
        label="管理员角色"
        hint="平台必须至少保留 1 名活跃 super_admin（违例返回 422）。"
      >
        <Select
          value={role}
          disabled={!isSuperAdmin}
          onValueChange={(v) => v && setRole(v as AdminRole)}
        >
          <SelectTrigger id="da-role">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="admin">平台管理员 (admin)</SelectItem>
            <SelectItem value="super_admin">超级管理员 (super_admin)</SelectItem>
          </SelectContent>
        </Select>
      </FormField>
      <FormField htmlFor="da-status" label="状态">
        <Select
          value={status}
          disabled={!isSuperAdmin}
          onValueChange={(v) => v && setStatus(v as AccountStatus)}
        >
          <SelectTrigger id="da-status">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="active">正常 (active)</SelectItem>
            <SelectItem value="suspended">已停用 (suspended)</SelectItem>
            <SelectItem value="closed">已关闭 (closed)</SelectItem>
          </SelectContent>
        </Select>
      </FormField>

      {isSuperAdmin ? (
        <SheetFooter className="bg-transparent px-0">
          <Button type="submit" disabled={mutation.isPending}>
            {mutation.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
            保存修改
          </Button>
        </SheetFooter>
      ) : null}
    </form>
  )
}

function AdminDetailSheet({
  adminId,
  isSuperAdmin,
  onClose,
}: {
  adminId: string | null
  isSuperAdmin: boolean
  onClose: () => void
}) {
  const queryClient = useQueryClient()

  const adminQuery = useQuery({
    queryKey: adminQueryKeys.admins.detail(adminId ?? ''),
    queryFn: () => adminApi.getAdmin(adminId!),
    enabled: Boolean(adminId),
  })

  const item = adminQuery.data

  return (
    <Sheet open={Boolean(adminId)} onOpenChange={(open) => !open && onClose()}>
      <SheetContent className="flex flex-col sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>平台管理员详情</SheetTitle>
          <SheetDescription className="font-mono text-xs">{item?.id ?? adminId}</SheetDescription>
        </SheetHeader>
        <div className="flex-1 space-y-5 overflow-y-auto px-6 py-4">
          {adminQuery.isLoading ? (
            <Skeleton className="h-44 w-full rounded-[14px]" />
          ) : adminQuery.isError ? (
            <QueryErrorCard error={adminQuery.error} onRetry={() => void adminQuery.refetch()} />
          ) : item ? (
            <AdminDetailForm
              key={`${item.id}-${item.updated_at}`}
              admin={item}
              isSuperAdmin={isSuperAdmin}
              onSaved={() => {
                void queryClient.invalidateQueries({ queryKey: adminQueryKeys.admins.all })
              }}
            />
          ) : null}
        </div>
      </SheetContent>
    </Sheet>
  )
}
