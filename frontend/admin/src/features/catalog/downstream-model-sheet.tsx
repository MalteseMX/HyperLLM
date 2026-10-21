import { useEffect } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Controller, useForm } from 'react-hook-form'
import { z } from 'zod'
import { SelectField } from '@/components/common/select-field'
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
import { Textarea } from '@/components/ui/textarea'
import {
  createDownstreamModel,
  updateDownstreamModel,
} from '@/lib/api/endpoints'
import type { DownstreamModel } from '@/lib/api/types'
import { applyServerErrors } from '@/lib/form-errors'
import { CATALOG_STATUSES } from '@/lib/labels'

const modelSchema = z.object({
  name: z.string().trim().min(1, '请输入名称').max(120, '名称最多 120 个字符'),
  displayName: z.string().trim().max(120, '展示名最多 120 个字符'),
  capabilities: z.string().refine((value) => {
    if (!value.trim()) {
      return true
    }
    try {
      const parsed: unknown = JSON.parse(value)
      return (
        typeof parsed === 'object' &&
        parsed !== null &&
        !Array.isArray(parsed)
      )
    } catch {
      return false
    }
  }, '请输入 JSON 对象'),
  status: z.enum(['active', 'disabled']),
})

type ModelValues = z.infer<typeof modelSchema>

function capabilitiesJson(model: DownstreamModel | null): string {
  if (!model?.capabilities || Object.keys(model.capabilities).length === 0) {
    return ''
  }
  return JSON.stringify(model.capabilities, null, 2)
}

export function DownstreamModelSheet({
  open,
  onOpenChange,
  groupId,
  model,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  groupId: string
  model: DownstreamModel | null
}) {
  const queryClient = useQueryClient()

  const form = useForm<ModelValues>({
    resolver: zodResolver(modelSchema),
    defaultValues: {
      name: '',
      displayName: '',
      capabilities: '',
      status: 'active',
    },
  })

  useEffect(() => {
    if (!open) {
      return
    }
    form.reset({
      name: model?.name ?? '',
      displayName: model?.displayName ?? '',
      capabilities: capabilitiesJson(model),
      status: model?.status === 'disabled' ? 'disabled' : 'active',
    })
  }, [open, model, form])

  const mutation = useMutation({
    mutationFn: (values: ModelValues) => {
      const capabilities = values.capabilities.trim()
        ? (JSON.parse(values.capabilities) as Record<string, unknown>)
        : model
          ? {}
          : undefined
      if (model) {
        return updateDownstreamModel(model.id, {
          name: values.name,
          displayName: values.displayName,
          capabilities,
          status: values.status,
        })
      }
      return createDownstreamModel(groupId, {
        name: values.name,
        displayName: values.displayName || undefined,
        capabilities,
      })
    },
    onSuccess: () => {
      onOpenChange(false)
      void queryClient.invalidateQueries({
        queryKey: ['model-group', groupId, 'downstream-models'],
      })
      void queryClient.invalidateQueries({ queryKey: ['model-group', groupId] })
      if (model) {
        void queryClient.invalidateQueries({
          queryKey: ['downstream', model.id],
        })
      }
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
          <SheetTitle>{model ? '编辑下游模型' : '新建下游模型'}</SheetTitle>
          <SheetDescription>
            {model ? model.name : '下游模型是网关对外暴露的模型名。'}
          </SheetDescription>
        </SheetHeader>
        <form
          className="flex flex-1 flex-col gap-4 overflow-y-auto px-6"
          onSubmit={form.handleSubmit((values) => mutation.mutate(values))}
          noValidate
        >
          {mutation.error ? (
            <Alert variant="destructive">
              <AlertTitle>{model ? '保存失败' : '创建失败'}</AlertTitle>
              <AlertDescription>{mutation.error.message}</AlertDescription>
            </Alert>
          ) : null}

          <FieldGroup>
            <Field data-invalid={!!form.formState.errors.name}>
              <FieldLabel htmlFor="downstream-name">名称</FieldLabel>
              <Input
                id="downstream-name"
                className="font-mono"
                aria-invalid={!!form.formState.errors.name}
                {...form.register('name')}
              />
              <FieldError errors={[form.formState.errors.name]} />
            </Field>

            <Field data-invalid={!!form.formState.errors.displayName}>
              <FieldLabel htmlFor="downstream-display-name">展示名</FieldLabel>
              <Input
                id="downstream-display-name"
                aria-invalid={!!form.formState.errors.displayName}
                {...form.register('displayName')}
              />
              <FieldError errors={[form.formState.errors.displayName]} />
            </Field>

            <Field data-invalid={!!form.formState.errors.capabilities}>
              <FieldLabel htmlFor="downstream-capabilities">能力</FieldLabel>
              <Textarea
                id="downstream-capabilities"
                rows={6}
                className="font-mono text-xs"
                placeholder='{"streaming": true}'
                aria-invalid={!!form.formState.errors.capabilities}
                {...form.register('capabilities')}
              />
              <FieldDescription>JSON 对象，留空表示无额外能力。</FieldDescription>
              <FieldError errors={[form.formState.errors.capabilities]} />
            </Field>

            {model ? (
              <Field>
                <FieldLabel htmlFor="downstream-status">状态</FieldLabel>
                <Controller
                  control={form.control}
                  name="status"
                  render={({ field }) => (
                    <SelectField
                      id="downstream-status"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={CATALOG_STATUSES}
                    />
                  )}
                />
              </Field>
            ) : null}
          </FieldGroup>

          <SheetFooter className="px-0">
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : model ? '保存' : '创建'}
            </Button>
          </SheetFooter>
        </form>
      </SheetContent>
    </Sheet>
  )
}
