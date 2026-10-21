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
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { AuthSplash } from '@/components/common/auth-splash'
import { ApiError } from '@/lib/api/client'
import { useAuth } from '@/features/auth/auth-context'

const loginSchema = z.object({
  email: z.email('请输入有效邮箱'),
  password: z.string().min(1, '请输入密码'),
  method: z.enum(['totp', 'recovery']),
  code: z.string().optional(),
})

type LoginFormValues = z.infer<typeof loginSchema>

export function LoginPage() {
  const { status, login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [showPassword, setShowPassword] = useState(false)
  const [serverError, setServerError] = useState<ApiError | null>(null)

  const form = useForm<LoginFormValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: {
      email: '',
      password: '',
      method: 'totp',
      code: '',
    },
  })

  const method = form.watch('method')

  if (status === 'booting') {
    return <AuthSplash />
  }

  if (status === 'authenticated') {
    const from = (location.state as { from?: string } | null)?.from
    return <Navigate to={from ?? '/'} replace />
  }

  const onSubmit = form.handleSubmit(async (values) => {
    setServerError(null)
    const code = values.code?.trim()
    try {
      await login({
        email: values.email,
        password: values.password,
        ...(code
          ? values.method === 'totp'
            ? { totpCode: code }
            : { recoveryCode: code }
          : {}),
      })
      const from = (location.state as { from?: string } | null)?.from
      navigate(from ?? '/', { replace: true })
    } catch (error) {
      if (error instanceof ApiError) {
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
          <CardTitle>登录管理后台</CardTitle>
          <CardDescription>HyperLLM</CardDescription>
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

              <Field>
                <FieldLabel>两步验证</FieldLabel>
                <Tabs
                  value={method}
                  onValueChange={(value) =>
                    form.setValue('method', value as 'totp' | 'recovery')
                  }
                >
                  <TabsList>
                    <TabsTrigger value="totp">TOTP</TabsTrigger>
                    <TabsTrigger value="recovery">恢复码</TabsTrigger>
                  </TabsList>
                </Tabs>
                <Input
                  aria-label={method === 'totp' ? 'TOTP 验证码' : '恢复码'}
                  placeholder={method === 'totp' ? '6 位验证码' : '恢复码'}
                  autoComplete="one-time-code"
                  {...form.register('code')}
                />
                <FieldDescription>未启用两步验证时可留空。</FieldDescription>
              </Field>

              <Button type="submit" disabled={form.formState.isSubmitting}>
                {form.formState.isSubmitting ? '登录中…' : '登录'}
              </Button>
            </FieldGroup>
          </form>
        </CardContent>
      </Card>
    </main>
  )
}
