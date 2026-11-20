import { QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { ColorSchemeProvider } from '../../../hooks/use-color-scheme'
import { ApiError, createApiClient } from '../../../lib/api-client'
import { createControlPlaneQueryClient } from '../../../lib/query-client'
import { AuthProvider } from '../../../stores/auth-context'
import type { AuthAdapter } from '../../../stores/auth-store'
import { LoginView } from '../login-view'

describe('LoginView HTTP 428 flow', () => {
  it('retains password in memory on 428 and toggles between TOTP and recovery code', async () => {
    const loginFn = vi.fn()
    loginFn
      .mockRejectedValueOnce(
        new ApiError({
          status: 428,
          code: 'second_factor_required',
          message: 'second factor verification required',
          requestId: 'req-428',
          isAuthFlow: true,
        }),
      )
      .mockResolvedValueOnce({
        access_token: 'acc-1',
        refresh_token: 'ref-1',
        access_expires_at: '2026-12-31T01:00:00Z',
        refresh_expires_at: '2027-01-07T01:00:00Z',
      })

    const client = createApiClient({ refreshStorageKey: 'login.test.refresh' })
    const adapter: AuthAdapter = {
      client,
      login: loginFn,
      logout: vi.fn().mockResolvedValue(undefined),
      getMe: vi.fn().mockResolvedValue({
        id: 'u-1',
        email: 'alice@example.com',
        display_name: 'Alice',
        status: 'active',
        totp_enabled: true,
        created_at: '2026-12-31T00:00:00Z',
        updated_at: '2026-12-31T00:00:00Z',
      }),
      setupTOTP: vi.fn(),
      confirmTOTP: vi.fn(),
      regenerateRecoveryCodes: vi.fn(),
    }

    const onSuccess = vi.fn()
    const qc = createControlPlaneQueryClient()
    render(
      <QueryClientProvider client={qc}>
        <ColorSchemeProvider>
          <AuthProvider adapter={adapter}>
            <LoginView title="HyperLLM Console" subtitle="登录控制台" onSuccess={onSuccess} />
          </AuthProvider>
        </ColorSchemeProvider>
      </QueryClientProvider>,
    )

    fireEvent.change(screen.getByLabelText(/邮箱账号/), {
      target: { value: 'alice@example.com' },
    })
    fireEvent.change(screen.getByLabelText(/登录密码/), {
      target: { value: 'SuperSecret123!' },
    })
    fireEvent.click(screen.getByRole('button', { name: '登录' }))

    await screen.findByText('两步验证')
    expect(screen.getByText(/HTTP 428/)).toBeInTheDocument()

    // Switch to recovery code mode
    fireEvent.click(screen.getByRole('button', { name: '无法使用验证器？使用恢复码' }))
    const codeInput = screen.getByLabelText(/一次性恢复码/)
    fireEvent.change(codeInput, { target: { value: 'ABCD2345EF' } })
    fireEvent.click(screen.getByRole('button', { name: '完成登录' }))

    await waitFor(() => expect(onSuccess).toHaveBeenCalledTimes(1))
    expect(loginFn).toHaveBeenNthCalledWith(2, {
      email: 'alice@example.com',
      password: 'SuperSecret123!',
      totp_code: undefined,
      recovery_code: 'ABCD2345EF',
    })
    window.localStorage.clear()
  })
})
