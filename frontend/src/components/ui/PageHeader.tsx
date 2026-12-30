import { clsx } from 'clsx'
import type { ReactNode } from 'react'

export interface PageHeaderProps {
  title: string
  subtitle?: string
  action?: ReactNode
  className?: string
}

export function PageHeader({
  title,
  subtitle,
  action,
  className,
}: PageHeaderProps) {
  return (
    <header className={clsx('ls-page-title', className)}>
      <div>
        <h1>{title}</h1>
        {subtitle && <p className="ls-subtitle">{subtitle}</p>}
      </div>
      {action && <div className="ls-title-action">{action}</div>}
    </header>
  )
}
