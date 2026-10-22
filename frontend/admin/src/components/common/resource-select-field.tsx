import { Combobox } from '@base-ui/react/combobox'
import { ChevronDownIcon, CheckIcon } from 'lucide-react'
import { cn } from 'cn'
import { ErrorState } from '@/components/common/error-state'
import type { SelectOption } from '@/components/common/select-field'

export function ResourceSelectField({
  id,
  value,
  onValueChange,
  options,
  placeholder = '搜索并选择',
  disabled = false,
  loading = false,
  error,
  onRetry,
  ariaInvalid = false,
  className,
}: {
  id?: string
  value: string
  onValueChange: (value: string) => void
  options: SelectOption[]
  placeholder?: string
  disabled?: boolean
  loading?: boolean
  error?: unknown
  onRetry?: () => void
  ariaInvalid?: boolean
  className?: string
}) {
  return (
    <div className={cn('flex min-w-0 flex-col gap-2', className)}>
      <Combobox.Root<SelectOption>
        items={options}
        value={options.find((option) => option.value === value) ?? null}
        onValueChange={(option) => onValueChange(option?.value ?? '')}
        isItemEqualToValue={(option, selected) => option.value === selected.value}
        filter={(option, query) =>
          `${option.label} ${option.value}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase())
        }
        disabled={disabled || loading}
        autoComplete="off"
      >
        <Combobox.InputGroup className="relative">
          <Combobox.Input
            id={id}
            aria-invalid={ariaInvalid}
            placeholder={loading ? '加载选项中…' : error && options.length === 0 ? '选项加载失败' : placeholder}
            className="h-8 w-full min-w-0 rounded-2xl border border-transparent bg-input/50 py-1 pr-8 pl-2.5 text-sm outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/30 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive"
          />
          <Combobox.Trigger
            aria-label="显示选项"
            className="absolute top-1/2 right-1.5 -translate-y-1/2 rounded p-0.5 text-muted-foreground disabled:opacity-50"
          >
            <ChevronDownIcon className="size-4" />
          </Combobox.Trigger>
        </Combobox.InputGroup>
        <Combobox.Portal>
          <Combobox.Positioner sideOffset={4} className="z-50 outline-none">
            <Combobox.Popup className="w-(--anchor-width) min-w-48 rounded-2xl border bg-popover p-1 text-popover-foreground shadow-md">
              <Combobox.Empty className="px-3 py-4 text-sm text-muted-foreground">没有匹配的资源</Combobox.Empty>
              <Combobox.List className="max-h-64 overflow-y-auto overscroll-contain">
                {(option: SelectOption) => (
                  <Combobox.Item
                    key={option.value}
                    value={option}
                    className="relative cursor-default rounded-xl py-1.5 pr-7 pl-2 text-sm outline-none data-highlighted:bg-accent data-highlighted:text-accent-foreground"
                  >
                    {option.label}
                    <Combobox.ItemIndicator className="absolute top-1/2 right-2 -translate-y-1/2">
                      <CheckIcon className="size-4" />
                    </Combobox.ItemIndicator>
                  </Combobox.Item>
                )}
              </Combobox.List>
            </Combobox.Popup>
          </Combobox.Positioner>
        </Combobox.Portal>
      </Combobox.Root>
      {error ? <ErrorState error={error} title="选项加载失败" onRetry={onRetry} /> : null}
    </div>
  )
}
