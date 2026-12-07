import { createContext, useContext, useLayoutEffect, useState, type ReactNode } from 'react'
import * as Menu from '@radix-ui/react-dropdown-menu'
import { Check, Monitor, Moon, Sun } from 'lucide-react'
import { Button } from '../shared/ui'

export type Theme = 'light' | 'dark' | 'system'
const options = [
  ['light', 'Светлая', Sun],
  ['dark', 'Тёмная', Moon],
  ['system', 'Системная', Monitor],
] as const
const Context = createContext<{ mode: Theme; change: (mode: Theme) => void }>({
  mode: 'system',
  change: () => {},
})
export function ThemeProvider({ children }: { children: ReactNode }) {
  const [mode, change] = useState<Theme>(() => {
    try {
      const saved = localStorage.getItem('support-theme')
      return saved === 'light' || saved === 'dark' ? saved : 'system'
    } catch {
      return 'system'
    }
  })
  useLayoutEffect(() => {
    const media = matchMedia('(prefers-color-scheme: dark)')
    const update = () => {
      document.documentElement.dataset.theme =
        mode === 'dark' || (mode === 'system' && media.matches) ? 'dark' : 'light'
    }
    update()
    media.addEventListener('change', update)
    try {
      localStorage.setItem('support-theme', mode)
    } catch {}
    return () => media.removeEventListener('change', update)
  }, [mode])
  return <Context.Provider value={{ mode, change }}>{children}</Context.Provider>
}
export function ThemeMenu() {
  const { mode, change } = useContext(Context)
  const Icon = options.find(([value]) => mode === value)?.[2] ?? Monitor
  return (
    <Menu.Root>
      <Menu.Trigger asChild>
        <Button size="icon" variant="ghost" aria-label="Тема оформления" title="Тема оформления">
          <Icon size={18} />
        </Button>
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Content className="menu" align="end" sideOffset={7}>
          <Menu.Label>Оформление</Menu.Label>
          <Menu.RadioGroup value={mode} onValueChange={(v) => change(v as Theme)}>
            {options.map(([value, label, ItemIcon]) => (
              <Menu.RadioItem className="menu-item" key={value} value={value}>
                <ItemIcon size={16} />
                {label}
                <Menu.ItemIndicator className="menu-check">
                  <Check size={15} />
                </Menu.ItemIndicator>
              </Menu.RadioItem>
            ))}
          </Menu.RadioGroup>
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  )
}
