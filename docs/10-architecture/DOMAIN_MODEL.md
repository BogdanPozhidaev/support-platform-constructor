# Логическая модель

G обозначает глобальную сущность, P — обязательную проектную область. Каждая запись имеет непрозрачный id, проектные FK включают project_id. Проект является корнем области. Все данные P закрыты, выдача только через разрешённую проекцию. Сроки и удаления сгруппированы по классам в [архитектуре данных](DATA_ARCHITECTURE.md).

| Сущность | Область | Ключевые поля и связи | Жизненный цикл | Целостность и конфиденциальность | Модуль |
| --- | --- | --- | --- | --- | --- |
| Account | G | login_norm, auth_epoch, status | новый → активный → заблокирован → обезличен | login уникален, профиль закрыт | Identity |
| Project | P | owner_membership_id, version, status | создание → активен → архив → удаление | обязательная отложенная FK на свой Membership | Projects |
| Membership | P | account_id, role_id, activation, epoch | ожидание → активно → отзыв | unique(project,account), права персональны | Projects |
| Transfer | P | from, to, expected_version, expires, proof_refs | ожидает → принято/отменено/истекло | адресат активен, доказательства ограничены операцией | Ownership |
| Session | G | account, digest, family, idle_until, abs_until | ограничена → полная → отозвана | digest уникален, удаление после срока расследования | Auth |
| Factor | G | account, encrypted_seed, last_step | ожидает → подтверждён → заменён | версия и последний шаг обновляются атомарно | Auth |
| RecoveryCode | G | account, digest, used_at | выпущен → потреблён/отозван | одноразовый, уничтожить по истечении | Auth |
| Invite | P | recipient_binding, role, digest, ttl | выдан → активирован/отозван | секрет только при выпуске, срок обязателен | Invitations |
| Role | P | name, permission_set, version | черновик → активна → архив | ссылка на известные разрешения, owner вычисляется | Access |
| Permission | G | stable_code, scope_kind | выпуск → устарело | каталог поставляется с кодом, без PII | Access |
| ProjectConfig | P | active_version_id, revision | создан → переключён | ровно один активный указатель | Configuration |
| ConfigVersion | P | schema, body, base_version | черновик → опубликована → архив | опубликованная неизменяема, только ссылки на секреты | Configuration |
| Preset | G | kind, template_version | релиз → архив | неизменяемый шаблон без данных арендаторов | Presets |
| Channel | P | type, enabled, config_ref | создан → активен → отключён | проект настроек совпадает | Channel |
| Integration | P | channel, provider_ref, secret_ref, revision | ожидает → проверена → отозвана | секрет извлекает только адаптер | Channel |
| TelegramBinding | P | integration, bot_lookup, webhook_ref | регистрация → подтверждение → отзыв | внешний бот имеет одну активную интеграцию | Telegram |
| Customer | P | public_ref, status | создан → архив → обезличен | внутренний ID скрыт в анонимном DTO | Customer Identity |
| IdentityBinding | P | customer, integration, lookup_digest, encrypted_address | привязка → отзыв → удаление | unique(project,integration,lookup_digest), особо ограниченный доступ | Customer Identity |
| Ticket | P | customer, state, workflow_version, seq_head, version | создание → назначение → работа/пауза → закрытие | псевдоним случайный для обращения | Conversations |
| Assignment | P | ticket, membership, start, end | назначено → прекращено | одна активная запись, тот же проект | Assignment |
| Workflow | P | graph, version, guards | черновик → выпуск → архив | ссылки переходов и действий проверены | Workflow |
| Execution | P | ticket, workflow_version, state_version | начато → переходы → завершено | версия соответствует ticket в транзакции | Workflow |
| Message | P | ticket, seq, actor_ref, payload_ref, public_ref | принято → скрыто/удалено | unique(project,ticket,seq), тело конфиденциально | Messages |
| Delivery | P | message_ref или notification_ref, binding, ordinal, state, attempt | ожидание → попытка → доставлено/ошибка/неизвестно | один план на источник, направление и адресата | Routing |
| Attachment | P | ticket, message_ref, digest, blob_version, scan_state | карантин → готово/отклонено → удалено | при привязке совпадают ticket и проект | Files |
| SLAPolicy | P | calendar, timezone, target, version | редакция → публикация → архив | версия политики закреплена за таймером | SLA |
| Deadline | P | execution, due_at, generation | ожидает → сработал/отменён | сверять generation при пробуждении | SLA |
| Notification | P | audience_ref, template, cause_id | план → подавлено/отправлено | уникальность причины и адресата | Notifications |
| Rule | P | trigger, guard, action, version | черновик → включено → отключено | allowlist действий и предел шагов | Automation |
| RuleRun | P | rule_version, event_id, outcome | запуск → завершён/остановлен | уникальная пара версии правила и события | Automation |
| Subscription | P | url_ref, allowed_events, key_ref | создана → активна → отозвана | отдельное право управления адресом | Webhooks |
| WebhookAttempt | P | subscription, event_id, status | ожидает → подтверждена/ошибка | повтор использует прежний event_id | Webhooks |
| AuditEvent | P/G | scope, actor_ref, action, result, occurred_at | добавлено → защищённая копия → истечение | для событий аккаунта отдельное глобальное хранилище, без секретов | Audit |
| Job | P | kind, subject, due_at, lease, state | готово → арендовано → готово/завершено/DLQ | версия аренды защищает от позднего результата | Jobs |
| Inbox | P | integration, external_event, result_ref | принято → обработано → истекло | уникально в окне повторов, без открытых идентификаторов | Jobs |
| Outbox | P | event_type, event_id, aggregate_version | записано → опубликовано → истекло | одна запись на логическое событие | Jobs |
| PurgeTask | P | resource, cutoff, outcome | запланировано → проверено | повтор проверяет актуальную политику | Retention |
| HealthSnapshot | G | component, state, timestamp | образец → истечение | агрегировано, без проектных меток | Operations |
