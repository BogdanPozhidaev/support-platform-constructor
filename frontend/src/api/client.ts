import { routes } from './routes'
import type { operations } from './schema'

export type Operation = keyof operations & keyof typeof routes
type Success = 200 | 201 | 202
type Payload<T> = T extends { content: { 'application/json': infer R } } ? R : never
type Responses<O extends Operation> = operations[O]['responses']
export type Data<O extends Operation> = Payload<Responses<O>[Extract<keyof Responses<O>, Success>]>
type Body<O extends Operation> = operations[O] extends {
  requestBody: { content: { 'application/json': infer B } }
}
  ? B
  : never
type Params<O extends Operation> = operations[O] extends { parameters: { path: infer P } } ? P : never
type Query<O extends Operation> = operations[O] extends { parameters: { query?: infer P } } ? P : never
type TokenPair = { access_token: string; refresh_token: string; expires_in: number }
type Options<O extends Operation> = {
  body?: Body<O>
  params?: Params<O>
  query?: Query<O>
  signal?: AbortSignal
  auth?: 'session' | 'none'
  proof?: string
  key?: string
  file?: File
}

const messages: Record<number, string> = {
  400: 'Проверьте введённые данные.',
  401: 'Войдите снова или проверьте данные для входа.',
  403: 'У вас нет доступа к этому действию.',
  404: 'Объект недоступен или больше не существует.',
  409: 'Данные изменились или действие недоступно в текущем состоянии.',
  413: 'Превышен допустимый размер.',
  415: 'Формат данных не поддерживается.',
  422: 'Сервер отклонил действие. Проверьте параметры.',
  429: 'Слишком много запросов. Повторите позже.',
  503: 'Сервис временно недоступен.',
}
export class ApiError extends Error {
  constructor(
    public status: number,
    public requestId?: string,
  ) {
    super(
      messages[status] ??
        (status ? 'Не удалось выполнить запрос.' : 'Проверьте соединение и попробуйте снова.'),
    )
  }
}
export const isUnavailable = (e: unknown) =>
  e instanceof ApiError && (e.status === 403 || e.status === 404)
export const safeMessage = (e: unknown) =>
  e instanceof ApiError ? e.message : 'Не удалось выполнить действие.'

export function createClient(base = '', transport: typeof fetch = (...args) => fetch(...args)) {
  let tokens: TokenPair | null = null
  let epoch = 0
  let rotation: Promise<void> | null = null
  const listeners = new Set<(active: boolean) => void>()
  const setSession = (pair: TokenPair | null) => {
    epoch++
    tokens = pair
    rotation = null
    listeners.forEach((listener) => listener(Boolean(pair)))
  }
  async function send(path: string, init: RequestInit) {
    try {
      return await transport(base + path, {
        ...init,
        credentials: 'omit',
        cache: 'no-store',
        redirect: 'error',
      })
    } catch (e) {
      if (init.signal?.aborted) throw e
      throw new ApiError(0)
    }
  }
  async function refresh() {
    if (!tokens) throw new ApiError(401)
    const start = epoch
    const refreshToken = tokens.refresh_token
    if (!rotation) {
      rotation = (async () => {
        try {
          const response = await send('/v1/auth/refresh', {
            method: 'POST',
            headers: { Authorization: 'Bearer ' + refreshToken },
          })
          if (!response.ok) throw new ApiError(response.status)
          const next = (await response.json()) as TokenPair
          if (start !== epoch) throw new ApiError(401)
          tokens = next
        } catch (error) {
          if (start === epoch) setSession(null)
          throw error
        } finally {
          if (start === epoch) rotation = null
        }
      })()
    }
    return rotation
  }
  async function request<O extends Operation>(
    op: O,
    options: Options<O> = {},
  ): Promise<O extends 'downloadFile' ? Blob : Data<O>> {
    const { method, path } = routes[op]
    const parameters = options.params as Record<string, string> | undefined
    const url = path.replace(/\{(\w+)\}/g, (_, key: string) => {
      if (!parameters?.[key]) throw new Error('Missing API path parameter: ' + key)
      return encodeURIComponent(parameters[key])
    })
    const search = new URLSearchParams()
    for (const [k, v] of Object.entries(options.query ?? {}))
      if (v !== undefined && v !== '') search.set(k, String(v))
    const headers = new Headers({ Accept: op === 'downloadFile' ? 'image/jpeg' : 'application/json' })
    const authenticated = options.auth !== 'none' && options.proof === undefined
    const sentToken =
      options.proof ??
      (authenticated ? (op === 'logout' ? tokens?.refresh_token : tokens?.access_token) : undefined)
    const sentEpoch = epoch
    if (sentToken) headers.set('Authorization', 'Bearer ' + sentToken)
    if (options.key) headers.set('Idempotency-Key', options.key)
    if (options.body !== undefined) headers.set('Content-Type', 'application/json')
    if (options.file) {
      headers.set('Content-Type', 'image/jpeg')
      headers.set(
        'X-File-Extension',
        options.file.name.toLowerCase().endsWith('.jpeg') ? '.jpeg' : '.jpg',
      )
    }
    const init = {
      method,
      headers,
      body: options.file ?? (options.body === undefined ? undefined : JSON.stringify(options.body)),
      signal: options.signal,
    }
    const target = url + (search.size ? '?' + search.toString() : '')
    let response = await send(target, init)
    if (response.status === 401 && authenticated && tokens && sentEpoch === epoch && op !== 'logout') {
      if (sentToken === tokens.access_token) await refresh()
      if (!tokens || sentEpoch !== epoch) throw new ApiError(401)
      if (options.signal?.aborted) throw options.signal.reason
      headers.set('Authorization', 'Bearer ' + tokens.access_token)
      response = await send(target, init)
      if (response.status === 401 && sentEpoch === epoch) setSession(null)
    }
    if (authenticated && sentEpoch !== epoch) throw new ApiError(401)
    if (!response.ok)
      throw new ApiError(response.status, response.headers.get('X-Request-ID') ?? undefined)
    const value = await (op === 'downloadFile' ? response.blob() : response.json())
    if (authenticated && sentEpoch !== epoch) throw new ApiError(401)
    return value as O extends 'downloadFile' ? Blob : Data<O>
  }
  return {
    request,
    setSession,
    active: () => Boolean(tokens),
    subscribe: (listener: (active: boolean) => void) => {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
  }
}
export const api = createClient(import.meta.env.VITE_API_BASE || '')
