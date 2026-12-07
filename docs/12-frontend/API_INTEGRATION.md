# Карта экранов и API

Клиент подключает операции из [действующего OpenAPI](../../api/openapi.json), включая ротацию refresh. Основные источники — [интеграция backend](../11-implementation/FRONTEND_INTEGRATION.md) и серверные правила [авторизации](../10-architecture/AUTHORIZATION_ARCHITECTURE.md).

| Экран | OpenAPI operationId | Граница |
| --- | --- | --- |
| Вход, регистрация, активация | login, register, verify, enroll, totp, recover, redeem, password, resetStart, resetFinish, refresh, logout | Токены в памяти, provisioning и коды в специальных шагах |
| Проекты, контекст | me, projects, project, permissions, createProject, editProject, archive | Роль вычисляется для выбранного проекта |
| Dashboard, аналитика | tickets, analytics, diagnostics, notifications | Снимок очереди на Dashboard, исторические агрегаты в аналитике, диагностика только Owner |
| Обращения | tickets, ticket, createTicket, editTicket, claim, assign, transition, messages, send, history, reserveFile, uploadFile, fileStatus, downloadFile, exportStart, exportResult | Метаданные, фильтры, курсор, версии и Idempotency-Key |
| Клиенты | tickets, customer | Только псевдонимы доступных обращений |
| Команда | members, invites, invite, revokeInvite, role, remove, transfers, offer, accept, cancel | Управление командой Owner, предложения по серверной проекции |
| Настройки и интеграции | config, presets, publish, settings, retention, preference, channels, channel, rotateChannel, disableChannel, webhook, webhooks, webhookDetail, editWebhook, rotateWebhook, disableWebhook, webhookDeliveries | Секреты выдаются однократно, состояние берётся с сервера |
| Workflow и автоматизации | workflow, setWorkflow, automation, automationRules, createAutomationRule, publishAutomationRule | Только серверные состояния и разрешённые действия |
| Аудит | audit, deliveries, resolveDelivery, diagnostics | Только Owner |

Детали обращения возвращают `has_thread_scope`. Панель использует его вместе с разрешениями проекта и загружает переписку и историю только в доступной области. Право назначить оператора проверяется независимо от доступа к переписке.

## Недостающие контракты

- Для блока последних обращений остаётся отдельный вопрос сортировки по времени. Исторический отчёт читает агрегаты через отдельную операцию. [Определения метрик и диапазон данных](../14-security-and-api/API_CHANGES.md).
- Директория клиентов требует отдельной проектной проекции. Существующий customer разрешает конкретный псевдоним обращения.
- Участники сейчас возвращают ссылку членства, роль и активацию. Для выбора по имени потребуется разрешённая серверная проекция участника. Для Operator/Moderator сервер не даёт список команды.
- Для настройки полного набора прав роли нужен контракт чтения текущего набора и версии роли до вызова publishPermissions.
- У уведомлений нет отметки прочтения и счётчика непрочитанных. У настроек уведомлений нет операции чтения предпочтения. У onboarding состояние выводится из действующих ресурсов, отдельного checkpoint нет.
