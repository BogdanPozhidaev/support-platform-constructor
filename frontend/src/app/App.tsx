import { lazy, Suspense, useEffect, useSyncExternalStore } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  createBrowserRouter,
  Link,
  Navigate,
  Outlet,
  RouterProvider,
  useLocation,
} from 'react-router-dom'
import { api, ApiError } from '../api/client'
import { Auth } from '../features/auth/Auth'
import { Projects, useProjectDirectory } from '../features/projects/Projects'
import { Button, Empty, Loading, Problem } from '../shared/ui'
import { Shell } from './Shell'
import { useWorkspace } from './workspace'

const Dashboard = lazy(() =>
  import('../features/dashboard/Dashboard').then((m) => ({ default: m.Dashboard })),
)
const Analytics = lazy(() =>
  import('../features/dashboard/Analytics').then((m) => ({ default: m.Analytics })),
)
const Tickets = lazy(() => import('../features/tickets/Tickets').then((m) => ({ default: m.Tickets })))
const TicketDetails = lazy(() =>
  import('../features/tickets/TicketDetails').then((m) => ({ default: m.TicketDetails })),
)
const Team = lazy(() => import('../features/team/Team').then((m) => ({ default: m.Team })))
const Onboarding = lazy(() =>
  import('../features/settings/Settings').then((m) => ({ default: m.Onboarding })),
)
const Settings = lazy(() =>
  import('../features/settings/Settings').then((m) => ({ default: m.Settings })),
)
const Integrations = lazy(() =>
  import('../features/settings/Integrations').then((m) => ({ default: m.Integrations })),
)
const Automations = lazy(() =>
  import('../features/settings/Workflow').then((m) => ({ default: m.Automations })),
)
const Workflow = lazy(() =>
  import('../features/settings/Workflow').then((m) => ({ default: m.Workflow })),
)
const Audit = lazy(() => import('../features/records/Records').then((m) => ({ default: m.Audit })))
const Customers = lazy(() =>
  import('../features/records/Records').then((m) => ({ default: m.Customers })),
)
const Notifications = lazy(() =>
  import('../features/records/Records').then((m) => ({ default: m.Notifications })),
)

function SessionGate() {
  const active = useSyncExternalStore(api.subscribe, api.active)
  const me = useQuery({
    queryKey: ['me'],
    queryFn: ({ signal }) => api.request('me', { signal }),
    enabled: active,
  })
  useEffect(() => {
    if (me.error instanceof ApiError && me.error.status === 401) api.setSession(null)
  }, [me.error])
  if (!active) return <Auth />
  if (me.isPending)
    return (
      <main className="context-check">
        <Loading label="Проверка сессии" />
      </main>
    )
  if (me.isError)
    return (
      <main className="context-check">
        <Problem error={me.error} retry={() => void me.refetch()} />
        <Button onClick={() => api.setSession(null)}>Вернуться ко входу</Button>
      </main>
    )
  return <Outlet />
}
function Landing() {
  const { list, items, queries } = useProjectDirectory()
  if (list.isPending || queries.some((q) => q.isPending))
    return (
      <main className="context-check">
        <Loading />
      </main>
    )
  if (list.isError)
    return (
      <main className="context-check">
        <Problem error={list.error} retry={() => void list.refetch()} />
      </main>
    )
  const first = items[0]
  return <Navigate to={first ? '/p/' + first.id : '/projects'} replace />
}
function TicketRoute() {
  const { pathname } = useLocation()
  return <TicketDetails key={pathname} />
}
function OnboardingRoute() {
  const p = useWorkspace()
  return p.role === 'owner' ? <Onboarding /> : <Navigate to={'/p/' + p.id} replace />
}
function NotFound() {
  return (
    <Empty title="Страница не найдена" description="Откройте список проектов и выберите нужный раздел.">
      <Button asChild>
        <Link to="/projects">К проектам</Link>
      </Button>
    </Empty>
  )
}
const router = createBrowserRouter([
  {
    element: <SessionGate />,
    children: [
      { index: true, element: <Landing /> },
      { path: 'projects', element: <Projects /> },
      {
        path: 'p/:project',
        element: <Shell />,
        children: [
          { index: true, element: <Dashboard /> },
          { path: 'analytics', element: <Analytics /> },
          { path: 'tickets', element: <Tickets /> },
          { path: 'tickets/:ticket', element: <TicketRoute /> },
          { path: 'team', element: <Team /> },
          { path: 'customers', element: <Customers /> },
          { path: 'automations', element: <Automations /> },
          { path: 'workflow', element: <Workflow /> },
          { path: 'integrations', element: <Integrations /> },
          { path: 'notifications', element: <Notifications /> },
          { path: 'audit', element: <Audit /> },
          { path: 'settings', element: <Settings /> },
          { path: 'onboarding', element: <OnboardingRoute /> },
          { path: '*', element: <NotFound /> },
        ],
      },
      { path: '*', element: <NotFound /> },
    ],
  },
])
export function App() {
  return (
    <Suspense
      fallback={
        <div className="context-check">
          <Loading label="Загрузка страницы" />
        </div>
      }
    >
      <RouterProvider router={router} />
    </Suspense>
  )
}
