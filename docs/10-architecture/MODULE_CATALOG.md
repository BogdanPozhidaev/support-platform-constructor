# Каталог модулей

Стрелка обозначает вызов публичного порта. Координатор команды связывает модули в одной транзакции. Только владелец изменяет свои таблицы. События передают ID и версии.

| Модуль | Владеет данными | Ответственность | Порты | Потребитель → поставщик | Поток событий | Отказ и инвариант |
| --- | --- | --- | --- | --- | --- | --- |
| Identity | Account | Аккаунт и профиль | Register, Disable | Auth, Projects → Identity | AccountDisabled → отзыв | Глобальный login уникален, блокировка повышает auth_epoch |
| Projects | Project, Membership | Граница арендатора и состав команды | CreateProject, RemoveMember | Ownership, Invitations → Projects | MembershipRevoked → доставка и подписки | Уникальная пара проект/аккаунт, последнего владельца блокировать |
| Ownership | Transfer | Передача полномочий владельца | Propose, Confirm, Accept, Cancel | API → Ownership → Projects | OwnershipChanged → аудит и уведомления | Повтор и гонка оставляют одного владельца |
| Auth | Session, Factor, RecoveryCode | Вход, MFA и отзыв | Challenge, Verify, Rotate, Recover | API → Auth → Identity | AccountDisabled → revoke | Просроченный challenge и повтор TOTP отклонить |
| Invitations | Invite | Адресная выдача ожидающего членства | Issue, Redeem, Revoke | API → Invitations → Projects, Identity | InviteRedeemed → onboarding | Role Owner запрещена, конкурентное потребление однократно |
| Access | Role, Permission | Решение о действии и видимости | Decide(subject,scope,resource) | Приложение → Access → Projects | MembershipRevoked → закрытие потоков | Нет подтверждённого допуска — отказ |
| Configuration | ConfigVersion, ProjectConfig | Проверка и публикация снимков | Compile, Publish, Resolve | Команды → Configuration → Presets | ConfigPublished → пересчёт | Несовместимый снимок остаётся черновиком |
| Presets | Preset | Шаблоны Anonymous, Standard и Custom | Instantiate, ValidateTemplate | Configuration → Presets | Версии шаблонов поступают при релизе | Нижняя граница защиты сохраняется |
| Telegram | TelegramBinding | Преобразование update и ответа Telegram | VerifyUpdate, Normalize, Send | Telegram → Channel через порт | Update → входная команда, результат → Delivery | Неверный секрет отклонить до разбора бизнес-данных |
| Channel | Channel, Integration | Реестр привязок и возможностей | ResolveIntegration, Capabilities | Routing, Telegram → Channel | IntegrationRevoked → остановка отправок | Одна активная внешняя привязка на бота |
| Customer Identity | Customer, IdentityBinding | Проектный клиент, защищённый адрес | ResolveCustomer, ResolveRecipient | Ingress, Delivery → Customer Identity | BindingRevoked → отмена маршрута | Чужая привязка даёт отказ, ключ поиска разделён по интеграциям |
| Conversations | Ticket | Состояние и участники обращения | Open, Transition, RequireParticipant | Команды → Conversations → Workflow | TicketTransitioned → SLA, Notifications | Устаревшая версия даёт конфликт |
| Messages | Message | Запись содержания и последовательности | Append, ReadPage | Команды → Messages → Conversations | MessageAccepted → Routing | Уникальный seq внутри обращения |
| Routing | Delivery | План и исход внешней доставки | PlanDelivery, Settle | Команда отправки → Routing → Channel | MessageAccepted → попытка, DeliveryFailed → уведомление | Неизвестный исход удерживает повтор |
| Assignment | Assignment | Ответственный и выбор доступного оператора | Claim, Transfer | Команды → Assignment → Projects | AssignmentChanged → подписки | Одна активная запись на ticket |
| Workflow | Workflow, Execution | Проверка условий и переходов | Evaluate, Advance | Conversations → Workflow | TransitionApplied → SLA | Событие/версия потребляются один раз |
| SLA | SLAPolicy, Deadline | Срок по политике и календарю | Schedule, EvaluateDeadline | SLA → Jobs | TicketTransitioned → DeadlineDue | Старый таймер подавляется версией исполнения |
| Notifications | Notification | Выбор аудитории и безопасный шаблон | Prepare, Dispatch | Notifications → Routing | TicketTransitioned → NotificationReady | Повтор и отзыв доступа проверяются до выдачи |
| Files | Attachment | Безопасная производная файла и допуск | Reserve, Inspect, AuthorizeRead | Команды → Files | ScanPassed → Ready, истечение → Purge | Недоступный сканер удерживает карантин |
| Automation | Rule, RuleRun | Разрешённые реакции на доменное событие | EvaluateRule | Automation → Jobs | TicketTransitioned → типизированная команда | Лимит глубины и дедупликация запуска |
| Audit | AuditEvent | Доказательство чувствительного действия | Append, ReadScoped | Команды → Audit | SensitiveAction → защищённая копия | Ошибка обязательной записи отменяет команду |
| Retention | PurgeTask | Сроки и подтверждение удаления | PlanPurge, VerifyPurge | Retention → Jobs | PolicyChanged → пересчёт сроков | Повтор удаления безопасен, действующий запрет удаления проверяется |
| Jobs | Job, Inbox, Outbox | Аренда, повтор, дедупликация | Claim, Complete, Defer | Диспетчеры → Jobs | OutboxReady → вызов обработчика | Просроченный токен аренды не завершает работу |
| Webhooks | Subscription, WebhookAttempt | Исходящие подписки партнёров | Subscribe, Deliver, Rotate | Webhooks → Jobs | Разрешённое событие → подписанный envelope | Запрещённое назначение блокируется перед вызовом |
| Operations | HealthSnapshot | Готовность и технический статус | Live, Ready, Diagnose | Operations → порты инфраструктуры | Деградация → сигнал дежурному | Публичный ответ без данных проектов |
