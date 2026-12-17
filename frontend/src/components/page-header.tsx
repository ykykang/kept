import type { ReactNode } from 'react'
import { useT } from '@/lib/i18n'
/** Page title on the left, main action on the right (like Evaly). Optional description, small and gray. */
export function PageHeader({ title, description, actions }: { title: string; description?: string; actions?: ReactNode }) {
  const { t } = useT()
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div data-tour="page-title">
        <h1 className="text-2xl font-medium tracking-tight">{t(title)}</h1>
        {description && <p className="mt-1 text-sm text-muted-foreground">{t(description)}</p>}
      </div>
      {actions && <div data-tour="page-actions" className="flex items-center gap-2">{actions}</div>}
    </div>
  )
}
