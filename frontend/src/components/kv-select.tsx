import { Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from '@/components/ui/select'
import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'

export interface KvOption { value: string; label: string }
export interface KvGroup { label: string; options: KvOption[] }

/** Select sederhana (value string -> label) berbasis Base UI. `soft`: tanpa border, latar lembut. */
export function KvSelect({ value, onChange, options, groups, className, placeholder, disabled, soft }: {
  value: string; onChange: (v: string) => void
  options?: KvOption[]; groups?: KvGroup[]
  className?: string; placeholder?: string; disabled?: boolean; soft?: boolean
}) {
  const { t } = useT()
  const all = [...(options ?? []), ...(groups ?? []).flatMap(g => g.options)]
  return (
    <Select value={value} onValueChange={v => onChange(v == null ? '' : String(v))} items={all} disabled={disabled}>
      <SelectTrigger className={cn(
        className ?? 'w-full',
        soft && 'h-9 border-transparent bg-muted/70 font-medium hover:bg-muted dark:bg-muted dark:hover:bg-muted/80',
      )}>
        <SelectValue placeholder={placeholder ? t(placeholder) : placeholder} />
      </SelectTrigger>
      <SelectContent>
        {options?.map(o => <SelectItem key={o.value} value={o.value}>{t(o.label)}</SelectItem>)}
        {groups?.map(g => (
          <SelectGroup key={g.label}>
            <SelectLabel>{t(g.label)}</SelectLabel>
            {g.options.map(o => <SelectItem key={o.value} value={o.value}>{t(o.label)}</SelectItem>)}
          </SelectGroup>
        ))}
      </SelectContent>
    </Select>
  )
}
