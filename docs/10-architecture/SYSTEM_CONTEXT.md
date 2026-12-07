# Контекст и контейнеры

У персонала есть аккаунт платформы. Клиенту Telegram достаточно подтверждённой привязки канала. Административное раскрытие личности требует отдельного допуска. Внешний партнёр ограничен проектной подпиской или scoped credential.

```mermaid
flowchart LR
 Staff[Владелец / модератор / оператор] --> Panel[Web Admin] --> Core[Support Platform]
 Client[Клиент] --> TG[Telegram] --> Core
 Partner[Внешний клиент] --> Core
 Core -->|проекция события| Subscriber[Webhook получателя]
 Ops[Дежурный] -->|диагностика| Core
```

```mermaid
flowchart LR
 Edge[HTTPS ingress] --> API[API и входной адаптер]
 API --> DB[(PostgreSQL)]
 Worker[Пул доставки] --> DB
 Worker --> Channel[Адаптер канала] --> TG[Telegram API]
 Scan[Сканер] --> Q[(Карантин)]
 Scan --> Clean[(Готовые файлы)]
 API --> Clean
 Channel --> Secrets[Менеджер секретов]
```
