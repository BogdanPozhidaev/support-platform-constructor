import { useQuery } from '@tanstack/react-query'
import {
  Activity,
  ArrowDownRight,
  ArrowRight,
  ArrowUpRight,
  CircleCheck,
  FolderOpen,
  Inbox,
  Layers3,
  Send,
  ShieldCheck,
  UserPlus,
} from 'lucide-react'
import { Link } from 'react-router-dom'
import { api } from '../../api/client'
import { can, projectKey, type Ticket } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import { Button, Empty, Loading, PageHead, Panel, PanelHead, Problem, Status } from '../../shared/ui'
import { short } from '../../shared/text'
import { TicketCharts } from './Charts'
import { CreateProject } from '../projects/Projects'

export function snapshot(items: Pick<Ticket, 'state'>[]) {
  const base = [
    { state: 'created', label: 'Новые', color: 'var(--primary)' },
    { state: 'assigned', label: 'Назначено', color: 'var(--chart-indigo-light)' },
    { state: 'working', label: 'В работе', color: 'var(--chart-blue)' },
    { state: 'paused', label: 'На паузе', color: 'var(--accent)' },
    { state: 'closed', label: 'Закрыто', color: 'var(--success)' },
  ]
  return base.map((b) => ({ ...b, value: items.filter((i) => i.state === b.state).length }))
}
export function Dashboard() {
  const project = useWorkspace()
  const base = '/p/' + project.id
  const enabled = can(project, 'tickets.read')
  const data = useQuery({
    queryKey: [...projectKey(project.id), 'overview'],
    queryFn: ({ signal }) => api.request('tickets', { params: { project: project.id }, signal }),
    enabled,
  })
  const me = useQuery({ queryKey: ['me'], queryFn: ({ signal }) => api.request('me', { signal }) })
  const owner = project.role === 'owner'
  const items = data.data?.items ?? []
  const counts = snapshot(items)
  const value = (state: string) => counts.find((x) => x.state === state)?.value ?? 0
  const metrics = [
    {
      label: 'Всего в выборке',
      v: items.length,
      icon: Layers3,
      tone: 'indigo',
      note: 'Доступные обращения',
    },
    {
      label: 'Открытые',
      v: items.length - value('closed'),
      icon: FolderOpen,
      tone: 'blue',
      note: 'Все состояния, кроме закрытых',
    },
    { label: 'В работе', v: value('working'), icon: Activity, tone: 'coral', note: 'Активные диалоги' },
    {
      label: 'Закрытые',
      v: value('closed'),
      icon: CircleCheck,
      tone: 'emerald',
      note: 'Завершённые диалоги',
    },
  ]
  return (
    <div className="page-stack">
      <PageHead title="Обзор поддержки" description="Следите за обращениями и работой проекта.">
        <span className="snapshot-pill">
          <span /> Текущий срез
        </span>
        {owner && <CreateProject variant="secondary" />}
      </PageHead>
      {
        <section className="welcome">
          <div className="welcome-copy">
            <span>
              <ShieldCheck size={15} /> {project.name}
            </span>
            <h2>{me.data?.email ? 'Добро пожаловать!' : 'Рабочее пространство'}</h2>
            <p>Обращения, каналы и команда вашего проекта.</p>
            {enabled && (
              <Button asChild className="welcome-action">
                <Link to={base + '/tickets'}>
                  Перейти к обращениям <ArrowRight size={16} />
                </Link>
              </Button>
            )}
          </div>
          <div aria-hidden="true" className="welcome-art">
            <div className="welcome-orbit o-1" />
            <div className="welcome-orbit o-2" />
            <div className="welcome-orbit o-3" />
            <i className="welcome-chip chip-one">
              <Inbox size={29} strokeWidth={1.5} />
            </i>
            <i className="welcome-chip chip-two">
              <ArrowUpRight size={21} />
            </i>
            <i className="welcome-chip chip-three">
              <CircleCheck size={21} />
            </i>
          </div>
        </section>
      }
      {!enabled ? (
        <Panel>
          <Empty
            title="Данные недоступны"
            description="Для просмотра обращений в этом проекте требуется соответствующее разрешение."
          />
        </Panel>
      ) : data.isPending ? (
        <Loading />
      ) : data.isError ? (
        <Problem error={data.error} retry={() => void data.refetch()} />
      ) : (
        <>
          <div className="metric-grid">
            {metrics.map(({ label, v, icon: Icon, tone, note }) => (
              <Panel className="metric" key={label}>
                <div className="metric-top">
                  <span className={'metric-icon ' + tone}>
                    <Icon size={19} />
                  </span>
                  <span>{label}</span>
                </div>
                <strong>{v.toLocaleString('ru')}</strong>
                <small>{note}</small>
              </Panel>
            ))}
          </div>
          <TicketCharts buckets={counts} total={items.length} />
          <p className="muted text-xs sample-note">
            {data.data.next_cursor != null
              ? 'Показатели рассчитаны по первой странице доступных обращений.'
              : 'Показатели рассчитаны по доступным вам обращениям.'}
          </p>
        </>
      )}
      {
        <div className="dashboard-bottom">
          <Panel>
            <PanelHead title="Обращения проекта" note="Из доступной выборки">
              {enabled && (
                <Button asChild size="small" variant="ghost">
                  <Link to={base + '/tickets'}>
                    Все обращения <ArrowRight size={14} />
                  </Link>
                </Button>
              )}
            </PanelHead>
            {items.length ? (
              <div className="overview-list">
                {items.slice(0, 4).map((t) => (
                  <Link className="overview-row" key={t.id} to={base + '/tickets/' + t.id}>
                    <span className="row-icon">
                      <Inbox size={16} />
                    </span>
                    <span>
                      <strong>{t.subject || '#' + short(t.id)}</strong>
                      <small>{t.display_label}</small>
                    </span>
                    <Status value={t.state} />
                    <ArrowUpRight size={15} />
                  </Link>
                ))}
              </div>
            ) : (
              <Empty
                title="Нет обращений"
                description={
                  data.isPending
                    ? 'Загружаем доступные данные.'
                    : 'Обращения появятся здесь, когда будут доступны в проекте.'
                }
              />
            )}
          </Panel>
          <Panel>
            <PanelHead title="Быстрые действия" note="Работа с текущим проектом" />
            <div className="quick-list">
              {enabled && (
                <Link to={base + '/tickets'}>
                  <span className="metric-icon indigo">
                    <Inbox size={16} />
                  </span>
                  <span>Открыть обращения</span>
                  <ArrowUpRight size={15} />
                </Link>
              )}
              {owner && (
                <>
                  <Link to={base + '/team?invite=1'}>
                    <span className="metric-icon emerald">
                      <UserPlus size={16} />
                    </span>
                    <span>Пригласить оператора</span>
                    <ArrowUpRight size={15} />
                  </Link>
                  <Link to={base + '/integrations'}>
                    <span className="metric-icon blue">
                      <Send size={16} />
                    </span>
                    <span>Подключить Telegram</span>
                    <ArrowUpRight size={15} />
                  </Link>
                </>
              )}
              <Link to={owner ? base + '/settings' : '/projects'}>
                <span className="metric-icon coral">
                  <ArrowDownRight size={16} />
                </span>
                <span>{owner ? 'Настройки проекта' : 'Переключить проект'}</span>
                <ArrowUpRight size={15} />
              </Link>
            </div>
          </Panel>
        </div>
      }
    </div>
  )
}
