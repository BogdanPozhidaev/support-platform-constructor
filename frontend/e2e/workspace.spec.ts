import { expect, test, type Page } from '@playwright/test'

const p = '10000000-0000-4000-8000-000000000001'
const other = '10000000-0000-4000-8000-000000000002'
const ticket = '20000000-0000-4000-8000-000000000113'
const archived = '20000000-0000-4000-8000-000000000114'
const prefix = '/v1/projects/'
const secret = 'synthetic-internal-telegram-id'
const base = {
  id: p,
  name: 'Поддержка клиентов',
  version: 1,
  role: 'owner',
  can_manage_members: true,
  can_read_audit: true,
}
const staff = {
  ...base,
  id: other,
  name: 'Сервисная команда',
  role: 'operator',
  can_manage_members: false,
  can_read_audit: false,
}
const permissions = [
  'tickets.read',
  'tickets.create',
  'tickets.claim',
  'tickets.transition',
  'messages.read',
  'messages.send',
  'files.read',
  'assignment.manage',
  'exports.create',
]

async function fixture(page: Page) {
  let invite = false
  const unknown: string[] = []
  await page.route('**/v1/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname
    const send = (json: unknown, status = 200) => route.fulfill({ json, status })
    if (path === '/v1/auth/login') return send({ challenge: 'browser-test-challenge', next: 'login' })
    if (path === '/v1/auth/totp/verify')
      return send({ access_token: 'test-session', refresh_token: 'test-refresh', expires_in: 900 })
    if (path === '/v1/accounts/me') return send({ email: 'operator@example.invalid', id: 'account' })
    if (path === '/v1/projects') return send({ items: [{ id: p }, { id: other }] })
    if (path === prefix + p || path === prefix + other) return send(path.endsWith(p) ? base : staff)
    if (path === prefix + p + '/permissions' || path === prefix + other + '/permissions')
      return send({ ...(path.includes(p) ? base : staff), permissions })
    if (path.endsWith('/permissions')) return send({ code: 'not_found' }, 404)
    if (path.endsWith('/conversations')) {
      const items = [
        {
          id: ticket,
          state: 'working',
          version: 2,
          display_label: 'Клиент Лазурь',
          participant_ref: 'public-a',
        },
        {
          id: archived,
          state: 'closed',
          version: 3,
          display_label: 'Клиент Кедр',
          participant_ref: 'public-b',
        },
      ]
      return send({
        items: items.filter(
          (i) => !url.searchParams.get('state') || i.state === url.searchParams.get('state'),
        ),
        next_cursor: null,
      })
    }
    if (path.endsWith('/conversations/' + ticket))
      return send({ id: ticket, state: 'working', version: 2, has_thread_scope: true })
    if (path.endsWith('/messages'))
      return send({
        items: [
          {
            id: 'm1',
            seq: 1,
            kind: 'incoming',
            text: 'Не открывается личный кабинет',
            delivery_state: 'local',
            attachment_ref: null,
            telegram_id: secret,
            username: secret,
          },
        ],
        next_cursor: null,
      })
    if (
      path.endsWith('/history') ||
      path.endsWith('/memberships') ||
      path.endsWith('/ownership-transfers') ||
      path.endsWith('/notifications')
    )
      return send({ items: [] })
    if (path.endsWith('/invitations')) {
      if (request.method() === 'POST') {
        expect(request.postDataJSON()).toEqual({ email: 'new@example.invalid', role: 'operator' })
        invite = true
        return send({ id: 'invite-id' }, 201)
      }
      return send({
        items: invite
          ? [{ id: 'invite-id', role: 'operator', state: 'issued', expires: '2030-07-01T10:00:00Z' }]
          : [],
      })
    }
    if (path.endsWith('/workflow') || path.endsWith('/workflows'))
      return send({
        version: 0,
        edges: {
          created: ['closed'],
          assigned: ['working', 'closed'],
          working: ['paused', 'closed'],
          paused: ['working', 'closed'],
        },
      })
    if (path.endsWith('/config'))
      return send({ version: 1, preset: 'anonymous', sla_minutes: 1440, notify_due: false })
    if (path.endsWith('/presets')) return send({ items: ['anonymous', 'standard', 'custom'] })
    if (path.endsWith('/settings'))
      return send({ version: 1, assignment: 'manual', file_days: null, message_days: null })
    if (path.endsWith('/channels')) return send({ items: [] })
    unknown.push(request.method() + ' ' + path)
    return send({ code: 'not_found' }, 404)
  })
  return unknown
}
async function login(page: Page) {
  await page.goto('/')
  await page.getByLabel('Рабочий email').fill('operator@example.invalid')
  await page.getByLabel('Пароль', { exact: true }).fill('synthetic password')
  await page.getByRole('button', { name: 'Продолжить' }).click()
  await page.getByLabel('Код аутентификатора').fill('123456')
  await page.getByRole('button', { name: 'Подтвердить' }).click()
  await expect(page.getByRole('heading', { name: 'Обзор поддержки' })).toBeVisible()
}
test('workspace, tickets, privacy, invitation and project roles', async ({ page }, testInfo) => {
  const unknown = await fixture(page)
  await login(page)
  await expect(page.getByRole('heading', { name: 'Обращения по статусам' })).toBeVisible()
  await expect(
    page.getByLabel('Новые: 0, Назначено: 0, В работе: 1, На паузе: 0, Закрыто: 1'),
  ).toBeVisible()
  if (process.env.WEB_SCREENSHOTS === '1') {
    await page.screenshot({ path: testInfo.outputPath('dashboard-light.png'), fullPage: true })
    await page.getByRole('button', { name: 'Тема оформления' }).click()
    await page.getByRole('menuitemradio', { name: 'Тёмная' }).click()
    await page.screenshot({ path: testInfo.outputPath('dashboard-dark.png'), fullPage: true })
  }
  const sidebar = page.getByRole('navigation', { name: 'Разделы проекта' })
  await sidebar.getByRole('link', { name: 'Обращения' }).click()
  await page.getByRole('button', { name: 'В работе', exact: true }).click()
  await expect(page.getByText('Клиент Кедр')).toHaveCount(0)
  await page.getByRole('link', { name: 'Открыть обращение 20000000' }).click()
  await expect(page.getByText('Не открывается личный кабинет')).toBeVisible()
  await expect(page.getByText(secret)).toHaveCount(0)
  expect(await page.locator('body').innerText()).not.toContain(secret)
  await page.getByLabel('Текст сообщения').fill('Несохранённый черновик')
  await sidebar.getByRole('link', { name: 'Команда' }).click()
  await expect(page.getByRole('dialog', { name: 'Несохранённые изменения' })).toBeVisible()
  await page.getByRole('button', { name: 'Уйти со страницы' }).click()
  await page.getByRole('button', { name: 'Пригласить оператора' }).click()
  const form = page.getByRole('dialog', { name: 'Пригласить участника' })
  const email = form.getByLabel('Email участника')
  const submit = form.getByRole('button', { name: 'Отправить приглашение' })
  await email.fill('incorrect-email')
  await submit.click()
  await expect(form).toBeVisible()
  expect(await email.evaluate((field: HTMLInputElement) => field.validity.typeMismatch)).toBe(true)
  await email.fill('new@example.invalid')
  await submit.click()
  await expect(page.getByText('Приглашение отправлено')).toBeVisible()
  await page.getByRole('button', { name: 'Переключить проект' }).click()
  await page.getByRole('menuitem', { name: 'Сервисная команда' }).click()
  await expect(page.getByRole('heading', { name: 'Обзор поддержки' })).toBeVisible()
  await expect(sidebar.getByRole('link', { name: 'Аудит и события' })).toHaveCount(0)
  await page.goto('/p/' + other + '/audit')
  await page.getByLabel('Рабочий email').fill('operator@example.invalid')
  await page.getByLabel('Пароль', { exact: true }).fill('synthetic password')
  await page.getByRole('button', { name: 'Продолжить' }).click()
  await page.getByLabel('Код аутентификатора').fill('123456')
  await page.getByRole('button', { name: 'Подтвердить' }).click()
  await expect(page.getByText('Доступ ограничен')).toBeVisible()
  expect(unknown).toEqual([])
})
test('system, light and dark themes and mobile menu', async ({ page }) => {
  await fixture(page)
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.setViewportSize({ width: 390, height: 844 })
  await login(page)
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  for (const [label, theme] of [
    ['Светлая', 'light'],
    ['Тёмная', 'dark'],
    ['Системная', 'dark'],
  ]) {
    await page.getByRole('button', { name: 'Тема оформления' }).click()
    await page.getByRole('menuitemradio', { name: label }).click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
  }
  await page.getByRole('button', { name: 'Открыть меню' }).click()
  await page.getByRole('navigation').getByRole('link', { name: 'Уведомления' }).click()
  await expect(page.getByRole('heading', { name: 'Уведомления', exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
})
