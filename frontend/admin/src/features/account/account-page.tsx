import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { CopyButton } from '@/components/common/copy-button'
import { ErrorState } from '@/components/common/error-state'
import { PageHeader } from '@/components/common/page-header'
import { StatusBadge } from '@/components/common/status-badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Field, FieldError, FieldLabel } from '@/components/ui/field'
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
import { ApiError } from '@/lib/api/client'
import {
  confirmTotp,
  getCurrentAdmin,
  regenerateRecoveryCodes,
  setupTotp,
} from '@/lib/api/endpoints'
import { formatDateTime } from '@/lib/format'
import { roleLabel } from '@/lib/labels'
import type { TotpSetup } from '@/lib/api/types'
import { useAuth } from '@/features/auth/auth-context'

const confirmSchema = z.object({
  code: z.string().regex(/^\d{6}$/, '请输入 6 位数字'),
})

type ConfirmValues = z.infer<typeof confirmSchema>

function RecoveryCodesDialog({
  codes,
  open,
  onOpenChange,
}: {
  codes: string[] | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const text = codes?.join('\n') ?? ''

  function download() {
    if (!codes) {
      return
    }
    const blob = new Blob(
      [`HyperLLM 管理员恢复码\n\n${codes.join('\n')}\n`],
      { type: 'text/plain;charset=utf-8' },
    )
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = 'hyperllm-admin-recovery-codes.txt'
    link.click()
    URL.revokeObjectURL(url)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>恢复码</DialogTitle>
          <DialogDescription>
            每个恢复码只能使用一次，关闭后不再显示。
          </DialogDescription>
        </DialogHeader>
        <div className="grid grid-cols-2 gap-2 rounded-lg bg-muted p-3 font-mono text-xs">
          {codes?.map((code) => (
            <span key={code}>{code}</span>
          ))}
        </div>
        <DialogFooter>
          <CopyButton value={text} label="复制全部" size="sm" />
          <Button type="button" variant="outline" onClick={download}>
            下载 .txt
          </Button>
          <Button type="button" onClick={() => onOpenChange(false)}>
            我已保存
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function AccountPage() {
  const { admin } = useAuth()
  const queryClient = useQueryClient()
  const [setupData, setSetupData] = useState<TotpSetup | null>(null)
  const [setupOpen, setSetupOpen] = useState(false)
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null)
  const [recoveryOpen, setRecoveryOpen] = useState(false)
  const [regenerateOpen, setRegenerateOpen] = useState(false)

  const meQuery = useQuery({
    queryKey: ['admin', 'me'],
    queryFn: getCurrentAdmin,
    initialData: admin ?? undefined,
  })
  const me = meQuery.data ?? admin

  const confirmForm = useForm<ConfirmValues>({
    resolver: zodResolver(confirmSchema),
    defaultValues: { code: '' },
  })

  const setupMutation = useMutation({
    mutationFn: setupTotp,
    onSuccess: (data) => {
      setSetupData(data)
      setSetupOpen(true)
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 409) {
        void queryClient.invalidateQueries({ queryKey: ['admin', 'me'] })
      }
    },
  })

  const confirmMutation = useMutation({
    mutationFn: confirmTotp,
    onSuccess: (data) => {
      setSetupOpen(false)
      setSetupData(null)
      confirmForm.reset()
      setRecoveryCodes(data.codes)
      setRecoveryOpen(true)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'me'] })
    },
  })

  const regenerateMutation = useMutation({
    mutationFn: regenerateRecoveryCodes,
    onSuccess: (data) => {
      setRegenerateOpen(false)
      setRecoveryCodes(data.codes)
      setRecoveryOpen(true)
    },
  })

  function closeSetup(open: boolean) {
    setSetupOpen(open)
    if (!open) {
      setSetupData(null)
      confirmForm.reset()
      confirmMutation.reset()
    }
  }

  if (!me) {
    return null
  }

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <PageHeader title="账户安全" />

      <section className="flex flex-col gap-4">
        <h2 className="text-base font-medium">账户信息</h2>
        <dl className="grid gap-4 sm:grid-cols-2">
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">邮箱</dt>
            <dd className="text-sm">{me.email}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">显示名称</dt>
            <dd className="text-sm">{me.displayName || '—'}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">角色</dt>
            <dd className="text-sm">{roleLabel(me.role)}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">状态</dt>
            <dd>
              <StatusBadge status={me.status} />
            </dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">创建时间</dt>
            <dd className="text-sm tabular-nums">{formatDateTime(me.createdAt)}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">更新时间</dt>
            <dd className="text-sm tabular-nums">{formatDateTime(me.updatedAt)}</dd>
          </div>
        </dl>
      </section>

      <Separator />

      <section className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-col gap-1">
            <h2 className="text-base font-medium">两步验证</h2>
            <p className="text-sm text-muted-foreground">
              TOTP 验证器或一次性恢复码。
            </p>
          </div>
          <StatusBadge status={me.totpEnabled ? 'active' : 'disabled'} />
        </div>

        {setupMutation.error ? (
          <ErrorState
            error={setupMutation.error}
            title="无法启用两步验证"
          />
        ) : null}

        {me.totpEnabled ? (
          <div>
            <Button
              type="button"
              variant="outline"
              onClick={() => setRegenerateOpen(true)}
            >
              重新生成恢复码
            </Button>
          </div>
        ) : (
          <div>
            <Button
              type="button"
              disabled={setupMutation.isPending}
              onClick={() => setupMutation.mutate()}
            >
              {setupMutation.isPending ? '正在初始化…' : '启用两步验证'}
            </Button>
          </div>
        )}
      </section>

      <Sheet open={setupOpen} onOpenChange={closeSetup}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>启用两步验证</SheetTitle>
            <SheetDescription>
              将密钥添加到验证器，再输入生成的 6 位验证码。
            </SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={confirmForm.handleSubmit((values) =>
              confirmMutation.mutate(values.code),
            )}
            noValidate
          >
            <Field>
              <FieldLabel>密钥</FieldLabel>
              <div className="flex items-center gap-2 rounded-lg bg-muted p-2">
                <code className="min-w-0 flex-1 break-all font-mono text-xs">
                  {setupData?.secret ?? ''}
                </code>
                <CopyButton value={setupData?.secret ?? ''} />
              </div>
            </Field>

            <Field>
              <FieldLabel>otpauth URI</FieldLabel>
              <div className="flex items-center gap-2 rounded-lg bg-muted p-2">
                <code className="min-w-0 flex-1 break-all font-mono text-xs">
                  {setupData?.otpauthUri ?? ''}
                </code>
                <CopyButton value={setupData?.otpauthUri ?? ''} />
              </div>
            </Field>

            {confirmMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>验证失败</AlertTitle>
                <AlertDescription>
                  {confirmMutation.error instanceof ApiError
                    ? confirmMutation.error.message
                    : '请重试。'}
                </AlertDescription>
              </Alert>
            ) : null}

            <Field data-invalid={!!confirmForm.formState.errors.code}>
              <FieldLabel htmlFor="totp-code">验证码</FieldLabel>
              <Input
                id="totp-code"
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={6}
                aria-invalid={!!confirmForm.formState.errors.code}
                {...confirmForm.register('code')}
              />
              <FieldError errors={[confirmForm.formState.errors.code]} />
            </Field>

            <SheetFooter className="px-0">
              <Button
                type="submit"
                disabled={confirmMutation.isPending}
              >
                {confirmMutation.isPending ? '验证中…' : '确认启用'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      <RecoveryCodesDialog
        codes={recoveryCodes}
        open={recoveryOpen}
        onOpenChange={setRecoveryOpen}
      />

      <ConfirmDialog
        open={regenerateOpen}
        onOpenChange={setRegenerateOpen}
        title="重新生成恢复码"
        description="现有恢复码会立即失效。"
        confirmLabel="生成"
        pending={regenerateMutation.isPending}
        onConfirm={() => regenerateMutation.mutate()}
      />
    </div>
  )
}
