import { PROTOCOL_CAPABILITIES } from '@hyperllm/shared'
import { Button } from '@hyperllm/shared'
import { Switch } from '@hyperllm/shared'

const CATEGORIES = ['基础', '工具与推理', '有状态', '托管工具'] as const

interface CapabilitiesEditorProps {
  value: Record<string, boolean>
  onChange: (next: Record<string, boolean>) => void
  disabled?: boolean
}

export function CapabilitiesEditor({
  value,
  onChange,
  disabled = false,
}: CapabilitiesEditorProps) {
  const toggle = (key: string, checked: boolean) => {
    onChange({
      ...value,
      [key]: checked,
    })
  }

  const applyPreset = (mode: 'basic' | 'standard_tools' | 'all' | 'clear') => {
    if (mode === 'clear') {
      onChange({})
      return
    }
    const next: Record<string, boolean> = {}
    for (const item of PROTOCOL_CAPABILITIES) {
      if (mode === 'all') {
        next[item.key] = true
      } else if (mode === 'basic') {
        next[item.key] = item.key === 'text' || item.key === 'streaming' || item.key === 'usage'
      } else {
        next[item.key] =
          item.category === '基础' ||
          item.category === '工具与推理'
      }
    }
    onChange(next)
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs font-medium text-muted-foreground">
          已启用 {Object.values(value).filter(Boolean).length} / {PROTOCOL_CAPABILITIES.length} 项能力
        </span>
        <div className="flex flex-wrap gap-1.5">
          <Button
            type="button"
            variant="secondary"
            size="xs"
            disabled={disabled}
            onClick={() => applyPreset('basic')}
          >
            基础文本+流式
          </Button>
          <Button
            type="button"
            variant="secondary"
            size="xs"
            disabled={disabled}
            onClick={() => applyPreset('standard_tools')}
          >
            基础+工具/推理
          </Button>
          <Button
            type="button"
            variant="secondary"
            size="xs"
            disabled={disabled}
            onClick={() => applyPreset('all')}
          >
            全部开启
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="xs"
            disabled={disabled}
            onClick={() => applyPreset('clear')}
          >
            清空
          </Button>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-2">
        {CATEGORIES.map((category) => {
          const items = PROTOCOL_CAPABILITIES.filter((cap) => cap.category === category)
          return (
            <div key={category} className="rounded-[14px] bg-(--bg-grouped) p-3">
              <div className="mb-2 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
                {category}
              </div>
              <div className="space-y-1.5">
                {items.map((cap) => {
                  const checked = Boolean(value[cap.key])
                  return (
                    <label
                      key={cap.key}
                      className="flex cursor-pointer items-center justify-between gap-3 rounded-[10px] px-2 py-1.5 text-[13px] transition-colors hover:bg-card/80"
                    >
                      <span className="min-w-0">
                        <span className="block font-medium text-foreground">{cap.label}</span>
                        <span className="block truncate font-mono text-[11px] text-muted-foreground">
                          {cap.key}
                        </span>
                      </span>
                      <Switch
                        size="sm"
                        checked={checked}
                        disabled={disabled}
                        aria-label={cap.label}
                        onCheckedChange={(next) => toggle(cap.key, next)}
                      />
                    </label>
                  )
                })}
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}
