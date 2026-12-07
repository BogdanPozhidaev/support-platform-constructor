import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'
import { ThemeMenu, ThemeProvider } from '../app/theme'
import { allows } from '../app/navigation'
import { ApiError } from '../api/client'
import { projectKey, type Project } from '../api/hooks'
import { Empty, Loading, Problem, Status } from './ui'
import { snapshot } from '../features/dashboard/Dashboard'
import { TicketDetails } from '../features/tickets/TicketDetails'

afterEach(() => {
  localStorage.clear()
  delete document.documentElement.dataset.theme
  vi.unstubAllGlobals()
})
it('switches among system, light and dark without navigation', async () => {
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() })),
  )
  const user = userEvent.setup()
  render(
    <ThemeProvider>
      <ThemeMenu />
    </ThemeProvider>,
  )
  const menu = screen.getByRole('button', { name: 'Тема оформления' })
  expect(document.documentElement.dataset.theme).toBe('dark')
  await user.click(menu)
  await user.click(screen.getByRole('menuitemradio', { name: 'Светлая' }))
  expect(document.documentElement.dataset.theme).toBe('light')
  expect(localStorage.getItem('support-theme')).toBe('light')
  await user.click(menu)
  await user.click(screen.getByRole('menuitemradio', { name: 'Тёмная' }))
  expect(document.documentElement.dataset.theme).toBe('dark')
  await user.click(menu)
  await user.click(screen.getByRole('menuitemradio', { name: 'Системная' }))
  expect(localStorage.getItem('support-theme')).toBe('system')
})
it('shows project-specific menus and respects granular capabilities', () => {
  const base = { id: 'p', name: 'Проект', version: 1, can_manage_members: false, can_read_audit: false }
  expect(allows({ ...base, role: 'operator', permissions: ['tickets.read'] }, 'tickets')).toBe(true)
  expect(allows({ ...base, role: 'operator', permissions: [] }, 'tickets')).toBe(false)
  expect(allows({ ...base, role: 'operator', permissions: ['tickets.read'] }, 'audit')).toBe(false)
  expect(allows({ ...base, role: 'owner', permissions: [] }, 'audit')).toBe(true)
})
it('renders accessible loading, empty and safe error states', () => {
  render(
    <>
      <Loading />
      <Empty description="Данных нет." />
      <Status value="closed" />
      <Problem error={new ApiError(403)} />
    </>,
  )
  expect(screen.getByRole('status')).toHaveAccessibleName('Загрузка данных')
  expect(screen.getByRole('alert')).toHaveTextContent('У вас нет доступа')
  expect(screen.getByText('Данных нет.')).toBeInTheDocument()
  expect(screen.getByText('Закрыто')).toBeInTheDocument()
})
it('calculates only received ticket states', () => {
  const stub = { id: 't', version: 1, display_label: 'Клиент', participant_ref: 'participant' }
  expect(
    snapshot([
      { ...stub, state: 'created' },
      { ...stub, state: 'closed' },
    ]).map((b) => b.value),
  ).toEqual([1, 0, 0, 0, 1])
})

it('hides cached conversation and history after thread scope is lost', async () => {
  const project: Project = {
    id: 'p',
    name: 'Проект',
    role: 'operator',
    version: 1,
    can_manage_members: false,
    can_read_audit: false,
    permissions: ['tickets.read', 'messages.read'],
  }
  const cache = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity } } })
  const key = [...projectKey(project.id), 'ticket', 'ticket-qa']
  const details = { id: 'ticket-qa', state: 'assigned', version: 1, has_thread_scope: true }
  cache.setQueryData(key, details)
  cache.setQueryData([...key, 'messages', ''], {
    items: [{ id: 'message-qa', seq: 1, kind: 'note', text: '<em>Тестовая переписка</em>' }],
    next_cursor: 1,
  })
  cache.setQueryData([...key, 'history'], {
    items: [{ action: 'ticket.assign', at: '2026-01-01T00:00:00Z' }],
  })
  render(
    <QueryClientProvider client={cache}>
      <MemoryRouter initialEntries={['/tickets/ticket-qa']}>
        <Routes>
          <Route element={<Outlet context={project} />}>
            <Route path="/tickets/:ticket" element={<TicketDetails />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
  expect(screen.getByText('<em>Тестовая переписка</em>')).toBeInTheDocument()
  expect(screen.queryByText('Тестовая переписка')).not.toBeInTheDocument()
  expect(screen.getByText('Изменено назначение')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Следующая страница' })).toBeInTheDocument()
  act(() => {
    cache.setQueryData(key, { ...details, version: 2, state: 'created', has_thread_scope: false })
  })
  expect(await screen.findByText('Переписка недоступна')).toBeInTheDocument()
  expect(screen.getByText('История пока недоступна.')).toBeInTheDocument()
  expect(screen.queryByText('<em>Тестовая переписка</em>')).not.toBeInTheDocument()
  expect(screen.queryByText('Изменено назначение')).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Следующая страница' })).not.toBeInTheDocument()
})
