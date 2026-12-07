import { useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Paperclip, Send, X } from 'lucide-react'
import { api } from '../../api/client'
import { projectKey, useRefreshProject } from '../../api/hooks'
import { useWorkspace } from '../../app/workspace'
import { Button, Form, Problem, Status, Submit, useAction, useUnloadGuard } from '../../shared/ui'

export function Composer({ ticket }: { ticket: string }) {
  const p = useWorkspace()
  const a = useAction()
  const upload = useAction()
  const refresh = useRefreshProject(p.id)
  const [kind, setKind] = useState<'reply' | 'note'>('reply')
  const [text, change] = useState('')
  const [file, setFile] = useState('')
  const draft = useRef<{ body: string; key: string } | null>(null)
  const input = useRef<HTMLInputElement>(null)
  useUnloadGuard(Boolean(text.trim() || file))
  const status = useQuery({
    queryKey: [...projectKey(p.id), 'file', file],
    queryFn: ({ signal }) => api.request('fileStatus', { params: { project: p.id, id: file }, signal }),
    enabled: Boolean(file),
    refetchInterval: (query) =>
      ['ready', 'rejected', 'deleted'].includes(query.state.data?.state ?? '') ? false : 3000,
  })
  function add(event: React.ChangeEvent<HTMLInputElement>) {
    const next = event.target.files?.[0]
    event.target.value = ''
    if (!next) return
    void upload.run(async () => {
      if (next.size > 4 * 1024 * 1024 || next.type !== 'image/jpeg' || !/\.jpe?g$/i.test(next.name))
        throw new Error('Unsupported file')
      const reserved = await api.request('reserveFile', {
        params: { project: p.id },
        body: { ticket_ref: ticket },
      })
      if (!reserved.attachment_ref) throw new Error('Missing attachment reference')
      await api.request('uploadFile', {
        params: { project: p.id, id: reserved.attachment_ref },
        file: next,
      })
      setFile(reserved.attachment_ref)
    }, 'JPEG передан на проверку')
  }
  return (
    <div className="composer">
      <div className="tabs" aria-label="Тип сообщения">
        {(['reply', 'note'] as const).map((mode) => (
          <Button
            size="small"
            key={mode}
            variant="ghost"
            className={kind === mode ? 'active-tab' : ''}
            aria-pressed={kind === mode}
            onClick={() => setKind(mode)}
          >
            {mode === 'reply' ? 'Ответ клиенту' : 'Внутренняя заметка'}
          </Button>
        ))}
      </div>
      <Form
        action={() => {
          const bodyText = text.trim()
          if (!bodyText) return
          const body = { kind, text: bodyText, ...(file ? { attachment_ref: file } : {}) }
          const encoded = JSON.stringify(body)
          if (draft.current?.body !== encoded)
            draft.current = { body: encoded, key: crypto.randomUUID() }
          const key = draft.current.key
          void a.run(
            async () => {
              await api.request('send', { params: { project: p.id, id: ticket }, body, key })
              change('')
              setFile('')
              draft.current = null
              await refresh()
            },
            kind === 'reply' ? 'Ответ добавлен в очередь' : 'Заметка сохранена',
          )
        }}
      >
        <textarea
          className="field"
          rows={3}
          value={text}
          onChange={(e) => change(e.target.value)}
          maxLength={file && kind === 'reply' ? 1024 : 4000}
          required
          placeholder={kind === 'reply' ? 'Напишите ответ клиенту…' : 'Напишите заметку для команды…'}
          aria-label="Текст сообщения"
        />
        {file && (
          <div className="inline-actions">
            <span>JPEG</span>
            <Status value={status.data?.state ?? 'quarantine'} />
            <Button size="icon" variant="ghost" aria-label="Убрать вложение" onClick={() => setFile('')}>
              <X size={15} />
            </Button>
          </div>
        )}
        {a.error != null && <Problem error={a.error} />}
        {upload.error != null && (
          <p className="problem">Вложение не загружено. Поддерживается JPEG до 4 МиБ.</p>
        )}
        {status.isError && <Problem error={status.error} retry={() => void status.refetch()} />}
        <div className="composer-foot">
          <input ref={input} hidden type="file" accept=".jpeg,.jpg,image/jpeg" onChange={add} />
          <Button
            size="small"
            variant="ghost"
            disabled={upload.busy || Boolean(file)}
            onClick={() => input.current?.click()}
          >
            <Paperclip size={16} /> {upload.busy ? 'Загрузка…' : 'JPEG до 4 МиБ'}
          </Button>
          <Submit
            busy={a.busy}
            disabled={!text.trim() || Boolean(file && status.data?.state !== 'ready')}
          >
            <Send size={15} /> {kind === 'reply' ? 'Отправить' : 'Сохранить заметку'}
          </Submit>
        </div>
      </Form>
    </div>
  )
}
