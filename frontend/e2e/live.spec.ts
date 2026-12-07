import { createHmac } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { createServer, type Socket } from 'node:net'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'

function totp(seed: string, periodOffset = 0) {
  let bits = 0,
    value = 0
  const key: number[] = []
  for (const char of seed.replace(/=+$/, '').toUpperCase()) {
    value = (value << 5) | 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(char)
    bits += 5
    if (bits >= 8) {
      key.push((value >> (bits - 8)) & 255)
      bits -= 8
    }
  }
  const counter = Buffer.alloc(8)
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000) + periodOffset))
  const digest = createHmac('sha1', Buffer.from(key)).update(counter).digest()
  const offset = digest.at(-1)! & 15
  return String((digest.readUInt32BE(offset) & 0x7fffffff) % 1_000_000).padStart(6, '0')
}

function mailbox(port: number) {
  let last = ''
  const sockets = new Set<Socket>()
  const server = createServer((socket) => {
    sockets.add(socket)
    socket.on('close', () => sockets.delete(socket))
    socket.write('220 localhost test mailbox\r\n')
    let buffer = '',
      data = false,
      content: string[] = []
    socket.on('data', (chunk) => {
      buffer += chunk.toString()
      for (let end = buffer.indexOf('\r\n'); end >= 0; end = buffer.indexOf('\r\n')) {
        const line = buffer.slice(0, end)
        buffer = buffer.slice(end + 2)
        if (data) {
          if (line === '.') {
            last = content.at(-1) ?? ''
            data = false
            socket.write('250 queued\r\n')
          } else content.push(line)
          continue
        }
        if (line === 'DATA') {
          data = true
          content = []
          socket.write('354 enter message\r\n')
        } else if (line === 'QUIT') {
          socket.end('221 closing\r\n')
        } else socket.write('250 localhost\r\n')
      }
    })
  })
  return {
    last: () => last,
    start: () =>
      new Promise<void>((resolve, reject) => {
        server.once('error', reject)
        server.listen(port, '127.0.0.1', () => resolve())
      }),
    close: () => {
      for (const socket of sockets) socket.destroy()
      server.close()
    },
  }
}

test('live Go API and PostgreSQL through the browser', async ({ page }) => {
  test.skip(process.env.SUPPORT_WEB_LIVE !== '1', 'Isolated backend is started by test-live.ps1')
  const mail = mailbox(Number(process.env.LIVE_SMTP_PORT))
  await mail.start()
  const email = 'web-admin@example.invalid'
  const password = 'Local browser integration only'
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error') errors.push(message.text())
  })
  try {
    await page.goto('/')
    await page.getByRole('button', { name: 'Создать аккаунт' }).click()
    await page.getByLabel('Рабочий email').fill(email)
    await page.getByLabel('Пароль', { exact: true }).fill(password)
    await page.getByRole('button', { name: 'Подтвердить' }).click()
    await expect(page.getByRole('heading', { name: 'Подтвердите email' })).toBeVisible()
    expect(mail.last().length).toBeGreaterThan(20)
    await page.getByLabel('Код из письма').fill(mail.last())
    await page.getByLabel('Пароль', { exact: true }).fill(password)
    await page.getByRole('button', { name: 'Подтвердить' }).click()
    await page.getByLabel('Рабочий email').fill(email)
    await page.getByLabel('Пароль', { exact: true }).fill(password)
    await page.getByRole('button', { name: 'Продолжить' }).click()
    await page.getByText('Установить ключ вручную').click()
    const seed = await page.locator('.auth-details code').innerText()
    await page.getByLabel('Код аутентификатора').fill(totp(seed))
    await page.getByRole('button', { name: 'Подтвердить' }).click()
    await page.getByRole('button', { name: 'Коды сохранены' }).click()
    await page.getByRole('button', { name: 'Создать проект' }).first().click()
    await page.getByLabel('Название проекта').fill('Проект браузерной приёмки')
    await page.getByRole('dialog').getByRole('button', { name: 'Создать', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'Настройка проекта' })).toBeVisible()
    const nav = page.getByRole('navigation', { name: 'Разделы проекта' })
    await nav.getByRole('link', { name: 'Обращения' }).click()
    await page.getByRole('button', { name: 'Создать обращение' }).click()
    await page.getByLabel('Тема', { exact: true }).fill('Синтетическая тема приёмки')
    await page.getByRole('combobox', { name: 'Приоритет', exact: true }).selectOption('high')
    await page.getByLabel('Содержание').fill('Синтетическое обращение для проверки браузера')
    await page.getByRole('dialog').getByRole('button', { name: 'Создать', exact: true }).click()
    await expect(page.getByText('Переписка недоступна')).toBeVisible()
    await nav.getByRole('link', { name: 'Клиенты', exact: true }).click()
    await page.getByRole('button', { name: 'Профиль обращения' }).click()
    const profile = page.getByRole('dialog', { name: 'Участник обращения' })
    await expect(profile.getByText(/^Клиент /)).toBeVisible()
    await profile.getByRole('link', { name: 'Открыть обращение' }).click()
    const assignee = page.getByLabel('Назначить участника')
    const ownerOption = assignee.getByRole('option', { name: /Владелец/ })
    await assignee.selectOption({ label: await ownerOption.innerText() })
    await page.getByRole('button', { name: 'Применить назначение' }).click()
    await expect(page.getByText('Синтетическое обращение для проверки браузера')).toBeVisible()
    await assignee.selectOption('')
    await page.getByRole('button', { name: 'Применить назначение' }).click()
    await expect(page.getByText('Переписка недоступна')).toBeVisible()
    await expect(page.getByText('Синтетическое обращение для проверки браузера')).toHaveCount(0)
    await page.getByRole('button', { name: 'Принять в работу' }).click()
    await expect(page.getByText('Синтетическое обращение для проверки браузера')).toBeVisible()
    await page.getByLabel('Тема', { exact: true }).fill('Тема после изменения')
    await page.getByRole('combobox', { name: 'Приоритет', exact: true }).selectOption('urgent')
    await page.getByRole('button', { name: 'Сохранить параметры' }).click()
    await expect(page.getByRole('heading', { name: 'Тема после изменения' })).toBeVisible()
    await nav.getByRole('link', { name: 'Команда' }).click()
    await page.getByRole('button', { name: 'Пригласить оператора' }).click()
    await page.getByLabel('Email участника').fill('invitee@example.invalid')
    await page.getByRole('button', { name: 'Отправить приглашение' }).click()
    await expect(page.getByText('Отправлено', { exact: true })).toBeVisible()
    await nav.getByRole('link', { name: 'Главная' }).click()
    await expect(page.getByRole('heading', { name: 'Обзор поддержки' })).toBeVisible()
    await expect(
      page.getByLabel('Новые: 0, Назначено: 1, В работе: 0, На паузе: 0, Закрыто: 0'),
    ).toBeVisible()
    await nav.getByRole('link', { name: 'Обращения' }).click()
    await page.getByRole('combobox', { name: 'Приоритет', exact: true }).selectOption('low')
    await expect(page.getByText('Обращения не найдены')).toBeVisible()
    await page.getByRole('combobox', { name: 'Приоритет', exact: true }).selectOption('urgent')
    await expect(page.getByText('Тема после изменения')).toBeVisible()
    await page.getByRole('button', { name: 'Закрыто', exact: true }).click()
    await expect(page.getByText('Обращения не найдены')).toBeVisible()
    await page.getByRole('button', { name: 'Назначено', exact: true }).click()
    await page.getByRole('link', { name: /Открыть обращение/ }).click()
    await page.getByRole('button', { name: 'Начать работу' }).click()
    await page.getByRole('button', { name: 'Внутренняя заметка' }).click()
    await page.getByLabel('Текст сообщения').fill('Контрольная заметка приёмки')
    await page.getByRole('button', { name: 'Сохранить заметку' }).click()
    await expect(page.getByText('Контрольная заметка приёмки')).toBeVisible()
    await page.getByRole('button', { name: 'Экспорт', exact: true }).click()
    await expect(page.getByRole('button', { name: 'Скачать JSON' })).toBeVisible({ timeout: 8000 })
    const exportDownload = page.waitForEvent('download')
    await page.getByRole('button', { name: 'Скачать JSON' }).click()
    const exportedPath = await (await exportDownload).path()
    expect(await readFile(exportedPath, 'utf8')).toContain('Контрольная заметка приёмки')
    await page.getByRole('button', { name: 'Закрыть обращение' }).click()
    const close = page.getByRole('dialog', { name: 'Закрыть обращение' })
    await close.getByRole('button', { name: 'Отмена' }).click()
    await expect(close).toHaveCount(0)
    await page.getByRole('button', { name: 'Закрыть обращение' }).click()
    await close.getByRole('button', { name: 'Закрыть обращение' }).click()
    await expect(page.getByRole('main').getByText('Закрыто', { exact: true })).toBeVisible()
    await nav.getByRole('link', { name: 'Аналитика', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'Сравнение периодов' })).toBeVisible()
    await expect(page.getByRole('row', { name: 'Решено 1 0', exact: true })).toBeVisible()
    await page.getByRole('combobox', { name: 'Группировка' }).selectOption('month')
    await expect(page.getByRole('heading', { name: 'Динамика обращений' })).toBeVisible()
    for (const [section, heading, content] of [
      ['Клиенты', 'Клиенты', 'Профиль обращения'],
      ['Интеграции', 'Интеграции', 'Telegram ещё не подключён'],
      ['Автоматизации', 'Автоматизации', 'Правил пока нет'],
      ['Рабочие процессы', 'Рабочие процессы', 'Схема переходов'],
      ['Аудит и события', 'Аудит и события', 'Создан проект'],
      ['Настройки', 'Настройки проекта', 'Основная информация'],
      ['Уведомления', 'Уведомления', 'Новых событий нет'],
    ]) {
      await nav.getByRole('link', { name: section, exact: true }).click()
      await expect(page.getByRole('heading', { name: heading, exact: true })).toBeVisible()
      await expect(page.getByText(content, { exact: true }).first()).toBeVisible()
    }
    await nav.getByRole('link', { name: 'Интеграции', exact: true }).click()
    await expect(page.getByText('Подписок пока нет')).toBeVisible()
    await page.getByRole('button', { name: 'Создать подписку' }).click()
    const subscription = page.getByRole('dialog', { name: 'Создать подписку' })
    await subscription.getByLabel('Адрес получателя').fill('https://events.example.invalid/receive')
    await subscription.getByRole('button', { name: 'Создать', exact: true }).click()
    await expect(subscription.getByLabel('Секрет подписи')).toBeVisible()
    await subscription.getByRole('button', { name: 'Сохранено' }).click()
    await page.getByRole('button', { name: 'Изменить', exact: true }).click()
    const edit = page.getByRole('dialog', { name: 'Изменить подписку' })
    await edit.getByLabel('Подписка активна').uncheck()
    await edit.getByRole('button', { name: 'Сохранить', exact: true }).click()
    await expect(page.getByText('Отключено', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Доставка', exact: true }).click()
    const deliveries = page.getByRole('dialog', { name: 'Состояние доставки' })
    await expect(deliveries.getByText('Доставок пока нет')).toBeVisible()
    await deliveries.getByRole('button', { name: 'Закрыть окно' }).click()
    await nav.getByRole('link', { name: 'Проекты', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'Ваши проекты' })).toBeVisible()
    await expect(page.getByRole('link', { name: /Проект браузерной приёмки/ })).toBeVisible()
    expect(errors).toEqual([])
  } finally {
    mail.close()
  }
})

async function command<T>(
  request: APIRequestContext,
  path: string,
  method: string,
  status: number,
  data?: object,
  token?: string,
) {
  const response = await request.fetch(path, {
    method,
    data,
    headers: token ? { Authorization: 'Bearer ' + token } : {},
  })
  expect(response.status(), method + ' ' + path).toBe(status)
  return (await response.json()) as T
}

async function verifyEmail(
  request: APIRequestContext,
  email: string,
  password: string,
  mail: ReturnType<typeof mailbox>,
) {
  await command(request, '/v1/accounts', 'POST', 202, { email, password })
  const proof = mail.last()
  await command(request, '/v1/accounts/verify', 'POST', 200, { proof, password })
}

async function acceptInvite(
  page: Page,
  email: string,
  password: string,
  nextPassword: string,
  project: string,
  proof: string,
  offset: number,
  knownSeed?: string,
) {
  await page.getByLabel('Рабочий email').fill(email)
  await page.getByLabel('Пароль', { exact: true }).fill(password)
  await page.getByLabel('У меня есть приглашение в проект').check()
  await page.getByRole('button', { name: 'Продолжить' }).click()
  await page.getByLabel('Идентификатор проекта').fill(project)
  await page.getByLabel('Код из письма').fill(proof)
  await page.getByRole('button', { name: 'Подтвердить' }).click()
  let seed = knownSeed
  if (!seed) {
    await page.getByText('Установить ключ вручную').click()
    seed = await page.locator('.auth-details code').innerText()
  }
  await page.getByLabel('Код аутентификатора').fill(totp(seed, offset))
  await page.getByRole('button', { name: 'Подтвердить' }).click()
  if (!knownSeed) await page.getByRole('button', { name: 'Коды сохранены' }).click()
  await page.getByLabel('Текущий пароль').fill(password)
  await page.getByLabel('Новый пароль').fill(nextPassword)
  await page.getByRole('button', { name: 'Подтвердить' }).click()
  await expect(page.getByRole('heading', { name: 'Вход в рабочее пространство' })).toBeVisible()
  return seed
}

test('real invitations, project switch and role boundaries', async ({ browser, page, request }) => {
  test.skip(process.env.SUPPORT_WEB_LIVE !== '1', 'Isolated backend is started by test-live.ps1')
  const mail = mailbox(Number(process.env.LIVE_SMTP_PORT))
  await mail.start()
  const password = 'Initial QA Browser Password'
  const changed = 'Updated QA Browser Password'
  const finalPassword = 'Final QA Browser Password'
  const ownerEmail = 'qa-owner@example.invalid'
  const email = 'qa-role-matrix@example.invalid'
  try {
    await verifyEmail(request, ownerEmail, password, mail)
    const login = await command<{ challenge: string }>(request, '/v1/auth/login', 'POST', 200, {
      email: ownerEmail,
      password,
    })
    const begin = await command<{ provisioning_uri: string }>(
      request,
      '/v1/auth/totp/enroll',
      'POST',
      200,
      undefined,
      login.challenge,
    )
    const ownerSeed = new URL(begin.provisioning_uri).searchParams.get('secret')!
    const owner = (
      await command<{ access_token: string }>(
        request,
        '/v1/auth/totp/verify',
        'POST',
        200,
        { code: totp(ownerSeed) },
        login.challenge,
      )
    ).access_token
    const create = (name: string) =>
      command<{ id: string }>(request, '/v1/projects', 'POST', 201, { name }, owner)
    const b = await create('Приёмка B')
    const c = await create('Приёмка C')
    const d = await create('Закрытый проект D')
    await verifyEmail(request, email, password, mail)
    const invite = async (project: string, role: string) => {
      await command(
        request,
        '/v1/projects/' + project + '/invitations',
        'POST',
        201,
        { email, role },
        owner,
      )
      const [reference, proof] = mail.last().split(' ')
      expect(reference).toBe(project)
      return proof
    }
    await page.goto('/')
    const seed = await acceptInvite(
      page,
      email,
      password,
      changed,
      b.id,
      await invite(b.id, 'moderator'),
      -1,
    )
    await acceptInvite(
      page,
      email,
      changed,
      finalPassword,
      c.id,
      await invite(c.id, 'operator'),
      0,
      seed,
    )
    await page.getByLabel('Рабочий email').fill(email)
    await page.getByLabel('Пароль', { exact: true }).fill(finalPassword)
    await page.getByRole('button', { name: 'Продолжить' }).click()
    await page.getByLabel('Код аутентификатора').fill(totp(seed, 1))
    const verifyResponse = page.waitForResponse(
      (r) => r.url().endsWith('/v1/auth/totp/verify') && r.status() === 200,
    )
    await page.getByRole('button', { name: 'Подтвердить' }).click()
    const access = (await (await verifyResponse).json()).access_token as string
    const nav = page.getByRole('navigation', { name: 'Разделы проекта' })
    await nav.getByRole('link', { name: 'Проекты', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'Ваши проекты' })).toBeVisible()
    await expect(page.getByRole('link', { name: /Закрытый проект D/ })).toHaveCount(0)
    await page.getByRole('button', { name: 'Создать проект' }).click()
    await page.getByLabel('Название проекта').fill('Приёмка A')
    const createResponse = page.waitForResponse(
      (r) => r.url().endsWith('/v1/projects') && r.request().method() === 'POST' && r.status() === 201,
    )
    await page.getByRole('dialog').getByRole('button', { name: 'Создать', exact: true }).click()
    const a = (await (await createResponse).json()) as { id: string }
    await expect(page.getByRole('heading', { name: 'Настройка проекта' })).toBeVisible()
    await nav.getByRole('link', { name: 'Проекты', exact: true }).click()
    await page.getByRole('link', { name: /Приёмка A/ }).click()
    await expect(page).toHaveURL(new RegExp('/p/' + a.id + '$'))
    await expect(nav.getByRole('link', { name: 'Аудит и события' })).toBeVisible()
    for (const [name, id, role] of [
      ['Приёмка B', b.id, 'Модератор'],
      ['Приёмка C', c.id, 'Оператор'],
    ]) {
      await page.getByRole('button', { name: 'Переключить проект' }).click()
      await page.getByRole('menuitem', { name }).click()
      await expect(page).toHaveURL(new RegExp('/p/' + id + '$'))
      await expect(page.getByRole('button', { name: 'Переключить проект' })).toContainText(role)
      await expect(nav.getByRole('link', { name: 'Аудит и события' })).toHaveCount(0)
      await nav.getByRole('link', { name: 'Команда' }).click()
      await expect(page.getByRole('button', { name: 'Пригласить оператора' })).toHaveCount(0)
    }
    await command(request, '/v1/projects/' + d.id + '/permissions', 'GET', 404, undefined, access)
    const ownerPage = await browser.newPage()
    try {
      const queue = '/p/' + c.id + '/tickets'
      await ownerPage.goto(new URL(queue, page.url()).href)
      await ownerPage.getByLabel('Рабочий email').fill(ownerEmail)
      await ownerPage.getByLabel('Пароль', { exact: true }).fill(password)
      await ownerPage.getByRole('button', { name: 'Продолжить' }).click()
      await ownerPage.getByLabel('Код аутентификатора').fill(totp(ownerSeed, 1))
      await ownerPage.getByRole('button', { name: 'Подтвердить' }).click()
      await ownerPage.getByRole('button', { name: 'Создать обращение' }).click()
      const note = 'Синтетическое назначение оператору'
      await ownerPage.getByLabel('Содержание').fill(note)
      await ownerPage.getByRole('dialog').getByRole('button', { name: 'Создать', exact: true }).click()
      await expect(ownerPage.getByText('Переписка недоступна')).toBeVisible()
      const assignee = ownerPage.getByLabel('Назначить участника')
      await assignee.selectOption({
        label: await assignee.getByRole('option', { name: /Оператор/ }).innerText(),
      })
      await ownerPage.getByRole('button', { name: 'Применить назначение' }).click()
      await expect(ownerPage).toHaveURL(new RegExp(queue + '$'))
      await expect(ownerPage.getByText('Назначение изменено')).toBeVisible()
      await expect(ownerPage.getByText('Обращения не найдены')).toBeVisible()
      await nav.getByRole('link', { name: 'Обращения', exact: true }).click()
      const assigneeFilter = page.getByRole('combobox', { name: 'Ответственный', exact: true })
      await expect(assigneeFilter.getByRole('option')).toHaveCount(3)
      await assigneeFilter.selectOption({ index: 2 })
      await page.getByRole('link', { name: /Открыть обращение/ }).click()
      await expect(page.getByText(note)).toBeVisible()
    } finally {
      await ownerPage.close()
    }
  } finally {
    mail.close()
  }
})
