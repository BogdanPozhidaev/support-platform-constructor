# Компоненты

| Компонент | Назначение |
| --- | --- |
| Shell, ProjectSwitch, Profile | Боковая и верхняя панели, контекст проекта, меню пользователя и выход |
| ThemeMenu | Три режима через меню Radix и системный media query |
| Button, Field, Panel, Status | Переиспользуемые локальные компоненты на основе подхода shadcn/ui, Radix, Tailwind и CVA |
| Modal, Confirm, NavigationGuard | Управляемые диалоги с фокусом, подтверждение опасных действий и предупреждение при уходе с черновиком |
| Loading, Empty, Problem | Состояния загрузки, отсутствия данных и безопасной ошибки |
| TicketCharts | Колонки по состояниям и кольцо доли закрытых на Recharts |
| Composer, TicketDetails | Сообщения, заметки, защита от повторной отправки, карантин JPEG и история |
| ConfigForm, Retention, RuleForm | Серверные версии, проверяемые условия и подтверждение изменений |

Оболочка и поля оформлены локально, поэтому их токены можно менять в репозитории. Действия возвращают объяснение ошибки рядом с формой, успех — через toast. React Router блокирует навигацию из несохранённых настроек, редактора переходов и черновика сообщения. [Компонентный слой](../../frontend/src/shared/ui.tsx) · [shadcn/ui](https://ui.shadcn.com/docs/installation/vite) · [Recharts](https://recharts.github.io/en-US/api/ResponsiveContainer/)
