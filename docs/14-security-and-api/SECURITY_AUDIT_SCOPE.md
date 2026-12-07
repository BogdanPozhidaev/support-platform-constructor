# Область и методика

Исходники API, worker, scanner и migrator, миграции, SQL и PostgreSQL RLS, React, OpenAPI, локальный Compose и эксплуатационные требования рассмотрены по границам доверия. Ревью маршрутов охватывает все 87 операций после изменений. API и браузерные проверки покрывают выбранные критические сценарии на изолированном PostgreSQL. [Матрица OpenAPI](OPENAPI_REVIEW.md) · [Проверки](SECURITY_VERIFICATION.md).

| Основа | Применение |
| --- | --- |
| STRIDE | Границы, активы, актёры и негативные условия в модели. |
| OWASP ASVS 5.0 | Выбор технических проверок сессий, доступа, валидации, файлов и API. |
| OWASP Top 10:2025 и API Security Top 10:2023 | Проверка зон доступа к объекту и операции, расхода ресурсов, интеграций и цепочки поставок. |
| NIST CSF 2.0 | Разделение технических мер, обнаружения, реагирования и восстановления. |
| NIST SP 800-63B-4 | Проверка исполнения пароля, TOTP, recovery, срока и отзыва сессий. |
| FIRST CVSS 4.0 | Оценка только при достаточном подтверждении предпосылок и последствий. |

[STRIDE](https://learn.microsoft.com/en-us/azure/security/develop/threat-modeling-tool-threats) · [ASVS](https://asvs.owasp.org/) · [OWASP Top 10](https://top10.owasp.org/2025/) · [OWASP API Security](https://owasp.org/projects/api-security-project) · [NIST CSF](https://www.nist.gov/cyberframework) · [NIST SP 800-63B-4](https://pages.nist.gov/800-63-4/sp800-63b.html) · [FIRST CVSS 4.0](https://www.first.org/cvss/v4.0/user-guide).

Техническая оценка относится к исходникам и стенду. Развёрнутый ingress, production IAM, внешние поставщики и восстановление находятся в отдельных контурах. Сопоставление со стандартами используется для выбора проверок. Формальная проверка соответствия и сертификация не проводились. [Остаточные риски](REMAINING_RISKS.md).
