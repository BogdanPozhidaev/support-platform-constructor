export const stateLabels: Record<string, string> = {
  created: 'Новое',
  assigned: 'Назначено',
  working: 'В работе',
  paused: 'На паузе',
  closed: 'Закрыто',
  active: 'Активно',
  pending: 'Ожидает',
  expired: 'Истекло',
  revoked: 'Отозвано',
  used: 'Принято',
  issued: 'Отправлено',
  accepted: 'Принято',
  cancelled: 'Отменено',
  queued: 'В очереди',
  retry: 'Повтор',
  sending: 'Отправляется',
  delivered: 'Доставлено',
  unknown: 'Исход неизвестен',
  failed: 'Не доставлено',
  configuring: 'Настраивается',
  disabled: 'Отключено',
  quarantine: 'На проверке',
  ready: 'Готово',
  rejected: 'Отклонено',
  deleted: 'Удалено',
  local: 'Внутреннее',
}
export const roles: Record<string, string> = {
  owner: 'Владелец',
  moderator: 'Модератор',
  operator: 'Оператор',
}
export const presets: Record<string, string> = {
  anonymous: 'Анонимная поддержка',
  standard: 'Стандартная поддержка',
  custom: 'Пользовательская настройка',
}
export const eventLabels: Record<string, string> = {
  'ticket.created': 'Создано обращение',
  'ticket.claimed': 'Обращение принято',
  'ticket.transition': 'Изменён статус',
  'ticket.assign': 'Изменено назначение',
  'ticket.editTicket': 'Обновлены параметры обращения',
  'message.note': 'Добавлена заметка',
  'message.reply': 'Отправлен ответ',
  sla_due: 'Наступил срок SLA',
  'project.created': 'Создан проект',
  'invite.issued': 'Отправлено приглашение',
  'invite.redeemed': 'Принято приглашение',
  'membership.activated': 'Активирован участник',
  'ownership.offer': 'Предложена передача владения',
  'ownership.accept': 'Владение передано',
  'ownership.cancel': 'Передача отменена',
  'export.requested': 'Запрошен экспорт',
  'export.read': 'Получен экспорт',
  'attachment.read': 'Скачано вложение',
  editProject: 'Изменён проект',
  publish: 'Опубликована конфигурация',
  revokeInvite: 'Отозвано приглашение',
  'automation.rule_published': 'Опубликовано правило автоматизации',
  automation: 'Изменено распределение',
  retention: 'Изменены сроки хранения',
  setWorkflow: 'Опубликован workflow',
  sla: 'Изменён SLA',
  channel: 'Подключён Telegram',
  rotateChannel: 'Обновлён токен Telegram',
  disableChannel: 'Telegram отключён',
}
export const labelState = (state: string) => stateLabels[state] ?? 'Неизвестный статус'
export const labelEvent = (action: string) =>
  eventLabels[action] ?? (action.startsWith('automation:') ? 'Сработало правило' : 'Изменение в проекте')
export const short = (id: string) => id.slice(0, 8).toUpperCase()
export const date = (value: string) => {
  const result = new Date(value)
  return Number.isNaN(result.getTime())
    ? '—'
    : new Intl.DateTimeFormat('ru', { dateStyle: 'medium', timeStyle: 'short' }).format(result)
}
