import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TooltipProvider } from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import type { WalletDTO } from '@/lib/types/admin'
import { WalletAdjustDialog } from '../wallet-adjust-dialog'

function renderWithQuery(ui: React.ReactNode) {
  const qc = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  })
  return render(
    <QueryClientProvider client={qc}>
      <TooltipProvider>{ui}</TooltipProvider>
    </QueryClientProvider>,
  )
}

const sampleWallet: WalletDTO = {
  id: 'w-1',
  workspace_id: 'ws-1',
  currency: 'USD',
  status: 'active',
  balance: '100.00000000',
  version: 1,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('WalletAdjustDialog', () => {
  it('validates 10^-8 decimal strings and preserves exact string value', async () => {
    const adjustSpy = vi.spyOn(adminApi, 'adjustWallet').mockResolvedValue({
      id: 'adj-1',
      wallet_id: 'w-1',
      workspace_id: 'ws-1',
      actor_admin_id: 'adm-1',
      idempotency_key: 'k1',
      direction: 'credit',
      amount: '12.34567891',
      balance_after: '112.34567891',
      reason: 'bonus',
      created_at: '2026-01-01T00:00:00Z',
    })

    const onOpenChange = vi.fn()
    renderWithQuery(
      <WalletAdjustDialog wallet={sampleWallet} open onOpenChange={onOpenChange} />,
    )

    const amountInput = screen.getByLabelText(/金额 \(USD\)/)
    fireEvent.change(amountInput, { target: { value: '0' } })
    fireEvent.click(screen.getByRole('button', { name: '确认入账' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('大于 0')
    expect(adjustSpy).not.toHaveBeenCalled()

    fireEvent.change(amountInput, { target: { value: '12.345678912' } })
    fireEvent.click(screen.getByRole('button', { name: '确认入账' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('最多 8 位小数')
    expect(adjustSpy).not.toHaveBeenCalled()

    fireEvent.change(amountInput, { target: { value: '12.34567891' } })
    fireEvent.change(screen.getByLabelText(/调账说明/), { target: { value: 'bonus' } })
    fireEvent.click(screen.getByRole('button', { name: '确认入账' }))

    await waitFor(() => expect(adjustSpy).toHaveBeenCalledTimes(1))
    expect(adjustSpy.mock.calls[0]?.[0]).toBe('ws-1')
    expect(adjustSpy.mock.calls[0]?.[1]).toMatchObject({
      direction: 'credit',
      amount: '12.34567891',
      reason: 'bonus',
    })
    expect(adjustSpy.mock.calls[0]?.[1].idempotency_key).toBeTruthy()
  })

  it('reuses the exact same idempotency_key on failed retry and regenerates when amount changes', async () => {
    const adjustSpy = vi
      .spyOn(adminApi, 'adjustWallet')
      .mockRejectedValueOnce(new Error('temporary error'))
      .mockResolvedValue({
        id: 'adj-2',
        wallet_id: 'w-1',
        workspace_id: 'ws-1',
        actor_admin_id: 'adm-1',
        idempotency_key: 'k2',
        direction: 'credit',
        amount: '5.50',
        balance_after: '105.50',
        reason: null,
        created_at: '2026-01-01T00:00:00Z',
      })

    renderWithQuery(
      <WalletAdjustDialog wallet={sampleWallet} open onOpenChange={vi.fn()} />,
    )

    const amountInput = screen.getByLabelText(/金额 \(USD\)/)
    fireEvent.change(amountInput, { target: { value: '5.50' } })
    fireEvent.click(screen.getByRole('button', { name: '确认入账' }))

    await waitFor(() => expect(adjustSpy).toHaveBeenCalledTimes(1))
    const firstKey = adjustSpy.mock.calls[0]?.[1].idempotency_key

    // Retry with identical parameters -> same idempotency_key
    fireEvent.click(screen.getByRole('button', { name: '确认入账' }))
    await waitFor(() => expect(adjustSpy).toHaveBeenCalledTimes(2))
    const retryKey = adjustSpy.mock.calls[1]?.[1].idempotency_key
    expect(retryKey).toBe(firstKey)

    // New intent after editing amount -> new idempotency_key
    fireEvent.change(amountInput, { target: { value: '9.00' } })
    fireEvent.click(screen.getByRole('button', { name: '确认入账' }))
    await waitFor(() => expect(adjustSpy).toHaveBeenCalledTimes(3))
    const nextIntentKey = adjustSpy.mock.calls[2]?.[1].idempotency_key
    expect(nextIntentKey).not.toBe(firstKey)
  })
})
