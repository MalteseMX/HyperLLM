import { useEffect, useState } from 'react'
import QRCode from 'qrcode'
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
  getCurrentUser,
  regenerateRecoveryCodes,
  setupTotp,
  updateCurrentUser,
} from '@/lib/api/endpoints'
import { formatDateTime } from '@/lib/format'
import type { TotpSetup } from '@/lib/api/types'
import { useAuth } from '@/features/auth/auth-context'

const confirmSchema = z.object({
  code: z.string().regex(/^\d{6}$/, '请输入 6 位数字'),
})

type ConfirmValues = z.infer<typeof confirmSchema>

function TotpQrCode({ uri }: { uri: string }) {
  const [image, setImage] = useState<{ dataUrl: string } | { failed: true } | null>(null)

  useEffect(() => {
    let active = true
    QRCode.toDataURL(uri, { width: 240, margin: 4 }).then(
      (dataUrl) => {
        if (active) {
          setImage({ dataUrl })
        }
      },
      () => {
        if (active) {
          setImage({ failed: true })
        }
      },
    )
    return () => {
      active = false
    }
  }, [uri])

  if (!image) {
    return <p role="status" className="text-sm text-muted-foreground">正在生成二维码…</p>
  }
  if ('failed' in image) {
    return <p role="alert" className="text-sm text-destructive">二维码生成失败，可使用下方密钥手动添加。</p>
  }
  return (
    <img
      src={image.dataUrl}
      alt="使用验证器扫描此二维码以添加 HyperLLM 账户"
      width={240}
      height={240}
      className="mx-auto rounded-lg"
    />
  )
}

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
      [`HyperLLM 用户恢复码\n\n${codes.join('\n')}\n`],
      { type: 'text/plain;charset=utf-8' },
    )
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = 'hyperllm-recovery-codes.txt'
    link.click()
    URL.revokeObjectURL(url)
  }

  return (
    <Dialog open={open} onOpenChange={(next) => { if (next) onOpenChange(true) }}>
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
  const { user, setUser } = useAuth()
  const queryClient = useQueryClient()
  const [displayName, setDisplayName] = useState(user?.displayName ?? '')
  const [setupData, setSetupData] = useState<TotpSetup | null>(null)
  const [setupOpen, setSetupOpen] = useState(false)
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null)
  const [recoveryOpen, setRecoveryOpen] = useState(false)
  const [regenerateOpen, setRegenerateOpen] = useState(false)

  const meQuery = useQuery({
    queryKey: ['user', 'me'],
    queryFn: getCurrentUser,
    initialData: user ?? undefined,
  })
  const me = meQuery.data ?? user

  const confirmForm = useForm<ConfirmValues>({
    resolver: zodResolver(confirmSchema),
    defaultValues: { code: '' },
  })

  const profileMutation = useMutation({
    mutationFn: updateCurrentUser,
    onSuccess: (data) => {
      queryClient.setQueryData(['user', 'me'], data)
      setUser(data)
    },
  })

  const setupMutation = useMutation({
    mutationFn: setupTotp,
    onSuccess: (data) => {
      setSetupData(data)
      setSetupOpen(true)
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 409) {
        void queryClient.invalidateQueries({ queryKey: ['user', 'me'] })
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
      void queryClient.invalidateQueries({ queryKey: ['user', 'me'] })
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
            <dt className="text-xs text-muted-foreground">用户 ID</dt>
            <dd className="flex items-center gap-1 break-all text-sm font-mono">{me.id}<CopyButton value={me.id} /></dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">邮箱</dt>
            <dd className="text-sm">{me.email}</dd>
          </div>
          <div className="flex flex-col gap-1">
            <dt className="text-xs text-muted-foreground">显示名称</dt>
            <dd className="text-sm">{me.displayName || '—'}</dd>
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

      <form className="flex max-w-md flex-col gap-3" onSubmit={(event) => { event.preventDefault(); profileMutation.mutate(displayName) }}>
        <Field><FieldLabel htmlFor="display-name">修改显示名称</FieldLabel>
          <Input id="display-name" value={displayName} maxLength={120} onChange={(event) => setDisplayName(event.target.value)} />
        </Field>
        {profileMutation.error ? <ErrorState error={profileMutation.error} title="保存失败" /> : null}
        <div><Button type="submit" disabled={profileMutation.isPending || displayName === (me.displayName ?? '')}>保存</Button></div>
      </form>
      <Separator />

      <section className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-col gap-1">
            <h2 className="text-base font-medium">两步验证</h2>
            <p className="text-sm text-muted-foreground">
              登录时使用验证器验证码，无法使用验证器时可用恢复码。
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
              onClick={() => {
                regenerateMutation.reset()
                setRegenerateOpen(true)
              }}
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
              用验证器扫描二维码，再输入生成的 6 位验证码。
            </SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={confirmForm.handleSubmit((values) =>
              confirmMutation.mutate(values.code),
            )}
            noValidate
          >
            {setupOpen && setupData ? (
              <TotpQrCode key={setupData.otpauthUri} uri={setupData.otpauthUri} />
            ) : null}
            <details className="rounded-lg border p-3">
              <summary className="cursor-pointer text-sm font-medium">无法扫码？手动输入密钥</summary>
              <div className="mt-3 flex flex-col gap-4">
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
              </div>
            </details>

            {confirmMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>验证失败</AlertTitle>
                <AlertDescription>
                  {confirmMutation.error instanceof ApiError
                    ? confirmMutation.error.message
                    : '请重试。'}
                  {confirmMutation.error instanceof ApiError && confirmMutation.error.requestId ? (
                    <span className="mt-1 block font-mono text-xs">requestId: {confirmMutation.error.requestId}</span>
                  ) : null}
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
        onOpenChange={(open) => {
          setRecoveryOpen(open)
          if (!open) setRecoveryCodes(null)
        }}
      />

      <ConfirmDialog
        open={regenerateOpen}
        onOpenChange={setRegenerateOpen}
        title="重新生成恢复码"
        description="现有恢复码会立即失效。"
        confirmLabel={regenerateMutation.isError ? '重试' : '生成'}
        error={regenerateMutation.error ? (
          <ErrorState error={regenerateMutation.error} title="恢复码生成失败" />
        ) : null}
        pending={regenerateMutation.isPending}
        onConfirm={() => regenerateMutation.mutate()}
      />
    </div>
  )
}
