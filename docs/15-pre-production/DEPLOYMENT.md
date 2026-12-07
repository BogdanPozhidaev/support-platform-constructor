# Развёртывание pre-production

Dev использует deploy/compose.yaml и локальные секреты. Тестовый стенд создаётся тестовыми скриптами с временными БД и уникальными именами сервисов. Pre-production используется с APP_ENV=preproduction. Этот режим требует verify-full PostgreSQL, HTTPS ingress, приватное S3 с TLS, SMTP с STARTTLS и отдельные LOGIN-роли. Production требует выделенных внешних зависимостей и проверки критериев приёмки.

## Подготовка

1. Создать выделенную PostgreSQL БД, миграционную учётную запись и отдельные runtime LOGIN-роли. После миграции назначить support_api, support_worker, support_scanner соответственно. Для TLS передать sslrootcert=/run/config/ca.pem в DSN. Доступ к БД ограничить сетью приложения.
2. Создать приватный bucket, включить Block Public Access или эквивалент и выдать три учётные записи по шаблонам. Подставить имя своей тестовой корзины вместо BUCKET. SMTP и ClamAV использовать в отдельном доверенном контуре. ClamAV не публиковать в Интернет.
3. Передать настройки из secret manager по шаблону preproduction.env.example. Для ingress смонтировать сертификат и ключ с правом чтения только для UID контейнера. Использовать DNS-имя из сертификата в PP_PUBLIC_URL. Закрепить доверенные CIDR внешнего прокси.
4. Выполнить локальную проверку структуры Compose, собрать образ, запустить миграцию и развёртывание. Не выводить полностью развёрнутую конфигурацию с подставленными секретами. Проверить readiness и убедиться, что наружу опубликован только TLS.

```powershell
docker compose -f deploy/compose.preproduction.yaml config --quiet
docker compose -f deploy/compose.preproduction.yaml build ingress
docker compose -f deploy/compose.preproduction.yaml up -d
```

Контейнеры приложения запускаются с UID 65532, без capability, с read-only rootfs, ограничениями CPU, памяти/PID и ротацией логов. Остановка обрабатывается сигналами и ограниченными таймаутами. Readiness проверяет PostgreSQL с API. Подключение S3, ClamAV, SMTP и backlog проверяются интеграционными сценариями и диагностикой, а не только HTTP liveness. Внешние зависимости используют отдельные volumes и процедуры сопровождения их владельца. Теги базовых образов перед выпуском закрепляются digest в контуре поставки.

Фактически собран образ support-platform-preproduction:local и проверен Compose config --quiet с синтетическими подстановками. В WSL запущен контейнер ingress с временным сертификатом. Проверены HTTPS, CSP, маршрут SPA и UID 65532. Полный Compose с внешними зависимостями площадки не запускался. [Тест контейнера](../../scripts/test-ingress-image.sh).

[Compose](../../deploy/compose.preproduction.yaml) · [Dockerfile](../../deploy/Dockerfile) · [Среда](../../deploy/preproduction.env.example) · [Привилегии](PROCESS_PRIVILEGES.md).
