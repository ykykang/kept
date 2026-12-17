import { useRef, useState } from 'react'
import { BanknoteIcon, EllipsisIcon, PaletteIcon, LandmarkIcon, PencilIcon, PlusIcon, SmartphoneIcon, TrendingUpIcon, WalletIcon } from 'lucide-react'
import { AccountFormDialog, AdjustDialog } from '@/components/account-dialogs'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { Amount } from '@/components/amount'
import { PageHeader } from '@/components/page-header'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { useApp } from '@/lib/app-context'
import { ThemeGrid } from '@/components/card-theme-picker'
import { defaultTheme, themeById, useCardThemes, type CardTheme } from '@/lib/card-themes'
import { ACC_TYPES, GROUPS, balances, portfolio, totals, val, type Balances } from '@/lib/calc'
import { baseCur, convert, fmt } from '@/lib/format'
import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'
import type { Account } from '@/lib/types'

const TYPE_ICON = { bank: LandmarkIcon, ewallet: SmartphoneIcon, cash: BanknoteIcon, investment: TrendingUpIcon } as const
function Contactless({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" className={className} aria-hidden>
      <path d="M8.5 8.5a5 5 0 0 1 0 7" /><path d="M12 6a8.5 8.5 0 0 1 0 12" /><path d="M15.5 3.5a12 12 0 0 1 0 17" />
    </svg>
  )
}

/** EMV chip: a metal plate with contact traces like a real card. */
function EmvChip({ tone }: { tone: string }) {
  return (
    <span aria-hidden className={cn('relative block h-9 w-12 overflow-hidden rounded-[7px] border border-black/25 bg-gradient-to-br shadow-[inset_0_1px_0_rgb(255_255_255/0.45),0_1px_2px_rgb(0_0_0/0.3)]', tone)}>
      <svg viewBox="0 0 48 36" className="absolute inset-0 size-full" fill="none" stroke="rgb(0 0 0 / 0.35)" strokeWidth="1">
        <path d="M0 12h13M0 24h13M35 12h13M35 24h13M13 0v36M35 0v36M13 18h22" />
        <rect x="13" y="9" width="22" height="18" rx="4" />
      </svg>
    </span>
  )
}

const NOISE = `url("data:image/svg+xml,${encodeURIComponent("<svg xmlns='http://www.w3.org/2000/svg' width='160' height='160'><filter id='n'><feTurbulence type='fractalNoise' baseFrequency='.85' numOctaves='2' stitchTiles='stitch'/><feColorMatrix values='0 0 0 0 1  0 0 0 0 1  0 0 0 0 1  0 0 0 .55 0'/></filter><rect width='100%' height='100%' filter='url(%23n)'/></svg>")}")`

const EMBOSS = { textShadow: '0 1px 0 rgb(255 255 255 / 0.22), 0 -1px 0 rgb(0 0 0 / 0.35)' }
const EMBOSS_LIGHT = { textShadow: '0 1px 0 rgb(255 255 255 / 0.7), 0 -1px 0 rgb(0 0 0 / 0.18)' }

function AccCard({ a, b, stocks, i, holder, theme, onTheme, onEdit, onAdjust }: {
  a: Account; b: Balances; stocks: number; i: number; holder: string; theme: CardTheme; onTheme: (id: string) => void; onEdit: () => void; onAdjust: () => void
}) {
  const { t } = useT()
  const ref = useRef<HTMLDivElement>(null)
  const book = b[a.id]
  const negative = a.type !== 'investment' && book < 0
  const Icon = TYPE_ICON[a.type]
  const L = !!theme.light
  const emboss = L ? EMBOSS_LIGHT : EMBOSS

  // 3D tilt following the cursor + a moving glare
  const move = (e: React.MouseEvent) => {
    const el = ref.current
    if (!el || matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const r = el.getBoundingClientRect()
    const x = (e.clientX - r.left) / r.width, y = (e.clientY - r.top) / r.height
    el.style.setProperty('--rx', `${((0.5 - y) * 12).toFixed(2)}deg`)
    el.style.setProperty('--ry', `${((x - 0.5) * 14).toFixed(2)}deg`)
    el.style.setProperty('--mx', `${(x * 100).toFixed(1)}%`)
    el.style.setProperty('--my', `${(y * 100).toFixed(1)}%`)
  }
  const leave = () => {
    const el = ref.current
    if (!el) return
    for (const k of ['--rx', '--ry']) el.style.setProperty(k, '0deg')
    el.style.setProperty('--mx', '50%'); el.style.setProperty('--my', '30%')
  }

  return (
    <div className="animate-in fade-in slide-in-from-bottom-2 [perspective:900px]" style={{ animationDelay: `${i * 60}ms`, animationFillMode: 'both' }}>
      <div ref={ref} role="button" tabIndex={0} onClick={onEdit} onKeyDown={e => { if (e.key === 'Enter') onEdit() }} onMouseMove={move} onMouseLeave={leave}
        style={{
          background: theme.bg, '--rx': '0deg', '--ry': '0deg', '--mx': '50%', '--my': '30%',
          transform: 'rotateX(var(--rx)) rotateY(var(--ry))', transformStyle: 'preserve-3d',
        } as React.CSSProperties}
        className={cn('group relative flex aspect-[1.586/1] min-h-48 cursor-pointer flex-col justify-between overflow-hidden rounded-[1.1rem] p-5 shadow-[0_1px_0_rgb(255_255_255/0.25)_inset,0_10px_25px_-8px_rgb(0_0_0/0.45)] ring-1 ring-black/15 transition-[transform,box-shadow] duration-200 ease-out hover:shadow-[0_1px_0_rgb(255_255_255/0.25)_inset,0_22px_40px_-12px_rgb(0_0_0/0.55)] focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
          L ? 'text-neutral-900' : 'text-white')}>
        {/* texture: pattern, grain, diagonal glare, holographic on highlight */}
        <div aria-hidden className="pointer-events-none absolute inset-0" style={{ backgroundImage: theme.art }} />
        <div aria-hidden className="pointer-events-none absolute inset-0 opacity-[0.16] mix-blend-overlay" style={{ backgroundImage: NOISE }} />
        <div aria-hidden className={cn('pointer-events-none absolute inset-0 bg-gradient-to-br via-transparent to-transparent', L ? 'from-white/55' : 'from-white/[0.14]')} />
        <div aria-hidden className="pointer-events-none absolute inset-0 opacity-0 mix-blend-soft-light transition-opacity duration-300 group-hover:opacity-100"
          style={{ background: 'conic-gradient(from 210deg at var(--mx) var(--my), #ff7ab8, #ffd36e, #7dffb3, #6ec8ff, #b58bff, #ff7ab8)' }} />
        <div aria-hidden className="pointer-events-none absolute inset-0 opacity-0 transition-opacity duration-300 group-hover:opacity-100"
          style={{ background: `radial-gradient(circle at var(--mx) var(--my), rgb(255 255 255 / ${L ? 0.6 : 0.28}), transparent 45%)` }} />
        <Icon aria-hidden strokeWidth={1.1} className="pointer-events-none absolute -right-8 -bottom-10 size-52 -rotate-12 text-current opacity-[0.06]" />

        <div className="relative flex items-start justify-between gap-2" style={{ transform: 'translateZ(20px)' }}>
          <div className="min-w-0">
            <div className="truncate text-[15px] font-semibold tracking-wide uppercase" style={emboss}>{a.name}</div>
            <div className="mt-0.5 flex items-center gap-1.5 text-[10px] font-medium tracking-[0.18em] uppercase opacity-60"><Icon className="size-3" />{t(ACC_TYPES[a.type].label)}</div>
          </div>
          <div className="-mt-1 -mr-2 flex items-center" onClick={e => e.stopPropagation()}>
            <Popover>
              <PopoverTrigger aria-label={t('Ganti desain kartu')} title={t('Ganti desain kartu')}
                className="flex size-8 items-center justify-center rounded-md opacity-0 transition-all outline-none group-hover:opacity-70 hover:bg-current/15 hover:!opacity-100 focus-visible:opacity-100 data-popup-open:opacity-100">
                <PaletteIcon className="size-4" />
              </PopoverTrigger>
              <PopoverContent align="end" className="w-72 gap-3 p-3">
                <p className="text-xs font-medium text-muted-foreground">{t('Desain kartu')}</p>
                <ThemeGrid value={theme.id} onChange={onTheme} />
              </PopoverContent>
            </Popover>
            <DropdownMenu>
              <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={t('Aksi {name}', { name: a.name })} className="opacity-70 hover:bg-current/15 hover:text-current hover:opacity-100" />}><EllipsisIcon /></DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-auto min-w-44">
                <DropdownMenuItem onClick={onEdit}><PencilIcon />{t('Edit akun')}</DropdownMenuItem>
                <DropdownMenuItem onClick={onAdjust}>{t('Sesuaikan saldo')}</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>

        <div className="relative flex flex-col gap-3" style={{ transform: 'translateZ(30px)' }}>
          <div className="flex items-center gap-3">
            <EmvChip tone={theme.chip} />
            <Contactless className="size-7 opacity-70" />
          </div>
          <div className="font-mono text-[17px] tracking-[0.16em] sm:text-lg" style={emboss}>•••• •••• •••• {a.id.slice(-4).toUpperCase()}</div>
        </div>

        <div className="relative flex items-end justify-between gap-3" style={{ transform: 'translateZ(20px)' }}>
          <div className="flex min-w-0 flex-col gap-0.5">
            <span className="text-[9px] tracking-[0.2em] uppercase opacity-55">{t('Pemegang')}</span>
            <span className="truncate text-xs font-medium tracking-wider uppercase" style={emboss}>{holder}</span>
            {a.type === 'investment' && stocks > 0 && <span className="mt-0.5 text-[11px] opacity-75">{t('Saham')} <span className="num">{fmt(stocks, 'IDR')}</span></span>}
            {negative && (
              <span className={cn('mt-0.5 text-[11px]', L ? 'text-red-700' : 'text-rose-200')}>{t('Saldo negatif')} · <button type="button" className="underline underline-offset-2" onClick={e => { e.stopPropagation(); onAdjust() }}>{t('Sesuaikan saldo')}</button></span>
            )}
          </div>
          <div className="flex flex-col items-end">
            <span className="text-[9px] tracking-[0.2em] uppercase opacity-55">{a.type === 'investment' ? t('Saldo RDN') : t('Saldo')}</span>
            <Amount value={book} cur={a.currency} className={cn('text-xl font-semibold tracking-tight', negative && (L ? 'text-red-700' : 'text-rose-200'))} />
            {a.currency !== baseCur() && <span className="num text-[11px] opacity-70">≈ {fmt(convert(book + stocks, a.currency))}</span>}
          </div>
        </div>
      </div>
    </div>
  )
}

export default function AccountsPage() {
  const { S, user } = useApp()
  const [themes, setTheme] = useCardThemes(user?.id)
  const { t } = useT()
  const [form, setForm] = useState<{ acc: Account | null } | null>(null)
  const [adjust, setAdjust] = useState<Account | null>(null)
  const b = balances(S)
  const tot = totals(S)
  const pf = portfolio(S)
  const none = S.accounts.length === 0
  const add = () => setForm({ acc: null })

  return (
    <div className="flex flex-col gap-5">
      <PageHeader title={t('Akun')} actions={<Button onClick={add}>{t('Tambah akun')}</Button>} />

      {!none && <div>
        <div className="text-sm text-muted-foreground">{t('Total saldo')}</div>
        <Amount value={tot.total} className="mt-1 block text-2xl font-medium tracking-tight" />
      </div>}

      <div>
        {none ? (
          <EmptyBox icon={WalletIcon} title={t('Belum ada akun')} description={t('Mulai dengan akun bank atau dompet tunai.')}>
            <Button onClick={add}>{t('Tambah akun')}</Button>
          </EmptyBox>
        ) : (
          <div className="flex flex-col gap-8">
            {(Object.keys(GROUPS) as (keyof typeof GROUPS)[]).map(g => {
              const list = S.accounts.filter(a => ACC_TYPES[a.type].group === g)
              if (!list.length) return null
              const sum = list.reduce((s, a) => s + convert(val(a, b) + (pf.byAcc[a.id]?.value ?? 0), a.currency), 0)
              return (
                <section key={g} className="flex flex-col gap-3">
                  <h2 className="text-sm text-muted-foreground">{t(GROUPS[g])} · <span className="num">{fmt(sum)}</span></h2>
                  <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
                    {list.map((a, i) => <AccCard key={a.id} a={a} b={b} stocks={pf.byAcc[a.id]?.value ?? 0} i={i} holder={user?.name ?? 'Kept'} theme={themeById(themes[a.id]) ?? defaultTheme(a.id, a.type)} onTheme={id => setTheme(a.id, id)} onEdit={() => setForm({ acc: a })} onAdjust={() => setAdjust(a)} />)}
                    {g === 'cash' && (
                      <button type="button" onClick={add}
                        className="flex aspect-[1.586/1] min-h-48 flex-col items-center justify-center gap-2 rounded-2xl border border-dashed text-sm text-muted-foreground transition-colors hover:border-foreground/40 hover:bg-muted/40 hover:text-foreground">
                        <PlusIcon className="size-5" />{t('Tambah akun')}
                      </button>
                    )}
                  </div>
                </section>
              )
            })}
          </div>
        )}
      </div>

      {form && <AccountFormDialog key={form.acc?.id ?? 'new'} account={form.acc} open onClose={() => setForm(null)} />}
      {adjust && <AdjustDialog key={adjust.id} account={adjust} open onClose={() => setAdjust(null)} />}
    </div>
  )
}
