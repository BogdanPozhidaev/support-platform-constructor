import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './client'
import type { Data } from './client'

export type Project = Data<'permissions'>
export type Ticket = NonNullable<Data<'tickets'>['items']>[number]
export type Message = NonNullable<Data<'messages'>['items']>[number]
export const projectKey = (id: string) => ['project', id] as const
export function usePermissions(id: string) {
  return useQuery({
    queryKey: [...projectKey(id), 'permissions'],
    queryFn: ({ signal }) => api.request('permissions', { params: { project: id }, signal }),
    enabled: Boolean(id),
    staleTime: 0,
  })
}
export function useRefreshProject(id: string) {
  const cache = useQueryClient()
  return () => cache.invalidateQueries({ queryKey: projectKey(id) })
}
export const can = (project: Project, permission: string) => project.permissions.includes(permission)
