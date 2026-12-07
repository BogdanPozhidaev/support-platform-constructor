# Матрица OpenAPI

Всего 87 операций. Для каждой сопоставлены метод, маршрут, субъект и фактическая граница серверного разрешения. Маршрутный тест проверяет полный инвентарь, operationId и поля тела. Негативные HTTP-сценарии покрывают критические группы по матрице безопасности. [Исходный OpenAPI](../../api/openapi.json) · [Маршруты](../../internal/transport/routes.go) · [Тест контрактов](../../internal/transport/contracts_test.go) · [Фактические прогоны](SECURITY_VERIFICATION.md).

Новые операции прописывают ожидаемые 400, 401, 403, 404 и 409 по назначению, остальные ошибки используют общий безопасный JSON. Поля темы и приоритета при создании необязательны. Для действующих клиентов порядок списка и структура старого запроса сохранены. Новые поля ответа расширяют DTO. Перед выпуском клиенты, использующие строгие локальные схемы ответов, должны обновить схему.

| Operation ID | Маршрут | Субъект и разрешение | Граница объекта и действия |
| --- | --- | --- | --- |
| `register` | `POST /v1/accounts` | Публичный | Лимиты и валидация, результат заявки без выдачи состояния учётной записи. |
| `verify` | `POST /v1/accounts/verify` | Публичный, доказательство из письма | Доказательство регистрации, пароль этой регистрации, одно использование. |
| `login` | `POST /v1/auth/login` | Публичный | Лимиты и валидация, результат заявки без выдачи состояния учётной записи. |
| `enroll` | `POST /v1/auth/totp/enroll` | Bearer соответствующего этапа | Назначение и срок, обязательный TOTP либо восстановление с новым фактором. |
| `totp` | `POST /v1/auth/totp/verify` | Bearer соответствующего этапа | Назначение и срок, обязательный TOTP либо восстановление с новым фактором. |
| `recover` | `POST /v1/auth/totp/recover` | Bearer соответствующего этапа | Назначение и срок, обязательный TOTP либо восстановление с новым фактором. |
| `logout` | `POST /v1/auth/logout` | Bearer сессии или семейства | Ротация и отзыв текущего семейства. Refresh ограничен scope refresh/spent. |
| `refresh` | `POST /v1/auth/refresh` | Bearer сессии или семейства | Ротация и отзыв текущего семейства. Refresh ограничен scope refresh/spent. |
| `password` | `POST /v1/auth/password` | Активный или временный Bearer | Действующий пароль, для активации приглашение и scoped членство. |
| `me` | `GET /v1/accounts/me` | Активный Bearer | Собственный аккаунт, собственный список членств или создание проекта. |
| `projects` | `GET /v1/projects` | Активный Bearer | Собственный аккаунт, собственный список членств или создание проекта. |
| `createProject` | `POST /v1/projects` | Активный Bearer | Собственный аккаунт, собственный список членств или создание проекта. |
| `project` | `GET /v1/projects/{project}` | Активное членство | Чтение проекта и конфигурации либо собственное предпочтение. |
| `editProject` | `PATCH /v1/projects/{project}` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `archive` | `POST /v1/projects/{project}/archive` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `permissions` | `GET /v1/projects/{project}/permissions` | Активное членство | Чтение проекта и конфигурации либо собственное предпочтение. |
| `members` | `GET /v1/projects/{project}/memberships` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `remove` | `POST /v1/projects/{project}/memberships/{id}/revoke` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `role` | `PATCH /v1/projects/{project}/memberships/{id}` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `invite` | `POST /v1/projects/{project}/invitations` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `invites` | `GET /v1/projects/{project}/invitations` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `revokeInvite` | `POST /v1/projects/{project}/invitations/{id}/revoke` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `redeem` | `POST /v1/projects/{project}/invitations/redeem` | Bearer входа или активной сессии | Членство создаётся по проекту, адресату, состоянию и сроку доказательства. |
| `offer` | `POST /v1/projects/{project}/ownership-transfers` | Owner и TOTP до пяти минут | Доступный активный получатель, версия проекта и срок. |
| `transfers` | `GET /v1/projects/{project}/ownership-transfers` | Активное членство | Предложения, относящиеся к действующему субъекту. |
| `accept` | `POST /v1/projects/{project}/ownership-transfers/{id}/accept` | Членство и TOTP до пяти минут | Назначенный получатель или допустимая сторона, состояние передачи. |
| `cancel` | `POST /v1/projects/{project}/ownership-transfers/{id}/cancel` | Членство и TOTP до пяти минут | Назначенный получатель или допустимая сторона, состояние передачи. |
| `presets` | `GET /v1/projects/{project}/presets` | Активное членство | Чтение проекта и конфигурации либо собственное предпочтение. |
| `config` | `GET /v1/projects/{project}/config` | Активное членство | Чтение проекта и конфигурации либо собственное предпочтение. |
| `publish` | `POST /v1/projects/{project}/config/versions/publish` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `channel` | `POST /v1/projects/{project}/integrations/telegram` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `rotateChannel` | `POST /v1/projects/{project}/integrations/telegram/{id}/rotate` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `disableChannel` | `POST /v1/projects/{project}/integrations/telegram/{id}/disable` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `tickets` | `GET /v1/projects/{project}/conversations` | tickets.read | Список видимых объектов. Для поиска по переписке дополнительно проверяются messages.read и назначение. |
| `createTicket` | `POST /v1/projects/{project}/conversations` | tickets.create | Создание в проекте, идемпотентность и проверка метаданных. |
| `ticket` | `GET /v1/projects/{project}/conversations/{id}` | tickets.read | Список видимых объектов, проверка проекта и назначения. |
| `editTicket` | `PATCH /v1/projects/{project}/conversations/{id}` | tickets.transition | Разрешённая ветка, состояние, версия и допустимые поля. |
| `claim` | `POST /v1/projects/{project}/conversations/{id}/claim` | tickets.claim | Неназначенная запись и актуальная версия. |
| `assign` | `POST /v1/projects/{project}/conversations/{id}/assignment` | assignment.manage | Доступный объект, активное и включённое назначение, версия. |
| `transition` | `POST /v1/projects/{project}/conversations/{id}/transitions` | tickets.transition | Разрешённая ветка, состояние, версия и допустимые поля. |
| `history` | `GET /v1/projects/{project}/conversations/{id}/history` | tickets.read | События, псевдоним или уведомления только в предметной области. |
| `send` | `POST /v1/projects/{project}/conversations/{id}/messages` | messages.send | Назначение, состояние, идемпотентность, связанный файл и его проект. |
| `messages` | `GET /v1/projects/{project}/conversations/{id}/messages` | messages.read | Назначение или модератор, ограниченный курсор. |
| `notifications` | `GET /v1/projects/{project}/notifications` | tickets.read | События, псевдоним или уведомления только в предметной области. |
| `audit` | `GET /v1/projects/{project}/audit` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `reserveFile` | `POST /v1/projects/{project}/attachments` | files.write | Файл, обращение и состояние в текущем проекте. |
| `fileStatus` | `GET /v1/projects/{project}/attachments/{id}` | files.read | Проверка обращения. Содержимое выдаётся только после карантина. |
| `deleteFile` | `DELETE /v1/projects/{project}/attachments/{id}` | files.write | Файл, обращение и состояние в текущем проекте. |
| `uploadFile` | `PUT /v1/projects/{project}/attachments/{id}/upload` | files.write | Файл, обращение и состояние в текущем проекте. |
| `downloadFile` | `GET /v1/projects/{project}/attachments/{id}/content` | files.read | Проверка обращения. Содержимое выдаётся только после карантина. |
| `settings` | `GET /v1/projects/{project}/settings` | Активное членство | Чтение проекта и конфигурации либо собственное предпочтение. |
| `workflow` | `GET /v1/projects/{project}/workflows` | Активное членство | Чтение проекта и конфигурации либо собственное предпочтение. |
| `setWorkflow` | `POST /v1/projects/{project}/workflows/publish` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `automation` | `POST /v1/projects/{project}/automations/assignment` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `retention` | `PUT /v1/projects/{project}/settings/retention` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `preference` | `PUT /v1/projects/{project}/preferences` | Активное членство | Чтение проекта и конфигурации либо собственное предпочтение. |
| `webhook` | `POST /v1/projects/{project}/webhooks` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `webhooks` | `GET /v1/projects/{project}/webhooks` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `disableWebhook` | `POST /v1/projects/{project}/webhooks/{id}/revoke` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `sla` | `POST /v1/projects/{project}/sla-policies` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `draft` | `POST /v1/projects/{project}/config/versions` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `publishDraft` | `POST /v1/projects/{project}/config/versions/{id}/publish` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `resetStart` | `POST /v1/auth/password/reset` | Публичный | Лимиты и валидация, результат заявки без выдачи состояния учётной записи. |
| `resetFinish` | `POST /v1/auth/password/reset/confirm` | Bearer соответствующего этапа | Назначение и срок, обязательный TOTP либо восстановление с новым фактором. |
| `sessionList` | `GET /v1/auth/sessions` | Активный Bearer | Только семейства собственной учётной записи. |
| `sessionRevoke` | `DELETE /v1/auth/sessions/{id}` | Активный Bearer | Только семейства собственной учётной записи. |
| `roles` | `GET /v1/projects/{project}/roles` | Активное членство | Чтение проекта и конфигурации либо собственное предпочтение. |
| `deliveries` | `GET /v1/projects/{project}/deliveries` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `resolveDelivery` | `POST /v1/projects/{project}/deliveries/{id}/resolve` | Owner и TOTP до пяти минут | Чужой объект закрыт, ручное решение только поддерживаемого состояния. |
| `alive` | `GET /health/live` | Публичный | Лимиты и валидация, результат заявки без выдачи состояния учётной записи. |
| `ready` | `GET /health/ready` | Публичный | Лимиты и валидация, результат заявки без выдачи состояния учётной записи. |
| `telegramUpdate` | `POST /ingress/telegram/{project}/{id}` | Секрет интеграции | Активные проект и канал, проверка секрета и событие inbox. |
| `openapi` | `GET /openapi.json` | Публичный | Лимиты и валидация, результат заявки без выдачи состояния учётной записи. |
| `channels` | `GET /v1/projects/{project}/channels` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `exportStart` | `POST /v1/projects/{project}/exports` | exports.create | Доступная ветка, задача своего субъекта и повторная проверка в worker. |
| `exportResult` | `GET /v1/projects/{project}/exports/{id}` | exports.create | Доступная ветка, задача своего субъекта и повторная проверка в worker. |
| `customer` | `GET /v1/projects/{project}/customers/{id}` | tickets.read | События, псевдоним или уведомления только в предметной области. |
| `publishPermissions` | `POST /v1/projects/{project}/roles/{role}/publish` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `diagnostics` | `GET /v1/projects/{project}/diagnostics` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `automationRules` | `GET /v1/projects/{project}/automations` | Текущий Owner | Чтение правил текущего проекта. |
| `createAutomationRule` | `POST /v1/projects/{project}/automations` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `publishAutomationRule` | `POST /v1/projects/{project}/automations/{id}/publish` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `webhookDetail` | `GET /v1/projects/{project}/webhooks/{id}` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `editWebhook` | `PATCH /v1/projects/{project}/webhooks/{id}` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `rotateWebhook` | `POST /v1/projects/{project}/webhooks/{id}/rotate` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `webhookDeliveries` | `GET /v1/projects/{project}/webhooks/{id}/deliveries` | Текущий Owner | Запись, чтение или scoped объект текущего проекта. Версия там, где она заложена в контракте. |
| `analytics` | `GET /v1/projects/{project}/analytics` | tickets.read | Метрики нынешней разрешённой области. Сведения об ответе требуют messages.read и области ветки. |
