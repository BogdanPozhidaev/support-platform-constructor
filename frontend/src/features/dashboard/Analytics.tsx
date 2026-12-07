import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api, type Data } from '../../api/client'
import { can, projectKey } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import { date, labelState, short } from '../../shared/text'
import { Empty, Field, Input, Loading, PageHead, Panel, PanelHead, Problem } from '../../shared/ui'

type Report = Data<'analytics'>
type Period = Report['current']

function localDate(offset: number) {
  const d = new Date()
  d.setDate(d.getDate() + offset)
  return [d.getFullYear(), d.getMonth() + 1, d.getDate()]
    .map((value) => String(value).padStart(2, '0'))
    .join('-')
}

function duration(seconds: number | null) {
  return seconds == null ? '—' : Math.round(seconds / 60).toLocaleString('ru') + ' мин'
}

function metrics(period: Period) {
  return [
    ['Получено', period.received],
    ['Решено', period.resolved],
    ['Открыто на конец', period.open_end],
    ['Первый подтверждённый ответ', duration(period.avg_first_reply_seconds)],
    ['Среднее время решения', duration(period.avg_resolution_seconds)],
    ['Решено в SLA', period.resolved ? Math.round((period.sla_met / period.resolved) * 100) + '%' : '—'],
  ]
}

function ProjectDiagnostics({ project }: { project: string }) {
  const diagnostics = useQuery({
    queryKey: [...projectKey(project), 'diagnostics'],
    queryFn: ({ signal }) => api.request('diagnostics', { params: { project }, signal }),
  })
  return (
    <Panel>
      <PanelHead title="Состояние интеграций" note="Диагностика проекта" />
      {diagnostics.isPending ? (
        <Loading />
      ) : diagnostics.isError ? (
        <Problem error={diagnostics.error} retry={() => void diagnostics.refetch()} />
      ) : (
        <div className="detail-grid">
          {[
            ['В очереди', diagnostics.data.delivery_pending],
            ['Неизвестный исход', diagnostics.data.delivery_unknown],
            ['Ошибки webhook', diagnostics.data.webhook_failed],
            ['Файлы на проверке', diagnostics.data.file_quarantine],
          ].map(([label, count]) => (
            <div key={label}>
              <small>{label}</small>
              <strong>{count}</strong>
            </div>
          ))}
        </div>
      )}
    </Panel>
  )
}

export function Analytics() {
  const p = useWorkspace()
  const [from, setFrom] = useState(() => localDate(-29))
  const [to, setTo] = useState(() => localDate(1))
  const [bucket, setBucket] = useState<Report['bucket']>('day')
  const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  const allowed = can(p, 'tickets.read')
  const dateOrder = from !== '' && to !== '' && from < to
  const report = useQuery({
    queryKey: [...projectKey(p.id), 'analytics', from, to, bucket, timezone],
    queryFn: ({ signal }) =>
      api.request('analytics', {
        params: { project: p.id },
        query: { from, to, timezone, bucket },
        signal,
      }),
    enabled: allowed && dateOrder,
  })
  const current = report.data?.current
  const previous = report.data?.previous
  return (
    <div className="page-stack">
      <PageHead title="Аналитика" description="История обращений, доступных в выбранном проекте." />
      {!allowed ? (
        <Empty title="Данные недоступны" description="Требуется разрешение на чтение обращений." />
      ) : (
        <>
          <Panel>
            <PanelHead title="Период" note={timezone} />
            <div className="ticket-tools">
              <Field label="С даты">
                <Input type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
              </Field>
              <Field label="До даты, не включая">
                <Input type="date" value={to} onChange={(e) => setTo(e.target.value)} />
              </Field>
              <Field label="Группировка">
                <select
                  className="field"
                  value={bucket}
                  onChange={(e) => setBucket(e.target.value as Report['bucket'])}
                >
                  <option value="day">Дни</option>
                  <option value="week">Недели</option>
                  <option value="month">Месяцы</option>
                </select>
              </Field>
            </div>
          </Panel>
          {!dateOrder ? (
            <Empty title="Укажите период" description="Дата окончания должна быть позже даты начала." />
          ) : report.isPending ? (
            <Loading />
          ) : report.isError ? (
            <Problem error={report.error} retry={() => void report.refetch()} />
          ) : (
            current &&
            previous && (
              <>
                <Panel>
                  <PanelHead title="Сравнение периодов" note="Окончание периода не включено" />
                  <div className="table-scroll">
                    <table className="data-table">
                      <thead>
                        <tr>
                          <th>Показатель</th>
                          <th>
                            {current.from} — {current.to}
                          </th>
                          <th>
                            {previous.from} — {previous.to}
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        {metrics(current).map(([label, value], i) => (
                          <tr key={label}>
                            <th>{label}</th>
                            <td>{value}</td>
                            <td>{metrics(previous)[i][1]}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </Panel>
                <Panel>
                  <PanelHead title="Динамика обращений" />
                  <div className="table-scroll">
                    <table className="data-table">
                      <thead>
                        <tr>
                          <th>Начало интервала</th>
                          <th>Получено</th>
                          <th>Решено</th>
                          <th>Открыто на конец</th>
                        </tr>
                      </thead>
                      <tbody>
                        {current.buckets.map((row) => (
                          <tr key={row.date}>
                            <td>{row.date}</td>
                            <td>{row.received}</td>
                            <td>{row.resolved}</td>
                            <td>{row.open_end}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </Panel>
                <Panel>
                  <PanelHead title="Статусы на конец периода" />
                  {current.statuses == null ? (
                    <Empty
                      title="История ещё недоступна"
                      description={
                        'Запись состояний началась ' + date(report.data?.history_from ?? '') + '.'
                      }
                    />
                  ) : current.statuses.length ? (
                    <div className="detail-grid">
                      {current.statuses.map((row) => (
                        <div key={row.state}>
                          <small>{labelState(row.state)}</small>
                          <strong>{row.count}</strong>
                        </div>
                      ))}
                    </div>
                  ) : (
                    <Empty
                      title="Обращений нет"
                      description="На конец периода в доступной области нет обращений."
                    />
                  )}
                </Panel>
                <Panel>
                  <PanelHead title="Открытые обращения по ответственным" />
                  {current.workload?.length ? (
                    <div className="detail-grid">
                      {current.workload.map((row) => (
                        <div key={row.assignee_ref}>
                          <small>{short(row.assignee_ref)}</small>
                          <strong>{row.open}</strong>
                        </div>
                      ))}
                    </div>
                  ) : (
                    <Empty
                      description={
                        current.workload == null
                          ? 'На эту дату снимок назначений недоступен.'
                          : 'Нет открытых назначений в доступной области.'
                      }
                    />
                  )}
                </Panel>
              </>
            )
          )}
        </>
      )}
      {p.role === 'owner' && <ProjectDiagnostics project={p.id} />}
    </div>
  )
}
