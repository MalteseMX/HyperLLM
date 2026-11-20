import { useRef, useState } from 'react'
import type { FormEvent } from 'react'
import {
  ArrowLeft,
  Eye,
  EyeOff,
  KeyRound,
  Loader2,
  Lock,
  Mail,
  Moon,
  ShieldCheck,
  Sun,
} from 'lucide-react'
import { useColorScheme } from '../../hooks/color-scheme-context'
import { getErrorMessage, getRequestIDFromError } from '../../lib/api-client'
import { useAuth } from '../../stores/auth-store'
import { FormField } from '../common/form-field'
import { Button } from '../ui/button'
import { Input } from '../ui/input'

export interface LoginViewProps {
  title: string
  subtitle: string
  logoLabel?: string
  accentClassName?: string
  onSuccess: () => void
}

/**
 * Shared sign-in view with memory-only password retention for HTTP 428
 * second_factor_required (6-digit TOTP & 10-char recovery code toggle).
 */
export function LoginView({
  title,
  subtitle,
  logoLabel = 'H',
  accentClassName = 'bg-(--accent-fill)',
  onSuccess,
}: LoginViewProps) {
  const { login } = useAuth()
  const { resolvedScheme, toggleScheme } = useColorScheme()

  const emailRef = useRef<HTMLInputElement>(null)
  const passwordRef = useRef<HTMLInputElement>(null)
  const codeRef = useRef<HTMLInputElement>(null)

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [needsSecondFactor, setNeedsSecondFactor] = useState(false)
  const [useRecoveryCode, setUseRecoveryCode] = useState(false)
  const [factorCode, setFactorCode] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [errorMessage, setErrorMessage] = useState('')
  const [errorRequestId, setErrorRequestId] = useState('')

  const handlePasswordSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (!email.trim()) {
      setErrorMessage('请输入登录邮箱')
      setErrorRequestId('')
      emailRef.current?.focus()
      return
    }
    if (!password) {
      setErrorMessage('请输入登录密码')
      setErrorRequestId('')
      passwordRef.current?.focus()
      return
    }
    setSubmitting(true)
    setErrorMessage('')
    setErrorRequestId('')
    try {
      const outcome = await login({ email, password })
      if (outcome.secondFactorRequired) {
        setNeedsSecondFactor(true)
        setUseRecoveryCode(false)
        setFactorCode('')
        return
      }
      onSuccess()
    } catch (err) {
      setErrorMessage(getErrorMessage(err))
      setErrorRequestId(getRequestIDFromError(err))
      passwordRef.current?.focus()
    } finally {
      setSubmitting(false)
    }
  }

  const handleSecondFactorSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const clean = factorCode.trim()
    if (!clean) {
      setErrorMessage(useRecoveryCode ? '请输入 10 位一次性恢复码' : '请输入 6 位动态验证码')
      setErrorRequestId('')
      codeRef.current?.focus()
      return
    }
    setSubmitting(true)
    setErrorMessage('')
    setErrorRequestId('')
    try {
      const outcome = await login({
        email,
        password,
        totp_code: useRecoveryCode ? undefined : clean,
        recovery_code: useRecoveryCode ? clean : undefined,
      })
      if (outcome.secondFactorRequired) {
        setErrorMessage('请完成二步验证后再提交')
        return
      }
      onSuccess()
    } catch (err) {
      setErrorMessage(getErrorMessage(err))
      setErrorRequestId(getRequestIDFromError(err))
      codeRef.current?.focus()
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <main className="relative flex min-h-dvh items-center justify-center bg-(--bg-grouped) px-4 py-12">
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={resolvedScheme === 'dark' ? '切换为浅色模式' : '切换为深色模式'}
        onClick={toggleScheme}
        className="fixed top-4 right-4 rounded-full text-muted-foreground hover:text-foreground"
      >
        {resolvedScheme === 'dark' ? (
          <Sun className="size-4" strokeWidth={1.75} aria-hidden="true" />
        ) : (
          <Moon className="size-4" strokeWidth={1.75} aria-hidden="true" />
        )}
      </Button>

      <div className="apple-surface w-full max-w-[392px] rounded-[24px] p-8">
        <div className="flex flex-col items-center text-center">
          <div
            className={`flex size-13 items-center justify-center rounded-[15px] text-xl font-bold text-white shadow-xs ${accentClassName}`}
          >
            {logoLabel}
          </div>
          <h1 className="mt-4 text-[22px] font-semibold tracking-[-0.015em] text-foreground">
            {needsSecondFactor ? '两步验证' : title}
          </h1>
          <p className="mt-1 text-[13px] text-muted-foreground">
            {needsSecondFactor
              ? useRecoveryCode
                ? '输入启用 TOTP 时保存的 10 位一次性恢复码'
                : '输入身份验证器中的 6 位动态验证码'
              : subtitle}
          </p>
        </div>

        <div className="mt-6">
          {needsSecondFactor ? (
            <form onSubmit={(e) => void handleSecondFactorSubmit(e)} className="space-y-4" noValidate>
              <div className="flex items-start gap-2.5 rounded-[12px] bg-(--status-info-bg) px-3.5 py-2.5 text-xs text-(--status-info-fg)">
                <ShieldCheck className="mt-0.5 size-4 shrink-0" strokeWidth={1.75} aria-hidden="true" />
                <span>已完成密码验证（HTTP 428 二步验证拦截），密码仅暂存于页面内存。</span>
              </div>

              <FormField
                htmlFor="login-second-factor"
                label={useRecoveryCode ? '一次性恢复码' : '6 位验证器动态码'}
                required
              >
                <div className="relative">
                  <KeyRound
                    className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
                    strokeWidth={1.75}
                    aria-hidden="true"
                  />
                  <Input
                    ref={codeRef}
                    id="login-second-factor"
                    name={useRecoveryCode ? 'recovery_code' : 'totp_code'}
                    type="text"
                    inputMode={useRecoveryCode ? 'text' : 'numeric'}
                    autoComplete="one-time-code"
                    autoCapitalize={useRecoveryCode ? 'characters' : 'none'}
                    enterKeyHint="done"
                    spellCheck={false}
                    required
                    placeholder={useRecoveryCode ? '例如 ABCD2345EF' : '000000'}
                    value={factorCode}
                    onChange={(e) => {
                      setFactorCode(e.target.value)
                      if (errorMessage) setErrorMessage('')
                    }}
                    className="pl-9 font-mono tracking-wider"
                    disabled={submitting}
                    autoFocus
                  />
                </div>
              </FormField>

              {errorMessage ? (
                <div
                  role="alert"
                  className="space-y-1 rounded-[10px] bg-(--status-danger-bg) px-3 py-2 text-xs font-medium text-(--status-danger-fg)"
                >
                  <p>{errorMessage}</p>
                  {errorRequestId ? (
                    <p className="font-mono text-[11px] opacity-85">request_id: {errorRequestId}</p>
                  ) : null}
                </div>
              ) : null}

              <Button type="submit" size="lg" className="w-full" disabled={submitting}>
                {submitting ? (
                  <>
                    <Loader2 className="size-4 animate-spin" />
                    正在验证…
                  </>
                ) : (
                  '完成登录'
                )}
              </Button>

              <div className="space-y-1 pt-1">
                <Button
                  type="button"
                  variant="link"
                  size="sm"
                  className="w-full text-xs"
                  disabled={submitting}
                  onClick={() => {
                    setUseRecoveryCode((prev) => !prev)
                    setFactorCode('')
                    setErrorMessage('')
                    setErrorRequestId('')
                    codeRef.current?.focus()
                  }}
                >
                  {useRecoveryCode ? '返回使用 6 位验证器动态码' : '无法使用验证器？使用恢复码'}
                </Button>

                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="w-full text-xs text-muted-foreground"
                  disabled={submitting}
                  onClick={() => {
                    setNeedsSecondFactor(false)
                    setUseRecoveryCode(false)
                    setFactorCode('')
                    setErrorMessage('')
                    setErrorRequestId('')
                  }}
                >
                  <ArrowLeft className="size-3.5" strokeWidth={1.75} />
                  返回邮箱密码登录
                </Button>
              </div>
            </form>
          ) : (
            <form onSubmit={(e) => void handlePasswordSubmit(e)} className="space-y-4" noValidate>
              <FormField htmlFor="login-email" label="邮箱账号" required>
                <div className="relative">
                  <Mail
                    className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
                    strokeWidth={1.75}
                    aria-hidden="true"
                  />
                  <Input
                    ref={emailRef}
                    id="login-email"
                    name="email"
                    type="email"
                    autoComplete="username"
                    autoCapitalize="none"
                    spellCheck={false}
                    enterKeyHint="next"
                    required
                    placeholder="name@example.com"
                    value={email}
                    onChange={(e) => {
                      setEmail(e.target.value)
                      if (errorMessage) setErrorMessage('')
                    }}
                    className="pl-9"
                    disabled={submitting}
                    autoFocus
                  />
                </div>
              </FormField>

              <FormField htmlFor="login-password" label="登录密码" required>
                <div className="relative">
                  <Lock
                    className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
                    strokeWidth={1.75}
                    aria-hidden="true"
                  />
                  <Input
                    ref={passwordRef}
                    id="login-password"
                    name="password"
                    type={showPassword ? 'text' : 'password'}
                    autoComplete="current-password"
                    enterKeyHint="done"
                    required
                    placeholder="请输入登录密码"
                    value={password}
                    onChange={(e) => {
                      setPassword(e.target.value)
                      if (errorMessage) setErrorMessage('')
                    }}
                    className="pr-10 pl-9"
                    disabled={submitting}
                  />
                  <button
                    type="button"
                    aria-pressed={showPassword}
                    aria-label={showPassword ? '隐藏密码' : '显示密码'}
                    onClick={() => setShowPassword((v) => !v)}
                    className="absolute top-1/2 right-2.5 flex size-7 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground hover:text-foreground"
                  >
                    {showPassword ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                  </button>
                </div>
              </FormField>

              {errorMessage ? (
                <div
                  role="alert"
                  className="space-y-1 rounded-[10px] bg-(--status-danger-bg) px-3 py-2 text-xs font-medium text-(--status-danger-fg)"
                >
                  <p>{errorMessage}</p>
                  {errorRequestId ? (
                    <p className="font-mono text-[11px] opacity-85">request_id: {errorRequestId}</p>
                  ) : null}
                </div>
              ) : null}

              <Button type="submit" size="lg" className="w-full" disabled={submitting}>
                {submitting ? (
                  <>
                    <Loader2 className="size-4 animate-spin" />
                    正在登录…
                  </>
                ) : (
                  '登录'
                )}
              </Button>
            </form>
          )}
        </div>
      </div>
    </main>
  )
}
