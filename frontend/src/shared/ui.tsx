import * as Dialog from '@radix-ui/react-dialog'
import { Slot } from '@radix-ui/react-slot'
import { cva, type VariantProps } from 'class-variance-authority'
import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'
import { AlertCircle, CircleHelp, Inbox, LoaderCircle, X } from 'lucide-react'
import { useEffect, useRef, useState, type ComponentProps, type FormEvent, type ReactNode } from 'react'
import { useBlocker } from 'react-router-dom'
import { toast } from 'sonner'
import { safeMessage } from '../api/client'
import { labelState } from './text'

export const cn = (...args: ClassValue[]) => twMerge(clsx(args))
const button = cva('button', {
  variants: {
    variant: {
      primary: 'button-primary',
      secondary: 'button-secondary',
      ghost: 'button-ghost',
      danger: 'button-danger',
    },
    size: { normal: '', small: 'button-small', icon: 'button-icon' },
  },
  defaultVariants: { variant: 'secondary', size: 'normal' },
})
export function Button({
  asChild,
  variant,
  size,
  className,
  ...props
}: ComponentProps<'button'> & VariantProps<typeof button> & { asChild?: boolean }) {
  const Tag = asChild ? Slot : 'button'
  return (
    <Tag
      type={asChild ? undefined : 'button'}
      className={cn(button({ variant, size }), className)}
      {...props}
    />
  )
}
export function Input({ className, ...props }: ComponentProps<'input'>) {
  return <input className={cn('field', className)} {...props} />
}
export function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="field-wrap">
      <span>{label}</span>
      {children}
      {hint && <small>{hint}</small>}
    </label>
  )
}
export function Panel({ className, ...props }: ComponentProps<'section'>) {
  return <section className={cn('panel', className)} {...props} />
}
export function PanelHead({
  title,
  note,
  children,
}: {
  title: string
  note?: string
  children?: ReactNode
}) {
  return (
    <div className="panel-head">
      <div>
        <h2>{title}</h2>
        {note && <p>{note}</p>}
      </div>
      {children}
    </div>
  )
}
export function Help({ label, children }: { label: string; children: ReactNode }) {
  const [open, setOpen] = useState(false)
  return (
    <Modal
      open={open}
      onOpenChange={setOpen}
      title={label}
      description="Справка по разделу"
      trigger={
        <Button variant="ghost" size="icon" aria-label={label} title={label}>
          <CircleHelp size={18} />
        </Button>
      }
    >
      <div className="muted text-sm">{children}</div>
    </Modal>
  )
}
export function PageHead({
  title,
  description,
  children,
}: {
  title: string
  description: string
  children?: ReactNode
}) {
  return (
    <div className="page-head">
      <div>
        <h1>{title}</h1>
        <p>{description}</p>
      </div>
      {children && <div className="inline-actions">{children}</div>}
    </div>
  )
}
export function Status({ value }: { value: string }) {
  return (
    <span className={cn('badge', 'state-' + value)}>
      <i />
      {labelState(value)}
    </span>
  )
}
export function Empty({
  title = 'Пока пусто',
  description,
  children,
}: {
  title?: string
  description: string
  children?: ReactNode
}) {
  return (
    <div className="empty">
      <span className="empty-icon">
        <Inbox size={20} />
      </span>
      <strong>{title}</strong>
      <p>{description}</p>
      {children}
    </div>
  )
}
export function Loading({ label = 'Загрузка данных' }: { label?: string }) {
  return (
    <div className="loading" role="status" aria-label={label}>
      <div />
      <div />
      <div />
    </div>
  )
}
export function Problem({ error, retry }: { error: unknown; retry?: () => void }) {
  return (
    <div className="problem" role="alert">
      <AlertCircle size={18} />
      <span>{safeMessage(error)}</span>
      {retry && (
        <Button size="small" onClick={retry}>
          Повторить
        </Button>
      )}
    </div>
  )
}
export function Modal({
  open,
  onOpenChange,
  title,
  description,
  children,
  trigger,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description: string
  children: ReactNode
  trigger?: ReactNode
}) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      {trigger && <Dialog.Trigger asChild>{trigger}</Dialog.Trigger>}
      <Dialog.Portal>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content className="modal">
          <div className="modal-head">
            <div>
              <Dialog.Title>{title}</Dialog.Title>
              <Dialog.Description>{description}</Dialog.Description>
            </div>
            <Dialog.Close asChild>
              <Button variant="ghost" size="icon" aria-label="Закрыть окно">
                <X size={18} />
              </Button>
            </Dialog.Close>
          </div>
          {children}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
export function useAction() {
  const lock = useRef(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(null)
  async function run<T>(action: () => Promise<T>, done?: string): Promise<T | undefined> {
    if (lock.current) return
    lock.current = true
    setBusy(true)
    setError(null)
    try {
      const result = await action()
      if (done) toast.success(done)
      return result
    } catch (e) {
      setError(e)
      return undefined
    } finally {
      lock.current = false
      setBusy(false)
    }
  }
  return { run, busy, error, clear: () => setError(null) }
}
export function Submit({
  busy,
  children = 'Сохранить',
  ...props
}: ComponentProps<'button'> & { busy: boolean }) {
  return (
    <Button type="submit" variant="primary" {...props} disabled={busy || props.disabled}>
      {busy && <LoaderCircle className="spin" size={16} />} {children}
    </Button>
  )
}
export function Form({
  action,
  children,
  className,
  onChange,
}: {
  action: (event: FormEvent<HTMLFormElement>) => void
  children: ReactNode
  className?: string
  onChange?: () => void
}) {
  return (
    <form
      className={cn('form', className)}
      onChange={onChange}
      onSubmit={(event) => {
        event.preventDefault()
        action(event)
      }}
    >
      {children}
    </form>
  )
}
export function Confirm({
  title,
  description,
  children,
  onConfirm,
  success,
}: {
  title: string
  description: string
  children?: ReactNode
  onConfirm: () => Promise<unknown>
  success: string
}) {
  const [open, setOpen] = useState(false)
  const a = useAction()
  return (
    <Modal
      open={open}
      onOpenChange={(v) => {
        if (!a.busy) {
          setOpen(v)
          a.clear()
        }
      }}
      title={title}
      description={description}
      trigger={
        <Button variant="ghost" className="danger-text">
          {children ?? title}
        </Button>
      }
    >
      {a.error != null && <Problem error={a.error} />}
      <div className="modal-actions">
        <Button disabled={a.busy} onClick={() => setOpen(false)}>
          Отмена
        </Button>
        <Button
          variant="danger"
          disabled={a.busy}
          onClick={() =>
            void a.run(async () => {
              await onConfirm()
              setOpen(false)
            }, success)
          }
        >
          {a.busy ? 'Выполняется…' : title}
        </Button>
      </div>
    </Modal>
  )
}
const dirtyForms = new Set<symbol>()
export function useUnloadGuard(dirty: boolean) {
  const identity = useRef(Symbol())
  useEffect(() => {
    if (!dirty) return
    const key = identity.current
    dirtyForms.add(key)
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault()
      e.returnValue = ''
    }
    window.addEventListener('beforeunload', warn)
    return () => {
      dirtyForms.delete(key)
      window.removeEventListener('beforeunload', warn)
    }
  }, [dirty])
}
export function NavigationGuard() {
  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      dirtyForms.size > 0 && currentLocation.pathname !== nextLocation.pathname,
  )
  const blocked = blocker.state === 'blocked'
  return (
    <Modal
      open={blocked}
      onOpenChange={(open) => {
        if (!open && blocked) blocker.reset()
      }}
      title="Несохранённые изменения"
      description="Если уйти со страницы, введённые данные будут потеряны."
    >
      <div className="modal-actions">
        <Button
          onClick={() => {
            if (blocked) blocker.reset()
          }}
        >
          Остаться
        </Button>
        <Button
          variant="danger"
          onClick={() => {
            if (blocked) blocker.proceed()
          }}
        >
          Уйти со страницы
        </Button>
      </div>
    </Modal>
  )
}
