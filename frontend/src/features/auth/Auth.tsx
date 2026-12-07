import { useEffect, useState } from 'react'
import {
  ArrowRight,
  ArrowUpRight,
  CircleCheck,
  Headset,
  LifeBuoy,
  LockKeyhole,
  ShieldCheck,
} from 'lucide-react'
import QRCode from 'qrcode'
import { api } from '../../api/client'
import { Button, Field, Form, Input, Problem, Submit, useAction } from '../../shared/ui'
import { ThemeMenu } from '../../app/theme'

type Stage =
  | 'login'
  | 'register'
  | 'verify'
  | 'factor'
  | 'codes'
  | 'invite'
  | 'password'
  | 'recover'
  | 'reset'
  | 'resetConfirm'
const titles: Record<Stage, [string, string]> = {
  login: ['Вход в рабочее пространство', 'Введите email и пароль своего аккаунта.'],
  register: ['Создать аккаунт', 'Укажите рабочий email и пароль от 15 символов.'],
  verify: ['Подтвердите email', 'Введите код из письма и пароль, выбранный при регистрации.'],
  factor: ['Двухфакторная проверка', 'Введите шестизначный код из приложения-аутентификатора.'],
  codes: ['Сохраните коды восстановления', 'Коды показаны один раз. Храните их в менеджере паролей.'],
  invite: ['Принять приглашение', 'Скопируйте идентификатор проекта и код из письма.'],
  password: ['Завершить активацию', 'Укажите текущий и новый пароли, затем войдите снова.'],
  recover: ['Восстановить фактор', 'Введите одноразовый код восстановления.'],
  reset: ['Сбросить пароль', 'Введите email аккаунта, чтобы запросить письмо.'],
  resetConfirm: ['Установить новый пароль', 'Используйте код из письма и действующий TOTP.'],
}
function provisioningUri(raw: string) {
  const uri = new URL(raw)
  if (uri.protocol !== 'otpauth:' || uri.hostname !== 'totp' || !uri.searchParams.get('secret')) {
    throw new Error('Invalid provisioning URI')
  }
  return uri.href
}

export function Auth() {
  const [stage, setStage] = useState<Stage>('login')
  const [challenge, setChallenge] = useState('')
  const [next, setNext] = useState('')
  const [uri, setUri] = useState('')
  const [qr, setQR] = useState('')
  const [codes, setCodes] = useState<string[]>([])
  const [pair, setPair] = useState<{ access_token: string; refresh_token: string; expires_in: number }>()
  const [acceptInvite, setAcceptInvite] = useState(false)
  const a = useAction()
  function go(s: Stage) {
    a.clear()
    setStage(s)
  }
  function restart() {
    setChallenge('')
    setNext('')
    setUri('')
    setQR('')
    setCodes([])
    setPair(undefined)
    go('login')
  }
  useEffect(() => {
    let active = true
    if (uri)
      void QRCode.toDataURL(uri, { margin: 2, width: 192 }).then(
        (image) => {
          if (active) setQR(image)
        },
        () => {},
      )
    return () => {
      active = false
    }
  }, [uri])
  async function factor(proof: string, step: string) {
    setChallenge(proof)
    setNext(step)
    setUri('')
    setQR('')
    go('factor')
    if (step === 'enroll' || step === 'recover_enroll') {
      const info = await api.request('enroll', { proof })
      setUri(provisioningUri(info.provisioning_uri))
    }
  }
  function submit(form: HTMLFormElement) {
    const fields = new FormData(form)
    const value = (key: string) => String(fields.get(key) ?? '').trim()
    const password = String(fields.get('password') ?? '')
    const newPassword = String(fields.get('new_password') ?? '')
    const email = value('email')
    void a.run(async () => {
      switch (stage) {
        case 'login': {
          const result = await api.request('login', { auth: 'none', body: { email, password } })
          if (acceptInvite) {
            setChallenge(result.challenge)
            setNext(result.next)
            go('invite')
          } else await factor(result.challenge, result.next)
          break
        }
        case 'register':
          await api.request('register', { auth: 'none', body: { email, password } })
          go('verify')
          break
        case 'verify':
          await api.request('verify', { auth: 'none', body: { proof: value('proof'), password } })
          restart()
          break
        case 'invite': {
          const result = await api.request('redeem', {
            proof: challenge,
            params: { project: value('project') },
            body: { proof: value('proof') },
          })
          setChallenge(result.temporary_credential)
          setNext('activate')
          go('factor')
          if (next === 'enroll') {
            const info = await api.request('enroll', { proof: result.temporary_credential })
            setUri(provisioningUri(info.provisioning_uri))
          }
          break
        }
        case 'factor': {
          const result = await api.request('totp', { proof: challenge, body: { code: value('code') } })
          setUri('')
          setQR('')
          setChallenge(result.challenge ?? '')
          const session =
            result.access_token && result.refresh_token && result.expires_in !== undefined
              ? {
                  access_token: result.access_token,
                  refresh_token: result.refresh_token,
                  expires_in: result.expires_in,
                }
              : undefined
          if (result.recovery_codes?.length) {
            setCodes(result.recovery_codes)
            setPair(session)
            go('codes')
          } else if (session) api.setSession(session)
          else go('password')
          break
        }
        case 'codes':
          setCodes([])
          if (pair) api.setSession(pair)
          else go('password')
          break
        case 'password':
          await api.request('password', {
            proof: challenge,
            body: { password, new_password: newPassword },
          })
          setAcceptInvite(false)
          restart()
          break
        case 'recover': {
          const result = await api.request('recover', {
            proof: challenge,
            body: { code: value('code') },
          })
          await factor(result.challenge, 'recover_enroll')
          break
        }
        case 'reset':
          await api.request('resetStart', { auth: 'none', body: { email } })
          go('resetConfirm')
          break
        case 'resetConfirm':
          await api.request('resetFinish', {
            proof: value('proof'),
            body: { code: value('code'), new_password: newPassword },
          })
          restart()
      }
    })
  }

  return (
    <div className="auth-page">
      <aside className="auth-art" aria-hidden="true">
        <div className="auth-brand">
          <span className="logo">
            <Headset size={23} />
          </span>{' '}
          Support Platform
        </div>
        <div className="auth-orbit">
          <div />
          <div />
          <div />
          <span>
            <Headset size={56} strokeWidth={1.4} />
          </span>
          <i className="orbit-a">
            <ShieldCheck size={23} />
          </i>
          <i className="orbit-b">
            <CircleCheck size={21} />
          </i>
          <i className="orbit-c">
            <LifeBuoy size={20} />
          </i>
        </div>
        <div className="auth-copy">
          <h2>
            Рабочее пространство
            <br />
            службы поддержки
          </h2>
          <p>Обращения, команда и каналы поддержки в одном интерфейсе.</p>
        </div>
      </aside>
      <main className="auth-main">
        <div className="auth-top">
          <span className="auth-mobile-brand">
            <Headset size={20} /> Support Platform
          </span>
          <ThemeMenu />
        </div>
        <div className="auth-form">
          <div className="auth-symbol">
            <LockKeyhole size={23} />
          </div>
          <h1>{titles[stage][0]}</h1>
          <p>{titles[stage][1]}</p>
          <Form key={stage} action={(e) => submit(e.currentTarget)}>
            {['login', 'register', 'reset'].includes(stage) && (
              <Field label="Рабочий email">
                <Input
                  name="email"
                  type="email"
                  autoComplete="email"
                  required
                  placeholder="name@company.ru"
                />
              </Field>
            )}
            {['login', 'register', 'verify', 'password'].includes(stage) && (
              <Field label={stage === 'password' ? 'Текущий пароль' : 'Пароль'}>
                <Input
                  type="password"
                  name="password"
                  autoComplete={stage === 'register' ? 'new-password' : 'current-password'}
                  required
                  minLength={stage === 'register' ? 15 : undefined}
                  maxLength={256}
                />
              </Field>
            )}
            {stage === 'invite' && (
              <Field label="Идентификатор проекта">
                <Input name="project" required autoComplete="off" />
              </Field>
            )}
            {['verify', 'invite', 'resetConfirm'].includes(stage) && (
              <Field label="Код из письма">
                <Input name="proof" required autoComplete="off" />
              </Field>
            )}
            {qr && stage === 'factor' && (
              <img className="totp-qr" src={qr} width={176} height={176} alt="QR-код настройки TOTP" />
            )}
            {uri && stage === 'factor' && (
              <details className="auth-details">
                <summary>Установить ключ вручную</summary>
                <code>{new URL(uri).searchParams.get('secret')}</code>
              </details>
            )}
            {['factor', 'resetConfirm', 'recover'].includes(stage) && (
              <Field label={stage === 'recover' ? 'Код восстановления' : 'Код аутентификатора'}>
                <Input
                  name="code"
                  required
                  autoComplete={stage === 'recover' ? 'off' : 'one-time-code'}
                  inputMode={stage === 'recover' ? 'text' : 'numeric'}
                  pattern={stage === 'recover' ? undefined : '[0-9]{6}'}
                />
              </Field>
            )}
            {['password', 'resetConfirm'].includes(stage) && (
              <Field label="Новый пароль">
                <Input
                  name="new_password"
                  type="password"
                  autoComplete="new-password"
                  required
                  minLength={15}
                  maxLength={256}
                />
              </Field>
            )}
            {stage === 'codes' && (
              <ul className="recovery-list">
                {codes.map((code) => (
                  <li key={code}>
                    <code>{code}</code>
                  </li>
                ))}
              </ul>
            )}
            {stage === 'login' && (
              <label className="check">
                <input
                  type="checkbox"
                  checked={acceptInvite}
                  onChange={(e) => setAcceptInvite(e.target.checked)}
                />{' '}
                У меня есть приглашение в проект
              </label>
            )}
            {a.error != null && <Problem error={a.error} />}
            <Submit busy={a.busy}>
              {stage === 'login' ? 'Продолжить' : stage === 'codes' ? 'Коды сохранены' : 'Подтвердить'}{' '}
              <ArrowRight size={16} />
            </Submit>
          </Form>
          <div className="auth-links">
            {stage === 'login' ? (
              <>
                <Button variant="ghost" onClick={() => go('register')}>
                  Создать аккаунт <ArrowUpRight size={14} />
                </Button>
                <Button variant="ghost" onClick={() => go('reset')}>
                  Забыли пароль?
                </Button>
              </>
            ) : (
              <Button variant="ghost" disabled={a.busy} onClick={restart}>
                Вернуться ко входу
              </Button>
            )}
            {stage === 'factor' && next === 'login' && (
              <Button variant="ghost" onClick={() => go('recover')}>
                Использовать код восстановления
              </Button>
            )}
          </div>
        </div>
      </main>
    </div>
  )
}
