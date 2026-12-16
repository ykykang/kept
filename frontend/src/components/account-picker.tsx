import { CheckIcon } from 'lucide-react'
import { useEffect, useRef } from 'react'
import { useApp } from '@/lib/app-context'
import { ACC_TYPES, balances } from '@/lib/calc'
import { defaultTheme, themeById, useCardThemes } from '@/lib/card-themes'
import { fmt } from '@/lib/format'
import { useT } from '@/lib/i18n'
import type { Account } from '@/lib/types'
import { cn } from '@/lib/utils'

/** Pilih akun lewat kartu mini yang bisa digeser, lengkap dengan saldo. Pengganti select. */
export function AccountPicker({ value, onChange, exclude, label }: {
  value: string; onChange: (id: string) => void; exclude?: string; label: string
}) {
  const { t } = useT()
  const { S, user } = useApp()
  const [themes] = useCardThemes(user?.id)
  const bal = balances(S)
  const list: Account[] = S.accounts.filter(a => a.id !== exclude)
  const sel = useRef<HTMLButtonElement>(null)
  const box = useRef<HTMLDivElement>(null)

  // geser agar kartu terpilih terlihat
  useEffect(() => {
    const el = sel.current, c = box.current
    if (!el || !c) return
    c.scrollTo({ left: el.offsetLeft - c.clientWidth / 2 + el.clientWidth / 2, behavior: 'smooth' })
  }, [value])

  const move = (dir: 1 | -1) => {
    const i = list.findIndex(a => a.id === value)
    const n = list[(i + dir + list.length) % list.length]
    if (n) onChange(n.id)
  }

  return (
    <div ref={box} role="radiogroup" aria-label={label}
      onKeyDown={e => { if (e.key === 'ArrowRight' || e.key === 'ArrowDown') { e.preventDefault(); move(1) } else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') { e.preventDefault(); move(-1) } }}
      className="flex snap-x snap-mandatory gap-2.5 overflow-x-auto px-1 pt-1 pb-3 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      {list.map(a => {
        const th = themeById(themes[a.id]) ?? defaultTheme(a.id, a.type)
        const L = !!th.light, on = a.id === value
        const b = bal[a.id] ?? 0
        return (
          <button key={a.id} ref={on ? sel : undefined} type="button" role="radio" aria-checked={on} tabIndex={on || (!value && a === list[0]) ? 0 : -1} onClick={() => onChange(a.id)}
            style={{ background: th.bg }}
            className={cn('relative flex aspect-[1.586/1] w-36 shrink-0 snap-center flex-col justify-between overflow-hidden rounded-xl p-3 text-left shadow-sm ring-1 ring-black/10 transition-all duration-200 outline-none focus-visible:ring-2 focus-visible:ring-ring',
              L ? 'text-neutral-900' : 'text-white',
              on ? 'scale-100 ring-2 ring-foreground ring-offset-2 ring-offset-background' : 'scale-[0.94] opacity-70 hover:opacity-100')}>
            <span aria-hidden className="absolute inset-0" style={{ backgroundImage: th.art }} />
            <span aria-hidden className={cn('absolute inset-0 bg-gradient-to-br via-transparent to-transparent', L ? 'from-white/55' : 'from-white/[0.14]')} />
            <span className="relative flex items-start justify-between gap-1">
              <span className="min-w-0">
                <span className="block truncate text-xs font-semibold tracking-wide uppercase">{a.name}</span>
                <span className="block text-[9px] tracking-[0.14em] uppercase opacity-60">{t(ACC_TYPES[a.type].label)}</span>
              </span>
              {on && <span className={cn('flex size-4 shrink-0 items-center justify-center rounded-full', L ? 'bg-neutral-900 text-white' : 'bg-white text-neutral-900')}><CheckIcon className="size-3" /></span>}
            </span>
            <span className="relative">
              <span className="block text-[9px] opacity-60">{t('Saldo')}</span>
              <span className={cn('num block truncate text-sm font-semibold', b < 0 && (L ? 'text-red-700' : 'text-rose-200'))}>{fmt(b, a.currency)}</span>
            </span>
          </button>
        )
      })}
    </div>
  )
}
