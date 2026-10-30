import { notifyError } from '@/lib/notify'
import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Controller, useForm } from 'react-hook-form'
import { z } from 'zod'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { SelectField } from '@/components/common/select-field'
import { StatusBadge } from '@/components/common/status-badge'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { ApiError } from '@/lib/api/client'
import { adjustWallet, createWallet, getWallet } from '@/lib/api/endpoints'
import { formatDateTime, formatMoney } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'

const adjustSchema = z.object({
  direction: z.enum(['credit', 'debit']),
  amount: z
    .string()
    .trim()
    .regex(/^\d+(\.\d{1,8})?$/, '请输入最多 8 位小数的金额')
    .refine((value) => Number(value) > 0, '金额必须大于 0'),
})

type AdjustValues = z.infer<typeof adjustSchema>

const currencySchema = z.object({
  currency: z
    .string()
    .trim()
    .regex(/^[A-Z]{3}$/, '请输入 3 位大写币种代码'),
})

type CurrencyValues = z.infer<typeof currencySchema>

const DIRECTION_OPTIONS = [
  { value: 'credit', label: '增加' },
  { value: 'debit', label: '扣减' },
]

export function WalletTab({
  workspaceId,
  workspaceName,
}: {
  workspaceId: string
  workspaceName: string
}) {
  const queryClient = useQueryClient()
  const [adjustOpen, setAdjustOpen] = useState(false)
  const [createOpen, setCreateOpen] = useState(false)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [pending, setPending] = useState<AdjustValues | null>(null)
  const [adjusted, setAdjusted] = useState(false)

  const walletQuery = useQuery({
    queryKey: ['workspace', workspaceId, 'wallet'],
    queryFn: async () => {
      try {
        return await getWallet(workspaceId)
      } catch (error) {
        if (error instanceof ApiError && error.status === 404) {
          return null
        }
        throw error
      }
    },
  })

  const wallet = walletQuery.data ?? null

  const adjustForm = useForm<AdjustValues>({
    resolver: zodResolver(adjustSchema),
    defaultValues: { direction: 'credit', amount: '' },
  })

  const currencyForm = useForm<CurrencyValues>({
    resolver: zodResolver(currencySchema),
    defaultValues: { currency: 'CNY' },
  })

  const createMutation = useMutation({
    mutationFn: (values: CurrencyValues) =>
      createWallet(workspaceId, values.currency),
    onSuccess: (created) => {
      setCreateOpen(false)
      currencyForm.reset()
      queryClient.setQueryData(['workspace', workspaceId, 'wallet'], created)
    },
    onError: (error) => {
      applyServerErrors(currencyForm.setError, error)
      notifyError('创建失败', error)
    },
  })

  const adjustMutation = useMutation({
    mutationFn: (values: AdjustValues) =>
      adjustWallet(workspaceId, {
        direction: values.direction,
        amount: values.amount,
      }),
    onSuccess: (updated) => {
      setAdjusted(true)
      setAdjustOpen(false)
      setConfirmOpen(false)
      setPending(null)
      adjustForm.reset()
      queryClient.setQueryData(['workspace', workspaceId, 'wallet'], updated)
    },
    onError: (error) => {
      applyServerErrors(adjustForm.setError, error)
      notifyError('调整失败', error)
    },
  })

  function submitAdjust(values: AdjustValues) {
    if (values.direction === 'debit') {
      setPending(values)
      setConfirmOpen(true)
      return
    }
    adjustMutation.mutate(values)
  }

  function closeAdjust(next: boolean) {
    setAdjustOpen(next)
    if (!next) {
      adjustForm.reset()
      adjustMutation.reset()
    }
  }

  if (walletQuery.isPending) {
    return <TableSkeleton rows={4} />
  }

  if (walletQuery.isError && !wallet) {
    return (
      <ErrorState
        error={walletQuery.error}
        onRetry={() => void walletQuery.refetch()}
      />
    )
  }

  if (!wallet) {
    return (
      <>
        <EmptyState
          title="尚未创建钱包"
          action={<Button onClick={() => setCreateOpen(true)}>创建钱包</Button>}
        />
        <Dialog open={createOpen} onOpenChange={setCreateOpen}>
          <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
            <DialogHeader>
              <DialogTitle>创建钱包</DialogTitle>
              <DialogDescription>币种创建后不可修改。</DialogDescription>
            </DialogHeader>
            <form
              className="flex flex-col gap-4"
              onSubmit={currencyForm.handleSubmit((values) =>
                createMutation.mutate(values),
              )}
              noValidate
            >
              <Field data-invalid={!!currencyForm.formState.errors.currency}>
                <FieldLabel htmlFor="wallet-currency">币种</FieldLabel>
                <Input
                  id="wallet-currency"
                  className="font-mono uppercase"
                  maxLength={3}
                  aria-invalid={!!currencyForm.formState.errors.currency}
                  {...currencyForm.register('currency')}
                />
                <FieldDescription>ISO 4217 三位代码，例如 CNY、USD。</FieldDescription>
                <FieldError errors={[currencyForm.formState.errors.currency]} />
              </Field>
              <DialogFooter>
                <Button type="submit" disabled={createMutation.isPending}>
                  {createMutation.isPending ? '创建中…' : '创建'}
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        </Dialog>
      </>
    )
  }

  return (
    <section className="flex flex-col gap-5">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-col gap-1">
          <span className="text-xs text-muted-foreground">实时可用余额</span>
          <span className="text-2xl font-semibold tabular-nums">
            {formatMoney(wallet.balance, wallet.currency)}
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={walletQuery.isFetching}
            onClick={() => void walletQuery.refetch()}
          >
            {walletQuery.isFetching ? '查询中…' : '刷新余额'}
          </Button>
          <Button onClick={() => setAdjustOpen(true)}>调整余额</Button>
        </div>
      </div>

      {adjusted ? (
        <Alert role="status">
          <AlertTitle>本次调账已生效</AlertTitle>
          <AlertDescription>当前余额已包含本次调整。</AlertDescription>
        </Alert>
      ) : null}
      {walletQuery.isError ? (
        <ErrorState error={walletQuery.error} onRetry={() => void walletQuery.refetch()} />
      ) : null}
      <dl className="grid grid-cols-2 gap-4 text-sm sm:grid-cols-4">
        <div className="flex flex-col gap-1">
          <dt className="text-xs text-muted-foreground">币种</dt>
          <dd className="font-mono">{wallet.currency}</dd>
        </div>
        <div className="flex flex-col gap-1">
          <dt className="text-xs text-muted-foreground">状态</dt>
          <dd>
            <StatusBadge status={wallet.status} />
          </dd>
        </div>
        <div className="flex flex-col gap-1">
          <dt className="text-xs text-muted-foreground">版本号</dt>
          <dd className="tabular-nums">{wallet.version}</dd>
        </div>
        <div className="flex flex-col gap-1">
          <dt className="text-xs text-muted-foreground">更新时间</dt>
          <dd className="tabular-nums">{formatDateTime(wallet.updatedAt)}</dd>
        </div>
      </dl>

      <Dialog open={adjustOpen && !confirmOpen} onOpenChange={closeAdjust}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>调整余额</DialogTitle>
            <DialogDescription>提交后将实时更新钱包余额。</DialogDescription>
          </DialogHeader>
          <form
            className="flex flex-col gap-4"
            onSubmit={adjustForm.handleSubmit(submitAdjust)}
            noValidate
          >
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="adjust-direction">方向</FieldLabel>
                <Controller
                  control={adjustForm.control}
                  name="direction"
                  render={({ field }) => (
                    <SelectField
                      id="adjust-direction"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={DIRECTION_OPTIONS}
                    />
                  )}
                />
              </Field>

              <Field data-invalid={!!adjustForm.formState.errors.amount}>
                <FieldLabel htmlFor="adjust-amount">金额</FieldLabel>
                <Input
                  id="adjust-amount"
                  inputMode="decimal"
                  aria-invalid={!!adjustForm.formState.errors.amount}
                  {...adjustForm.register('amount')}
                />
                <FieldDescription>以 {wallet.currency} 计，最多 8 位小数。</FieldDescription>
                <FieldError errors={[adjustForm.formState.errors.amount]} />
              </Field>
            </FieldGroup>

            <DialogFooter>
              <Button type="submit" disabled={adjustMutation.isPending}>
                {adjustMutation.isPending ? '提交中…' : '提交调整'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={(next) => {
          setConfirmOpen(next)
          if (!next) {
            setPending(null)
          }
        }}
        title="确认扣减"
        description={
          pending
            ? `从 ${workspaceName} 扣减 ${pending.amount} ${wallet.currency}？`
            : ''
        }
        confirmLabel="扣减"
        destructive
        pending={adjustMutation.isPending}
        onConfirm={() => {
          if (pending) {
            adjustMutation.mutate(pending)
          }
        }}
      />
    </section>
  )
}
