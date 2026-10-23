import { toast } from 'sonner'
import { ApiError } from '@/lib/api/client'

export function notifyError(title: string, error: unknown) {
  const message = error instanceof Error && error.message ? error.message : '请重试'
  const details = [message]
  if (error instanceof ApiError) {
    details.push(...error.fieldErrors.map((item) => `${item.field}: ${item.message}`))
    if (error.requestId) details.push(`requestId: ${error.requestId}`)
  }
  toast.error(title, { description: details.join(' · '), duration: 10000 })
}
