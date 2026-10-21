import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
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
import { createPrice, listPrices } from '@/lib/api/endpoints'
import type { PriceScope } from '@/lib/api/types'
import { formatDateTime, formatMoney } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'

const money = z
  .string()
  .trim()
  .regex(/^\d+(\.\d{1,8})?$/, '请输入最多 8 位小数的金额')
  .refine((value) => Number(value) >= 0, '金额不能为负')

const priceSchema = z.object({
  currency: z.string().trim().regex(/^[A-Z]{3}$/, '请输入 3 位大写币种代码'),
  inputPerMillion: money,
  outputPerMillion: money,
  cacheReadPerMillion: money,
  cacheWritePerMillion: money,
  effectiveAt: z.string().min(1, '请选择生效时间'),
})

type PriceValues = z.infer<typeof priceSchema>

function localDateTimeValue(): string {
  const now = new Date()
  const local = new Date(now.getTime() - now.getTimezoneOffset() * 60_000)
  return local.toISOString().slice(0, 16)
}

function PriceFormSheet({
  open,
  onOpenChange,
  scope,
  targetId,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  scope: PriceScope
  targetId: string
}) {
  const queryClient = useQueryClient()

  const form = useForm<PriceValues>({
    resolver: zodResolver(priceSchema),
    defaultValues: {
      currency: 'USD',
      inputPerMillion: '',
      outputPerMillion: '',
      cacheReadPerMillion: '',
      cacheWritePerMillion: '',
      effectiveAt: localDateTimeValue(),
    },
  })

  const mutation = useMutation({
    mutationFn: (values: PriceValues) =>
      createPrice({
        scope,
        ...(scope === 'downstream'
          ? { downstreamModelId: targetId }
          : { providerModelId: targetId }),
        currency: values.currency,
        inputPerMillion: values.inputPerMillion,
        outputPerMillion: values.outputPerMillion,
        cacheReadPerMillion: values.cacheReadPerMillion,
        cacheWritePerMillion: values.cacheWritePerMillion,
        effectiveAt: new Date(values.effectiveAt).toISOString(),
      }),
    onSuccess: () => {
      onOpenChange(false)
      form.reset()
      void queryClient.invalidateQueries({ queryKey: ['prices', scope, targetId] })
    },
    onError: (error) => applyServerErrors(form.setError, error),
  })

  function close(next: boolean) {
    onOpenChange(next)
    if (!next) {
      form.reset()
      mutation.reset()
    }
  }

  return (
    <Sheet open={open} onOpenChange={close}>
      <SheetContent>
        <SheetHeader>
          <SheetTitle>新建价格版本</SheetTitle>
          <SheetDescription>价格按每百万 token 计。</SheetDescription>
        </SheetHeader>
        <form
          className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
          onSubmit={form.handleSubmit((values) => mutation.mutate(values))}
          noValidate
        >
          {mutation.error ? (
            <Alert variant="destructive">
              <AlertTitle>创建失败</AlertTitle>
              <AlertDescription>{mutation.error.message}</AlertDescription>
            </Alert>
          ) : null}

          <FieldGroup>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field data-invalid={!!form.formState.errors.inputPerMillion}>
                <FieldLabel htmlFor="price-input">输入 / 百万</FieldLabel>
                <Input
                  id="price-input"
                  inputMode="decimal"
                  aria-invalid={!!form.formState.errors.inputPerMillion}
                  {...form.register('inputPerMillion')}
                />
                <FieldError errors={[form.formState.errors.inputPerMillion]} />
              </Field>
              <Field data-invalid={!!form.formState.errors.outputPerMillion}>
                <FieldLabel htmlFor="price-output">输出 / 百万</FieldLabel>
                <Input
                  id="price-output"
                  inputMode="decimal"
                  aria-invalid={!!form.formState.errors.outputPerMillion}
                  {...form.register('outputPerMillion')}
                />
                <FieldError errors={[form.formState.errors.outputPerMillion]} />
              </Field>
              <Field data-invalid={!!form.formState.errors.cacheReadPerMillion}>
                <FieldLabel htmlFor="price-cache-read">缓存读 / 百万</FieldLabel>
                <Input
                  id="price-cache-read"
                  inputMode="decimal"
                  aria-invalid={!!form.formState.errors.cacheReadPerMillion}
                  {...form.register('cacheReadPerMillion')}
                />
                <FieldError errors={[form.formState.errors.cacheReadPerMillion]} />
              </Field>
              <Field data-invalid={!!form.formState.errors.cacheWritePerMillion}>
                <FieldLabel htmlFor="price-cache-write">缓存写 / 百万</FieldLabel>
                <Input
                  id="price-cache-write"
                  inputMode="decimal"
                  aria-invalid={!!form.formState.errors.cacheWritePerMillion}
                  {...form.register('cacheWritePerMillion')}
                />
                <FieldError errors={[form.formState.errors.cacheWritePerMillion]} />
              </Field>
            </div>

            <Field data-invalid={!!form.formState.errors.currency}>
              <FieldLabel htmlFor="price-currency">币种</FieldLabel>
              <Input
                id="price-currency"
                className="font-mono uppercase"
                maxLength={3}
                aria-invalid={!!form.formState.errors.currency}
                {...form.register('currency')}
              />
              <FieldError errors={[form.formState.errors.currency]} />
            </Field>

            <Field data-invalid={!!form.formState.errors.effectiveAt}>
              <FieldLabel htmlFor="price-effective-at">生效时间</FieldLabel>
              <Input
                id="price-effective-at"
                type="datetime-local"
                aria-invalid={!!form.formState.errors.effectiveAt}
                {...form.register('effectiveAt')}
              />
              <FieldDescription>按本地时区输入。</FieldDescription>
              <FieldError errors={[form.formState.errors.effectiveAt]} />
            </Field>
          </FieldGroup>

          <SheetFooter className="px-0">
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '创建中…' : '创建'}
            </Button>
          </SheetFooter>
        </form>
      </SheetContent>
    </Sheet>
  )
}

export function PriceVersionsSection({
  scope,
  targetId,
}: {
  scope: PriceScope
  targetId: string
}) {
  const [open, setOpen] = useState(false)

  const pricesQuery = useQuery({
    queryKey: ['prices', scope, targetId],
    queryFn: () => listPrices(scope, targetId),
  })

  const prices = pricesQuery.data ?? []

  return (
    <section className="flex flex-col gap-4">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-base font-medium">价格版本</h2>
        <Button size="sm" onClick={() => setOpen(true)}>
          <PlusIcon />
          新建价格
        </Button>
      </div>

      {pricesQuery.isPending ? (
        <TableSkeleton rows={3} />
      ) : pricesQuery.isError ? (
        <ErrorState
          error={pricesQuery.error}
          onRetry={() => void pricesQuery.refetch()}
        />
      ) : prices.length === 0 ? (
        <EmptyState
          title="还没有价格版本"
          description="创建价格后才会按该模型计费。"
          action={<Button onClick={() => setOpen(true)}>新建价格</Button>}
        />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>生效时间</TableHead>
              <TableHead>币种</TableHead>
              <TableHead className="text-right">输入</TableHead>
              <TableHead className="text-right">输出</TableHead>
              <TableHead className="text-right">缓存读</TableHead>
              <TableHead className="text-right">缓存写</TableHead>
              <TableHead>创建时间</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {prices.map((price) => (
              <TableRow key={price.id}>
                <TableCell className="tabular-nums">
                  {formatDateTime(price.effectiveAt)}
                </TableCell>
                <TableCell className="font-mono">{price.currency}</TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatMoney(price.inputPerMillion)}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatMoney(price.outputPerMillion)}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatMoney(price.cacheReadPerMillion)}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatMoney(price.cacheWritePerMillion)}
                </TableCell>
                <TableCell className="tabular-nums">
                  {formatDateTime(price.createdAt)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <PriceFormSheet
        open={open}
        onOpenChange={setOpen}
        scope={scope}
        targetId={targetId}
      />
    </section>
  )
}
