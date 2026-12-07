import type { Ticket } from '../../api/hooks'

export const priorities: Record<Ticket['priority'], string> = {
  low: 'Низкий',
  normal: 'Обычный',
  high: 'Высокий',
  urgent: 'Срочный',
}

export function PriorityOptions() {
  return Object.entries(priorities).map(([value, label]) => (
    <option value={value} key={value}>
      {label}
    </option>
  ))
}
