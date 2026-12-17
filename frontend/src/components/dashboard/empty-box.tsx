import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { useT } from '@/lib/i18n'

/** Evaly-style empty state: gray tile, title, description, action. */
export function EmptyBox({ icon: Icon, title, description, children, className = 'py-16' }: {
  icon: LucideIcon; title: string; description: string; children?: ReactNode; className?: string
}) {
  const { t } = useT()
  return (
    <div className={`flex flex-col items-center gap-2 rounded-xl border border-dashed bg-card px-6 text-center ${className}`}>
      <span className="mb-2 flex size-12 items-center justify-center rounded-xl bg-muted text-muted-foreground"><Icon className="size-5" /></span>
      <p className="font-medium">{t(title)}</p>
      <p className="max-w-sm text-sm text-muted-foreground">{t(description)}</p>
      {children && <div className="mt-3">{children}</div>}
    </div>
  )
}
