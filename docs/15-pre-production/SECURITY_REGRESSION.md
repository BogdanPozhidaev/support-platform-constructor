# Защитные регрессии

Проверки сопоставлены с STRIDE, ASVS, OWASP Top 10 и API Security Top 10. Источники и критерии сохраняются из методики предыдущего аудита. Это проверка контролей приложения на синтетических данных. [Методика](../14-security-and-api/SECURITY_AUDIT_SCOPE.md) · [Модель угроз](../14-security-and-api/THREAT_MODEL.md).

| Область | Проверки |
| --- | --- |
| ISO-01–03 | Реальные PostgreSQL, FORCE RLS, отсутствие контекста и скрещивание проектов, межпроектные IDs и scoped операции. Режимы доступа API, worker/scanner, отзыв прав, rollback и повторное использование соединения. |
| IAM-01–04, INV-01, OWN-01 | Приглашение, отзыв, TTL, повтор, TOTP, recovery, ротация refresh, выход и конкурентная передача. Длительное восстановление требует fence и сверки независимых отзывов. |
| PRV-01–03 и AUD-01 | API, поиск, экспорт, журнал и уведомления проверены синтетическими маркерами. Утрата messages.read закрывает поиск по телу. Браузер выводит сообщение с HTML-подобным текстом как текст. |
| API-01–03 | Чистка Forwarded/XFF на реальном локальном HTTPS, конфигурация доверенной сети, rate limits PostgreSQL, точный Origin без cookie credentials, CORS и проверка типизированных маршрутов. |
| FIL-01–03 | Карантин, отказ до worker, очистка JPEG, отказ межпроектной выдачи и отсутствие fail-open при ошибке ClamAV. |
| MSG-01 и интеграции | Входящий паузный inbox хранит повторы и разные события атомарно. У webhook подписывается event ID в теле. Получатель проверяет HMAC, дедупликацию и отсутствие перенаправления. |
| IR-01 и цепочка поставок | Тестовый restore, сверка аудита и ревокации. Go vet, govulncheck, npm audit, редактированный Gitleaks на исходниках. |

Базовые команды запускаются из корня проекта:

```powershell
go build ./...
go vet ./...
$env:SUPPORT_TEST_LOAD_SMOKE='1'
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/test-real-services.ps1 -RestoreDrill
govulncheck ./...
npm --prefix frontend audit
```

Без внешних локальных контейнеров использовать scripts/test-native.ps1 -UpgradeFrom8 -RestoreDrill. Браузерную проверку выполнять после npm run build из frontend. Одна команда запускает изолированные контракты, вторая поднимает Go API и worker.

```powershell
npm test
$env:SUPPORT_WEB_PREVIEW='1'
npm run test:e2e -- e2e/workspace.spec.ts
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/test-live.ps1
```

[Итоговые количества и границы](ACCEPTANCE_REPORT.md) · [Проверки ролей](../../tests/process_privileges_test.go) · [Интеграции](REAL_INTEGRATIONS.md).

На Windows Docker Engine из WSL использовался для изолированных SeaweedFS, ClamAV и Mailpit. Контейнер ingress проверялся отдельно командой из корня проекта.

```powershell
wsl -d Ubuntu --cd /mnt/c/support-platform-constructor -- bash scripts/test-ingress-image.sh
```
