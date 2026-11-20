import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Check, ChevronsUpDown, Plus, ShieldCheck } from 'lucide-react'
import { toast } from 'sonner'
import {
  AppShell,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  FormField,
  Input,
  StatusBadge,
  cn,
  formatMemberRole,
  getErrorMessage,
  useAuth,
} from '@hyperllm/shared'
import { consoleApi } from '@/lib/api/console'
import { consoleQueryKeys } from '@/lib/api/query-keys'
import type { UserAccountDTO } from '@/lib/types/console'
import { useWorkspace } from '@/stores/workspace-store'
import { CONSOLE_NAV_GROUPS, CONSOLE_NAV_ITEMS } from './nav-items'

export function ConsoleShell() {
  const queryClient = useQueryClient()
  const { updatePrincipalLocal } = useAuth<UserAccountDTO>()
  const { workspaces, activeWorkspace, activeWorkspaceId, setActiveWorkspaceId, myRole } =
    useWorkspace()

  const [createOpen, setCreateOpen] = useState(false)
  const roleMeta = myRole ? formatMemberRole(myRole) : null

  return (
    <>
      <AppShell
        appName="HyperLLM"
        appSubtitle="开发者控制台 · Console"
        logoLabel="H"
        logoClassName="bg-[#007aff]"
        sidebarStorageKey="hyperllm.console.sidebar.collapsed"
        navGroups={CONSOLE_NAV_GROUPS}
        navItems={CONSOLE_NAV_ITEMS}
        onUpdateDisplayName={async (displayName) => {
          const updated = await consoleApi.updateMe({ display_name: displayName })
          updatePrincipalLocal(updated)
        }}
        toolbarBadge={
          <div className="flex items-center gap-1.5">
            {activeWorkspace?.zdr_enabled ? (
              <StatusBadge label="ZDR" tone="default" />
            ) : null}
            {roleMeta ? <StatusBadge label={roleMeta.label} tone={roleMeta.tone} /> : null}
          </div>
        }
        sidebarTopSlot={(collapsed) => (
          <div className="px-3 pb-2">
            <DropdownMenu>
              <DropdownMenuTrigger
                aria-label="切换当前工作区"
                className={cn(
                  'flex w-full cursor-pointer items-center rounded-[12px] bg-(--bg-grouped) px-2.5 py-2 text-left transition-colors hover:bg-(--fill-2) outline-none focus-visible:ring-2 focus-visible:ring-(--accent)',
                  collapsed ? 'justify-center px-0' : 'justify-between gap-2',
                )}
              >
                {collapsed ? (
                  <span className="flex size-7 items-center justify-center rounded-[8px] bg-(--accent-fill)/15 text-xs font-bold text-(--accent-text)">
                    {activeWorkspace?.name.slice(0, 1).toUpperCase() ?? '+'}
                  </span>
                ) : (
                  <>
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-1.5">
                        <span className="truncate text-[13px] font-semibold text-foreground">
                          {activeWorkspace?.name ?? '选择工作区'}
                        </span>
                        {activeWorkspace?.zdr_enabled ? (
                          <ShieldCheck
                            className="size-3.5 shrink-0 text-(--accent-text)"
                            aria-label="已开启 ZDR"
                          />
                        ) : null}
                      </div>
                      <div className="truncate font-mono text-[11px] text-muted-foreground">
                        {activeWorkspace ? activeWorkspace.slug : '暂无工作区'}
                      </div>
                    </div>
                    <ChevronsUpDown className="size-4 shrink-0 text-muted-foreground" />
                  </>
                )}
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start" side="right" className="w-60">
                <DropdownMenuGroup>
                  <DropdownMenuLabel>我的工作区</DropdownMenuLabel>
                  {workspaces.length === 0 ? (
                    <div className="px-2.5 py-2 text-xs text-muted-foreground">暂无加入的工作区</div>
                  ) : (
                    workspaces.map((ws) => (
                      <DropdownMenuItem
                        key={ws.id}
                        onClick={() => setActiveWorkspaceId(ws.id)}
                        className="flex items-center justify-between gap-2"
                      >
                        <div className="min-w-0">
                          <div className="truncate text-xs font-medium">{ws.name}</div>
                          <div className="truncate font-mono text-[10px] text-muted-foreground">
                            {ws.slug}
                          </div>
                        </div>
                        {ws.id === activeWorkspaceId ? (
                          <Check className="size-3.5 shrink-0 text-(--accent-text)" />
                        ) : null}
                      </DropdownMenuItem>
                    ))
                  )}
                </DropdownMenuGroup>
                <DropdownMenuSeparator />
                <DropdownMenuItem onClick={() => setCreateOpen(true)}>
                  <Plus className="size-3.5" />
                  <span>新建工作区…</span>
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        )}
      />

      <CreateWorkspaceDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        onCreated={(wsId) => {
          void queryClient.invalidateQueries({ queryKey: consoleQueryKeys.workspaces.all })
          setActiveWorkspaceId(wsId)
        }}
      />
    </>
  )
}

function CreateWorkspaceDialog({
  open,
  onOpenChange,
  onCreated,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (workspaceId: string) => void
}) {
  const [name, setName] = useState('')
  const [slug, setSlug] = useState('')

  const mutation = useMutation({
    mutationFn: () =>
      consoleApi.createWorkspace({
        name: name.trim(),
        slug: slug.trim(),
      }),
    onSuccess: (created) => {
      toast.success(`工作区「${created.name}」已创建，已切换为当前工作区`)
      setName('')
      setSlug('')
      onOpenChange(false)
      onCreated(created.id)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[420px]">
        <DialogHeader>
          <DialogTitle>新建工作区</DialogTitle>
          <DialogDescription>
            你会自动成为该工作区的所有者 (owner)，可在其下创建项目与 API Key。
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (!name.trim() || !slug.trim()) {
              toast.error('请填写工作区名称与 Slug')
              return
            }
            mutation.mutate()
          }}
          className="space-y-4"
        >
          <FormField htmlFor="console-ws-name" label="工作区名称" required>
            <Input
              id="console-ws-name"
              placeholder="例如 AI Lab"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </FormField>
          <FormField
            htmlFor="console-ws-slug"
            label="唯一标识 (Slug)"
            required
            hint="建议小写字母、数字和连字符，例如 ai-lab"
          >
            <Input
              id="console-ws-slug"
              placeholder="ai-lab"
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
            />
          </FormField>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '创建中…' : '创建工作区'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
