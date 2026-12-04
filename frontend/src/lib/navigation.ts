import { useLocation, useNavigate } from 'react-router'

export function useOpenTask() {
  const navigate = useNavigate()
  const location = useLocation()
  return (id: number) => navigate(`/tasks/${id}`, { state: { background: location } })
}
