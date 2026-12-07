import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from 'react-router-dom'
import { ArrowRight, Check, CircleHelp, ShieldCheck } from 'lucide-react'
import { api } from '../../api/client'
import { projectKey, useRefreshProject } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import { presets } from '../../shared/text'
import {
  Button,
  Confirm,
  Field,
  Form,
  Input,
  Loading,
  PageHead,
  Panel,
  PanelHead,
  Problem,
  Submit,
  useAction,
  useUnloadGuard,
} from '../../shared/ui'

export function ConfigForm() {
  const p = useWorkspace()
  const key = projectKey(p.id)
  const params = { project: p.id }
  const cfg = useQuery({
    queryKey: [...key, 'config'],
    queryFn: ({ signal }) => api.request('config', { params, signal }),
  })
  const choices = useQuery({
    queryKey: [...key, 'presets'],
    queryFn: ({ signal }) => api.request('presets', { params, signal }),
  })
  const refresh = useRefreshProject(p.id)
  const [dirty, setDirty] = useState(false)
  const a = useAction()
  useUnloadGuard(dirty)
  if (cfg.isPending || choices.isPending) return <Loading />
  if (cfg.isError || choices.isError) return <Problem error={cfg.error ?? choices.error} />
  const c = cfg.data
  return (
    <Form
      key={c.version}
      className="panel-form"
      onChange={() => setDirty(true)}
      action={(e) => {
        const f = new FormData(e.currentTarget)
        void a.run(async () => {
          await api.request('publish', {
            params,
            body: {
              preset: String(f.get('preset')),
              sla_minutes: Number(f.get('sla')),
              notify_due: f.has('notify'),
              expected_version: c.version,
            },
          })
          setDirty(false)
          await refresh()
        }, 'Конфигурация опубликована')
      }}
    >
      <Field label="Режим поддержки" hint="В анонимном режиме интерфейс использует псевдоним обращения.">
        <select className="field" name="preset" defaultValue={c.preset}>
          {choices.data.items?.map((v) => (
            <option key={v} value={v}>
              {presets[v] ?? v}
            </option>
          ))}
        </select>
      </Field>
      <Field
        label="Целевое время SLA, минут"
        hint="Календарные минуты. Настройка применяется согласно правилам версий проекта."
      >
        <Input name="sla" type="number" min={1} max={43200} required defaultValue={c.sla_minutes} />
      </Field>
      <label className="check">
        <input name="notify" type="checkbox" defaultChecked={c.notify_due} /> Создавать уведомление при
        наступлении срока SLA
      </label>
      {a.error != null && <Problem error={a.error} retry={() => void refresh()} />}
      <Submit busy={a.busy} disabled={!dirty}>
        Опубликовать версию
      </Submit>
    </Form>
  )
}
export function Retention() {
  const p = useWorkspace()
  const params = { project: p.id }
  const q = useQuery({
    queryKey: [...projectKey(p.id), 'settings'],
    queryFn: ({ signal }) => api.request('settings', { params, signal }),
  })
  const refresh = useRefreshProject(p.id)
  const [days, setDays] = useState<{ files: number; messages: number } | null>(null)
  useUnloadGuard(days !== null)
  if (q.isPending) return <Loading />
  if (q.isError) return <Problem error={q.error} />
  const config = q.data
  const current = days ?? { files: config.file_days ?? 0, messages: config.message_days ?? 0 }
  return (
    <div className="panel-form form">
      <Field label="Срок хранения файлов, дней" hint="0 — срок не установлен.">
        <Input
          type="number"
          min={0}
          max={3650}
          value={current.files}
          onChange={(e) => setDays({ ...current, files: Number(e.target.value) })}
        />
      </Field>
      <Field label="Срок хранения закрытой переписки, дней">
        <Input
          type="number"
          min={0}
          max={3650}
          value={current.messages}
          onChange={(e) => setDays({ ...current, messages: Number(e.target.value) })}
        />
      </Field>
      {days &&
        current.files >= 0 &&
        current.files <= 3650 &&
        current.messages >= 0 &&
        current.messages <= 3650 &&
        Number.isInteger(current.files) &&
        Number.isInteger(current.messages) && (
          <Confirm
            title="Применить сроки"
            description="Материалы старше выбранного срока могут быть удалены в следующем цикле фоновой обработки."
            success="Сроки хранения обновлены"
            onConfirm={async () => {
              await api.request('retention', {
                params,
                body: {
                  file_days: current.files,
                  message_days: current.messages,
                  expected_version: config.version,
                },
              })
              setDays(null)
              await refresh()
            }}
          />
        )}
    </div>
  )
}

export function Settings() {
  const p = useWorkspace()
  const [name, setName] = useState(p.name)
  const a = useAction()
  const cache = useQueryClient()
  const navigate = useNavigate()
  const refresh = useRefreshProject(p.id)
  useUnloadGuard(name !== p.name)
  return (
    <div className="page-stack">
      <PageHead
        title="Настройки проекта"
        description="Основные данные, режим поддержки и сроки хранения."
      />
      <div className="settings-grid">
        <Panel>
          <PanelHead title="Основная информация" />
          <Form
            className="panel-form"
            action={() =>
              void a.run(async () => {
                const submittedName = name.trim()
                await api.request('editProject', {
                  params: { project: p.id },
                  body: { name: submittedName, expected_version: p.version },
                })
                setName(submittedName)
                await refresh()
              }, 'Название обновлено')
            }
          >
            <Field label="Название проекта">
              <Input value={name} onChange={(e) => setName(e.target.value)} required maxLength={120} />
            </Field>
            {a.error != null && <Problem error={a.error} />}
            <Submit busy={a.busy} disabled={name === p.name || !name.trim()}>
              Сохранить
            </Submit>
          </Form>
        </Panel>
        <Panel>
          <PanelHead title="Приватность и SLA" note="Версионируемая конфигурация">
            <ShieldCheck size={18} />
          </PanelHead>
          <ConfigForm />
        </Panel>
        <Panel>
          <PanelHead title="Сроки хранения" note="Удаление выполняется фоновой задачей" />
          <Retention />
        </Panel>
        <Panel>
          <PanelHead title="Управление проектом" />
          <div className="panel-form form">
            <Button asChild>
              <Link to={'/p/' + p.id + '/onboarding'}>
                Открыть настройку проекта <ArrowRight size={16} />
              </Link>
            </Button>
            <Confirm
              title="Архивировать проект"
              description="Пользователи потеряют доступ к проекту до восстановления сервером."
              success="Проект архивирован"
              onConfirm={async () => {
                await api.request('archive', {
                  params: { project: p.id },
                  body: { expected_version: p.version },
                })
                await cache.invalidateQueries({ queryKey: ['projects'] })
                navigate('/projects')
              }}
            />
          </div>
        </Panel>
      </div>
    </div>
  )
}

export function Onboarding() {
  const p = useWorkspace()
  const base = '/p/' + p.id
  const channels = useQuery({
    queryKey: [...projectKey(p.id), 'channels'],
    queryFn: ({ signal }) => api.request('channels', { params: { project: p.id }, signal }),
    enabled: p.role === 'owner',
  })
  const config = useQuery({
    queryKey: [...projectKey(p.id), 'config'],
    queryFn: ({ signal }) => api.request('config', { params: { project: p.id }, signal }),
  })
  const ready = channels.data?.items?.some((c) => c.state === 'active')
  const steps = [
    { title: 'Создать проект', text: p.name, done: true, path: base },
    {
      title: 'Выбрать режим поддержки',
      text: config.data ? presets[config.data.preset] : 'Выберите конфигурацию проекта',
      done: Boolean(config.data && config.data.version > 1),
      path: base + '/settings',
    },
    {
      title: 'Подключить и проверить Telegram',
      text: ready ? 'Интеграция активна' : 'Зарегистрируйте бота и проверьте его состояние',
      done: Boolean(ready),
      path: base + '/integrations',
    },
  ]
  return (
    <div className="page-stack">
      <PageHead title="Настройка проекта" description="Продолжите с текущего состояния проекта." />
      <Panel>
        <PanelHead title="Первые шаги">
          <CircleHelp size={18} />
        </PanelHead>
        <div className="onboarding-list">
          {steps.map((s, i) => (
            <div key={s.title}>
              <span className={'step ' + (s.done ? 'done' : '')}>
                {s.done ? <Check size={19} /> : i + 1}
              </span>
              <div>
                <strong>{s.title}</strong>
                <p>{s.text}</p>
              </div>
              <Button size="small" asChild>
                <Link to={s.path}>{s.done ? 'Открыть' : 'Настроить'}</Link>
              </Button>
            </div>
          ))}
        </div>
        {channels.isError && <Problem error={channels.error} />}
      </Panel>
    </div>
  )
}
