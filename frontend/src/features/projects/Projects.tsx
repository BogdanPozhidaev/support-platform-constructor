import { useState } from 'react'
import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowRight, Box, Headset, Layers3, Plus } from 'lucide-react'
import { Link, useNavigate } from 'react-router-dom'
import { api } from '../../api/client'
import { projectKey } from '../../api/hooks'
import { roles } from '../../shared/text'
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
  Submit,
  useAction,
} from '../../shared/ui'

export const useProjectList = () =>
  useQuery({ queryKey: ['projects'], queryFn: ({ signal }) => api.request('projects', { signal }) })
export function useProjectDirectory() {
  const list = useProjectList()
  const queries = useQueries({
    queries: (list.data?.items ?? []).map(({ id }) => ({
      queryKey: [...projectKey(id), 'project-info'],
      queryFn: ({ signal }: { signal: AbortSignal }) =>
        api.request('project', { params: { project: id }, signal }),
      retry: false,
    })),
  })
  return { list, queries, items: queries.flatMap((q) => (q.data ? [q.data] : [])) }
}
export function CreateProject({ variant = 'primary' }: { variant?: 'primary' | 'secondary' }) {
  const [open, setOpen] = useState(false)
  const a = useAction()
  const cache = useQueryClient()
  const nav = useNavigate()
  return (
    <Modal
      open={open}
      onOpenChange={(v) => {
        if (!a.busy) {
          setOpen(v)
          a.clear()
        }
      }}
      title="Создать проект"
      description="После создания вы сможете выбрать режим поддержки и подключить Telegram."
      trigger={
        <Button variant={variant}>
          <Plus size={17} /> Создать проект
        </Button>
      }
    >
      <Form
        action={(e) => {
          const name = String(new FormData(e.currentTarget).get('name') ?? '').trim()
          if (!name) return
          void a.run(async () => {
            const p = await api.request('createProject', { body: { name } })
            void cache.invalidateQueries({ queryKey: ['projects'] })
            setOpen(false)
            nav('/p/' + p.id + '/onboarding')
          }, 'Проект создан')
        }}
      >
        <Field label="Название проекта">
          <Input name="name" required maxLength={120} placeholder="Например, Поддержка клиентов" />
        </Field>
        {a.error != null && <Problem error={a.error} />}
        <div className="modal-actions">
          <Button onClick={() => setOpen(false)} disabled={a.busy}>
            Отмена
          </Button>
          <Submit busy={a.busy}>Создать</Submit>
        </div>
      </Form>
    </Modal>
  )
}
export function Projects() {
  const { list, queries, items } = useProjectDirectory()
  return (
    <main className="directory">
      <header className="directory-top">
        <span className="brand">
          <span className="logo">
            <Headset size={19} />
          </span>{' '}
          Support Platform
        </span>
        <CreateProject />
      </header>
      <div className="directory-body">
        <PageHead title="Ваши проекты" description="Выберите рабочее пространство, чтобы продолжить." />
        {list.isPending || queries.some((q) => q.isPending) ? (
          <Loading />
        ) : list.isError ? (
          <Problem error={list.error} retry={() => void list.refetch()} />
        ) : items.length > 0 ? (
          <div className="project-grid">
            {items.map((p) => (
              <Link className="project-tile" key={p.id} to={'/p/' + p.id}>
                <span className="tile-symbol">
                  <Layers3 size={22} />
                </span>
                <span className="project-tile-name">
                  {p.name}
                  <small>{roles[p.role] ?? 'Участник'}</small>
                </span>
                <ArrowRight size={18} />
              </Link>
            ))}
          </div>
        ) : (
          <Panel>
            <Empty
              title="Нет доступных проектов"
              description="Создайте первый проект или примите приглашение вашей команды."
            >
              <CreateProject variant="secondary" />
            </Empty>
          </Panel>
        )}
        {queries.some((q) => q.isError) && (
          <p className="muted text-sm">Некоторые проекты архивированы или временно недоступны.</p>
        )}
      </div>
    </main>
  )
}
export function ProjectGlyph() {
  return (
    <span className="project-glyph">
      <Box size={17} />
    </span>
  )
}
