import type { ReactNode } from 'react'
import { Eye } from 'lucide-react'

interface ReadonlyNoticeProps {
  title?: string
  description?: ReactNode
}

export function ReadonlyNotice({
  title = '当前处于只读权限视图',
  description = '你可以浏览配置与记录；新建、修改或删除等写操作需要更高角色权限。',
}: ReadonlyNoticeProps) {
  return (
    <div
      role="status"
      className="flex items-start gap-3 rounded-[14px] bg-(--status-info-bg) px-4 py-3 text-[13px] text-(--status-info-fg)"
    >
      <Eye className="mt-0.5 size-4 shrink-0" strokeWidth={1.75} aria-hidden="true" />
      <div className="space-y-0.5">
        <div className="font-semibold">{title}</div>
        <div className="opacity-90">{description}</div>
      </div>
    </div>
  )
}
