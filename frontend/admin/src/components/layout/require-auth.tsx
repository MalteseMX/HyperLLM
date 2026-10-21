import { Navigate, Outlet, useLocation } from 'react-router'
import { AuthSplash } from '@/components/common/auth-splash'
import { useAuth } from '@/features/auth/auth-context'

export function RequireAuth() {
  const { status } = useAuth()
  const location = useLocation()

  if (status === 'booting') {
    return <AuthSplash />
  }

  if (status === 'anonymous') {
    return (
      <Navigate
        to="/login"
        replace
        state={{ from: `${location.pathname}${location.search}` }}
      />
    )
  }

  return <Outlet />
}
