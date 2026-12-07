import { useEffect, useLayoutEffect } from 'react'
import { BrowserRouter, Route, Routes, useLocation, useNavigate, type Location } from 'react-router'
import { MutationCache, QueryCache, QueryClient, QueryClientProvider, useQueryClient } from '@tanstack/react-query'
import { ApiError, errorMessage, isAuthRedirectError, setAuthHandlers } from './api/client'
import { keys, useMe } from './api/queries'
import { applyAppearance } from './lib/appearance'
import { toast } from './lib/toast'
import { Layout } from './components/Layout'
import { PublicOnly, RequireAdmin, RequireAuth } from './components/guards'
import { Toaster } from './components/Toaster'
import { ConfirmHost } from './components/ConfirmHost'
import { LoginPage } from './pages/LoginPage'
import { ChangePasswordPage } from './pages/ChangePasswordPage'
import { ResetPasswordPage } from './pages/ResetPasswordPage'
import { TodayPage } from './pages/TodayPage'
import { ProjectPage } from './pages/ProjectPage'
import { TaskModal } from './pages/TaskModal'
import { ProfilePage } from './pages/ProfilePage'
import { AdminPage } from './pages/AdminPage'
import { InvitePage } from './pages/InvitePage'
import { NotFoundPage } from './pages/NotFoundPage'

function shouldRetry(failureCount: number, error: unknown) {
  if (error instanceof ApiError && error.status > 0 && error.status < 500) {
    return false
  }
  return failureCount < 2
}

const queryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: shouldRetry, staleTime: 15_000 },
  },
  queryCache: new QueryCache({
    onError: (error, query) => {
      if (isAuthRedirectError(error) || query.meta?.silent) return
      toast.error(errorMessage(error))
    },
  }),
  mutationCache: new MutationCache({
    onError: (error, _variables, _context, mutation) => {
      if (isAuthRedirectError(error) || mutation.meta?.silent) return
      toast.error(errorMessage(error))
    },
  }),
})

function AuthBridge() {
  const navigate = useNavigate()
  const client = useQueryClient()
  useEffect(() => {
    setAuthHandlers({
      onUnauthorized: () => {
        client.setQueryData(keys.me, null)
      },
      onMustChangePassword: () => {
        client.invalidateQueries({ queryKey: keys.me })
        navigate('/change-password', { replace: true })
      },
    })
    return () => setAuthHandlers(null)
  }, [navigate, client])
  return null
}

function AppearanceSync() {
  const { data: me } = useMe()
  useLayoutEffect(() => {
    if (me) applyAppearance(me)
  }, [me])
  return null
}

function AppRoutes() {
  const location = useLocation()
  const state = location.state as { background?: Location } | null
  const background = state?.background
  const showTaskModal = location.pathname.startsWith('/tasks/')

  return (
    <>
      <Routes location={background ?? location}>
        <Route
          path="/login"
          element={
            <PublicOnly>
              <LoginPage />
            </PublicOnly>
          }
        />
        <Route path="/reset-password" element={<ResetPasswordPage />} />
        <Route
          path="/change-password"
          element={
            <RequireAuth allowMustChange>
              <ChangePasswordPage />
            </RequireAuth>
          }
        />
        <Route
          element={
            <RequireAuth>
              <Layout />
            </RequireAuth>
          }
        >
          <Route index element={<TodayPage />} />
          <Route path="/tasks/:id" element={<TodayPage />} />
          <Route path="/projects/:id" element={<ProjectPage />} />
          <Route path="/profile" element={<ProfilePage />} />
          <Route path="/invite/:token" element={<InvitePage />} />
          <Route
            path="/admin"
            element={
              <RequireAdmin>
                <AdminPage />
              </RequireAdmin>
            }
          />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
      </Routes>
      {showTaskModal && (
        <Routes>
          <Route
            path="/tasks/:id"
            element={
              <RequireAuth>
                <TaskModal />
              </RequireAuth>
            }
          />
        </Routes>
      )}
    </>
  )
}

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <AuthBridge />
        <AppearanceSync />
        <AppRoutes />
        <Toaster />
        <ConfirmHost />
      </BrowserRouter>
    </QueryClientProvider>
  )
}
