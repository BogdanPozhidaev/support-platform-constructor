# Группы и примеры контрактов

P обозначает /v1/projects/{project}. У остальных путей, кроме технических health, diagnostics и webhook ingress, подразумевается префикс /v1. Для всех строк P сервер проверяет действующий проект и доступ к объекту. Переданные role и ссылки описывают желаемое действие. Субъект берётся из сессии, а права — из проверенной политики. Все изменения прав, факторов, настроек, интеграций, выдача данных повышенной чувствительности и экспорт требуют аудита. Поддерживаемые поля ответа перечислены как минимальная проекция. Байтовые лимиты, защита от перебора, ошибки и правила повторов общие с [контрактом транспорта](API_ARCHITECTURE.md).

| Запрос | Вызывающий и допуск | Вход | Успех и поля | Атомарный эффект или представление |
| --- | --- | --- | --- | --- |
| `POST /auth/login` | `Публичный, лимиты входа` | `login,password` | `200 challenge_ref,next` | `Промежуточный вход` |
| `POST /auth/totp/verify` | `Владелец challenge` | `challenge_ref,code` | `200 session_created` | `Потребить challenge и шаг MFA` |
| `POST /auth/refresh` | `Владелец refresh` | `refresh_credential` | `200 rotated` | `Ротация семейства` |
| `POST /auth/recover` | `Подтверждённый первичный фактор` | `challenge_ref,recovery_code` | `200 enrollment_ref` | `Только настройка нового фактора` |
| `POST /accounts` | `Публичный, защита регистрации` | `email,password` | `202 verification_pending` | `Регистрация` |
| `GET /accounts/me` | `Аутентифицированный субъект` | `—` | `200 account_ref,status` | `Только собственный профиль` |
| `POST /projects` | `Подтверждённый аккаунт` | `name` | `201 project_ref,version` | `Создание проекта и владельца` |
| `GET P/memberships` | `members.read` | `cursor` | `200 items,next_cursor` | `Проектная проекция команды` |
| `POST P/memberships/{m}/revoke` | `members.manage` | `expected_version` | `200 revoked` | `Отзыв, аудит и разрыв подписок` |
| `POST P/invitations` | `invites.issue и потолок делегирования` | `recipient,role` | `201 invite_ref,expires_at` | `Ссылка в адресный канал` |
| `POST P/invitations/{i}/revoke` | `invites.manage` | `expected_version` | `200 revoked` | `Аудит отзыва` |
| `POST /invitations/redeem` | `Подтверждённый адресат` | `one_time_proof` | `200 onboarding_ref` | `Проект из записи приглашения` |
| `POST P/ownership-transfers` | `Текущий Owner и step-up` | `to_membership,expected_version` | `201 transfer_ref,pending` | `Подтверждение предложения` |
| `POST P/ownership-transfers/{t}/accept` | `Назначенный адресат и step-up` | `expected_version` | `200 owner_ref,version` | `Атомарная передача и аудит` |
| `POST P/ownership-transfers/{t}/cancel` | `Владелец или отказ адресата` | `expected_version` | `200 cancelled` | `Закрытие ожидания` |
| `GET P/roles` | `roles.read` | `—` | `200 roles,allowed_permissions` | `Проектная матрица` |
| `POST P/roles/{r}/publish` | `roles.manage` | `permissions,expected_version` | `200 role_ref,version` | `Проверка делегирования и аудит` |
| `POST P/config/versions` | `config.edit` | `base_version,patch` | `201 draft_ref` | `Валидируемый черновик` |
| `POST P/config/versions/{v}/publish` | `config.publish` | `expected_version` | `200 active_version` | `CAS и аудит` |
| `GET P/presets` | `config.read` | `—` | `200 templates` | `Доступные безопасные шаблоны` |
| `POST P/channels` | `channels.manage` | `type,preset_ref` | `201 channel_ref` | `Настройка области` |
| `POST P/integrations/telegram` | `integrations.manage и step-up` | `channel_ref,write_only_token` | `202 integration_ref,status` | `Привязка после проверки бота, аудит` |
| `POST /ingress/telegram/{binding}` | `Подтверждённый webhook` | `update` | `200 accepted` | `Регистрация определяет проект` |
| `GET P/customers/{c}` | `customers.read и область работы` | `—` | `200 public_ref,display_label` | `Только разрешённая проекция` |
| `POST P/conversations` | `tickets.create либо проверенный канал` | `channel_ref,initial_text` | `201 ticket_ref,state,version` | `Создать и записать первое сообщение` |
| `POST P/conversations/{c}/transitions` | `tickets.transition и разрешённый переход` | `action,expected_version` | `200 state,version` | `Переход и изменение таймеров` |
| `POST P/conversations/{c}/messages` | `messages.send и участие` | `text,attachment_refs` | `201 message_ref,seq,delivery_state` | `Запись и outbox` |
| `GET P/conversations/{c}/messages` | `messages.read и участие` | `cursor,limit` | `200 items,next_cursor` | `Проекция истории` |
| `POST P/conversations/{c}/claim` | `assignment.claim и разрешённая очередь` | `expected_version` | `200 assignment_ref,version` | `Один ответственный` |
| `POST P/workflows/{w}/publish` | `workflow.manage` | `graph,expected_version` | `200 workflow_version` | `Проверка переходов` |
| `POST P/sla-policies` | `sla.manage` | `calendar,target,timezone` | `201 policy_ref,version` | `Политика сроков` |
| `GET P/notifications` | `notifications.read и адресат` | `cursor` | `200 items,next_cursor` | `Только сообщения субъекту` |
| `POST P/attachments` | `files.upload и доступ к ticket` | `ticket_ref,size,type_hint` | `201 upload_ref,state` | `Резервирование карантина` |
| `GET P/attachments/{a}/content` | `files.read и доступ к сообщению` | `—` | `200 binary` | `Только готовая версия` |
| `POST P/automations/{r}/enable` | `automation.manage` | `expected_version` | `200 active_version` | `Проверка допустимых действий` |
| `POST P/webhooks` | `integrations.manage` | `destination,event_types` | `201 subscription_ref` | `Проверить адрес и scope` |
| `POST P/exports` | `exports.create и область чтения` | `ticket_filter` | `202 job_ref` | `Аудит подготовки и выдачи` |
| `GET P/audit` | `audit.read` | `cursor,action` | `200 items,next_cursor` | `Минимальная неизменяемая проекция` |
| `GET /health/live` | `Публичный технический` | `—` | `200 alive` | `Без деталей инфраструктуры` |
| `GET /diagnostics` | `Дежурный с отдельным допуском` | `component` | `200 aggregate_status` | `Ограниченный технический контур` |

## Примеры обмена с синтетическими ссылками

| Запрос и JSON | Ответ |
| --- | --- |
| POST P/invitations `{"recipient":"agent@example.invalid","role":"operator"}` | 201 `{"invite_ref":"inv_demo","expires_at":"2030-01-02T10:00:00Z"}` |
| POST P/ownership-transfers `{"to_membership":"mem_demo","expected_version":8}` | 201 `{"transfer_ref":"tr_demo","state":"pending"}` |
| POST P/ownership-transfers/tr_demo/accept `{"expected_version":8}` | 200 `{"owner_ref":"mem_demo","version":9}` |
| POST P/conversations/t_demo/claim `{"expected_version":2}` | 200 `{"assignment_ref":"as_demo","version":3}` |
| POST P/conversations/t_demo/messages `{"text":"Нужна помощь","attachment_refs":[]}` | 201 `{"message_ref":"msg_demo","seq":4,"delivery_state":"queued"}` |
| POST P/config/versions/v_demo/publish `{"expected_version":3}` | 200 `{"active_version":4}` |
| GET P/conversations/t_demo/messages?limit=1 | 200 `{"items":[{"seq":4,"display_label":"Клиент","text":"Нужна помощь"}],"next_cursor":null}` |
| Повтор несовместимой команды для предыдущей версии | 409 `{"code":"version_conflict","message":"Обновите состояние обращения","request_id":"req_demo"}` |

Исходящий webhook содержит event_id, type, schema_version, occurred_at и project-scoped public resource_ref. Тело подписывается ключом подписки с отметкой времени и версией ключа. Получатель проверяет окно и дедуплицирует event_id. Статус 2xx подтверждает приём. Временная ошибка повторяется в пределах бюджета. Перед выдачей подписчику проверяются действующие права, безопасная проекция, список адресов, DNS и конечный адрес без доступа к внутренним сетям. Перенаправления закрыты.

Загрузка байтов идёт через PUT P/attachments/{a}/upload с ограниченным upload_ref и проверкой лимита потока. POST P/attachments/{a}/complete закрепляет версию объекта и ставит проверку в очередь, возвращая 202 и состояние quarantine. GET P/attachments/{a} возвращает только разрешённый статус. Отзыв membership проверяется при каждом шаге.
