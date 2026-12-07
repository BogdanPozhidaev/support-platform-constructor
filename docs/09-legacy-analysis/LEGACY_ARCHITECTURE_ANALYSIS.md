# Архитектура legacy

| Компонент | Ответственность и граница доверия | Источник |
| --- | --- | --- |
| Telegram-бот Go | Polling или webhook, частные чаты, команды, локализация, скачивание, пересылка от имени бота через создание новых сообщений | `bot/cmd/bot/main.go`, `webhook.go`, `bot/internal/handlers/`, `bot/internal/server/server.go` |
| API Go/Gin | Внутренние маршруты бота и маршруты панели, аутентификация, бизнес-правила и вызовы хранилищ | `backend/internal/api/router.go`, `backend/internal/service/` |
| PostgreSQL | Идентичность маршрутизации, заявки, сеансы, сообщения, outbox, аудит | `migrations/*up.sql` |
| Redis | Временное состояние аутентификации, throttling и счётчики модерации | `backend/internal/auth/`, `backend/internal/moderation/service.go` |
| Панель React | Интерфейс оператора, bearer-токен из состояния Zustand, вызовы API | `webpanel/src/stores/authStore.ts`, `webpanel/src/api/client.ts` |
| Worker и retention | Фоновая доставка через бот и очистка по срокам; локальные файлы доступны сервисам через тома | `backend/internal/delivery/worker.go`, `backend/cmd/retention/main.go`, `infra/docker-compose.yml` |

У API есть встроенные границы ролей и владельца сеанса. В изученной схеме нет сущности проекта или ключа арендатора, поэтому разграничение внутри одной инсталляции нельзя использовать как доказательство проектной изоляции. PostgreSQL-очередь и раздельные роли компонентов можно использовать как концепции. Топология развертывания остаётся решением архитектурной фазы. [Оценка переноса](LEGACY_REUSE_ASSESSMENT.md).
