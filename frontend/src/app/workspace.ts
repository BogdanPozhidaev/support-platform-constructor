import { useOutletContext } from 'react-router-dom'
import type { Project } from '../api/hooks'
export function useWorkspace() {
  return useOutletContext<Project>()
}
