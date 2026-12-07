import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ShieldCheck, UserPlus, Users } from 'lucide-react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { api } from '../../api/client'
import { projectKey, useRefreshProject } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import { date, roles, short } from '../../shared/text'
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

export function Team() {
  const p = useWorkspace()
  const owner = p.role === 'owner'
  const params = { project: p.id }
  const key = projectKey(p.id)
  const query = useQueryClient()
  const nav = useNavigate()
  const refresh = useRefreshProject(p.id)
  const [search, setSearch] = useSearchParams()
  const [inviteOpen, setInviteOpen] = useState(owner && search.get('invite') === '1')
  const invite = useAction()
  const transfer = useAction()
  const roleChange = useAction()
  const [recipient, setRecipient] = useState('')
  const members = useQuery({
    queryKey: [...key, 'members'],
    queryFn: ({ signal }) => api.request('members', { params, signal }),
    enabled: owner,
  })
  const invites = useQuery({
    queryKey: [...key, 'invites'],
    queryFn: ({ signal }) => api.request('invites', { params, signal }),
    enabled: owner,
  })
  const offers = useQuery({
    queryKey: [...key, 'transfers'],
    queryFn: ({ signal }) => api.request('transfers', { params, signal }),
  })
  const available = members.data?.items?.filter((m) => m.active && m.role !== 'owner') ?? []
  function closeInvite() {
    setInviteOpen(false)
    setSearch({}, { replace: true })
  }
  return (
    <div className="page-stack">
      <PageHead title="Команда" description="Участники, приглашения и передача владения проектом.">
        {owner && (
          <Modal
            open={inviteOpen}
            onOpenChange={(v) => {
              if (!invite.busy) {
                invite.clear()
                if (v) setInviteOpen(true)
                else closeInvite()
              }
            }}
            title="Пригласить участника"
            description="Приглашение активируется через подтверждённую почту и TOTP."
            trigger={
              <Button variant="primary">
                <UserPlus size={18} /> Пригласить оператора
              </Button>
            }
          >
            <Form
              action={(e) => {
                const f = new FormData(e.currentTarget)
                void invite.run(async () => {
                  await api.request('invite', {
                    params,
                    body: { email: String(f.get('email')).trim(), role: String(f.get('role')) },
                  })
                  closeInvite()
                  await refresh()
                }, 'Приглашение отправлено')
              }}
            >
              <Field label="Email участника">
                <Input name="email" type="email" required autoComplete="email" maxLength={254} />
              </Field>
              <Field label="Роль">
                <select className="field" name="role" defaultValue="operator">
                  <option value="operator">Оператор</option>
                  <option value="moderator">Модератор</option>
                </select>
              </Field>
              {invite.error != null && <Problem error={invite.error} />}
              <div className="modal-actions">
                <Button disabled={invite.busy} onClick={closeInvite}>
                  Отмена
                </Button>
                <Submit busy={invite.busy}>Отправить приглашение</Submit>
              </div>
            </Form>
          </Modal>
        )}
      </PageHead>
      {owner && (
        <>
          <Panel>
            <PanelHead title="Участники проекта" note="Роль и состояние активации" />
            {members.isPending ? (
              <Loading />
            ) : members.isError ? (
              <Problem error={members.error} retry={() => void members.refetch()} />
            ) : (
              <div className="table-scroll">
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>Участник</th>
                      <th>Роль</th>
                      <th>Активация</th>
                      <th>Управление</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(members.data.items ?? []).map((m) => (
                      <tr key={m.membership}>
                        <td>
                          <span className="table-link">
                            <span className="row-icon">
                              <Users size={15} />
                            </span>{' '}
                            #{short(m.membership)}
                          </span>
                        </td>
                        <td>{roles[m.role] ?? 'Участник'}</td>
                        <td>
                          <Status value={m.active ? 'active' : 'pending'} />
                        </td>
                        <td>
                          {m.role === 'owner' ? (
                            <span className="muted">—</span>
                          ) : (
                            <div className="inline-actions">
                              <select
                                className="field field-compact"
                                aria-label={'Изменить роль ' + short(m.membership)}
                                value={m.role}
                                disabled={roleChange.busy}
                                onChange={(e) => {
                                  const role = e.target.value
                                  void roleChange.run(async () => {
                                    await api.request('role', {
                                      params: { ...params, id: m.membership },
                                      body: { role, expected_version: p.version },
                                    })
                                    await refresh()
                                  }, 'Роль обновлена')
                                }}
                              >
                                <option value="operator">Оператор</option>
                                <option value="moderator">Модератор</option>
                              </select>
                              <Confirm
                                title="Отозвать доступ"
                                description="Участник потеряет доступ к обращениям и настройкам этого проекта."
                                success="Доступ отозван"
                                onConfirm={async () => {
                                  await api.request('remove', {
                                    params: { ...params, id: m.membership },
                                    body: { expected_version: p.version },
                                  })
                                  await refresh()
                                }}
                              >
                                Отозвать
                              </Confirm>
                            </div>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            {roleChange.error != null && (
              <Problem error={roleChange.error} retry={() => void refresh()} />
            )}
          </Panel>
          <Panel>
            <PanelHead title="Приглашения" note="Срок действия и активация" />
            {invites.isPending ? (
              <Loading />
            ) : invites.isError ? (
              <Problem error={invites.error} />
            ) : invites.data.items?.length ? (
              <div className="table-scroll">
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>Приглашение</th>
                      <th>Роль</th>
                      <th>Состояние</th>
                      <th>Срок</th>
                      <th>Действие</th>
                    </tr>
                  </thead>
                  <tbody>
                    {invites.data.items.map((i) => (
                      <tr key={i.id}>
                        <td>#{short(i.id)}</td>
                        <td>{roles[i.role]}</td>
                        <td>
                          <Status value={i.state} />
                        </td>
                        <td>{date(i.expires)}</td>
                        <td>
                          {(i.state === 'issued' || i.state === 'used') && (
                            <Confirm
                              title="Отозвать приглашение"
                              description="Получатель с незавершённой активацией потеряет возможность присоединиться."
                              success="Приглашение отозвано"
                              onConfirm={async () => {
                                await api.request('revokeInvite', { params: { ...params, id: i.id } })
                                await refresh()
                              }}
                            >
                              Отозвать
                            </Confirm>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <Empty
                title="Нет приглашений"
                description="Отправьте участнику приглашение по электронной почте."
              />
            )}
          </Panel>
        </>
      )}
      <Panel>
        <PanelHead
          title="Передача владения"
          note="Предложение и принятие требуют недавней проверки TOTP"
        >
          <ShieldCheck size={18} />
        </PanelHead>
        {owner && available.length > 0 && (
          <div className="panel-form">
            <Field label="Новый владелец">
              <select className="field" value={recipient} onChange={(e) => setRecipient(e.target.value)}>
                <option value="">Выберите активного участника</option>
                {available.map((m) => (
                  <option key={m.membership} value={m.membership}>
                    {roles[m.role]} · {short(m.membership)}
                  </option>
                ))}
              </select>
            </Field>
            {recipient && (
              <Confirm
                title="Предложить передачу"
                description="После принятия предложения вы потеряете членство в проекте."
                success="Предложение создано"
                onConfirm={async () => {
                  await api.request('offer', {
                    params,
                    body: { membership: recipient, expected_version: p.version },
                  })
                  setRecipient('')
                  await refresh()
                }}
              >
                Предложить передачу
              </Confirm>
            )}
          </div>
        )}
        {offers.isPending ? (
          <Loading />
        ) : offers.isError ? (
          <Problem error={offers.error} />
        ) : offers.data.items?.length ? (
          <div className="overview-list">
            {offers.data.items.map((o) => (
              <div className="overview-row" key={o.transfer_ref}>
                <span>
                  <strong>
                    {o.direction === 'incoming' ? 'Входящее предложение' : 'Исходящее предложение'}
                  </strong>
                  <small>До {date(o.expires)}</small>
                </span>
                <Status value={o.state} />
                {o.state === 'pending' && (
                  <div className="inline-actions">
                    {o.direction === 'incoming' && (
                      <Confirm
                        title="Принять владение"
                        description="Вы станете владельцем этого проекта."
                        success="Владение передано"
                        onConfirm={async () => {
                          await api.request('accept', {
                            params: { ...params, id: o.transfer_ref },
                            body: { expected_version: o.expected_version },
                          })
                          await refresh()
                          await query.invalidateQueries({ queryKey: ['projects'] })
                          nav('/p/' + p.id)
                        }}
                      />
                    )}
                    <Button
                      size="small"
                      disabled={transfer.busy}
                      onClick={() =>
                        void transfer.run(async () => {
                          await api.request('cancel', { params: { ...params, id: o.transfer_ref } })
                          await refresh()
                        }, 'Предложение отменено')
                      }
                    >
                      Отменить
                    </Button>
                  </div>
                )}
              </div>
            ))}
          </div>
        ) : (
          <Empty
            title="Нет предложений"
            description="В этом проекте пока нет доступных предложений передачи."
          />
        )}
        {transfer.error != null && <Problem error={transfer.error} />}
      </Panel>
    </div>
  )
}
