import { Suspense, useEffect, useRef, useState } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate, useParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import * as Menu from '@radix-ui/react-dropdown-menu'
import {
  ArrowLeft,
  ArrowRight,
  Bell,
  ChevronsUpDown,
  Headset,
  LogOut,
  Menu as MenuIcon,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  X,
} from 'lucide-react'
import { api, isUnavailable } from '../api/client'
import { can, projectKey, usePermissions, type Project } from '../api/hooks'
import { ProjectGlyph, useProjectDirectory } from '../features/projects/Projects'
import { Button, Empty, Input, Loading, Modal, NavigationGuard, Problem } from '../shared/ui'
import { roles, short } from '../shared/text'
import { allows, sections } from './navigation'
import { ThemeMenu } from './theme'

function ProjectSwitch({ project }: { project: Project }) {
  const directory = useProjectDirectory()
  return (
    <Menu.Root>
      <Menu.Trigger asChild>
        <button type="button" className="project-switch" aria-label="Переключить проект">
          <ProjectGlyph />
          <span className="project-switch-text">
            <strong>{project.name}</strong>
            <small>{roles[project.role] ?? 'Участник проекта'}</small>
          </span>
          <ChevronsUpDown size={15} />
        </button>
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Content className="menu project-menu" align="start" sideOffset={8}>
          <Menu.Label>Рабочие пространства</Menu.Label>
          {directory.items.map((p) => (
            <Menu.Item asChild key={p.id}>
              <Link to={'/p/' + p.id} className="menu-item">
                {p.name}
                {p.id === project.id && <small>Текущий</small>}
              </Link>
            </Menu.Item>
          ))}
          <Menu.Separator />
          <Menu.Item asChild>
            <Link className="menu-item" to="/projects">
              Все проекты <ArrowRight size={14} />
            </Link>
          </Menu.Item>
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  )
}
function SearchBox({
  project,
  open,
  setOpen,
}: {
  project: Project
  open: boolean
  setOpen: (v: boolean) => void
}) {
  const [search, change] = useState('')
  const keyword = search.trim()
  const matches = useQuery({
    queryKey: [...projectKey(project.id), 'global-search', keyword],
    queryFn: ({ signal }) =>
      api.request('tickets', { params: { project: project.id }, query: { q: keyword }, signal }),
    enabled: open && keyword.length >= 2,
  })
  return (
    <Modal
      open={open}
      onOpenChange={(v) => {
        setOpen(v)
        if (!v) change('')
      }}
      title="Поиск по обращениям"
      description="Результаты ограничены правами в текущем проекте."
    >
      <Input
        placeholder="Введите текст обращения"
        aria-label="Текст поиска"
        autoFocus
        maxLength={128}
        value={search}
        onChange={(e) => change(e.target.value)}
      />
      {keyword.length < 2 ? (
        <p className="muted text-sm mt-4">Введите хотя бы два символа.</p>
      ) : matches.isPending ? (
        <Loading />
      ) : matches.isError ? (
        <Problem error={matches.error} />
      ) : matches.data.items?.length ? (
        <div className="search-results">
          {matches.data.items.slice(0, 8).map((t) => (
            <Link key={t.id} to={'/p/' + project.id + '/tickets/' + t.id} onClick={() => setOpen(false)}>
              <span>
                <strong>#{short(t.id)}</strong> {t.display_label}
              </span>
              <ArrowRight size={16} />
            </Link>
          ))}
        </div>
      ) : (
        <Empty description="Доступных обращений по запросу нет." />
      )}
    </Modal>
  )
}
function Profile() {
  const cache = useQueryClient()
  const user = useQuery({ queryKey: ['me'], queryFn: ({ signal }) => api.request('me', { signal }) })
  const email = user.data?.email ?? ''
  const [busy, setBusy] = useState(false)
  async function logout() {
    if (busy) return
    setBusy(true)
    try {
      await api.request('logout')
    } catch {
    } finally {
      api.setSession(null)
      cache.clear()
    }
  }
  return (
    <Menu.Root>
      <Menu.Trigger asChild>
        <button className="profile" type="button" aria-label="Профиль пользователя">
          <span className="avatar">{(email.slice(0, 2) || 'Я').toUpperCase()}</span>
        </button>
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Content className="menu" align="end" sideOffset={8}>
          <Menu.Label>{email || 'Ваш аккаунт'}</Menu.Label>
          <Menu.Item asChild>
            <Link className="menu-item" to="/projects">
              <ArrowLeft size={16} /> К списку проектов
            </Link>
          </Menu.Item>
          <Menu.Item className="menu-item danger-text" onSelect={() => void logout()} disabled={busy}>
            <LogOut size={16} /> Выйти
          </Menu.Item>
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  )
}
export function Shell() {
  const { project: id = '' } = useParams()
  const scope = usePermissions(id)
  const location = useLocation()
  const nav = useNavigate()
  const [compact, collapse] = useState(false)
  const [mobile, setMobile] = useState(false)
  const menuButton = useRef<HTMLButtonElement>(null)
  const closeButton = useRef<HTMLButtonElement>(null)
  const wasOpen = useRef(false)
  const [search, setSearch] = useState(false)
  const project = scope.data
  const canSearch = Boolean(project && can(project, 'tickets.read'))
  useEffect(() => {
    const handle = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k' && canSearch) {
        event.preventDefault()
        setSearch(true)
      }
      if (event.key === 'Escape') setMobile(false)
    }
    window.addEventListener('keydown', handle)
    return () => window.removeEventListener('keydown', handle)
  }, [canSearch])
  useEffect(() => {
    setMobile(false)
    setSearch(false)
  }, [location.pathname])
  useEffect(() => {
    if (mobile) closeButton.current?.focus()
    else if (wasOpen.current) menuButton.current?.focus()
    wasOpen.current = mobile
  }, [mobile])
  if (!project)
    return (
      <div className="context-check">
        <Button asChild>
          <Link to="/projects">
            <ArrowLeft size={15} /> Проекты
          </Link>
        </Button>
        {scope.isError ? (
          <Problem
            error={scope.error}
            retry={isUnavailable(scope.error) ? undefined : () => void scope.refetch()}
          />
        ) : (
          <Loading label="Проверка доступа к проекту" />
        )}
      </div>
    )
  const base = '/p/' + id
  const segment = location.pathname.slice(base.length).split('/')[1] ?? ''
  const current = sections.flatMap((s) => s.items).find((i) => i.path === segment)
  return (
    <div className={'shell' + (compact ? ' compact' : '') + (mobile ? ' mobile-open' : '')}>
      <a className="skip" href="#main">
        К содержимому
      </a>
      {mobile && (
        <button
          className="mobile-backdrop"
          aria-label="Закрыть навигацию"
          onClick={() => setMobile(false)}
        />
      )}
      <aside className="sidebar" aria-label="Боковая панель">
        <div className="brand-row">
          <Link className="brand" to={base} title="Support Platform">
            <span className="logo">
              <Headset size={20} />
            </span>
            <span className="brand-name">
              Support<span>Platform</span>
            </span>
          </Link>
          <Button
            ref={closeButton}
            variant="ghost"
            size="icon"
            className="mobile-close"
            aria-label="Закрыть меню"
            onClick={() => setMobile(false)}
          >
            <X size={18} />
          </Button>
        </div>
        <div className="switch-wrapper">
          <ProjectSwitch project={project} />
        </div>
        <nav className="navigation" aria-label="Разделы проекта">
          {sections.map((section) => (
            <div className="nav-group" key={section.group}>
              <div className="nav-heading">{section.group}</div>
              {section.items
                .filter((item) => allows(project, item.path))
                .map(({ path, label, icon: Icon }) => (
                  <NavLink
                    end={path === ''}
                    className="nav-item"
                    key={path}
                    to={path === 'projects' ? '/projects' : base + (path ? '/' + path : '')}
                    title={label}
                    aria-label={label}
                  >
                    <Icon size={17} strokeWidth={1.8} />
                    <span>{label}</span>
                  </NavLink>
                ))}
            </div>
          ))}
        </nav>
        <div className="sidebar-foot">
          <Button
            variant="ghost"
            className="collapse-control"
            onClick={() => collapse((v) => !v)}
            aria-label={compact ? 'Развернуть панель' : 'Свернуть панель'}
          >
            {compact ? <PanelLeftOpen size={17} /> : <PanelLeftClose size={17} />}
            <span>Свернуть панель</span>
          </Button>
        </div>
      </aside>
      <div className="workarea" inert={mobile}>
        <header className="topbar">
          <Button
            ref={menuButton}
            size="icon"
            variant="ghost"
            className="mobile-menu"
            aria-label="Открыть меню"
            aria-expanded={mobile}
            onClick={() => setMobile(true)}
          >
            <MenuIcon size={21} />
          </Button>
          <div className="breadcrumbs">
            <Link to={base}>{project.name}</Link>
            <span>/</span>
            <strong>{current?.label ?? 'Настройка проекта'}</strong>
          </div>
          <div className="toolbar">
            {canSearch && (
              <button
                type="button"
                className="search-trigger"
                onClick={() => setSearch(true)}
                aria-label="Поиск"
              >
                <Search size={16} />
                <span>Поиск</span>
                <kbd>Ctrl K</kbd>
              </button>
            )}
            <ThemeMenu />
            {canSearch && (
              <Button asChild variant="ghost" size="icon">
                <Link aria-label="Уведомления" title="Уведомления" to={base + '/notifications'}>
                  <Bell size={18} />
                </Link>
              </Button>
            )}
            <span className="toolbar-divider" />
            <Profile />
          </div>
        </header>
        <main className="content" id="main" key={id}>
          {allows(project, segment) ? (
            <Suspense fallback={<Loading label="Загрузка раздела" />}>
              <Outlet context={project} />
            </Suspense>
          ) : (
            <Empty
              title="Доступ ограничен"
              description="Этот раздел недоступен для вашей роли в текущем проекте."
            >
              <Button onClick={() => nav(base)}>На главную</Button>
            </Empty>
          )}
        </main>
      </div>
      {canSearch && <SearchBox key={id} open={search} setOpen={setSearch} project={project} />}
      <NavigationGuard />
    </div>
  )
}
