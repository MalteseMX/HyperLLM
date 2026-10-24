import { notifyError } from '@/lib/notify'
import { useEffect, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Controller, useForm } from 'react-hook-form'
import { z } from 'zod'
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
import { Textarea } from '@/components/ui/textarea'
import {
  createProviderModel,
  updateProviderModel,
} from '@/lib/api/endpoints'
import type { ProviderModel } from '@/lib/api/types'
import { applyServerErrors } from '@/lib/form-errors'
import { PROTOCOLS, PROVIDER_STATUSES } from '@/lib/labels'

const modelSchema = z.object({
  upstreamModel: z
    .string()
    .trim()
    .min(1, '请输入上游模型名')
    .max(200, '最多 200 个字符'),
  protocol: z.enum(['openai_chat', 'openai_responses', 'anthropic_messages']),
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

function capabilitiesJson(model: ProviderModel | null): string {
  if (!model?.capabilities || Object.keys(model.capabilities).length === 0) {
    return ''
  }
  return JSON.stringify(model.capabilities, null, 2)
}

export function ProviderModelDialog({
  open,
  onOpenChange,
  providerId,
  model,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  providerId: string
  model: ProviderModel | null
}) {
  const queryClient = useQueryClient()
  const [advancedOpen, setAdvancedOpen] = useState(false)

  const form = useForm<ModelValues>({
    resolver: zodResolver(modelSchema),
    defaultValues: {
      upstreamModel: '',
      protocol: 'openai_chat',
      capabilities: '',
      status: 'active',
    },
  })

  useEffect(() => {
    if (!open) {
      return
    }
    setAdvancedOpen(model !== null)
    form.reset({
      upstreamModel: model?.upstreamModel ?? '',
      protocol: model?.protocol ?? 'openai_chat',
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
        return updateProviderModel(model.id, {
          upstreamModel: values.upstreamModel,
          protocol: values.protocol,
          capabilities,
          status: values.status,
        })
      }
      return createProviderModel(providerId, {
        upstreamModel: values.upstreamModel,
        protocol: values.protocol,
        capabilities,
      })
    },
    onSuccess: () => {
      onOpenChange(false)
      void queryClient.invalidateQueries({
        queryKey: ['provider', providerId, 'models'],
      })
      void queryClient.invalidateQueries({ queryKey: ['provider', providerId] })
      if (model) {
        void queryClient.invalidateQueries({
          queryKey: ['provider-model', model.id],
        })
      }
    },
    onError: (error) => {
      applyServerErrors(form.setError, error)
      notifyError(model ? '保存失败' : '创建失败', error)
    },
  })

  function close(next: boolean) {
    onOpenChange(next)
    if (!next) {
      form.reset()
      mutation.reset()
    }
  }

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{model ? '编辑供应商模型' : '新建供应商模型'}</DialogTitle>
          <DialogDescription>
            {model ? model.upstreamModel : '模型名由上游供应商定义。'}
          </DialogDescription>
        </DialogHeader>
        <form
          className="flex flex-col gap-4"
          onSubmit={form.handleSubmit((values) => mutation.mutate(values), () => setAdvancedOpen(true))}
          noValidate
        >

          <FieldGroup>
            <Field data-invalid={!!form.formState.errors.upstreamModel}>
              <FieldLabel htmlFor="provider-model-name">上游模型名</FieldLabel>
              <Input
                id="provider-model-name"
                className="font-mono"
                aria-invalid={!!form.formState.errors.upstreamModel}
                {...form.register('upstreamModel')}
              />
              <FieldError errors={[form.formState.errors.upstreamModel]} />
            </Field>

            <Field>
              <FieldLabel htmlFor="provider-model-protocol">协议</FieldLabel>
              <Controller
                control={form.control}
                name="protocol"
                render={({ field }) => (
                  <SelectField
                    id="provider-model-protocol"
                    value={field.value}
                    onValueChange={field.onChange}
                    options={PROTOCOLS}
                  />
                )}
              />
            </Field>

            <details open={advancedOpen} onToggle={(event) => setAdvancedOpen(event.currentTarget.open)} className="rounded-md border p-3">
              <summary className="cursor-pointer text-sm font-medium">模型能力</summary>
              <div className="pt-4">
                <Field data-invalid={!!form.formState.errors.capabilities}>
                  <FieldLabel htmlFor="provider-model-capabilities">能力</FieldLabel>
                  <Textarea
                    id="provider-model-capabilities"
                    rows={6}
                    className="font-mono text-xs"
                    placeholder='{"tool_calling": true}'
                    aria-invalid={!!form.formState.errors.capabilities}
                    {...form.register('capabilities')}
                  />
                  <FieldDescription>JSON 对象，留空表示无额外能力。</FieldDescription>
                  <FieldError errors={[form.formState.errors.capabilities]} />
                </Field>
              </div>
            </details>

            {model ? (
              <Field>
                <FieldLabel htmlFor="provider-model-status">状态</FieldLabel>
                <Controller
                  control={form.control}
                  name="status"
                  render={({ field }) => (
                    <SelectField
                      id="provider-model-status"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={PROVIDER_STATUSES}
                    />
                  )}
                />
              </Field>
            ) : null}
          </FieldGroup>

          <DialogFooter>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : model ? '保存' : '创建'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
