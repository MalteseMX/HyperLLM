import { QueryClient } from '@tanstack/react-query'
import { ApiError } from '@/lib/api/client'

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      refetchOnWindowFocus: false,
      retry: (failureCount, error) => {
        if (failureCount >= 2) {
          return false
        }
        if (error instanceof ApiError) {
          return error.status === 0 || error.status >= 500
        }
        return false
      },
    },
  },
})
