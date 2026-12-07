import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { ArrowUpRight, KeyRound, Plus, Send } from 'lucide-react'
import { Webhooks } from './Webhooks'
import { api } from '../../api/client'
import { projectKey, useRefreshProject } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import { short } from '../../shared/text'
import {
  Button,
  Confirm,
  Empty,
  Field,
  Form,
  Input,
  Loading,
  Modal,
  PageHead,
  Panel,
  PanelHead,
  Problem,
  Status,
  Submit,
  useAction,
} from '../../shared/ui'

function BotForm({ channel }: { channel?: string }) {
  const p = useWorkspace()
  const [open, setOpen] = useState(false)
  const a = useAction()
  const refresh = useRefreshProject(p.id)
  return (
    <Modal
      title={channel ? 'Ротация токена' : 'Подключить Telegram'}
      description="Передайте токен бота. Состояние регистрации будет видно в списке интеграций."
      open={open}
      onOpenChange={(v) => {
        if (!a.busy) {
          setOpen(v)
          a.clear()
        }
      }}
      trigger={
        <Button size={channel ? 'small' : 'normal'} variant={channel ? 'secondary' : 'primary'}>
          {channel ? <KeyRound size={15} /> : <Plus size={17} />}{' '}
          {channel ? 'Обновить токен' : 'Подключить бота'}
        </Button>
      }
    >
      <Form
        action={(e) => {
          const token = String(new FormData(e.currentTarget).get('token') ?? '').trim()
          void a.run(async () => {
            try {
              if (channel)
                await api.request('rotateChannel', {
                  params: { project: p.id, id: channel },
                  body: { token },
                })
              else await api.request('channel', { params: { project: p.id }, body: { token } })
              setOpen(false)
            } finally {
              await refresh()
            }
          }, 'Запрос на подключение обработан')
        }}
      >
        <Field label="Токен Telegram Bot" hint="Получите токен в BotFather.">
          <Input
            name="token"
            type="password"
            autoComplete="new-password"
            spellCheck={false}
            required
            minLength={20}
            maxLength={130}
          />
        </Field>
        {a.error != null && <Problem error={a.error} />}
        <div className="modal-actions">
          <Button disabled={a.busy} onClick={() => setOpen(false)}>
            Отмена
          </Button>
          <Submit busy={a.busy}>{channel ? 'Обновить' : 'Подключить'}</Submit>
        </div>
      </Form>
    </Modal>
  )
}
export function Integrations() {
  const p = useWorkspace()
  const refresh = useRefreshProject(p.id)
  const q = useQuery({
    queryKey: [...projectKey(p.id), 'channels'],
    queryFn: ({ signal }) => api.request('channels', { params: { project: p.id }, signal }),
    refetchInterval: (query) =>
      query.state.data?.items?.some((c) => c.state === 'configuring') ? 4000 : false,
  })
  return (
    <div className="page-stack">
      <PageHead title="Интеграции" description="Каналы поддержки и исходящие проектные события.">
        <BotForm />
      </PageHead>
      <div className="settings-grid">
        <Panel>
          <PanelHead title="Telegram" note="Поддержка через ботов проекта">
            <Send size={20} />
          </PanelHead>
          {q.isPending ? (
            <Loading />
          ) : q.isError ? (
            <Problem error={q.error} retry={() => void q.refetch()} />
          ) : q.data.items?.length ? (
            <div className="overview-list">
              {q.data.items.map((c) => (
                <div className="overview-row integration-row" key={c.id}>
                  <span className="row-icon">
                    <Send size={16} />
                  </span>
                  <strong>Бот · {short(c.id)}</strong>
                  <Status value={c.state} />
                  <div className="inline-actions">
                    <BotForm channel={c.id} />
                    {c.state !== 'disabled' && (
                      <Confirm
                        title="Отключить бота"
                        description="Платформа перестанет принимать и отправлять обновления этой интеграции."
                        success="Бот отключён"
                        onConfirm={async () => {
                          await api.request('disableChannel', { params: { project: p.id, id: c.id } })
                          await refresh()
                        }}
                      >
                        Отключить
                      </Confirm>
                    )}
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <Empty
              title="Telegram ещё не подключён"
              description="Подключите бота, чтобы принимать обращения через Telegram."
            />
          )}
          <div className="panel-actions">
            <Button size="small" asChild variant="ghost">
              <Link to={'/p/' + p.id + '/onboarding'}>
                К шагам настройки <ArrowUpRight size={14} />
              </Link>
            </Button>
          </div>
        </Panel>
        <Webhooks />
      </div>
    </div>
  )
}
