import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { ArrowRight, BellRing, ShieldCheck, UserRound } from 'lucide-react'
import { api } from '../../api/client'
import { projectKey, useRefreshProject, type Ticket } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import { date, labelEvent, short } from '../../shared/text'
import {
  Button,
  Confirm,
  Empty,
  Loading,
  Modal,
  PageHead,
  Panel,
  PanelHead,
  Problem,
  Status,
  useAction,
} from '../../shared/ui'

export function Customers() {
  const p = useWorkspace()
  const [selected, select] = useState<Ticket | null>(null)
  const q = useQuery({
    queryKey: [...projectKey(p.id), 'customer-tickets'],
    queryFn: ({ signal }) => api.request('tickets', { params: { project: p.id }, signal }),
  })
  const details = useQuery({
    queryKey: [...projectKey(p.id), 'ticket', selected?.id],
    queryFn: ({ signal }) =>
      api.request('ticket', { params: { project: p.id, id: selected!.id }, signal }),
    enabled: Boolean(selected),
  })
  const canLoadProfile = details.data?.has_thread_scope === true
  const info = useQuery({
    queryKey: [...projectKey(p.id), 'customer', selected?.participant_ref],
    queryFn: ({ signal }) =>
      api.request('customer', { params: { project: p.id, id: selected!.participant_ref }, signal }),
    enabled: canLoadProfile && Boolean(selected?.participant_ref),
  })
  return (
    <div className="page-stack">
      <PageHead title="Клиенты" description="Псевдонимы участников доступных обращений." />
      <Panel>
        <PanelHead title="Участники" note="По видимым обращениям текущего проекта" />
        {q.isPending ? (
          <Loading />
        ) : q.isError ? (
          <Problem error={q.error} />
        ) : q.data.items?.length ? (
          <div className="overview-list">
            {q.data.items.map((t) => (
              <div className="overview-row" key={t.id}>
                <span className="row-icon">
                  <UserRound size={17} />
                </span>
                <span>
                  <strong>{t.display_label}</strong>
                  <small>Обращение #{short(t.id)}</small>
                </span>
                <Button size="small" onClick={() => select(t)}>
                  Профиль обращения
                </Button>
              </div>
            ))}
          </div>
        ) : (
          <Empty
            title="Нет доступных участников"
            description="Псевдонимы появятся вместе с обращениями."
          />
        )}
      </Panel>
      <Modal
        open={Boolean(selected)}
        onOpenChange={(v) => {
          if (!v) select(null)
        }}
        title="Участник обращения"
        description="Отображается только серверная проекция этого обращения."
      >
        {details.isPending || (canLoadProfile && info.isPending) ? (
          <Loading />
        ) : details.isError ? (
          <Problem error={details.error} />
        ) : canLoadProfile && info.isError ? (
          <Problem error={info.error} />
        ) : (
          <p>{(canLoadProfile ? info.data?.display_label : null) ?? selected?.display_label}</p>
        )}
        {selected && (
          <div className="modal-actions">
            <Button asChild>
              <Link to={'/p/' + p.id + '/tickets/' + selected.id}>
                Открыть обращение <ArrowRight size={16} />
              </Link>
            </Button>
          </div>
        )}
      </Modal>
    </div>
  )
}
export function Notifications() {
  const p = useWorkspace()
  const a = useAction()
  const refresh = useRefreshProject(p.id)
  const q = useQuery({
    queryKey: [...projectKey(p.id), 'notifications'],
    queryFn: ({ signal }) => api.request('notifications', { params: { project: p.id }, signal }),
  })
  return (
    <div className="page-stack">
      <PageHead title="Уведомления" description="Доступные события обращений и SLA." />
      <Panel>
        <PanelHead title="События проекта">
          <BellRing size={18} />
        </PanelHead>
        {q.isPending ? (
          <Loading />
        ) : q.isError ? (
          <Problem error={q.error} retry={() => void q.refetch()} />
        ) : q.data.items?.length ? (
          <div className="overview-list">
            {q.data.items.map((n) => (
              <Link
                className="overview-row"
                key={n.ticket_ref + n.kind + n.at}
                to={'/p/' + p.id + '/tickets/' + n.ticket_ref}
              >
                <span className="row-icon">
                  <BellRing size={16} />
                </span>
                <span>
                  <strong>{labelEvent(n.kind)}</strong>
                  <small>{date(n.at)}</small>
                </span>
                <ArrowRight size={16} />
              </Link>
            ))}
          </div>
        ) : (
          <Empty
            title="Новых событий нет"
            description="События появятся, когда сервер создаст уведомление для проекта."
          />
        )}
      </Panel>
      <Panel>
        <PanelHead title="Личное предпочтение" note="Измените получение уведомлений для этого проекта" />
        <div className="panel-form">
          <div className="inline-actions">
            {[true, false].map((flag) => (
              <Button
                key={String(flag)}
                disabled={a.busy}
                onClick={() =>
                  void a.run(
                    async () => {
                      await api.request('preference', {
                        params: { project: p.id },
                        body: { notify_due: flag },
                      })
                      await refresh()
                    },
                    flag ? 'Уведомления включены' : 'Уведомления отключены',
                  )
                }
              >
                {flag ? 'Включить' : 'Отключить'}
              </Button>
            ))}
          </div>
          {a.error != null && <Problem error={a.error} />}
        </div>
      </Panel>
    </div>
  )
}
export function Audit() {
  const p = useWorkspace()
  const refresh = useRefreshProject(p.id)
  const params = { project: p.id }
  const log = useQuery({
    queryKey: [...projectKey(p.id), 'audit'],
    queryFn: ({ signal }) => api.request('audit', { params, signal }),
  })
  const deliveries = useQuery({
    queryKey: [...projectKey(p.id), 'deliveries'],
    queryFn: ({ signal }) => api.request('deliveries', { params, signal }),
  })
  return (
    <div className="page-stack">
      <PageHead title="Аудит и события" description="Изменения проекта и результаты отправок." />
      <Panel>
        <PanelHead title="Журнал проекта" note="Последние события по данным сервера">
          <ShieldCheck size={19} />
        </PanelHead>
        {log.isPending ? (
          <Loading />
        ) : log.isError ? (
          <Problem error={log.error} />
        ) : log.data.items?.length ? (
          <div className="table-scroll">
            <table className="data-table">
              <thead>
                <tr>
                  <th>Событие</th>
                  <th>Время</th>
                </tr>
              </thead>
              <tbody>
                {log.data.items.map((row, i) => (
                  <tr key={row.time + '-' + i}>
                    <td>{labelEvent(row.action)}</td>
                    <td>{date(row.time)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <Empty
            title="Записей пока нет"
            description="Здесь появятся операции, зафиксированные сервером."
          />
        )}
      </Panel>
      <Panel>
        <PanelHead title="Доставка сообщений" note="Подтверждённый или неопределённый исход" />
        {deliveries.isPending ? (
          <Loading />
        ) : deliveries.isError ? (
          <Problem error={deliveries.error} />
        ) : deliveries.data.items?.length ? (
          <div className="overview-list">
            {deliveries.data.items.map((item) => (
              <div className="overview-row" key={item.message_ref}>
                <span>
                  <strong>#{short(item.message_ref)}</strong>
                  <small>Попыток: {item.attempt}</small>
                </span>
                <Status value={item.state} />
                {item.state === 'unknown' && (
                  <div className="inline-actions">
                    {(['delivered', 'failed'] as const).map((state) => (
                      <Confirm
                        key={state}
                        title={state === 'delivered' ? 'Подтвердить доставку' : 'Отметить сбой'}
                        description="Сверьте исход отправки у провайдера перед подтверждением. Требуется недавний TOTP."
                        success="Исход зафиксирован"
                        onConfirm={async () => {
                          await api.request('resolveDelivery', {
                            params: { ...params, id: item.message_ref },
                            body: { state },
                          })
                          await refresh()
                        }}
                      />
                    ))}
                  </div>
                )}
              </div>
            ))}
          </div>
        ) : (
          <Empty
            title="Отправок пока нет"
            description="Записи появятся после ответов через внешний канал."
          />
        )}
      </Panel>
    </div>
  )
}
