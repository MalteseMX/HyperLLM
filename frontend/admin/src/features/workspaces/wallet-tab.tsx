import { useEffect, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { Controller, useForm } from 'react-hook-form'
import { z } from 'zod'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { SelectField } from '@/components/common/select-field'
import { StatusBadge } from '@/components/common/status-badge'
import { TableSkeleton } from '@/components/common/table-skeleton'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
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
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ApiError } from '@/lib/api/client'
import {
  adjustWallet,
  createWallet,
  getLedger,
  getWallet,
} from '@/lib/api/endpoints'
import type { LedgerEntry } from '@/lib/api/types'
import { formatCount, formatDateTime, formatMoney } from '@/lib/format'
import {
  directionLabel,
  ledgerKindLabel,
  usageSourceLabel,
} from '@/lib/labels'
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
  const [lastAdjustment, setLastAdjustment] = useState<{
    entry: LedgerEntry
    submittedAt: number
  } | null>(null)
  const [delayed, setDelayed] = useState(false)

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
    refetchInterval: (query) =>
      lastAdjustment && query.state.data &&
      query.state.data.lastAppliedLedgerSeq < lastAdjustment.entry.seq
        ? 2_000
        : false,
  })

  const wallet = walletQuery.data ?? null
  const awaitingApplication = lastAdjustment !== null && wallet !== null &&
    wallet.lastAppliedLedgerSeq < lastAdjustment.entry.seq

  useEffect(() => {
    if (!awaitingApplication || !lastAdjustment) return
    const timer = window.setTimeout(() => setDelayed(true),
      Math.max(0, 60_000 - (Date.now() - lastAdjustment.submittedAt)))
    return () => window.clearTimeout(timer)
  }, [awaitingApplication, lastAdjustment])

  const ledgerQuery = useInfiniteQuery({
    queryKey: ['ledger', workspaceId],
    queryFn: ({ pageParam }) => getLedger(workspaceId, pageParam, 50),
    initialPageParam: null as number | null,
    getNextPageParam: (lastPage) => lastPage.nextAfterSeq ?? undefined,
    enabled: wallet !== null,
  })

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
    onSuccess: () => {
      setCreateOpen(false)
      currencyForm.reset()
      void queryClient.invalidateQueries({
        queryKey: ['workspace', workspaceId, 'wallet'],
      })
      void queryClient.invalidateQueries({ queryKey: ['ledger', workspaceId] })
    },
    onError: (error) => applyServerErrors(currencyForm.setError, error),
  })

  const adjustMutation = useMutation({
    mutationFn: (values: AdjustValues) =>
      adjustWallet(workspaceId, {
        direction: values.direction,
        amount: values.amount,
      }),
    onSuccess: (entry) => {
      setLastAdjustment({ entry, submittedAt: Date.now() })
      setDelayed(false)
      setAdjustOpen(false)
      setConfirmOpen(false)
      setPending(null)
      adjustForm.reset()
      void queryClient.invalidateQueries({ queryKey: ['ledger', workspaceId] })
      void queryClient.invalidateQueries({
        queryKey: ['workspace', workspaceId, 'wallet'],
      })
    },
    onError: (error) => applyServerErrors(adjustForm.setError, error),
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
          description="钱包用于预占和结算调用费用。"
          action={<Button onClick={() => setCreateOpen(true)}>创建钱包</Button>}
        />
        <Sheet open={createOpen} onOpenChange={setCreateOpen}>
          <SheetContent>
            <SheetHeader>
              <SheetTitle>创建钱包</SheetTitle>
              <SheetDescription>币种创建后不可修改。</SheetDescription>
            </SheetHeader>
            <form
              className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
              onSubmit={currencyForm.handleSubmit((values) =>
                createMutation.mutate(values),
              )}
              noValidate
            >
              {createMutation.error ? (
                <Alert variant="destructive">
                  <AlertTitle>创建失败</AlertTitle>
                  <AlertDescription>{createMutation.error.message}</AlertDescription>
                </Alert>
              ) : null}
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
              <SheetFooter className="px-0">
                <Button type="submit" disabled={createMutation.isPending}>
                  {createMutation.isPending ? '创建中…' : '创建'}
                </Button>
              </SheetFooter>
            </form>
          </SheetContent>
        </Sheet>
      </>
    )
  }

  const entries = ledgerQuery.data?.pages.flatMap((page) => page.items) ?? []

  return (
    <section className="flex flex-col gap-5">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-col gap-1">
          <span className="text-xs text-muted-foreground">余额</span>
          <span className="text-2xl font-semibold tabular-nums">
            {formatMoney(wallet.balance, wallet.currency)}
          </span>
        </div>
        <Button onClick={() => setAdjustOpen(true)}>调整余额</Button>
      </div>

      {lastAdjustment ? (
        <Alert role="status">
          <AlertTitle>
            {awaitingApplication ? '调账已提交，等待入账' : '本次调账已到账'}
          </AlertTitle>
          <AlertDescription>
            {awaitingApplication
              ? delayed
                ? '入账时间较长，正在继续查询。可刷新余额查看进度。'
                : '余额更新后会自动显示入账结果。'
              : '当前余额已包含本次调整。'}
          </AlertDescription>
        </Alert>
      ) : null}
      {walletQuery.isError ? (
        <ErrorState error={walletQuery.error} onRetry={() => void walletQuery.refetch()} />
      ) : null}
      <div>
        <Button
          variant="outline"
          size="sm"
          disabled={walletQuery.isFetching}
          onClick={() => void walletQuery.refetch()}
        >
          {walletQuery.isFetching ? '查询中…' : '刷新余额'}
        </Button>
      </div>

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
          <dt className="text-xs text-muted-foreground">已应用账本序号</dt>
          <dd className="tabular-nums">{wallet.lastAppliedLedgerSeq}</dd>
        </div>
        <div className="flex flex-col gap-1">
          <dt className="text-xs text-muted-foreground">更新时间</dt>
          <dd className="tabular-nums">{formatDateTime(wallet.updatedAt)}</dd>
        </div>
      </dl>

      <p className="text-xs text-muted-foreground">
        余额在账本入账后更新。
      </p>

      <div className="flex flex-col gap-3">
        <h2 className="text-base font-medium">账本</h2>
        {ledgerQuery.isPending ? (
          <TableSkeleton rows={5} />
        ) : ledgerQuery.isError ? (
          <ErrorState
            error={ledgerQuery.error}
            onRetry={() => void ledgerQuery.refetch()}
          />
        ) : entries.length === 0 ? (
          <EmptyState
            title="还没有账本记录"
            description="调用计费和人工调整都会写入账本。"
          />
        ) : (
          <>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-16">序号</TableHead>
                  <TableHead>类型</TableHead>
                  <TableHead className="text-right">金额</TableHead>
                  <TableHead>Tokens</TableHead>
                  <TableHead>来源</TableHead>
                  <TableHead>时间</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {entries.map((entry) => {
                  const amount = Number(entry.amount)
                  const signed =
                    entry.direction === 'debit'
                      ? -Math.abs(amount)
                      : Math.abs(amount)
                  return (
                    <TableRow key={entry.id}>
                      <TableCell className="font-mono text-xs tabular-nums">
                        {entry.seq}
                      </TableCell>
                      <TableCell>
                        <div className="flex items-center gap-2">
                          <span>{ledgerKindLabel(entry.kind)}</span>
                          <Badge variant="outline">
                            {directionLabel(entry.direction)}
                          </Badge>
                        </div>
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        {formatMoney(signed, wallet.currency)}
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground tabular-nums">
                        <div>
                          入 {formatCount(entry.usage.inputTokens)} · 出{' '}
                          {formatCount(entry.usage.outputTokens)}
                        </div>
                        <div>
                          缓存读 {formatCount(entry.usage.cacheReadTokens)} · 写{' '}
                          {formatCount(entry.usage.cacheWriteTokens)}
                        </div>
                      </TableCell>
                      <TableCell className="text-xs">
                        {usageSourceLabel(entry.usageSource)}
                      </TableCell>
                      <TableCell className="tabular-nums">
                        {formatDateTime(entry.createdAt)}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
            {ledgerQuery.hasNextPage ? (
              <div>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={ledgerQuery.isFetchingNextPage}
                  onClick={() => void ledgerQuery.fetchNextPage()}
                >
                  {ledgerQuery.isFetchingNextPage ? '加载中…' : '加载更多'}
                </Button>
              </div>
            ) : null}
          </>
        )}
      </div>

      <Sheet open={adjustOpen} onOpenChange={closeAdjust}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>调整余额</SheetTitle>
            <SheetDescription>
              提交后将自动查询入账进度。
            </SheetDescription>
          </SheetHeader>
          <form
            className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
            onSubmit={adjustForm.handleSubmit(submitAdjust)}
            noValidate
          >
            {adjustMutation.error ? (
              <Alert variant="destructive">
                <AlertTitle>调整失败</AlertTitle>
                <AlertDescription>{adjustMutation.error.message}</AlertDescription>
              </Alert>
            ) : null}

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

            <SheetFooter className="px-0">
              <Button type="submit" disabled={adjustMutation.isPending}>
                {adjustMutation.isPending ? '提交中…' : '提交调整'}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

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
