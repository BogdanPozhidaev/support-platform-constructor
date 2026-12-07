import {
  Bell,
  Boxes,
  ChartNoAxesCombined,
  GitBranch,
  Inbox,
  LayoutDashboard,
  PlugZap,
  Settings,
  ShieldCheck,
  Users,
  UsersRound,
  Zap,
} from 'lucide-react'
import { can, type Project } from '../api/hooks'
export const sections = [
  {
    group: 'РАБОЧЕЕ ПРОСТРАНСТВО',
    items: [
      { path: '', label: 'Главная', icon: LayoutDashboard },
      { path: 'tickets', label: 'Обращения', icon: Inbox },
      { path: 'customers', label: 'Клиенты', icon: UsersRound },
      { path: 'team', label: 'Команда', icon: Users },
      { path: 'projects', label: 'Проекты', icon: Boxes },
      { path: 'analytics', label: 'Аналитика', icon: ChartNoAxesCombined },
    ],
  },
  {
    group: 'УПРАВЛЕНИЕ',
    items: [
      { path: 'automations', label: 'Автоматизации', icon: Zap },
      { path: 'workflow', label: 'Рабочие процессы', icon: GitBranch },
      { path: 'integrations', label: 'Интеграции', icon: PlugZap },
      { path: 'notifications', label: 'Уведомления', icon: Bell },
      { path: 'audit', label: 'Аудит и события', icon: ShieldCheck },
      { path: 'settings', label: 'Настройки', icon: Settings },
    ],
  },
]
export function allows(project: Project, path: string) {
  if (['audit', 'automations', 'integrations', 'settings'].includes(path))
    return project.role === 'owner'
  if (['tickets', 'customers', 'notifications'].includes(path)) return can(project, 'tickets.read')
  return true
}
