import type { ReactNode } from 'react'
import { SegmentedTabs } from './SegmentedTabs'
import '../../../styles/training-system.css'

interface TrainingPageShellProps {
  title?: string
  subtitle?: string
  children: ReactNode
  actionBar?: ReactNode
  spacious?: boolean
}

export function TrainingPageShell({
  children,
  actionBar,
}: TrainingPageShellProps) {
  return (
    <div className="training-console-page">
      <div>
        {actionBar && <div className="mb-3 flex items-center justify-end gap-3">{actionBar}</div>}
        <SegmentedTabs />
        {children}
      </div>
    </div>
  )
}
