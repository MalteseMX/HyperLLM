import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Check, Copy, KeyRound, Loader2, RefreshCw, ShieldCheck, User } from 'lucide-react'
import { toast } from 'sonner'
import { useClipboard } from '../../hooks/use-clipboard'
import { getErrorMessage, type TOTPSetupDTO } from '../../lib/api-client'
import { formatLocalDateTime } from '../../lib/datetime'
import { formatAccountStatus, formatAdminRole } from '../../lib/formatters'
import { useAuth } from '../../stores/auth-store'
import { ConfirmDialog } from '../common/confirm-dialog'
import { FormField } from '../common/form-field'
import { StatusBadge } from '../common/status-badge'
import { Button } from '../ui/button'
import { Input } from '../ui/input'
import { Separator } from '../ui/separator'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '../ui/sheet'

interface SecurityDrawerProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onUpdateDisplayName?: (displayName: string | null) => Promise<void>
}

function DisplayNameForm({
  initialName,
  onSave,
}: {
  initialName: string
  onSave: (displayName: string | null) => Promise<void>
}) {
  const [draft, setDraft] = useState(initialName)
  const profileMutation = useMutation({
    mutationFn: async () => {
      const trimmed = draft.trim()
      await onSave(trimmed ? trimmed : null)
    },
    onSuccess: () => toast.success('个人显示名称已更新'),
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        profileMutation.mutate()
      }}
      className="flex items-end gap-2"
    >
      <FormField htmlFor="sec-display-name" label="显示名称" className="flex-1">
        <Input
          id="sec-display-name"
          type="text"
          value={draft}
          placeholder="例如 张三"
          onChange={(e) => setDraft(e.target.value)}
          disabled={profileMutation.isPending}
        />
      </FormField>
      <Button type="submit" size="sm" disabled={profileMutation.isPending}>
        {profileMutation.isPending ? <Loader2 className="size-3.5 animate-spin" /> : null}
        保存名称
      </Button>
    </form>
  )
}

export function SecurityDrawer({
  open,
  onOpenChange,
  onUpdateDisplayName,
}: SecurityDrawerProps) {
  const { principal, setupTOTP, confirmTOTP, regenerateRecoveryCodes } = useAuth()
  const { copiedKey, copy } = useClipboard()

  const [totpSetup, setTotpSetup] = useState<TOTPSetupDTO | null>(null)
  const [totpCode, setTotpCode] = useState('')
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null)
  const [regenConfirmOpen, setRegenConfirmOpen] = useState(false)

  const setupMutation = useMutation({
    mutationFn: () => setupTOTP(),
    onSuccess: (res) => {
      setTotpSetup(res)
      setTotpCode('')
      setRecoveryCodes(null)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const confirmMutation = useMutation({
    mutationFn: () => confirmTOTP(totpCode),
    onSuccess: (res) => {
      setRecoveryCodes(res.codes ?? [])
      setTotpSetup(null)
      setTotpCode('')
      toast.success('已开启两步验证，请立即妥善保存一次性恢复码')
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const regenMutation = useMutation({
    mutationFn: () => regenerateRecoveryCodes(),
    onSuccess: (res) => {
      setRecoveryCodes(res.codes ?? [])
      setRegenConfirmOpen(false)
      toast.success('已重新生成 10 个一次性恢复码，旧恢复码已失效')
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const roleMeta = principal?.role ? formatAdminRole(principal.role) : null
  const statusMeta = principal ? formatAccountStatus(principal.status) : null

  return (
    <>
      <Sheet open={open} onOpenChange={onOpenChange}>
        <SheetContent className="flex flex-col sm:max-w-lg">
          <SheetHeader>
            <SheetTitle className="flex items-center gap-2">
              <ShieldCheck className="size-4 text-(--accent-text)" strokeWidth={1.75} aria-hidden="true" />
              <span>账号资料与安全</span>
            </SheetTitle>
            <SheetDescription className="flex flex-wrap items-center gap-2">
              <span>{principal?.email || '当前登录账号'}</span>
              {roleMeta ? <StatusBadge label={roleMeta.label} tone={roleMeta.tone} /> : null}
              {statusMeta ? <StatusBadge label={statusMeta.label} tone={statusMeta.tone} /> : null}
            </SheetDescription>
          </SheetHeader>

          <div className="flex-1 space-y-6 overflow-y-auto px-6 py-4">
            <section className="space-y-3" aria-labelledby="security-profile-heading">
              <h2 id="security-profile-heading" className="flex items-center gap-1.5 text-[14px] font-semibold">
                <User className="size-4 text-muted-foreground" strokeWidth={1.75} aria-hidden="true" />
                <span>个人资料</span>
              </h2>

              <dl className="grid grid-cols-1 gap-2 rounded-[14px] bg-(--bg-grouped) p-4 text-xs sm:grid-cols-2">
                <div>
                  <dt className="text-muted-foreground">邮箱</dt>
                  <dd className="mt-0.5 font-mono text-foreground">{principal?.email ?? '—'}</dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">创建时间</dt>
                  <dd className="mt-0.5 font-mono text-foreground">
                    {formatLocalDateTime(principal?.created_at)}
                  </dd>
                </div>
              </dl>

              {onUpdateDisplayName ? (
                <DisplayNameForm
                  key={`${principal?.id ?? 'anon'}-${principal?.display_name ?? ''}-${String(open)}`}
                  initialName={principal?.display_name ?? ''}
                  onSave={onUpdateDisplayName}
                />
              ) : null}
            </section>

            <Separator />

            <section className="space-y-3" aria-labelledby="security-totp-heading">
              <div className="flex items-center justify-between">
                <h2 id="security-totp-heading" className="flex items-center gap-1.5 text-[14px] font-semibold">
                  <KeyRound className="size-4 text-muted-foreground" strokeWidth={1.75} aria-hidden="true" />
                  <span>两步验证（TOTP）</span>
                </h2>
                <StatusBadge
                  label={principal?.totp_enabled ? '已开启' : '未开启'}
                  tone={principal?.totp_enabled ? 'success' : 'secondary'}
                />
              </div>

              {recoveryCodes && recoveryCodes.length > 0 ? (
                <div
                  role="status"
                  className="space-y-3 rounded-[14px] bg-(--status-warning-bg) p-4 text-xs"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold text-(--status-warning-fg)">
                      请立即保存一次性恢复码（仅展示一次）
                    </span>
                    <Button
                      type="button"
                      variant="outline"
                      size="xs"
                      onClick={() =>
                        void copy(recoveryCodes.join('\n'), {
                          key: 'all-recovery-codes',
                          successMessage: '已复制全部 10 个恢复码',
                        })
                      }
                    >
                      {copiedKey === 'all-recovery-codes' ? (
                        <>
                          <Check className="size-3 text-(--status-success-fg)" />
                          已复制
                        </>
                      ) : (
                        <>
                          <Copy className="size-3" />
                          复制全部
                        </>
                      )}
                    </Button>
                  </div>
                  <div className="grid grid-cols-2 gap-2 font-mono text-[12px] text-foreground">
                    {recoveryCodes.map((code) => (
                      <div key={code} className="rounded-[8px] bg-card px-2.5 py-1.5 text-center">
                        {code}
                      </div>
                    ))}
                  </div>
                </div>
              ) : null}

              {!principal?.totp_enabled ? (
                totpSetup ? (
                  <form
                    onSubmit={(e) => {
                      e.preventDefault()
                      if (totpCode.trim()) confirmMutation.mutate()
                    }}
                    className="space-y-3.5 rounded-[14px] bg-(--bg-grouped) p-4 text-xs"
                  >
                    <p className="leading-relaxed text-muted-foreground">
                      在验证器应用（Apple 密码 / 1Password / Google Authenticator）中添加以下密钥或配网 URI：
                    </p>
                    <div className="space-y-2">
                      <div className="flex items-center justify-between gap-2 rounded-[10px] bg-card px-3 py-2 font-mono text-xs">
                        <span className="truncate">{totpSetup.secret}</span>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-xs"
                          aria-label="复制 Base32 密钥"
                          onClick={() =>
                            void copy(totpSetup.secret, {
                              key: 'totp-secret',
                              successMessage: '已复制 TOTP 密钥',
                            })
                          }
                        >
                          {copiedKey === 'totp-secret' ? (
                            <Check className="size-3.5 text-(--status-success-fg)" />
                          ) : (
                            <Copy className="size-3.5" />
                          )}
                        </Button>
                      </div>
                      <div className="flex items-center justify-between gap-2 rounded-[10px] bg-card px-3 py-2 font-mono text-[11px] text-muted-foreground">
                        <span className="truncate">{totpSetup.otpauth_uri}</span>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-xs"
                          aria-label="复制 otpauth URI"
                          onClick={() =>
                            void copy(totpSetup.otpauth_uri, {
                              key: 'otpauth-uri',
                              successMessage: '已复制配网 URI',
                            })
                          }
                        >
                          {copiedKey === 'otpauth-uri' ? (
                            <Check className="size-3.5 text-(--status-success-fg)" />
                          ) : (
                            <Copy className="size-3.5" />
                          )}
                        </Button>
                      </div>
                    </div>

                    <FormField htmlFor="totp-confirm-code" label="输入 6 位动态验证码完成激活" required>
                      <Input
                        id="totp-confirm-code"
                        type="text"
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        spellCheck={false}
                        required
                        placeholder="000000"
                        value={totpCode}
                        onChange={(e) => setTotpCode(e.target.value)}
                        className="bg-card font-mono tracking-wider"
                      />
                    </FormField>

                    <div className="flex items-center gap-2">
                      <Button type="submit" size="sm" disabled={confirmMutation.isPending}>
                        {confirmMutation.isPending ? <Loader2 className="size-3.5 animate-spin" /> : null}
                        确认激活
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        onClick={() => setTotpSetup(null)}
                      >
                        取消
                      </Button>
                    </div>
                  </form>
                ) : (
                  <div className="space-y-3 rounded-[14px] bg-(--bg-grouped) p-4 text-xs text-muted-foreground">
                    <p>开启 TOTP 二步验证后，登录时将通过 HTTP 428 状态机要求输入动态验证码或一次性恢复码。</p>
                    <Button
                      type="button"
                      size="sm"
                      disabled={setupMutation.isPending}
                      onClick={() => setupMutation.mutate()}
                    >
                      {setupMutation.isPending ? <Loader2 className="size-3.5 animate-spin" /> : null}
                      初始化 TOTP 密钥
                    </Button>
                  </div>
                )
              ) : (
                <div className="space-y-3 rounded-[14px] bg-(--bg-grouped) p-4 text-xs text-muted-foreground">
                  <p>两步验证已激活。若备份恢复码即将用完或疑似泄漏，可重新生成 10 个新恢复码。</p>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => setRegenConfirmOpen(true)}
                  >
                    <RefreshCw className="size-3.5" strokeWidth={1.75} />
                    重新生成恢复码…
                  </Button>
                </div>
              )}
            </section>
          </div>
        </SheetContent>
      </Sheet>

      <ConfirmDialog
        open={regenConfirmOpen}
        onOpenChange={setRegenConfirmOpen}
        title="重新生成一次性恢复码？"
        description="将立即作废此前未使用的旧恢复码，并签发 10 个全新 10 位恢复码。"
        confirmLabel="确认生成"
        destructive
        loading={regenMutation.isPending}
        onConfirm={() => void regenMutation.mutateAsync()}
      />
    </>
  )
}
