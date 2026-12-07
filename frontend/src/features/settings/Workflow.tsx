import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ArrowRight, GitBranch, Zap } from 'lucide-react'
import { api, type Data } from '../../api/client'
import { projectKey, useRefreshProject } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import { labelEvent, labelState, short } from '../../shared/text'
import {
  Button,
  Empty,
  Field,
  Form,
  Loading,
  PageHead,
  Panel,
  PanelHead,
  Problem,
  Submit,
  useAction,
  useUnloadGuard,
} from '../../shared/ui'

const edges: Record<string, string[]> = {
  created: ['closed'],
  assigned: ['working', 'closed'],
  working: ['paused', 'closed'],
  paused: ['working', 'closed'],
}
function Editor({ value }: { value: Data<'workflow'> }) {
  const p = useWorkspace()
  const refresh = useRefreshProject(p.id)
  const [graph, setGraph] = useState(value.edges)
  const [dirty, setDirty] = useState(false)
  const a = useAction()
  useUnloadGuard(dirty)
  return (
    <Form
      className="panel-form"
      action={() =>
        void a.run(async () => {
          await api.request('setWorkflow', {
            params: { project: p.id },
            body: { edges: graph, expected_version: value.version },
          })
          setDirty(false)
          await refresh()
        }, 'Рабочий процесс опубликован')
      }
    >
      <div className="workflow-rows">
        {Object.entries(edges).map(([state, allowed]) => (
          <div key={state}>
            <strong>{labelState(state)}</strong>
            <ArrowRight size={16} />
            <div>
              {allowed.map((target) => (
                <label className="check" key={target}>
                  <input
                    type="checkbox"
                    checked={(graph[state] ?? []).includes(target)}
                    disabled={target === 'closed' || p.role !== 'owner'}
                    onChange={(e) => {
                      setDirty(true)
                      setGraph((g) => ({
                        ...g,
                        [state]: e.target.checked
                          ? [...(g[state] ?? []), target]
                          : (g[state] ?? []).filter((v) => v !== target),
                      }))
                    }}
                  />
                  {labelState(target)}
                </label>
              ))}
            </div>
          </div>
        ))}
      </div>
      {a.error != null && <Problem error={a.error} retry={() => void refresh()} />}
      {p.role === 'owner' && (
        <Submit busy={a.busy} disabled={!dirty}>
          Опубликовать
        </Submit>
      )}
    </Form>
  )
}
export function Workflow() {
  const p = useWorkspace()
  const q = useQuery({
    queryKey: [...projectKey(p.id), 'workflow'],
    queryFn: ({ signal }) => api.request('workflow', { params: { project: p.id }, signal }),
  })
  return (
    <div className="page-stack">
      <PageHead
        title="Рабочие процессы"
        description="Разрешённые переходы обращений между состояниями."
      />
      <Panel>
        <PanelHead
          title="Схема переходов"
          note={q.data ? 'Версия ' + q.data.version : 'Загрузка версии'}
        >
          <GitBranch size={19} />
        </PanelHead>
        {q.isPending ? (
          <Loading />
        ) : q.isError ? (
          <Problem error={q.error} retry={() => void q.refetch()} />
        ) : (
          <Editor key={q.data.version} value={q.data} />
        )}
      </Panel>
    </div>
  )
}
const triggers = ['ticket.created', 'ticket.claimed', 'ticket.transition']
type Rule = NonNullable<Data<'automationRules'>['items']>[number] & {
  id: string
  trigger: string
  version: number
}
const usableRule = (r: NonNullable<Data<'automationRules'>['items']>[number]): r is Rule =>
  Boolean(r.id && r.trigger && r.version !== undefined)
function RuleForm({ rule, onDone }: { rule?: Rule; onDone?: () => void }) {
  const p = useWorkspace()
  const refresh = useRefreshProject(p.id)
  const [trigger, setTrigger] = useState(rule?.trigger ?? 'ticket.created')
  const [state, setState] = useState(rule?.state ?? '')
  const [enabled, setEnabled] = useState(rule?.enabled ?? true)
  const a = useAction()
  return (
    <Form
      className="panel-form"
      action={() =>
        void a.run(async () => {
          const body = {
            trigger: trigger as 'ticket.created' | 'ticket.claimed' | 'ticket.transition',
            state: trigger === 'ticket.transition' ? state : '',
            enabled,
          }
          if (rule)
            await api.request('publishAutomationRule', {
              params: { project: p.id, id: rule.id },
              body: { ...body, expected_version: rule.version },
            })
          else await api.request('createAutomationRule', { params: { project: p.id }, body })
          await refresh()
          onDone?.()
        }, 'Правило сохранено')
      }
    >
      <Field label="Событие">
        <select className="field" value={trigger} onChange={(e) => setTrigger(e.target.value)}>
          {triggers.map((t) => (
            <option key={t} value={t}>
              {labelEvent(t)}
            </option>
          ))}
        </select>
      </Field>
      {trigger === 'ticket.transition' && (
        <Field label="Целевое состояние">
          <select className="field" value={state} onChange={(e) => setState(e.target.value)}>
            <option value="">Любое</option>
            {['created', 'assigned', 'working', 'paused', 'closed'].map((s) => (
              <option key={s} value={s}>
                {labelState(s)}
              </option>
            ))}
          </select>
        </Field>
      )}
      <label className="check">
        <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />{' '}
        Создавать уведомление команды
      </label>
      {a.error != null && <Problem error={a.error} />}
      <Submit busy={a.busy}>{rule ? 'Сохранить версию' : 'Создать правило'}</Submit>
    </Form>
  )
}
export function Automations() {
  const p = useWorkspace(),
    refresh = useRefreshProject(p.id)
  const params = { project: p.id },
    key = projectKey(p.id)
  const [create, setCreate] = useState(false)
  const [edit, setEdit] = useState('')
  const a = useAction()
  const settings = useQuery({
    queryKey: [...key, 'settings'],
    queryFn: ({ signal }) => api.request('settings', { params, signal }),
  })
  const rules = useQuery({
    queryKey: [...key, 'automation-rules'],
    queryFn: ({ signal }) => api.request('automationRules', { params, signal }),
  })
  return (
    <div className="page-stack">
      <PageHead title="Автоматизации" description="Распределение обращений и правила уведомлений." />
      <Panel>
        <PanelHead title="Назначение обращений">
          <Zap size={19} />
        </PanelHead>
        {settings.isPending ? (
          <Loading />
        ) : settings.isError ? (
          <Problem error={settings.error} />
        ) : (
          <Form
            key={settings.data.version}
            className="panel-form"
            action={(e) => {
              const assignment = String(new FormData(e.currentTarget).get('assignment'))
              void a.run(async () => {
                await api.request('automation', {
                  params,
                  body: { assignment, expected_version: settings.data.version },
                })
                await refresh()
              }, 'Правило назначения обновлено')
            }}
          >
            <Field label="Способ назначения">
              <select className="field" name="assignment" defaultValue={settings.data.assignment}>
                <option value="manual">Вручную</option>
                <option value="least_loaded">Наименее загруженный оператор</option>
              </select>
            </Field>
            {a.error != null && <Problem error={a.error} />}
            <Submit busy={a.busy}>Сохранить</Submit>
          </Form>
        )}
      </Panel>
      <Panel>
        <PanelHead title="Правила уведомлений" note="Действуют на новые события">
          <Button size="small" onClick={() => setCreate((v) => !v)}>
            {create ? 'Закрыть форму' : 'Создать правило'}
          </Button>
        </PanelHead>
        {create && <RuleForm onDone={() => setCreate(false)} />}
        {rules.isPending ? (
          <Loading />
        ) : rules.isError ? (
          <Problem error={rules.error} />
        ) : rules.data.items?.length ? (
          <div className="overview-list">
            {rules.data.items.filter(usableRule).map((rule) => (
              <div key={rule.id}>
                <div className="overview-row">
                  <span>
                    <strong>{labelEvent(rule.trigger)}</strong>
                    <small>
                      #{short(rule.id)} · {rule.enabled ? 'Включено' : 'Выключено'}
                    </small>
                  </span>
                  <Button size="small" onClick={() => setEdit(edit === rule.id ? '' : rule.id)}>
                    {edit === rule.id ? 'Закрыть' : 'Настроить'}
                  </Button>
                </div>
                {edit === rule.id && (
                  <RuleForm key={rule.version} rule={rule} onDone={() => setEdit('')} />
                )}
              </div>
            ))}
          </div>
        ) : (
          <Empty
            title="Правил пока нет"
            description="Создайте правило, чтобы получать уведомления о событиях обращения."
          />
        )}
      </Panel>
    </div>
  )
}
