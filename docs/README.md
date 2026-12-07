# Спецификация Support Platform Constructor

Подготовлена продуктовая спецификация по приложенному дополнению. Рабочий каталог был пуст, поэтому структура документации заведена с нуля. Нумерация из дополнения сохранена для разделов безопасности, разработки и legacy. Для требований и пресетов выбраны разделы 02 и 03. Текст дополнения заканчивается незавершённой фразой о трассировке; в реестре добавлены ссылки на предметное требование и проверку, не зависящую от реализации.

## Требования и пресет

- [Функциональные требования](02-requirements/FUNCTIONAL_REQUIREMENTS.md)
- [Нефункциональные требования](02-requirements/NON_FUNCTIONAL_REQUIREMENTS.md)
- [Требования к API](02-requirements/API_REQUIREMENTS.md)
- [Движок конфигурации](02-requirements/CONFIGURATION_ENGINE.md)
- [Пресет Anonymous Support](03-presets/ANONYMOUS_SUPPORT_PRESET.md)

## Безопасность

- [Реестр требований и глобальная приёмка](05-security/SECURITY_REQUIREMENTS.md)
- [Модель угроз STRIDE](05-security/THREAT_MODEL.md)
- [Контроль доступа](05-security/ACCESS_CONTROL.md)
- [Изоляция проектов](05-security/PROJECT_ISOLATION.md)
- [Приватность и личность](05-security/PRIVACY_MODEL.md)
- [Приглашения и передача владения](05-security/INVITATION_REQUIREMENTS.md)
- [Онбординг и аккаунт](05-security/ONBOARDING_REQUIREMENTS.md)
- [Безопасность API](05-security/API_SECURITY.md)
- [Криптография и секреты](05-security/CRYPTOGRAPHY_AND_SECRET_MANAGEMENT.md)
- [Безопасность файлов](05-security/FILE_SECURITY.md)
- [Аудит и реагирование](05-security/INCIDENT_RESPONSE.md)

## Проверки

- [Стратегия тестирования](08-development/TESTING_STRATEGY.md)
- [Проверки безопасности](08-development/SECURITY_TESTING.md)

## Legacy

- [Обзор](09-legacy-analysis/LEGACY_SYSTEM_OVERVIEW.md)
- [Архитектура](09-legacy-analysis/LEGACY_ARCHITECTURE_ANALYSIS.md)
- [Доменная модель](09-legacy-analysis/LEGACY_DOMAIN_MODEL.md)
- [Правила домена](09-legacy-analysis/LEGACY_DOMAIN_RULES.md)
- [Анонимный сценарий](09-legacy-analysis/LEGACY_ANONYMOUS_WORKFLOW.md)
- [Маршрутизация](09-legacy-analysis/LEGACY_MESSAGE_ROUTING.md)
- [Приватность](09-legacy-analysis/LEGACY_PRIVACY_MODEL.md)
- [Безопасность](09-legacy-analysis/LEGACY_SECURITY_ANALYSIS.md)
- [Технический долг](09-legacy-analysis/LEGACY_TECHNICAL_DEBT.md)
- [Оценка переноса](09-legacy-analysis/LEGACY_REUSE_ASSESSMENT.md)
- [Условия миграции](09-legacy-analysis/LEGACY_MIGRATION_NOTES.md)

## Целевая архитектура

[Второй этап: архитектура, решения и review](10-architecture/README.md).

## Реализация backend

- [Запуск и проверка](../README.md)
- [Подключение будущего Web Admin](11-implementation/FRONTEND_INTEGRATION.md)
- [Эксплуатация и интеграции](11-implementation/OPERATIONS.md)
- [Решения реализации](11-implementation/DECISIONS.md)
- [Покрытие критериев](11-implementation/VERIFICATION.md)

## Web Admin

- [Запуск, архитектура и дизайн-система](12-frontend/README.md)
- [Подключённые операции и недостающие API](12-frontend/API_INTEGRATION.md)
- [Статус реализации](12-frontend/IMPLEMENTATION_STATUS.md)

## Интеграционная приёмка

- [Материалы QA](13-qa/README.md)
- [Итоговый отчёт](13-qa/ACCEPTANCE_REPORT.md)

## Безопасность и полнота API

- [Материалы аудита и контрактов](14-security-and-api/README.md)
- [Итог аудита](14-security-and-api/ACCEPTANCE_REPORT.md)

## Pre-production

- [Материалы этапов 4–5](15-pre-production/README.md)
- [Итоговая приёмка](15-pre-production/ACCEPTANCE_REPORT.md)
