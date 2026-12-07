# Критерии приёмки

| Проверка | Статус и доказательство |
| --- | --- |
| Раздельные runtime-роли и RLS | VERIFIED для изолированного PostgreSQL. [Привилегии](PROCESS_PRIVILEGES.md) |
| Telegram-пауза, повторы и конкурентность | VERIFIED для синтетических updates в штатном HTTP handler. [Пауза](PAUSED_CONVERSATIONS.md) |
| TLS ingress, доверенный IP и CSP | PARTIALLY VERIFIED. Локальный HTTPS и подлинность цепочки проверены. Отдельная площадка и upstream firewall ожидаются. [Ingress](TRUSTED_INGRESS.md) |
| Реальные интеграции | См. результаты для каждого поставщика. [Интеграции](REAL_INTEGRATIONS.md) |
| Резервирование и восстановление | См. границы синтетического учения. [DR](DISASTER_RECOVERY.md) |
| Security regression | Локальные результаты и границы. [Регрессия](SECURITY_REGRESSION.md) |
| Нагрузочная приёмка | PARTIALLY VERIFIED при локальном smoke, production SLO не измерены. [Нагрузка](LOAD_TESTS.md) |
| Presigned URL | NOT APPLICABLE. Файлы выдаются через авторизованный API. |
| Выпуск | Условия перечислены в [отчёте](ACCEPTANCE_REPORT.md) и [реестре](OPEN_ISSUES.md). |
