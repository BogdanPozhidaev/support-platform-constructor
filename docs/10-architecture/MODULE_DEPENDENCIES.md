# Зависимости и границы сборки

Транспорт вызывает application-координаторы. Они запрашивают доступ, берут актуальные версии и получают порты модулей из точки сборки приложения. Доменные пакеты объявляют нужные им интерфейсы. PostgreSQL и SDK канала реализуют их во внешнем слое. Репозитории приватны для своего модуля. Проверка импортов и интеграционные тесты транзакций входят в CI. Стрелки событий в каталоге описывают обмен данными без обратного импорта.

```mermaid
flowchart TD
 API --> Orchestrator
 Worker --> Orchestrator
 Orchestrator --> Access --> Projects --> Identity
 Orchestrator --> Ownership --> Projects
 Orchestrator --> Messages --> Conversations --> Workflow
 Orchestrator --> Routing --> Channel
 Orchestrator --> Configuration --> Presets
 Orchestrator --> Audit
 Orchestrator --> Jobs
```

В частности, Conversations не вызывает Messages для записи первого сообщения. Открытие и первое сообщение координирует application-команда в общей транзакции. Обратная обработка SLA или автоматизации приходит новой командой с ключом повтора и ограничением глубины.
