# Web Admin Support Platform

Панель находится в [frontend](../../frontend/package.json) и использует действующий REST API. Требуется Node.js 24. Запустите Go API по [инструкции backend](../../README.md), затем выполните команды в каталоге `frontend`.

```powershell
npm ci
npm run dev
```

Откройте `http://127.0.0.1:5173`. Vite проксирует `/v1`, `/health` и `/openapi.json` на `http://127.0.0.1:8080`. Для другого адреса задайте `BACKEND_PROXY_TARGET` в окружении запуска Vite. В production отдавайте содержимое `frontend/dist` через HTTPS. Для маршрутов панели включите SPA fallback на `index.html`, а API-маршруты направьте на Go. Для отдельного origin используйте `VITE_API_BASE` на этапе сборки и задайте точный `WEB_ORIGIN` на backend. [Проксирование Vite](https://vite.dev/config/server-options#server-proxy)

## Проверки

```powershell
npm run generate:api
npm run build
npm test
npx playwright install chromium
npm run test:e2e
powershell -NoProfile -File scripts/test-live.ps1
```

Браузерный сценарий с Go API использует локальную установку PostgreSQL 18 или путь `-PostgresBin` к совместимому PostgreSQL. Скрипт создаёт временный кластер и синтетическую почту. Для обычных браузерных тестов сетевые ответы изолированы в Playwright. Рабочая сборка использует реальные маршруты.

- [Архитектура](FRONTEND_ARCHITECTURE.md)
- [Дизайн-система](DESIGN_SYSTEM.md)
- [Компоненты](COMPONENTS.md)
- [API и недостающие данные](API_INTEGRATION.md)
- [Маршруты и доступ](ROUTES.md)
- [Статус и результаты](IMPLEMENTATION_STATUS.md)
