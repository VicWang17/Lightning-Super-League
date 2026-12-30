import { NavLink } from 'react-router-dom'
import { clsx } from 'clsx'

export interface RouteTab {
  path: string
  label: string
}

export interface StateTab {
  value: string
  label: string
}

export type SegmentedTab = RouteTab | StateTab

interface RouteModeProps {
  tabs: RouteTab[]
  mode: 'route'
}

interface StateModeProps {
  tabs: StateTab[]
  mode?: 'state'
  value?: string
  onChange?: (value: string) => void
}

export type SegmentedTabsProps = RouteModeProps | StateModeProps

export function SegmentedTabs(props: SegmentedTabsProps) {
  const { tabs, mode } = props

  const base = 'ls-tab'
  const inactive = ''
  const active = 'is-current'

  return (
    <nav className="ls-tabs" aria-label="页面导航">
      {tabs.map((tab) => {
        if (mode === 'route') {
          const routeTab = tab as RouteTab
          return (
            <NavLink
              key={routeTab.path}
              to={routeTab.path}
              className={({ isActive }) => clsx(base, isActive ? active : inactive)}
            >
              {routeTab.label}
            </NavLink>
          )
        }

        const stateTab = tab as StateTab
        const isActive =
          'value' in props ? props.value === stateTab.value : false

        return (
          <button
            key={stateTab.value}
            type="button"
            className={clsx(base, isActive ? active : inactive)}
            onClick={() =>
              'onChange' in props && props.onChange?.(stateTab.value)
            }
          >
            {stateTab.label}
          </button>
        )
      })}
    </nav>
  )
}
