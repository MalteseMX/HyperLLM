import { notifyError } from '@/lib/notify'
import { useEffect, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Controller, useForm, useWatch } from 'react-hook-form'
import { z } from 'zod'
import { ErrorState } from '@/components/common/error-state'
import { ResourceSelectField } from '@/components/common/resource-select-field'
import { SelectField } from '@/components/common/select-field'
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
import { createRoute, getProviderModel, updateRoute } from '@/lib/api/endpoints'
import type { Route } from '@/lib/api/types'
import { shortId } from '@/lib/format'
import { applyServerErrors } from '@/lib/form-errors'
import { CATALOG_STATUSES, protocolLabel } from '@/lib/labels'
import { useProviderModelLookup } from '@/features/catalog/use-provider-model-lookup'

export function RouteDialog({
  open,
  onOpenChange,
  downstreamModelId,
  route,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  downstreamModelId: string
  route: Route | null
}) {
  const queryClient = useQueryClient()
  const [advancedOpen, setAdvancedOpen] = useState(false)

  const isEdit = route !== null

  const routeSchema = z
    .object({
      providerId: z.string(),
      providerModelId: z.string(),
      priority: z.string().trim().regex(/^-?\d+$/, '请输入整数'),
      weight: z.string().trim().regex(/^\d+$/, '请输入非负整数'),
      maxConcurrency: z.string().trim(),
      status: z.enum(['active', 'disabled']),
    })
    .superRefine((values, context) => {
      if (values.maxConcurrency === '') {
        if (isEdit && route?.maxConcurrency != null) {
          context.addIssue({
            code: 'custom',
            path: ['maxConcurrency'],
            message: '已有并发上限，不能清空',
          })
        }
        return
      }
      if (
        !/^\d+$/.test(values.maxConcurrency) ||
        Number(values.maxConcurrency) < 1
      ) {
        context.addIssue({
          code: 'custom',
          path: ['maxConcurrency'],
          message: '请输入大于等于 1 的整数',
        })
      }
    })

  type RouteValues = z.infer<typeof routeSchema>

  const form = useForm<RouteValues>({
    resolver: zodResolver(routeSchema),
    defaultValues: {
      providerId: '',
      providerModelId: '',
      priority: '0',
      weight: '1',
      maxConcurrency: '',
      status: 'active',
    },
  })

  useEffect(() => {
    if (!open) {
      return
    }
    setAdvancedOpen(isEdit)
    form.reset({
      providerId: '',
      providerModelId: route?.providerModelId ?? '',
      priority: route ? String(route.priority) : '0',
      weight: route ? String(route.weight) : '1',
      maxConcurrency:
        route?.maxConcurrency === null || route?.maxConcurrency === undefined
          ? ''
          : String(route.maxConcurrency),
      status: route?.status === 'disabled' ? 'disabled' : 'active',
    })
    // Reset only when the dialog opens; lookup data may arrive later.
  }, [open, route, form, isEdit])

  const selectedProvider = useWatch({ control: form.control, name: 'providerId' })
  const lookup = useProviderModelLookup(selectedProvider)
  const selectedModelsQuery = lookup.modelQueriesByProvider.get(selectedProvider)
  const routeModelId = route?.providerModelId ?? ''
  const routeModelQuery = useQuery({
    queryKey: ['provider-model', routeModelId],
    queryFn: () => getProviderModel(routeModelId),
    enabled: open && isEdit && routeModelId !== '',
  })

  const mutation = useMutation({
    mutationFn: (values: RouteValues) => {
      const maxConcurrency = values.maxConcurrency
        ? Number(values.maxConcurrency)
        : null
      if (route) {
        return updateRoute(route.id, {
          priority: Number(values.priority),
          weight: Number(values.weight),
          maxConcurrency,
          status: values.status,
        })
      }
      return createRoute(downstreamModelId, {
        providerModelId: values.providerModelId,
        priority: Number(values.priority),
        weight: Number(values.weight),
        maxConcurrency,
      })
    },
    onSuccess: () => {
      onOpenChange(false)
      void queryClient.invalidateQueries({
        queryKey: ['downstream', downstreamModelId, 'routes'],
      })
    },
    onError: (error) => {
      applyServerErrors(form.setError, error)
      notifyError(isEdit ? '保存失败' : '创建失败', error)
    },
  })

  function close(next: boolean) {
    onOpenChange(next)
    if (!next) {
      form.reset()
      mutation.reset()
    }
  }

  const providerOptions = lookup.providers.map((provider) => ({
    value: provider.id,
    label: provider.name,
  }))

  const modelOptions = (lookup.modelsByProvider.get(selectedProvider) ?? []).map(
    (model) => ({
      value: model.id,
      label: `${model.upstreamModel} · ${protocolLabel(model.protocol)}`,
    }),
  )

  const routeModel = routeModelQuery.data
  const routeProvider = lookup.providers.find((provider) => provider.id === routeModel?.providerId)

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{isEdit ? '编辑路由' : '新建路由'}</DialogTitle>
          <DialogDescription>
            {isEdit
              ? '供应商模型不可修改。'
              : '选择供应商模型并设置优先级和权重。'}
          </DialogDescription>
        </DialogHeader>
        <form
          className="flex flex-col gap-4"
          onSubmit={form.handleSubmit((values) => {
            if (!isEdit && !values.providerModelId) {
              form.setError('providerModelId', {
                type: 'manual',
                message: '请选择供应商模型',
              })
              return
            }
            mutation.mutate(values)
          }, () => setAdvancedOpen(true))}
          noValidate
        >

          {lookup.providersQuery.error ? (
            <ErrorState
              error={lookup.providersQuery.error}
              title="供应商加载失败"
              onRetry={() => void lookup.providersQuery.refetch()}
            />
          ) : null}

          <FieldGroup>
            {isEdit ? (
              <Field>
                <FieldLabel>供应商模型</FieldLabel>
                <div className="rounded-lg bg-muted p-2 text-sm">
                  {routeModel
                    ? `${routeProvider?.name ?? shortId(routeModel.providerId)} / ${routeModel.upstreamModel}`
                    : shortId(route?.providerModelId)}
                </div>
                {routeModelQuery.error ? (
                  <ErrorState
                    error={routeModelQuery.error}
                    title="供应商模型加载失败"
                    onRetry={() => void routeModelQuery.refetch()}
                  />
                ) : null}
              </Field>
            ) : (
              <>
                <Field>
                  <FieldLabel htmlFor="route-provider">供应商</FieldLabel>
                  <Controller
                    control={form.control}
                    name="providerId"
                    render={({ field }) => (
                      <ResourceSelectField
                        id="route-provider"
                        value={field.value}
                        onValueChange={(value) => {
                          field.onChange(value)
                          form.setValue('providerModelId', '')
                        }}
                        options={providerOptions}
                        placeholder="选择供应商"
                        loading={lookup.providersQuery.isPending}
                        disabled={lookup.providersQuery.isPending || providerOptions.length === 0}
                      />
                    )}
                  />
                </Field>

                <Field data-invalid={!!form.formState.errors.providerModelId}>
                  <FieldLabel htmlFor="route-model">供应商模型</FieldLabel>
                  <Controller
                    control={form.control}
                    name="providerModelId"
                    render={({ field }) => (
                      <ResourceSelectField
                        id="route-model"
                        value={field.value}
                        onValueChange={field.onChange}
                        options={modelOptions}
                        loading={selectedModelsQuery?.isPending}
                        error={selectedModelsQuery?.error}
                        onRetry={() => void selectedModelsQuery?.refetch()}
                        placeholder={
                          selectedProvider
                            ? modelOptions.length === 0
                              ? '该供应商没有模型'
                              : '选择模型'
                            : '先选择供应商'
                        }
                        ariaInvalid={!!form.formState.errors.providerModelId}
                        disabled={!selectedProvider || selectedModelsQuery?.isPending || modelOptions.length === 0}
                      />
                    )}
                  />
                  <FieldError errors={[form.formState.errors.providerModelId]} />
                </Field>
              </>
            )}

            <details open={advancedOpen} onToggle={(event) => setAdvancedOpen(event.currentTarget.open)} className="rounded-md border p-3">
              <summary className="cursor-pointer text-sm font-medium">路由设置</summary>
              <div className="space-y-4 pt-4">
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field data-invalid={!!form.formState.errors.priority}>
                    <FieldLabel htmlFor="route-priority">优先级</FieldLabel>
                    <Input
                      id="route-priority"
                      inputMode="numeric"
                      aria-invalid={!!form.formState.errors.priority}
                      {...form.register('priority')}
                    />
                    <FieldDescription>数值越小越优先。</FieldDescription>
                    <FieldError errors={[form.formState.errors.priority]} />
                  </Field>

                  <Field data-invalid={!!form.formState.errors.weight}>
                    <FieldLabel htmlFor="route-weight">权重</FieldLabel>
                    <Input
                      id="route-weight"
                      inputMode="numeric"
                      aria-invalid={!!form.formState.errors.weight}
                      {...form.register('weight')}
                    />
                    <FieldError errors={[form.formState.errors.weight]} />
                  </Field>
                </div>

                <Field data-invalid={!!form.formState.errors.maxConcurrency}>
                  <FieldLabel htmlFor="route-max-concurrency">最大并发</FieldLabel>
                  <Input
                    id="route-max-concurrency"
                    inputMode="numeric"
                    aria-invalid={!!form.formState.errors.maxConcurrency}
                    {...form.register('maxConcurrency')}
                  />
                  <FieldDescription>
                    {isEdit && route?.maxConcurrency != null
                      ? '已有并发上限，需填写大于等于 1 的整数。'
                      : '留空表示不限制。'}
                  </FieldDescription>
                  <FieldError errors={[form.formState.errors.maxConcurrency]} />
                </Field>
              </div>
            </details>

            {isEdit ? (
              <Field>
                <FieldLabel htmlFor="route-status">状态</FieldLabel>
                <Controller
                  control={form.control}
                  name="status"
                  render={({ field }) => (
                    <SelectField
                      id="route-status"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={CATALOG_STATUSES}
                    />
                  )}
                />
              </Field>
            ) : null}
          </FieldGroup>

          <DialogFooter>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : isEdit ? '保存' : '创建'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
