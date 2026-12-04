import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router'
import { useMe } from '../api/queries'
import { ErrorState, FullScreenSpinner } from './ui'

export function RequireAuth({ children, allowMustChange = false }: { children: ReactNode; allowMustChange?: boolean }) {
  const { data: me, isPending, isError, refetch } = useMe()
  const location = useLocation()

  if (isPending) {
    return <FullScreenSpinner />
  }
  if (isError) {
    return (
      <div className="mx-auto max-w-md p-8">
        <ErrorState message="Не удалось связаться с сервером" onRetry={() => refetch()} />
      </div>
    )
  }
  if (!me) {
    return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />
  }
  if (me.must_change_password && !allowMustChange) {
    return <Navigate to="/change-password" replace />
  }
  return <>{children}</>
}

export function PublicOnly({ children }: { children: ReactNode }) {
  const { data: me, isPending } = useMe()
  if (isPending) {
    return <FullScreenSpinner />
  }
  if (me) {
    return <Navigate to={me.must_change_password ? '/change-password' : '/'} replace />
  }
  return <>{children}</>
}

export function RequireAdmin({ children }: { children: ReactNode }) {
  const { data: me } = useMe()
  if (me?.role !== 'admin') {
    return <Navigate to="/" replace />
  }
  return <>{children}</>
}
