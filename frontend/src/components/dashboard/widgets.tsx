import { useEffect, useState, type ReactNode } from 'react'
import { InfoHint } from '@/components/info-hint'
import { cn } from '@/lib/utils'
import { addDays, dateLabel, daysBetween, fmt, parseDate, periodEnd, periodStart } from '@/lib/format'
import { locale, useT } from '@/lib/i18n'

/** Blok berlatar lembut tanpa garis tepi. */
export function Block({ title, hint, tour, action, children, className }: { title?: string; hint?: string; tour?: string; action?: ReactNode; children: ReactNode; className?: string }) {
  const { t } = useT()
  return (
    <section data-tour={tour} className={cn('flex flex-col gap-4 rounded-3xl bg-muted/50 p-5 md:p-6', className)}>
      {(title || action) && (
        <div className="flex items-center justify-between gap-3">
          {title && <h2 className="flex items-center gap-1 text-sm font-medium text-muted-foreground">{t(title)}{hint && <InfoHint text={hint} />}</h2>}
          {action}
        </div>
      )}
      {children}
    </section>
  )
}

/** Memicu animasi masuk satu kali setelah mount. */
export function useMounted() {
  const [m, setM] = useState(false)
  useEffect(() => { const id = requestAnimationFrame(() => setM(true)); return () => cancelAnimationFrame(id) }, [])
  return m
}

/** Grafik area lebar tanpa sumbu; garis menggambar diri, titik terakhir berdenyut. */
export function AreaChart({ values, className = 'h-40 w-full', tone = 'text-brand', ring = 'ring-background' }: { values: number[]; className?: string; tone?: string; ring?: string }) {
  const mounted = useMounted()
  if (values.length < 2) return null
  const min = Math.min(...values), max = Math.max(...values), span = max - min || 1
  const W = 400, H = 120, px = 4, top = 10, bot = 4
  const pts = values.map((v, i) => [px + (i / (values.length - 1)) * (W - 2 * px), top + (1 - (v - min) / span) * (H - top - bot)])
  const line = pts.map(([x, y], i) => `${i ? 'L' : 'M'}${x.toFixed(1)},${y.toFixed(1)}`).join(' ')
  const area = `${line} L${pts[pts.length - 1][0]},${H} L${pts[0][0]},${H} Z`
  const last = pts[pts.length - 1]
  return (
    <div className={cn('relative', className)}>
      <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" className={cn('size-full', tone)} aria-hidden>
        <defs>
          <linearGradient id="dash-area" x1="0" x2="0" y1="0" y2="1">
            <stop offset="0%" stopColor="currentColor" stopOpacity="0.22" />
            <stop offset="100%" stopColor="currentColor" stopOpacity="0" />
          </linearGradient>
        </defs>
        <path d={area} fill="url(#dash-area)" className={cn('transition-opacity duration-1000', mounted ? 'opacity-100' : 'opacity-0')} />
        <path d={line} fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" vectorEffect="non-scaling-stroke"
          pathLength={1} strokeDasharray={1} strokeDashoffset={mounted ? 0 : 1} style={{ transition: 'stroke-dashoffset 1.2s ease-out' }} />
      </svg>
      <span className={cn('absolute size-2.5 -translate-x-1/2 -translate-y-1/2', tone)} style={{ left: `${(last[0] / W) * 100}%`, top: `${(last[1] / H) * 100}%` }}>
        <span className="absolute inset-0 animate-ping rounded-full bg-current opacity-40" />
        <span className={cn('absolute inset-0 rounded-full bg-current ring-2', ring)} />
      </span>
    </div>
  )
}

/** Kalender panas: satu kotak per hari dalam periode, makin pekat makin besar pengeluaran. */
export function SpendHeatmap({ month, daily, todayStr }: { month: string; daily: Record<string, number>; todayStr: string }) {
  const { t } = useT()
  const mounted = useMounted()
  const start = periodStart(month), end = periodEnd(month)
  const n = daysBetween(start, end) + 1
  const dates = Array.from({ length: n }, (_, i) => addDays(start, i))
  const sp = parseDate(start)
  const lead = (new Date(sp.y, sp.m - 1, sp.d).getDay() + 6) % 7 // Senin = 0
  const max = Math.max(...Object.values(daily), 0)
  const isThis = todayStr >= start && todayStr <= end
  const wk = Array.from({ length: 7 }, (_, i) => new Date(2024, 0, 1 + i).toLocaleDateString(locale(), { weekday: 'narrow' }))
  const cells: (string | null)[] = [...Array(lead).fill(null), ...dates]
  const top = Object.entries(daily).sort((a, b) => b[1] - a[1])[0]
  return (
    <div className="flex flex-col gap-3">
      <div className="grid grid-cols-7 gap-1.5 text-center text-[10px] text-muted-foreground">{wk.map((w, i) => <span key={i}>{w}</span>)}</div>
      <div className="grid grid-cols-7 gap-1.5">
        {cells.map((d, i) => {
          if (d == null) return <span key={i} />
          const v = daily[d] ?? 0
          const future = d > todayStr
          const pct = v > 0 && max > 0 ? 18 + (v / max) * 72 : 0
          return (
            <span key={i} title={`${dateLabel(d)} · ${v ? fmt(v) : '—'}`}
              className={cn('aspect-square rounded-md transition-all duration-500', future ? 'border border-dashed border-border bg-transparent' : v ? '' : 'bg-background/70',
                isThis && d === todayStr && 'ring-2 ring-foreground/60 ring-offset-1 ring-offset-muted')}
              style={{ background: v && !future ? `color-mix(in oklab, var(--brand) ${mounted ? pct : 0}%, transparent)` : undefined, transitionDelay: `${i * 12}ms` }} />
          )
        })}
      </div>
      <div className="flex items-center justify-between text-xs text-muted-foreground">
        <span>{top ? t('Terboros: {d} · {a}', { d: dateLabel(top[0]), a: fmt(top[1]) }) : t('Belum ada pengeluaran')}</span>
        <span className="flex items-center gap-1">{t('Sedikit')}
          {[20, 45, 70, 90].map(p => <span key={p} className="size-2.5 rounded-sm" style={{ background: `color-mix(in oklab, var(--brand) ${p}%, transparent)` }} />)}
          {t('Banyak')}</span>
      </div>
    </div>
  )
}

export const PALETTE = ['var(--brand)', 'oklch(0.62 0.08 165)', 'oklch(0.74 0.05 165)', 'oklch(0.55 0 0)', 'oklch(0.78 0 0)', 'oklch(0.88 0 0)']

/** Satu batang bertingkat + legenda; dipakai untuk kategori dan alokasi akun. */
export function StackBar({ items }: { items: { id: string; name: string; v: number }[] }) {
  const mounted = useMounted()
  const total = items.reduce((s, c) => s + c.v, 0)
  if (total <= 0) return null
  return (
    <div className="flex flex-col gap-4">
      <div className="flex h-3 gap-0.5 overflow-hidden rounded-full">
        {items.map((c, i) => (
          <div key={c.id} title={`${c.name} · ${fmt(c.v)}`} className="h-full transition-all duration-1000 ease-out first:rounded-l-full last:rounded-r-full"
            style={{ width: mounted ? `${(c.v / total) * 100}%` : '0%', background: PALETTE[i % PALETTE.length], transitionDelay: `${i * 90}ms` }} />
        ))}
      </div>
      <ul className="flex flex-col gap-2 text-sm">
        {items.map((c, i) => (
          <li key={c.id} className="flex items-center gap-2.5">
            <span className="size-2 shrink-0 rounded-full" style={{ background: PALETTE[i % PALETTE.length] }} />
            <span className="min-w-0 flex-1 truncate">{c.name}</span>
            <span className="num text-muted-foreground">{fmt(c.v)}</span>
            <span className="num w-9 text-right text-xs text-muted-foreground">{Math.round((c.v / total) * 100)}%</span>
          </li>
        ))}
      </ul>
    </div>
  )
}
