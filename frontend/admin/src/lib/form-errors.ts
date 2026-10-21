import type { FieldValues, Path, UseFormSetError } from 'react-hook-form'
import { ApiError } from '@/lib/api/client'

export function applyServerErrors<T extends FieldValues>(
  setError: UseFormSetError<T>,
  error: unknown,
) {
  if (!(error instanceof ApiError)) {
    return
  }
  for (const fieldError of error.fieldErrors) {
    setError(fieldError.field as Path<T>, {
      type: 'server',
      message: fieldError.message,
    })
  }
}
