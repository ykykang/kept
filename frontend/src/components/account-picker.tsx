import { CheckIcon, ChevronDownIcon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useApp } from '@/lib/app-context'
import { ACC_TYPES, GROUPS, balances, groupAccounts } from '@/lib/calc'
import { baseCur, fmt } from '@/lib/format'
import { useT } from '@/lib/i18n'
import type { Account } from '@/lib/types'
import { ACC_STYLE } from '@/lib/theme'
import { cn } from '@/lib/utils'

/** Icon, name, subtitle and balance of one account. Shared by the collapsed summary and the list rows. */
function AccountLine({ a, balance, group }: { a: Account; balance: number; group?: boolean }) {
  const { t } = useT()
  const style = ACC_STYLE[a.type]
  const Icon = style.icon
  const foreign = (a.currency || 'IDR') !== baseCur()
  const sub = [group && t(GROUPS[ACC_TYPES[a.type].group]), t(ACC_TYPES[a.type].label), foreign && a.currency].filter(Boolean).join(' · ')
  return <>
    <span className={cn('flex size-8 shrink-0 items-center justify-center rounded-full', style.chip)}><Icon className="size-4" /></span>
    <span className="min-w-0 flex-1">
      <span className="block truncate text-sm font-medium">{a.name}</span>
      <span className="block truncate text-xs text-muted-foreground">{sub}</span>
    </span>
    <span className={cn('num shrink-0 text-sm', balance < 0 ? 'text-expense' : 'text-muted-foreground')}>{fmt(balance, a.currency)}</span>
  </>
}

const rowClass = 'flex w-full items-center gap-3 px-3 py-2 text-left outline-none transition-colors focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset'

/**
 * Pick an account. Collapsed it is one row (icon, name, parent group, balance); tapping it opens the list,
 * grouped by parent, and choosing a row closes it again.
 */
export function AccountPicker({ value, onChange, exclude, label }: {
  value: string; onChange: (id: string) => void; exclude?: string; label: string
}) {
  const { t } = useT()
  const { S } = useApp()
  const [open, setOpen] = useState(false)
  const bal = balances(S)
  const groups = groupAccounts(S.accounts.filter(a => a.id !== exclude))
  const list: Account[] = groups.flatMap(g => g.accounts) // arrow keys follow the displayed order
  const current = S.accounts.find(a => a.id === value)
  const sel = useRef<HTMLButtonElement>(null)

  // when opened, or when the arrows move the choice, keep the selected row focused and in view
  useEffect(() => {
    if (!open) return
    sel.current?.focus({ preventScroll: true })
    sel.current?.scrollIntoView({ block: 'nearest' })
  }, [open, value])

  const move = (dir: 1 | -1) => {
    const i = list.findIndex(a => a.id === value)
    const n = list[(i + dir + list.length) % list.length]
    if (n) onChange(n.id)
  }

  return (
    <div className="grid gap-1.5">
      <button type="button" aria-expanded={open} aria-label={label} onClick={() => setOpen(o => !o)}
        className={cn(rowClass, 'rounded-xl border bg-background hover:bg-muted/40 focus-visible:ring-inset', open && 'bg-muted/40')}>
        {current
          ? <AccountLine a={current} balance={bal[current.id] ?? 0} group />
          : <span className="flex-1 text-sm text-muted-foreground">{t('Pilih akun')}</span>}
        <ChevronDownIcon className={cn('size-4 shrink-0 text-muted-foreground transition-transform', open && 'rotate-180')} aria-hidden />
      </button>

      {open && (
        <div role="radiogroup" aria-label={label}
          onKeyDown={e => {
            if (e.key === 'ArrowDown' || e.key === 'ArrowRight') { e.preventDefault(); move(1) }
            else if (e.key === 'ArrowUp' || e.key === 'ArrowLeft') { e.preventDefault(); move(-1) }
            else if (e.key === 'Escape') { e.stopPropagation(); setOpen(false) } // close the list, not the dialog
          }}
          className="max-h-64 overflow-y-auto rounded-xl border animate-in fade-in slide-in-from-top-1 duration-150">
          {groups.map(g => (
            <div key={g.group} className="[&:not(:first-child)]:border-t">
              <div className="sticky top-0 z-10 flex items-center justify-between bg-background px-3 pt-2 pb-1 text-xs font-medium text-muted-foreground">
                <span>{t(g.label)}</span><span className="font-normal">{g.accounts.length}</span>
              </div>
              <div className="divide-y divide-border/60">
                {g.accounts.map(a => {
                  const on = a.id === value
                  return (
                    <button key={a.id} ref={on ? sel : undefined} type="button" role="radio" aria-checked={on}
                      tabIndex={on || (!value && a === list[0]) ? 0 : -1}
                      onClick={() => { onChange(a.id); setOpen(false) }}
                      className={cn(rowClass, on ? 'bg-muted' : 'hover:bg-muted/40')}>
                      <AccountLine a={a} balance={bal[a.id] ?? 0} />
                      <CheckIcon className={cn('size-4 shrink-0', on ? 'opacity-100' : 'opacity-0')} aria-hidden />
                    </button>
                  )
                })}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
