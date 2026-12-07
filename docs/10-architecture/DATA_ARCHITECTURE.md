# Архитектура хранения

PostgreSQL хранит агрегаты, inbox/outbox, аудиторскую квитанцию и задания. В каждой проектной таблице уникальная пара (project_id,id). Составные FK защищают принадлежность и при импорте. Индексы списков начинаются с проекта, далее фильтр, сортировочное поле и id. Метаданные blob содержат версию, длину и digest. Защищённые привязки выделены в схему с отдельными правами чтения. Отчётные проекции строятся из разрешённых полей с указанием версии политики.

```mermaid
erDiagram
 ACCOUNT ||--o{ MEMBERSHIP : joins
 PROJECT ||--|{ MEMBERSHIP : includes
 PROJECT o|--|| MEMBERSHIP : owner
 PROJECT ||--o{ TRANSFER : scopes
 PROJECT ||--o{ CHANNEL : contains
 CHANNEL ||--o{ INTEGRATION : binds
 CUSTOMER ||--o{ IDENTITY_BINDING : routes
 INTEGRATION ||--o{ IDENTITY_BINDING : limits
```

```mermaid
erDiagram
 CUSTOMER ||--o{ TICKET : opens
 TICKET ||--o{ MESSAGE : contains
 TICKET ||--o{ ASSIGNMENT : records
 MESSAGE ||--o{ DELIVERY : schedules
 MESSAGE o|--o{ ATTACHMENT : links
 WORKFLOW ||--o{ EXECUTION : governs
 TICKET ||--|| EXECUTION : tracks
 EXECUTION ||--o{ DEADLINE : schedules
```

**Хранение по классам.** Удостоверители удаляются или отзываются по истечении, при замене и удалении аккаунта. Рабочие данные обращения и производные удаляются согласно проектной политике после закрытия. Справочники и закреплённые версии сохраняются до удаления зависимостей. Inbox, ключи повтора, задания и события сохраняются на весь допустимый горизонт replay. Audit имеет отдельный срок и правовой режим. Snapshot мониторинга агрегирован и краткоживущ. Отзыв доступа действует сразу, физическое удаление идёт проверяемой задачей. При восстановлении до открытия выдачи повторить реестр удалений и отзывов. Сроки и правовые удержания — открытый вопрос.
