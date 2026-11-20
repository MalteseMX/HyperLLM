import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TooltipProvider } from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import type { AdminRequestLogDTO } from '@/lib/types/admin'
import { PayloadInspectorSheet } from '../payload-inspector-sheet'

function renderWithQuery(ui: React.ReactNode) {
  const qc = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  })
  return render(
    <QueryClientProvider client={qc}>
      <TooltipProvider>{ui}</TooltipProvider>
    </QueryClientProvider>,
  )
}

const baseLog: AdminRequestLogDTO = {
  request_id: 'req-abc-123',
  occurred_at: '2026-01-01T12:00:00Z',
  workspace_id: 'ws-1',
  project_id: 'proj-1',
  api_key_id: 'key-1',
  wallet_id: 'w-1',
  inbound_protocol: 'openai_responses',
  upstream_protocol: 'anthropic_messages',
  model: 'gpt-4o',
  provider_id: 'prov-1',
  provider_model: 'claude-sonnet',
  stream: true,
  status_code: 200,
  outcome: 'success',
  error_type: null,
  ttft_ms: 120,
  duration_ms: 950,
  input_tokens: 100,
  output_tokens: 50,
  cache_read_tokens: 0,
  cache_write_tokens: 0,
  usage_source: 'provider',
  amount: '0.01230000',
  currency: 'USD',
  zdr: true,
  risk_flagged: true,
  retention_tier: 'zdr_flagged',
  has_archive: true,
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('PayloadInspectorSheet', () => {
  it('renders ZDR request_body_expired notice while preserving reconstructed response', async () => {
    const payloadSpy = vi.spyOn(adminApi, 'getRequestPayload').mockResolvedValue({
      request_id: 'req-abc-123',
      inbound_protocol: 'openai_responses',
      upstream_protocol: 'anthropic_messages',
      model: 'gpt-4o',
      request_body: null,
      request_body_expired: true,
      response: {
        text: 'final answer text',
        thinking: 'step-by-step reasoning',
        tool_calls: [{ id: 'tc-1', name: 'lookup', arguments: '{"q":"status"}' }],
        finish_reason: 'stop',
        truncated: false,
        error: null,
      },
    })

    renderWithQuery(
      <PayloadInspectorSheet workspaceId="ws-1" log={baseLog} onClose={vi.fn()} />,
    )

    expect(screen.getByText(/view_payload/)).toBeInTheDocument()
    await waitFor(() => expect(payloadSpy).toHaveBeenCalledWith('ws-1', 'req-abc-123'))
    expect(await screen.findByText('已按 ZDR 7 天策略清理')).toBeInTheDocument()
    expect(screen.getByText('final answer text')).toBeInTheDocument()
    expect(screen.getByText('step-by-step reasoning')).toBeInTheDocument()
    expect(screen.getByText('lookup')).toBeInTheDocument()
  })

  it('skips payload fetch when has_archive is false', () => {
    const payloadSpy = vi.spyOn(adminApi, 'getRequestPayload')
    renderWithQuery(
      <PayloadInspectorSheet
        workspaceId="ws-1"
        log={{ ...baseLog, has_archive: false }}
        onClose={vi.fn()}
      />,
    )

    expect(payloadSpy).not.toHaveBeenCalled()
    expect(screen.getByText('无可用归档段')).toBeInTheDocument()
  })
})
