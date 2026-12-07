import { describe, expect, it, vi } from 'vitest'
import { ApiError, createClient } from './client'
const pair = { access_token: 'access', refresh_token: 'refresh', expires_in: 900 }
const response = (body: unknown, status = 200) => Response.json(body, { status })

describe('API', () => {
  it('serializes refresh requests and preserves scope and idempotency key', async () => {
    const send = vi.fn<typeof fetch>(async (input, init) => {
      const path = String(input)
      const headers = new Headers(init?.headers)
      if (path === '/v1/auth/refresh') {
        expect(headers.get('Authorization')).toBe('Bearer refresh')
        await new Promise((resolve) => setTimeout(resolve, 12))
        return response({ ...pair, access_token: 'next' })
      }
      expect(path).toBe('/v1/projects/project-id/conversations')
      expect(headers.get('Idempotency-Key')).toBe('stable-command')
      expect(init?.credentials).toBe('omit')
      if (headers.get('Authorization') === 'Bearer access') return response({}, 401)
      expect(headers.get('Authorization')).toBe('Bearer next')
      return response({ id: 'ticket', state: 'created', version: 1 }, 201)
    })
    const client = createClient('', send)
    client.setSession(pair)
    const command = () =>
      client.request('createTicket', {
        params: { project: 'project-id' },
        key: 'stable-command',
        body: { text: 'example' },
      })
    await Promise.all([command(), command()])
    expect(send.mock.calls.filter(([path]) => path === '/v1/auth/refresh')).toHaveLength(1)
  })
  it('keeps strict no-auth endpoints separate, masks internal error content', async () => {
    const send = vi.fn<typeof fetch>(async (_, init) => {
      expect(new Headers(init?.headers).get('Authorization')).toBeNull()
      return Response.json(
        { message: 'sensitive server trace' },
        { status: 403, headers: { 'X-Request-ID': 'request-123' } },
      )
    })
    const client = createClient('', send)
    client.setSession(pair)
    await expect(
      client.request('login', {
        auth: 'none',
        body: { email: 'demo@example.invalid', password: 'synthetic password' },
      }),
    ).rejects.toMatchObject({
      status: 403,
      requestId: 'request-123',
      message: 'У вас нет доступа к этому действию.',
    })
    expect(send).toHaveBeenCalledTimes(1)
  })
  it('clears the session after failed refresh', async () => {
    const client = createClient('', async () => response({}, 401))
    client.setSession(pair)
    await expect(client.request('projects')).rejects.toBeInstanceOf(ApiError)
    expect(client.active()).toBe(false)
  })
  it('uses the family credential for logout while access tokens may rotate', async () => {
    const send = vi.fn<typeof fetch>(async (path, init) => {
      expect(path).toBe('/v1/auth/logout')
      expect(new Headers(init?.headers).get('Authorization')).toBe('Bearer refresh')
      return response({ revoked: true })
    })
    const client = createClient('', send)
    client.setSession(pair)
    await client.request('logout')
    expect(send).toHaveBeenCalledOnce()
  })
  it('discards a response body that finishes after the session changes', async () => {
    let finish!: (value: object) => void
    let reading!: () => void
    const bodyStarted = new Promise<void>((resolve) => {
      reading = resolve
    })
    const pending = new Promise<object>((resolve) => {
      finish = resolve
    })
    const slow = response({})
    vi.spyOn(slow, 'json').mockImplementation(() => {
      reading()
      return pending
    })
    const client = createClient('', async () => slow)
    client.setSession(pair)
    const request = client.request('projects')
    await bodyStarted
    client.setSession(null)
    finish({ items: [{ id: 'old-project' }] })
    await expect(request).rejects.toMatchObject({ status: 401 })
  })
})
