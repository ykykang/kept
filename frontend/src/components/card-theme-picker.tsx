import { CheckIcon } from 'lucide-react'
import { CARD_THEMES, type CardTheme } from '@/lib/card-themes'
import { cn } from '@/lib/utils'

/** Pilihan tema kartu sebagai kartu mini. */
export function ThemeGrid({ value, onChange, className }: { value: string; onChange: (id: string) => void; className?: string }) {
  return (
    <div className={cn('grid grid-cols-5 gap-2', className)}>
      {CARD_THEMES.map(th => (
        <button key={th.id} type="button" onClick={() => onChange(th.id)} title={th.label} aria-pressed={th.id === value}
          className={cn('relative aspect-[1.586/1] overflow-hidden rounded-md ring-1 ring-border transition-transform hover:scale-105', th.id === value && 'ring-2 ring-foreground')}
          style={{ background: th.bg }}>
          <span className="absolute inset-0" style={{ backgroundImage: th.art }} />
          {th.id === value && <CheckIcon className={cn('absolute top-1/2 left-1/2 size-4 -translate-x-1/2 -translate-y-1/2', th.light ? 'text-neutral-900' : 'text-white')} />}
        </button>
      ))}
    </div>
  )
}

/** Pratinjau kartu kecil untuk form. */
export function CardPreview({ theme, name, label }: { theme: CardTheme; name: string; label: string }) {
  const L = !!theme.light
  return (
    <div className={cn('relative flex aspect-[1.586/1] w-full max-w-60 flex-col justify-between overflow-hidden rounded-xl p-3.5 shadow-sm ring-1 ring-black/15 transition-all duration-300', L ? 'text-neutral-900' : 'text-white')}
      style={{ background: theme.bg }}>
      <div aria-hidden className="absolute inset-0" style={{ backgroundImage: theme.art }} />
      <div aria-hidden className={cn('absolute inset-0 bg-gradient-to-br via-transparent to-transparent', L ? 'from-white/55' : 'from-white/[0.14]')} />
      <div className="relative">
        <div className="truncate text-sm font-semibold tracking-wide uppercase">{name || 'Nama akun'}</div>
        <div className="text-[9px] tracking-[0.18em] uppercase opacity-60">{label}</div>
      </div>
      <div className="relative flex items-center gap-2">
        <span aria-hidden className={cn('block h-6 w-8 rounded-[5px] border border-black/25 bg-gradient-to-br', theme.chip)} />
        <span className="font-mono text-[11px] tracking-[0.14em] opacity-80">•••• •••• ••••</span>
      </div>
    </div>
  )
}
