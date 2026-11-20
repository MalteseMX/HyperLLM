import { useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  FormField,
  Input,
  SegmentedControl,
  formatCurrencyAmount,
  getErrorMessage,
  isValidMoneyInput,
} from '@hyperllm/shared'
import { adminApi } from '@/lib/api/admin'
import { adminQueryKeys } from '@/lib/api/query-keys'
import type { AdjustmentDirection, WalletDTO } from '@/lib/types/admin'

interface WalletAdjustDialogProps {
  wallet: WalletDTO | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

/**
 * PG-first wallet adjustment modal with a stable per-intent idempotency_key.
 */
export function WalletAdjustDialog({ wallet, open, onOpenChange }: WalletAdjustDialogProps) {
  const queryClient = useQueryClient()
  const intentKeyRef = useRef<{ signature: string; key: string } | null>(null)

  const [direction, setDirection] = useState<AdjustmentDirection>('credit')
  const [amount, setAmount] = useState('')
  const [reason, setReason] = useState('')
  const [amountError, setAmountError] = useState('')

  const mutation = useMutation({
    mutationFn: (vars: {
      workspaceId: string
      direction: AdjustmentDirection
      amount: string
      reason: string | null
      idempotencyKey: string
    }) =>
      adminApi.adjustWallet(vars.workspaceId, {
        direction: vars.direction,
        amount: vars.amount,
        idempotency_key: vars.idempotencyKey,
        reason: vars.reason,
      }),
    onSuccess: () => {
      intentKeyRef.current = null
      if (wallet) {
        void queryClient.invalidateQueries({
          queryKey: adminQueryKeys.workspaces.wallet(wallet.workspace_id),
        })
        void queryClient.invalidateQueries({
          queryKey: ['admin', 'workspaces', 'adjustments', wallet.workspace_id],
        })
      }
      toast.success('钱包调账已提交 PostgreSQL 并同步校准 Redis 可用余额')
      setAmount('')
      setReason('')
      setAmountError('')
      onOpenChange(false)
    },
    onError: (err) => toast.error(getErrorMessage(err)),
  })

  const handleOpenChange = (next: boolean) => {
    if (!next) {
      intentKeyRef.current = null
      setAmount('')
      setReason('')
      setAmountError('')
    }
    onOpenChange(next)
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (!wallet) return
    const cleanAmount = amount.trim()
    if (!isValidMoneyInput(cleanAmount)) {
      setAmountError('请输入大于 0 的合法十进制金额（最多 8 位小数）')
      return
    }
    setAmountError('')
    const cleanReason = reason.trim()
    const signature = `${wallet.workspace_id}:${direction}:${cleanAmount}:${cleanReason}`
    if (!intentKeyRef.current || intentKeyRef.current.signature !== signature) {
      intentKeyRef.current = { signature, key: crypto.randomUUID() }
    }
    mutation.mutate({
      workspaceId: wallet.workspace_id,
      direction,
      amount: cleanAmount,
      reason: cleanReason || null,
      idempotencyKey: intentKeyRef.current.key,
    })
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>工作区钱包人工调账</DialogTitle>
          <DialogDescription>
            {wallet
              ? `当前可用余额：${formatCurrencyAmount(wallet.balance, wallet.currency)}（${wallet.currency}），先提交 PG 流水与审计后再同步 Redis。`
              : ''}
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4" noValidate>
          <SegmentedControl
            ariaLabel="选择调账方向"
            value={direction}
            onValueChange={(v) => setDirection(v)}
            options={[
              { value: 'credit', label: '入账充值 (+)' },
              { value: 'debit', label: '扣减调账 (-)' },
            ]}
          />

          <FormField
            htmlFor="adj-amount"
            label={`金额 (${wallet?.currency ?? 'USD'})`}
            hint="精确到 10^-8 定点小数，纯字符串传递避免浮点误差。"
            error={amountError}
            required
          >
            <Input
              id="adj-amount"
              type="text"
              inputMode="decimal"
              spellCheck={false}
              placeholder="例如 100.00"
              aria-invalid={Boolean(amountError)}
              value={amount}
              onChange={(e) => {
                setAmount(e.target.value)
                if (amountError) setAmountError('')
              }}
            />
          </FormField>

          <FormField htmlFor="adj-reason" label="调账说明（写入流水与审计日志）">
            <Input
              id="adj-reason"
              type="text"
              placeholder="例如：银行打款充值 / 异常补偿"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </FormField>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => handleOpenChange(false)}>
              取消
            </Button>
            <Button
              type="submit"
              variant={direction === 'debit' ? 'destructive' : 'default'}
              disabled={mutation.isPending}
            >
              {mutation.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
              {direction === 'debit' ? '确认扣减' : '确认入账'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
