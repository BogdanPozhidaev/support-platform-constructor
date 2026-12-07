import { useEffect, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ArrowDownWideNarrow, ArrowLeft, ArrowRight, Inbox, Plus, Search } from 'lucide-react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { api } from '../../api/client'
import { can, projectKey, useRefreshProject, type Ticket } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import {
  Button,
  Empty,
  Field,
  Form,
  Input,
  Loading,
  Modal,
  PageHead,
  Panel,
  Problem,
  Status,
  Submit,
  useAction,
} from '../../shared/ui'
import { date, labelState, short } from '../../shared/text'
import { priorities, PriorityOptions } from './priority'

const filters = ['', 'created', 'assigned', 'working', 'paused', 'closed']
export function TicketCreate() {
  const project = useWorkspace()
  const [open, setOpen] = useState(false)
  const a = useAction()
  const refresh = useRefreshProject(project.id)
  const navigate = useNavigate()
  const request = useRef<{ payload: string; key: string } | null>(null)
  return (
    <Modal
      title="Новое обращение"
      description="Добавьте первичную внутреннюю заметку."
      open={open}
      onOpenChange={(v) => {
        if (!a.busy) {
          setOpen(v)
          a.clear()
          if (!v) request.current = null
        }
      }}
      trigger={
        <Button variant="primary">
          <Plus size={18} /> Создать обращение
        </Button>
      }
    >
      <Form
        action={(e) => {
          const form = new FormData(e.currentTarget)
          const text = String(form.get('text') ?? '').trim()
          if (!text) return
          const subject = String(form.get('subject') ?? '').trim()
          const priority = form.get('priority') as Ticket['priority']
          const body = { text, subject, priority }
          const payload = JSON.stringify(body)
          if (request.current?.payload !== payload)
            request.current = { payload, key: crypto.randomUUID() }
          const key = request.current.key
          void a.run(async () => {
            const t = await api.request('createTicket', {
              params: { project: project.id },
              body,
              key,
            })
            setOpen(false)
            request.current = null
            void refresh()
            navigate('/p/' + project.id + '/tickets/' + t.id)
          }, 'Обращение создано')
        }}
      >
        <Field label="Тема">
          <Input name="subject" maxLength={160} />
        </Field>
        <Field label="Приоритет">
          <select className="field" name="priority" defaultValue="normal">
            <PriorityOptions />
          </select>
        </Field>
        <Field label="Содержание">
          <textarea
            className="field"
            rows={4}
            maxLength={4000}
            required
            name="text"
            placeholder="Кратко опишите обращение"
          />
        </Field>
        {a.error != null && <Problem error={a.error} />}
        <div className="modal-actions">
          <Button disabled={a.busy} onClick={() => setOpen(false)}>
            Отмена
          </Button>
          <Submit busy={a.busy}>Создать</Submit>
        </div>
      </Form>
    </Modal>
  )
}
export function TicketTable({ items, project }: { items: Ticket[]; project: string }) {
  return (
    <div className="table-scroll">
      <table className="data-table">
        <thead>
          <tr>
            <th>Обращение</th>
            <th>Участник</th>
            <th>Статус</th>
            <th>Приоритет</th>
            <th>Ответственный</th>
            <th>Обновлено</th>
            <th>
              <span className="sr-only">Действие</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {items.map((t) => (
            <tr key={t.id}>
              <td>
                <Link className="table-link" to={'/p/' + project + '/tickets/' + t.id}>
                  <span className="row-icon">
                    <Inbox size={16} />
                  </span>{' '}
                  {t.subject || '#' + short(t.id)}
                </Link>
              </td>
              <td>{t.display_label}</td>
              <td>
                <Status value={t.state} />
              </td>
              <td>{priorities[t.priority]}</td>
              <td>{t.assignee_ref ? short(t.assignee_ref) : 'Не назначен'}</td>
              <td>{t.updated_at ? date(t.updated_at) : '—'}</td>
              <td>
                <Button asChild size="icon" variant="ghost">
                  <Link
                    to={'/p/' + project + '/tickets/' + t.id}
                    aria-label={'Открыть обращение ' + short(t.id)}
                  >
                    <ArrowRight size={16} />
                  </Link>
                </Button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
export function Tickets() {
  const p = useWorkspace()
  const [search, setSearch] = useSearchParams()
  const state = search.get('state') ?? ''
  const term = search.get('q') ?? ''
  const priority = search.get('priority') as Ticket['priority'] | null
  const assignee = search.get('assignee') ?? ''
  const sort = search.get('sort') === 'priority' ? 'priority' : undefined
  const [draft, setDraft] = useState(term)
  const [cursors, setCursors] = useState<string[]>([''])
  const cursor = cursors.at(-1) ?? ''
  useEffect(() => {
    setDraft(term)
    setCursors([''])
  }, [p.id, state, term, priority, assignee, sort])
  const q = useQuery({
    queryKey: [...projectKey(p.id), 'tickets', state, term, priority, assignee, sort, cursor],
    queryFn: ({ signal }) =>
      api.request('tickets', {
        params: { project: p.id },
        query: { state, q: term, priority: priority ?? undefined, assignee, sort, cursor },
        signal,
      }),
  })
  const members = useQuery({
    queryKey: [...projectKey(p.id), 'members'],
    queryFn: ({ signal }) => api.request('members', { params: { project: p.id }, signal }),
    enabled: p.role === 'owner' && p.can_manage_members,
  })
  const items = q.data?.items ?? []
  const assignees = new Set([
    ...(p.can_manage_members
      ? (members.data?.items?.filter((m) => m.active).map((m) => m.membership) ?? [])
      : []),
    ...items.flatMap((item) => (item.assignee_ref ? [item.assignee_ref] : [])),
    ...(assignee && assignee !== 'unassigned' ? [assignee] : []),
  ])
  function change(field: string, value: string) {
    setCursors([''])
    const updated = new URLSearchParams(search)
    if (value) updated.set(field, value)
    else updated.delete(field)
    setSearch(updated)
  }
  return (
    <div className="page-stack">
      <PageHead title="Обращения" description="Просматривайте очередь и ведите диалоги проекта.">
        {can(p, 'tickets.create') && <TicketCreate />}
      </PageHead>
      <Panel>
        <div className="ticket-tools">
          <div className="tabs" aria-label="Статус обращений">
            {filters.map((f) => (
              <Button
                key={f}
                variant="ghost"
                size="small"
                className={state === f ? 'active-tab' : ''}
                aria-pressed={state === f}
                onClick={() => change('state', f)}
              >
                {f ? labelState(f) : 'Все'}
              </Button>
            ))}
          </div>
          <form
            className="table-search"
            onSubmit={(e) => {
              e.preventDefault()
              change('q', draft.trim())
            }}
          >
            <Search size={16} />
            <Input
              aria-label="Поиск обращений"
              placeholder="Поиск по теме или тексту"
              maxLength={128}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
            />
            <Button size="small" type="submit">
              Найти
            </Button>
          </form>
        </div>
        <div className="ticket-tools">
          <Field label="Приоритет">
            <select
              className="field"
              value={priority ?? ''}
              onChange={(e) => change('priority', e.target.value)}
            >
              <option value="">Все приоритеты</option>
              <PriorityOptions />
            </select>
          </Field>
          <Field label="Ответственный">
            <select
              className="field"
              value={assignee}
              onChange={(e) => change('assignee', e.target.value)}
            >
              <option value="">Все ответственные</option>
              <option value="unassigned">Без назначения</option>
              {Array.from(assignees, (ref) => (
                <option key={ref} value={ref}>
                  {short(ref)}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Сортировка">
            <select
              className="field"
              value={sort ?? ''}
              onChange={(e) => change('sort', e.target.value)}
            >
              <option value="">По умолчанию</option>
              <option value="priority">По приоритету</option>
            </select>
          </Field>
        </div>
        {q.isPending ? (
          <Loading />
        ) : q.isError ? (
          <Problem error={q.error} retry={() => void q.refetch()} />
        ) : items.length ? (
          <TicketTable items={items} project={p.id} />
        ) : (
          <Empty
            title="Обращения не найдены"
            description="Измените фильтр или создайте обращение в проекте."
          />
        )}
        <div className="pager">
          <span>
            <ArrowDownWideNarrow size={15} /> Страница {cursors.length}
          </span>
          <div className="inline-actions">
            <Button
              size="small"
              disabled={cursors.length <= 1 || q.isPending}
              onClick={() => setCursors((c) => c.slice(0, -1))}
            >
              <ArrowLeft size={15} /> Назад
            </Button>
            <Button
              size="small"
              disabled={q.data?.next_cursor == null || q.isPending}
              onClick={() => setCursors((c) => [...c, String(q.data?.next_cursor)])}
            >
              Далее <ArrowRight size={15} />
            </Button>
          </div>
        </div>
      </Panel>
    </div>
  )
}
