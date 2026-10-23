import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { EyeIcon, EyeOffIcon } from 'lucide-react'
import { useForm } from 'react-hook-form'
import { Navigate, useLocation, useNavigate } from 'react-router'
import { z } from 'zod'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from '@/components/ui/input-group'
import { Input } from '@/components/ui/input'
import { AuthSplash } from '@/components/common/auth-splash'
import { ApiError } from '@/lib/api/client'
import { useAuth } from '@/features/auth/auth-context'

const loginSchema = z.object({
  email: z.email('请输入有效邮箱'),
  password: z.string().min(1, '请输入密码'),
  code: z.string().optional(),
})

type LoginFormValues = z.infer<typeof loginSchema>

export function LoginPage() {
  const { status, login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [step, setStep] = useState<'credentials' | 'totp' | 'recovery'>('credentials')
  const [showPassword, setShowPassword] = useState(false)
  const [serverError, setServerError] = useState<ApiError | null>(null)

  const form = useForm<LoginFormValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: {
      email: '',
      password: '',
      code: '',
    },
  })

  function changeStep(next: 'credentials' | 'totp' | 'recovery') {
    form.setValue('code', '')
    form.clearErrors('code')
    setServerError(null)
    setStep(next)
  }

  if (status === 'booting') {
    return <AuthSplash />
  }

  if (status === 'authenticated') {
    const from = (location.state as { from?: string } | null)?.from
    return <Navigate to={from ?? '/'} replace />
  }

  const onSubmit = form.handleSubmit(async (values) => {
    setServerError(null)
    const code = values.code?.trim() ?? ''
    if (step !== 'credentials' && !code) {
      form.setError('code', { message: step === 'totp' ? '请输入验证码' : '请输入恢复码' })
      return
    }
    if (step === 'totp' && !/^\d{6}$/.test(code)) {
      form.setError('code', { message: '请输入 6 位数字验证码' })
      return
    }
    try {
      await login({
        email: values.email,
        password: values.password,
        ...(step !== 'credentials'
          ? step === 'totp'
            ? { totpCode: code }
            : { recoveryCode: code }
          : {}),
      })
      const from = (location.state as { from?: string } | null)?.from
      navigate(from ?? '/', { replace: true })
    } catch (error) {
      if (error instanceof ApiError && error.code === 'second_factor_required') {
        changeStep('totp')
      } else if (error instanceof ApiError) {
        setServerError(error)
      } else {
        setServerError(new ApiError(0, 'unknown_error', '登录失败', ''))
      }
    }
  })

  return (
    <main className="grid min-h-svh place-items-center px-4 py-10">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle>{step === 'credentials' ? '登录用户控制台' : '两步验证'}</CardTitle>
          <CardDescription>
            {step === 'credentials' ? '输入账号邮箱和密码。' : `正在验证 ${form.getValues('email')}`}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={onSubmit} noValidate>
            <FieldGroup>
              {serverError ? (
                <Alert variant="destructive">
                  <AlertTitle>登录失败</AlertTitle>
                  <AlertDescription>
                    {serverError.message}
                    {serverError.requestId ? (
                      <span className="mt-1 block font-mono text-xs">
                        requestId: {serverError.requestId}
                      </span>
                    ) : null}
                  </AlertDescription>
                </Alert>
              ) : null}

              {step === 'credentials' ? (
                <>
                  <Field data-invalid={!!form.formState.errors.email}>
                    <FieldLabel htmlFor="email">邮箱</FieldLabel>
                    <Input
                      id="email"
                      type="email"
                      autoComplete="username"
                      aria-invalid={!!form.formState.errors.email}
                      {...form.register('email')}
                    />
                    <FieldError errors={[form.formState.errors.email]} />
                  </Field>

                  <Field data-invalid={!!form.formState.errors.password}>
                    <FieldLabel htmlFor="password">密码</FieldLabel>
                    <InputGroup>
                      <InputGroupInput
                        id="password"
                        type={showPassword ? 'text' : 'password'}
                        autoComplete="current-password"
                        aria-invalid={!!form.formState.errors.password}
                        {...form.register('password')}
                      />
                      <InputGroupAddon align="inline-end">
                        <InputGroupButton
                          size="icon-xs"
                          aria-label={showPassword ? '隐藏密码' : '显示密码'}
                          onClick={() => setShowPassword((current) => !current)}
                        >
                          {showPassword ? <EyeOffIcon /> : <EyeIcon />}
                        </InputGroupButton>
                      </InputGroupAddon>
                    </InputGroup>
                    <FieldError errors={[form.formState.errors.password]} />
                  </Field>

                </>
              ) : (
                <Field data-invalid={!!form.formState.errors.code}>
                  <FieldLabel htmlFor="login-code">
                    {step === 'totp' ? '验证码' : '恢复码'}
                  </FieldLabel>
                  <Input
                    key={step}
                    id="login-code"
                    autoFocus
                    autoComplete={step === 'totp' ? 'one-time-code' : 'off'}
                    inputMode={step === 'totp' ? 'numeric' : 'text'}
                    maxLength={step === 'totp' ? 6 : undefined}
                    aria-invalid={!!form.formState.errors.code}
                    {...form.register('code')}
                  />
                  <FieldDescription>
                    {step === 'totp'
                      ? '输入身份验证器中显示的 6 位验证码。'
                      : '输入启用两步验证时保存的一条恢复码，使用后该条恢复码将失效。'}
                  </FieldDescription>
                  <FieldError errors={[form.formState.errors.code]} />
                </Field>
              )}

              <Button type="submit" disabled={form.formState.isSubmitting}>
                {form.formState.isSubmitting ? '验证中…' : step === 'credentials' ? '登录' : '验证并登录'}
              </Button>
              {step !== 'credentials' ? (
                <div className="flex flex-col gap-1">
                  <Button
                    type="button"
                    variant="link"
                    disabled={form.formState.isSubmitting}
                    onClick={() => changeStep(step === 'totp' ? 'recovery' : 'totp')}
                  >
                    {step === 'totp' ? '无法使用验证器？使用恢复码' : '返回验证码验证'}
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    disabled={form.formState.isSubmitting}
                    onClick={() => changeStep('credentials')}
                  >
                    返回账号密码登录
                  </Button>
                </div>
              ) : null}
            </FieldGroup>
          </form>
        </CardContent>
      </Card>
    </main>
  )
}
