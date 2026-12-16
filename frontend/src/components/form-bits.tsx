import { useState, type ReactNode, type Ref } from 'react'
import { ChevronDownIcon } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useT } from '@/lib/i18n'
import { baseCur, curDec, curSymbol } from '@/lib/format'

/** Kelas DialogContent: bottom-sheet di mobile, dialog tengah di layar lebar. Scroll di dalam. */
export const sheetContentClass =
  'top-auto bottom-0 left-0 max-h-[92svh] max-w-none grid-cols-[minmax(0,1fr)] overflow-x-hidden translate-x-0 translate-y-0 gap-5 overflow-y-auto rounded-t-3xl rounded-b-none p-5 pb-[calc(1.25rem+env(safe-area-inset-bottom))] ' +
  'sm:top-1/2 sm:bottom-auto sm:left-1/2 sm:max-w-md sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-3xl sm:pb-5'

/** Label field: teks kecil abu di atas input. */
export function FieldLabel({ children, htmlFor, hint }: { children: ReactNode; htmlFor?: string; hint?: string }) {
  return (
    <label htmlFor={htmlFor} className="flex items-baseline gap-1.5 text-sm text-muted-foreground">
      {children}
      {hint && <span className="text-xs opacity-80">· {hint}</span>}
    </label>
  )
}

/** Chip pilihan netral (outline); terpilih = latar foreground. */
export function Chip({ active, onClick, children, className }: {
  active?: boolean; onClick: () => void; children: ReactNode; className?: string
}) {
  return (
    <button
      type="button" aria-pressed={!!active} onClick={onClick}
      className={cn(
        'inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border px-3 text-sm font-medium transition-colors outline-none focus-visible:ring-3 focus-visible:ring-ring/50 [&_svg:not([class*="size-"])]:size-3.5',
        active ? 'border-foreground bg-foreground text-background' : 'border-border bg-background text-foreground hover:bg-muted',
        className,
      )}
    >
      {children}
    </button>
  )
}

const digitsOnly = (s: string) => s.replace(/\D/g, '')
/** "1234567" -> "1.234.567" (negatif didukung). */
export const groupDigits = (s: string) => {
  const neg = s.startsWith('-')
  const d = digitsOnly(s)
  if (!d) return neg ? '-' : ''
  return (neg ? '-' : '') + d.replace(/\B(?=(\d{3})+(?!\d))/g, '.')
}

/** Nilai string ("1234.5") -> tampilan "1.234,5". Desimal hanya untuk mata uang yang memakainya. */
const showMoney = (v: string) => {
  const [int, dec] = v.split('.')
  const g = groupDigits(int)
  return dec === undefined ? g : (g || '0') + ',' + dec
}

/** Input nominal: tampil berformat ribuan; nilai (string) hanya angka, titik desimal, dan awalan '-' bila boleh. */
export function MoneyInput({ value, onChange, id, big, allowNegative, className, inputRef, autoFocus, placeholder = '0', cur = baseCur() }: {
  value: string; onChange: (v: string) => void; id?: string; big?: boolean; allowNegative?: boolean
  className?: string; inputRef?: Ref<HTMLInputElement>; autoFocus?: boolean; placeholder?: string
  /** mata uang (default: mata uang dasar) */ cur?: string
}) {
  const dec = curDec(cur)
  const handle = (raw: string) => {
    const neg = allowNegative && raw.includes('-')
    let out = ''
    if (dec > 0) {
      // koma = desimal; titik di akhir ketikan juga desimal (titik lain adalah pemisah ribuan)
      let i = raw.indexOf(',')
      if (i < 0 && raw.endsWith('.')) i = raw.length - 1
      if (i >= 0) out = digitsOnly(raw.slice(0, i)).slice(0, 13) + '.' + digitsOnly(raw.slice(i + 1)).slice(0, dec)
      else out = digitsOnly(raw).slice(0, 13)
    } else out = digitsOnly(raw).slice(0, 13)
    onChange((neg ? '-' : '') + out)
  }
  return (
    <div className={cn('flex items-baseline gap-2', big ? '' : 'h-9 items-center rounded-lg border bg-transparent px-3')}>
      <span className={cn('font-medium text-muted-foreground', big ? 'text-xl' : 'text-sm')}>{curSymbol(cur)}</span>
      <input
        id={id} ref={inputRef} autoFocus={autoFocus}
        inputMode={allowNegative ? 'text' : dec > 0 ? 'decimal' : 'numeric'} autoComplete="off"
        value={(value.startsWith('-') ? '-' : '') + showMoney(value.replace('-', ''))} onChange={e => handle(e.target.value)} placeholder={placeholder}
        className={cn(
          'num w-0 min-w-0 flex-1 bg-transparent outline-none placeholder:text-muted-foreground/40',
          big ? 'text-4xl font-medium tracking-tight' : 'text-sm font-medium',
          className,
        )}
      />
    </div>
  )
}

/** Bagian "Opsi lainnya": tertutup default (atau defaultOpen). Boleh dikontrol lewat open/onOpenChange. */
export function MoreOptions({ label = 'Opsi lainnya', defaultOpen = false, open: openProp, onOpenChange, children }: {
  label?: string; defaultOpen?: boolean; open?: boolean; onOpenChange?: (o: boolean) => void; children: ReactNode
}) {
  const { t } = useT()
  const [inner, setInner] = useState(defaultOpen)
  const open = openProp ?? inner
  const set = (o: boolean) => { setInner(o); onOpenChange?.(o) }
  return (
    <div className="grid gap-5">
      <button
        type="button" aria-expanded={open} onClick={() => set(!open)}
        className="inline-flex w-fit items-center gap-1 rounded-md text-xs text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50"
      >
        {t(label)}
        <ChevronDownIcon className={cn('size-3.5 transition-transform', open && 'rotate-180')} />
      </button>
      {open && <div className="grid grid-cols-[minmax(0,1fr)] gap-5">{children}</div>}
    </div>
  )
}
