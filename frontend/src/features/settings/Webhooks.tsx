import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Plus, Webhook } from 'lucide-react'
import { api, type Data } from '../../api/client'
import { projectKey, useRefreshProject } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import { date, labelEvent, short } from '../../shared/text'
import {
  Button,
  Confirm,
  Empty,
  Field,
  Form,
  Input,
  Loading,
  Modal,
  Panel,
  PanelHead,
  Problem,
  Status,
  Submit,
  useAction,
} from '../../shared/ui'

type Subscription = Data<'webhookDetail'>

function HookEditor({ hook }: { hook?: Subscription }) {
  const { id: project } = useWorkspace()
  const refresh = useRefreshProject(project)
  const [open, setOpen] = useState(false)
  const [secret, setSecret] = useState('')
  const a = useAction()
  function close() {
    setOpen(false)
    setSecret('')
  }
  return (
    <Modal
      open={open}
      onOpenChange={(value) => {
        if (a.busy) return
        setOpen(value)
        setSecret('')
        a.clear()
      }}
      title={hook ? 'Изменить подписку' : 'Создать подписку'}
      description={
        secret
          ? 'Сохраните секрет подписи. Он выдан один раз.'
          : 'Укажите HTTPS-адрес из списка окружения.'
      }
      trigger={
        hook ? (
          <Button size="small">Изменить</Button>
        ) : (
          <Button>
            <Plus size={17} /> Создать подписку
          </Button>
        )
      }
    >
      {secret ? (
        <div className="form">
          <Field label="Секрет подписи">
            <Input readOnly value={secret} spellCheck={false} />
          </Field>
          <Button variant="primary" onClick={close}>
            Сохранено
          </Button>
        </div>
      ) : (
        <Form
          action={(e) => {
            const form = new FormData(e.currentTarget)
            const destination = String(form.get('destination') ?? '').trim()
            void a.run(
              async () => {
                const result = hook
                  ? await api.request('editWebhook', {
                      params: { project, id: hook.id },
                      body: {
                        destination,
                        enabled: form.has('enabled'),
                        expected_version: hook.version,
                      },
                    })
                  : await api.request('webhook', { params: { project }, body: { destination } })
                if (result.signing_secret) setSecret(result.signing_secret)
                else close()
                await refresh()
              },
              hook ? 'Подписка изменена' : 'Подписка создана',
            )
          }}
        >
          <Field label="Адрес получателя">
            <Input
              name="destination"
              type="url"
              required
              maxLength={2048}
              defaultValue={hook?.destination}
              placeholder="https://example.org/events"
            />
          </Field>
          {hook && (
            <Field label="Подписка активна">
              <input type="checkbox" name="enabled" defaultChecked={hook.active} />
            </Field>
          )}
          {a.error != null && <Problem error={a.error} />}
          <div className="inline-actions">
            <Submit busy={a.busy}>{hook ? 'Сохранить' : 'Создать'}</Submit>
            {hook && (
              <Button
                type="button"
                disabled={a.busy}
                onClick={() =>
                  void a.run(async () => {
                    const result = await api.request('rotateWebhook', {
                      params: { project, id: hook.id },
                      body: { expected_version: hook.version },
                    })
                    setSecret(result.signing_secret)
                    await refresh()
                  }, 'Секрет обновлён')
                }
              >
                Обновить секрет
              </Button>
            )}
          </div>
        </Form>
      )}
    </Modal>
  )
}

function HookDeliveries({ id, close }: { id: string; close: () => void }) {
  const { id: project } = useWorkspace()
  const params = { project, id }
  const key = [...projectKey(project), 'webhook', id]
  const detail = useQuery({
    queryKey: key,
    queryFn: ({ signal }) => api.request('webhookDetail', { params, signal }),
  })
  const jobs = useQuery({
    queryKey: [...key, 'deliveries'],
    queryFn: ({ signal }) => api.request('webhookDeliveries', { params, signal }),
  })
  return (
    <Modal
      open
      onOpenChange={(value) => {
        if (!value) close()
      }}
      title="Состояние доставки"
      description="Последние события подписки и число попыток."
    >
      {detail.isPending || jobs.isPending ? (
        <Loading />
      ) : detail.isError || jobs.isError ? (
        <Problem
          error={detail.error ?? jobs.error}
          retry={() => {
            void detail.refetch()
            void jobs.refetch()
          }}
        />
      ) : (
        <div className="form">
          <p>{detail.data.destination}</p>
          {jobs.data.items.length ? (
            jobs.data.items.map((job) => (
              <div className="overview-row" key={job.event_id}>
                <span>
                  <strong>{labelEvent(job.kind)}</strong>
                  <small>Попыток: {job.attempt}</small>
                </span>
                <Status value={job.state} />
                {job.next_attempt_at && <small>{date(job.next_attempt_at)}</small>}
              </div>
            ))
          ) : (
            <Empty
              title="Доставок пока нет"
              description="Здесь появятся события, поставленные в очередь."
            />
          )}
          <Button size="small" onClick={() => void jobs.refetch()}>
            Обновить
          </Button>
        </div>
      )}
    </Modal>
  )
}

export function Webhooks() {
  const { id: project } = useWorkspace()
  const refresh = useRefreshProject(project)
  const [selected, select] = useState('')
  const [cursor, setCursor] = useState('')
  const q = useQuery({
    queryKey: [...projectKey(project), 'webhooks', cursor],
    queryFn: ({ signal }) => api.request('webhooks', { params: { project }, query: { cursor }, signal }),
  })
  return (
    <Panel>
      <PanelHead title="Исходящие webhook" note="Проектные события для доверенных HTTPS-получателей">
        <Webhook size={20} />
      </PanelHead>
      {q.isPending ? (
        <Loading />
      ) : q.isError ? (
        <Problem error={q.error} retry={() => void q.refetch()} />
      ) : q.data.items.length ? (
        <div className="overview-list">
          {q.data.items.map((hook) => (
            <div className="overview-row integration-row" key={hook.id}>
              <span>
                <strong>{hook.destination}</strong>
                <small>{short(hook.id)}</small>
              </span>
              <Status value={hook.revoked_at ? 'revoked' : hook.active ? 'active' : 'disabled'} />
              <div className="inline-actions">
                <Button size="small" onClick={() => select(hook.id)}>
                  Доставка
                </Button>
                {!hook.revoked_at && (
                  <>
                    <HookEditor hook={hook} />
                    <Confirm
                      title="Отозвать подписку"
                      description="Очередь будет отменена. Для возобновления создайте новую подписку."
                      success="Подписка отозвана"
                      onConfirm={async () => {
                        await api.request('disableWebhook', { params: { project, id: hook.id } })
                        await refresh()
                      }}
                    >
                      Отозвать
                    </Confirm>
                  </>
                )}
              </div>
            </div>
          ))}
        </div>
      ) : (
        <Empty title="Подписок пока нет" description="Создайте подписку для доверенного получателя." />
      )}
      <div className="panel-actions">
        <HookEditor />
        {cursor && (
          <Button size="small" onClick={() => setCursor('')}>
            К началу
          </Button>
        )}
        {q.data?.next_cursor && (
          <Button size="small" onClick={() => setCursor(q.data.next_cursor ?? '')}>
            Далее
          </Button>
        )}
      </div>
      {selected && <HookDeliveries key={selected} id={selected} close={() => select('')} />}
    </Panel>
  )
}
