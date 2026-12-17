import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'

/** Evaly-style segmented control: gray container, active item white with a border. */
export function Segmented<T extends string>({ value, onChange, options, className }: {
  value: T; onChange: (v: T) => void; options: { value: T; label: string }[]; className?: string
}) {
  const { t } = useT()
  return (
    <div className={cn('inline-flex items-center gap-1 rounded-lg bg-muted p-1', className)}>
      {options.map(o => (
        <button
          key={o.value}
          type="button"
          onClick={() => onChange(o.value)}
          className={cn(
            'rounded-md border px-3 py-1 text-sm font-medium transition-colors',
            value === o.value ? 'border-foreground/70 bg-background text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground',
          )}
        >
          {t(o.label)}
        </button>
      ))}
    </div>
  )
}
