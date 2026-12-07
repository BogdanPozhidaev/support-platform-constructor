# Support Platform Constructor

Платформа поддержки с изоляцией проектов, анонимными обращениями и панелью Web Admin. Backend использует Go и PostgreSQL, панель — React и TypeScript. Backend включает API, worker, scanner и отдельный мигратор. Контракт OpenAPI доступен на `/openapi.json`. [Архитектура](docs/10-architecture/README.md) · [Все материалы проекта](docs/README.md).

## Локальный запуск на Windows

Требуются Go 1.26.11 или совместимая более новая версия и Docker Compose. Выполните из корня проекта.

```powershell
powershell -NoProfile -File scripts/dev.ps1 setup
powershell -NoProfile -File scripts/dev.ps1 api
```

Запустите worker в отдельном терминале, а scanner — в ещё одном, если нужны проверенные вложения.

```powershell
powershell -NoProfile -File scripts/dev.ps1 worker
powershell -NoProfile -File scripts/dev.ps1 scanner
```

API слушает `http://127.0.0.1:8080`. Готовность проверяется по `/health/ready`. Mailpit доступен на `http://127.0.0.1:58025`. Локальный S3-совместимый контур использует SeaweedFS. Сценарий генерирует случайные пароли и хранит их в `.local/dev-secrets.xml` с защитой Windows DPAPI для текущего пользователя. Docker Compose публикует порты только на loopback. `scripts/dev.ps1 stop` останавливает локальные сервисы с сохранением томов. [SeaweedFS](https://github.com/seaweedfs/seaweedfs)

## Проверки

```powershell
go build ./...
go vet ./...
go test ./...
powershell -NoProfile -File scripts/test-postgres.ps1
```

Сценарий PostgreSQL поднимает временный контейнер с отдельной непривилегированной ролью. Для Windows с установленным PostgreSQL можно вместо контейнера использовать `scripts/test-native.ps1 -PostgresBin 'C:\Program Files\PostgreSQL\18\bin'`. Он запускает собственный временный кластер и проверяет запуск процесса API. При обычном `go test ./...` тесты, требующие внешнего стенда, помечаются как пропущенные.

- [Локальный и внешний контуры эксплуатации](docs/11-implementation/OPERATIONS.md)
- [Интеграция будущего фронтенда](docs/11-implementation/FRONTEND_INTEGRATION.md)
- [Решения по открытым вопросам](docs/11-implementation/DECISIONS.md)
- [Покрытие требований и проверки](docs/11-implementation/VERIFICATION.md)
- [Контракт REST API](api/openapi.json)
- [Web Admin](docs/12-frontend/README.md)
- [Подготовка pre-production и результаты приёмки](docs/15-pre-production/README.md)
