import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { Empty, Help, Panel, PanelHead } from '../../shared/ui'

export type Bucket = { state: string; label: string; value: number; color: string }
export function TicketCharts({ buckets, total }: { buckets: Bucket[]; total: number }) {
  const closed = buckets.find((b) => b.state === 'closed')?.value ?? 0
  const ratio = total ? Math.round((closed / total) * 100) : null
  return (
    <div className="chart-grid">
      <Panel className="chart-panel">
        <PanelHead title="Обращения по статусам" note="Распределение в текущей выборке">
          <Help label="Как рассчитаны показатели">
            Графики используют первую доступную страницу очереди проекта. Права определяет сервер.
            Закрытое обращение считается один раз по его текущему статусу.
          </Help>
        </PanelHead>
        {total > 0 ? (
          <div
            className="chart-plot"
            role="img"
            aria-label={buckets.map((b) => b.label + ': ' + b.value).join(', ')}
          >
            <ResponsiveContainer width="100%" height={213} minWidth={0}>
              <BarChart data={buckets} margin={{ top: 8, left: -23, right: 10, bottom: 3 }} barSize={31}>
                <CartesianGrid vertical={false} stroke="var(--border)" strokeDasharray="4 4" />
                <XAxis
                  dataKey="label"
                  stroke="var(--muted)"
                  axisLine={false}
                  tickLine={false}
                  tick={{ fontSize: 11 }}
                  interval={0}
                />
                <YAxis
                  domain={[0, Math.max(1, ...buckets.map((b) => b.value))]}
                  allowDecimals={false}
                  stroke="var(--muted)"
                  axisLine={false}
                  tickLine={false}
                  tick={{ fontSize: 11 }}
                />
                <Tooltip
                  formatter={(v) => [v, 'Обращения']}
                  cursor={{ fill: 'var(--elevated)' }}
                  contentStyle={{
                    background: 'var(--surface)',
                    border: '1px solid var(--border)',
                    borderRadius: 10,
                    color: 'var(--text)',
                  }}
                />
                <Bar dataKey="value" radius={[6, 6, 0, 0]} isAnimationActive={false}>
                  {buckets.map((b) => (
                    <Cell key={b.state} fill={b.color} />
                  ))}
                </Bar>
              </BarChart>
            </ResponsiveContainer>
          </div>
        ) : (
          <Empty
            title="График пока пуст"
            description="Здесь появится распределение после создания обращений."
          />
        )}
      </Panel>
      <Panel className="chart-panel">
        <PanelHead title="Доля закрытых" note="Среди доступных обращений в выборке" />
        {ratio === null ? (
          <Empty title="Нет обращений" description="Показатель доступен после первого обращения." />
        ) : (
          <>
            <div className="donut" role="img" aria-label={ratio + ' процентов закрыто'}>
              <ResponsiveContainer width="100%" height={155} minWidth={0}>
                <PieChart>
                  <Pie
                    data={[
                      { name: 'Закрыто', value: closed, color: 'var(--success)' },
                      { name: 'Остальные', value: total - closed, color: 'var(--chart-track)' },
                    ]}
                    dataKey="value"
                    nameKey="name"
                    innerRadius={52}
                    outerRadius={67}
                    stroke="none"
                    startAngle={90}
                    endAngle={-270}
                    isAnimationActive={false}
                  >
                    {[0, 1].map((i) => (
                      <Cell key={i} fill={i ? 'var(--chart-track)' : 'var(--success)'} />
                    ))}
                  </Pie>
                  <Tooltip
                    contentStyle={{
                      background: 'var(--surface)',
                      border: '1px solid var(--border)',
                      borderRadius: 10,
                    }}
                  />
                </PieChart>
              </ResponsiveContainer>
              <div className="donut-value">
                <strong>{ratio}%</strong>
                <small>закрыто</small>
              </div>
            </div>
            <div className="chart-legend">
              <span>
                <i /> Закрыто <strong>{closed}</strong>
              </span>
              <span>
                <i /> Остальные <strong>{total - closed}</strong>
              </span>
            </div>
          </>
        )}
      </Panel>
    </div>
  )
}
