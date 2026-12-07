import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Download, History, LockKeyhole, MessageSquare, UserRound } from 'lucide-react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, type Data } from '../../api/client'
import { can, projectKey, useRefreshProject } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import { date, labelEvent, labelState, roles, short } from '../../shared/text'
import {
  Button,
  Confirm,
  Empty,
  Field,
  Form,
  Input,
  Loading,
  PageHead,
  Panel,
  PanelHead,
  Problem,
  Status,
  Submit,
  useAction,
} from '../../shared/ui'
import { Composer } from './Composer'
import { priorities, PriorityOptions } from './priority'

function download(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 2000)
}
export function TicketDetails() {
  const p = useWorkspace()
  const { ticket = '' } = useParams()
  const navigate = useNavigate()
  const cache = useQueryClient()
  const [cursor, setCursor] = useState('')
  const [job, setJob] = useState('')
  const refresh = useRefreshProject(p.id)
  const args = { project: p.id, id: ticket }
  const key = [...projectKey(p.id), 'ticket', ticket]
  const detail = useQuery({
    queryKey: key,
    queryFn: ({ signal }) => api.request('ticket', { params: args, signal }),
  })
  const hasThreadScope = detail.data?.has_thread_scope === true
  const canReadMessages = hasThreadScope && can(p, 'messages.read')
  const canExport = hasThreadScope && can(p, 'exports.create')
  const messages = useQuery({
    queryKey: [...key, 'messages', cursor],
    queryFn: ({ signal }) => api.request('messages', { params: args, query: { cursor }, signal }),
    enabled: canReadMessages,
  })
  const history = useQuery({
    queryKey: [...key, 'history'],
    queryFn: ({ signal }) => api.request('history', { params: args, signal }),
    enabled: hasThreadScope,
  })
  const team = useQuery({
    queryKey: [...projectKey(p.id), 'members'],
    queryFn: ({ signal }) => api.request('members', { params: { project: p.id }, signal }),
    enabled: p.role === 'owner' && can(p, 'assignment.manage'),
  })
  const result = useQuery({
    queryKey: [...key, 'export', job],
    queryFn: ({ signal }) => api.request('exportResult', { params: { project: p.id, id: job }, signal }),
    enabled: canExport && Boolean(job),
    refetchInterval: (q) => (q.state.data?.status === 'queued' ? 1800 : false),
  })
  const a = useAction()
  function transition(state: string, version: number) {
    return async () => {
      await api.request('transition', { params: args, body: { state, expected_version: version } })
      await refresh()
    }
  }
  if (detail.isPending) return <Loading />
  if (detail.isError) return <Problem error={detail.error} retry={() => void detail.refetch()} />
  const t = detail.data
  const next =
    t.state === 'assigned' || t.state === 'paused' ? 'working' : t.state === 'working' ? 'paused' : null
  const messagePage = canReadMessages ? messages.data : undefined
  const events = hasThreadScope ? history.data?.items : undefined
  return (
    <div className="page-stack">
      <Button asChild variant="ghost" className="back-link">
        <Link to={'/p/' + p.id + '/tickets'}>
          <ArrowLeft size={16} /> Все обращения
        </Link>
      </Button>
      <PageHead
        title={t.subject || 'Обращение #' + short(ticket)}
        description="Диалог и действия в выбранном проекте."
      >
        <Status value={t.state} />
        {can(p, 'tickets.claim') && t.state === 'created' && (
          <Button
            variant="primary"
            disabled={a.busy}
            onClick={() =>
              void a.run(async () => {
                await api.request('claim', { params: args, body: { expected_version: t.version } })
                await refresh()
              }, 'Обращение принято')
            }
          >
            Принять в работу
          </Button>
        )}
        {can(p, 'tickets.transition') && hasThreadScope && next && (
          <Button
            variant="primary"
            disabled={a.busy}
            onClick={() => void a.run(transition(next, t.version), 'Статус изменён')}
          >
            {next === 'working' ? 'Начать работу' : 'На паузу'}
          </Button>
        )}
      </PageHead>
      {a.error != null && <Problem error={a.error} />}
      <div className="ticket-grid">
        <Panel>
          <PanelHead title="Переписка" note="Ответы и внутренние заметки">
            <MessageSquare size={19} />
          </PanelHead>
          {canReadMessages && messages.isPending ? (
            <Loading />
          ) : canReadMessages && messages.isError ? (
            <Problem error={messages.error} />
          ) : messagePage?.items?.length ? (
            <div className="messages">
              {messagePage.items.map((m) => (
                <div key={m.id} className={'message message-' + m.kind}>
                  <div>
                    <strong>
                      {m.kind === 'reply'
                        ? 'Поддержка'
                        : m.kind === 'note'
                          ? 'Внутренняя заметка'
                          : 'Клиент'}
                    </strong>
                    <small>№ {m.seq}</small>
                  </div>
                  <p>{m.text}</p>
                  <div>
                    {m.kind === 'reply' && <Status value={m.delivery_state} />}
                    {m.attachment_ref && can(p, 'files.read') && (
                      <Button
                        size="small"
                        variant="ghost"
                        disabled={a.busy}
                        onClick={() =>
                          void a.run(async () =>
                            download(
                              await api.request('downloadFile', {
                                params: { project: p.id, id: m.attachment_ref! },
                              }),
                              'attachment.jpg',
                            ),
                          )
                        }
                      >
                        <Download size={15} /> Вложение
                      </Button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <Empty
              title={canReadMessages ? 'Переписка пуста' : 'Переписка недоступна'}
              description={
                canReadMessages
                  ? 'Здесь появятся сообщения обращения.'
                  : 'Доступ к переписке зависит от назначения и прав в проекте.'
              }
            />
          )}
          {messagePage?.next_cursor != null && (
            <div className="pager">
              <Button size="small" onClick={() => setCursor(String(messagePage.next_cursor))}>
                Следующая страница
              </Button>
              <Button size="small" onClick={() => setCursor('')} disabled={!cursor}>
                К началу
              </Button>
            </div>
          )}
          {t.state === 'working' && hasThreadScope && can(p, 'messages.send') && (
            <Composer key={ticket} ticket={ticket} />
          )}
        </Panel>
        <div className="page-stack">
          <Panel>
            <PanelHead title="Карточка обращения" note="Данные текущего проекта" />
            <div className="info-list">
              <div>
                <UserRound size={17} />
                <span>Участник</span>
                <strong>Клиент</strong>
              </div>
              <div>
                <LockKeyhole size={17} />
                <span>Профиль клиента</span>
                <strong>Защищён</strong>
              </div>
              <div>
                <History size={17} />
                <span>Версия обращения</span>
                <strong>{t.version}</strong>
              </div>
              <div>
                <span>Приоритет</span>
                <strong>{priorities[t.priority]}</strong>
              </div>
              <div>
                <span>Ответственный</span>
                <strong>{t.assignee_ref ? short(t.assignee_ref) : 'Не назначен'}</strong>
              </div>
              {t.updated_at && (
                <div>
                  <span>Обновлено</span>
                  <strong>{date(t.updated_at)}</strong>
                </div>
              )}
            </div>
            {hasThreadScope && can(p, 'tickets.transition') && t.state !== 'closed' && (
              <Form
                key={'metadata-' + t.version}
                className="panel-form"
                action={(e) => {
                  const form = new FormData(e.currentTarget)
                  const subject = String(form.get('subject') ?? '').trim()
                  const priority = form.get('priority') as Data<'ticket'>['priority']
                  void a.run(async () => {
                    await api.request('editTicket', {
                      params: args,
                      body: { subject, priority, expected_version: t.version },
                    })
                    await refresh()
                  }, 'Обращение обновлено')
                }}
              >
                <Field label="Тема">
                  <Input name="subject" defaultValue={t.subject} maxLength={160} />
                </Field>
                <Field label="Приоритет">
                  <select className="field" name="priority" defaultValue={t.priority}>
                    <PriorityOptions />
                  </select>
                </Field>
                <Submit busy={a.busy}>Сохранить параметры</Submit>
              </Form>
            )}
            {team.data?.items && t.state !== 'closed' && (
              <Form
                key={'assignment-' + t.version}
                className="panel-form"
                action={(e) => {
                  const membership = String(new FormData(e.currentTarget).get('member') ?? '')
                  void a.run(async () => {
                    await api.request('assign', {
                      params: args,
                      body: { membership, expected_version: t.version },
                    })
                    await cache.invalidateQueries({ queryKey: projectKey(p.id), refetchType: 'none' })
                    const assignee = team.data?.items?.find((member) => member.membership === membership)
                    if (assignee && assignee.role !== 'owner') {
                      navigate('/p/' + p.id + '/tickets')
                      return
                    }
                    const updated = await detail.refetch()
                    if (hasThreadScope && updated.isSuccess && updated.data.has_thread_scope) {
                      await history.refetch()
                    }
                  }, 'Назначение изменено')
                }}
              >
                <Field label="Назначить участника">
                  <select className="field" name="member" defaultValue={t.assignee_ref ?? ''}>
                    <option value="">Снять назначение</option>
                    {team.data.items
                      .filter((m) => m.active)
                      .map((m) => (
                        <option key={m.membership} value={m.membership}>
                          {roles[m.role]} · {short(m.membership)}
                        </option>
                      ))}
                  </select>
                </Field>
                <Submit busy={a.busy}>Применить назначение</Submit>
              </Form>
            )}
            <div className="panel-actions">
              {t.state !== 'closed' && can(p, 'tickets.transition') && hasThreadScope && (
                <Confirm
                  title="Закрыть обращение"
                  description={
                    'Текущее состояние: ' + labelState(t.state) + '. Переписка будет закрыта.'
                  }
                  success="Обращение закрыто"
                  onConfirm={transition('closed', t.version)}
                />
              )}
              {canExport && (
                <Button
                  size="small"
                  disabled={a.busy}
                  onClick={() =>
                    void a.run(async () => {
                      const pending = await api.request('exportStart', {
                        params: { project: p.id },
                        body: { ticket_ref: ticket },
                      })
                      setJob(pending.job_ref)
                    }, 'Экспорт поставлен в очередь')
                  }
                >
                  <Download size={15} /> Экспорт
                </Button>
              )}
              {canExport && result.data?.status === 'ready' && (
                <Button
                  onClick={() =>
                    download(
                      new Blob([JSON.stringify(result.data?.items ?? [], null, 2)], {
                        type: 'application/json',
                      }),
                      'conversation.json',
                    )
                  }
                >
                  Скачать JSON
                </Button>
              )}
              {canExport && result.data && result.data.status !== 'ready' && (
                <Status value={result.data.status} />
              )}
              {canExport && result.isError && <Problem error={result.error} />}
            </div>
          </Panel>
          <Panel>
            <PanelHead title="История изменений" />
            <div className="timeline">
              {hasThreadScope && history.isPending ? (
                <Loading />
              ) : hasThreadScope && history.isError ? (
                <Problem error={history.error} />
              ) : events?.length ? (
                events.map((row, index) => (
                  <div key={row.at + '-' + index}>
                    <i />
                    <span>
                      <strong>{labelEvent(row.action)}</strong>
                      <small>{date(row.at)}</small>
                    </span>
                  </div>
                ))
              ) : (
                <p className="muted text-sm">
                  {hasThreadScope ? 'Событий пока нет.' : 'История пока недоступна.'}
                </p>
              )}
            </div>
          </Panel>
        </div>
      </div>
    </div>
  )
}
