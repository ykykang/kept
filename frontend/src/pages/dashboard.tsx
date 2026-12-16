import { useState } from 'react'
import { ArrowDownLeftIcon, ArrowUpRightIcon, EyeIcon, EyeOffIcon, InboxIcon, PlusIcon, WalletIcon } from 'lucide-react'
import { Amount } from '@/components/amount'
import { barWidth, bucketStatus } from '@/components/dashboard/dash-utils'
import { GettingStarted } from '@/components/dashboard/getting-started'
import { InboxCard } from '@/components/dashboard/inbox-card'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { AreaChart, Block, SpendHeatmap, StackBar } from '@/components/dashboard/widgets'
import { InfoHint } from '@/components/info-hint'
import { MonthPicker } from '@/components/month-picker'
import { PageHeader } from '@/components/page-header'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useApp } from '@/lib/app-context'
import { accCur, accName, balances, bamt, categoryBudget, val, budgetCalc, catOf, inMonth, isAdjust, monthExpense, monthIncome, portfolio, totals } from '@/lib/calc'
import { addDays, convert, currentPeriod, dateLabel, daysBetween, fmt, monthLabel, parseDate, today } from '@/lib/format'
import { catTone, toneBar } from '@/components/category-budget'
import { useBudgetMode } from '@/lib/budget-mode'
import { useT } from '@/lib/i18n'
import { dueLoans } from '@/lib/loans'
import { cn } from '@/lib/utils'

export default function DashboardPage() {
  const { t } = useT()
  const { S, user, month, setView, openTxForm, features, hideAmounts, setHideAmounts } = useApp()
  const [bmode] = useBudgetMode(user?.id)
  const [gsActive, setGsActive] = useState(false)
  const first = user?.name?.trim().split(/\s+/)[0] ?? ''
  const isNow = month === currentPeriod()
  const calc = budgetCalc(S, month)
  const catBudget = categoryBudget(S, month)
  const inc = monthIncome(S, month), exp = monthExpense(S, month), diff = inc - exp
  const spent = calc.rows.reduce((s, r) => s + r.spent, 0)
  const when = isNow ? t('bulan ini') : t('di {month}', { month: monthLabel(month) })

  let summary: string
  if (features.budget && bmode === 'bucket' && calc.base > 0 && spent > 0) summary = t('Kamu sudah memakai {pct}% budget {when}.', { pct: Math.round((spent / calc.base) * 100), when })
  else summary = ''

  const dueN = features.loans ? dueLoans(S, 7).length : 0
  if (dueN > 0) summary = (summary + ' ' + t('{n} hutang-piutang jatuh tempo minggu ini.', { n: dueN })).trim()

  const header = (
    <PageHeader
      title={first ? t('Halo, {name}', { name: first }) : t('Halo')}
      description={summary || undefined}
      actions={<><MonthPicker /></>}
    />
  )

  if (!S.accounts.length) {
    return (
      <div className="flex flex-col gap-6">
        {header}
        <EmptyBox icon={WalletIcon} title="Belum ada akun" description="Tambahkan akun pertamamu untuk mulai memantau kekayaan." className="py-24">
          <Button onClick={() => setView('accounts')}><PlusIcon />{t('Tambah akun pertama')}</Button>
        </EmptyBox>
      </div>
    )
  }

  const total = totals(S).total
  const snaps = (S.snapshots ?? []).slice(-12)
  const series = snaps.map(s => s.book)
  const prev = snaps.length >= 2 ? series[series.length - 2] : null
  const change = prev == null ? null : total - prev

  const dim = (() => { const { y, m } = parseDate(month + '-01'); return new Date(y, m, 0).getDate() })()
  const pace = isNow ? Math.min(new Date().getDate() / dim, 1) * 100 : null

  const topCats = (() => {
    const m = new Map<string, number>()
    for (const x of S.tx) if (x.type === 'expense' && !isAdjust(x) && inMonth(x.date, month)) m.set(x.cat, (m.get(x.cat) ?? 0) + bamt(S, x))
    return [...m.entries()].sort((a, b) => b[1] - a[1]).slice(0, 5)
      .map(([id, v]) => ({ id, name: t(catOf(S, id)?.name ?? '') || t('Tanpa kategori'), v }))
  })()

  const recent = S.tx
    .filter(x => inMonth(x.date, month))
    .sort((a, b) => (a.date < b.date ? 1 : a.date > b.date ? -1 : 0))
    .slice(0, 8)

  const bal = balances(S)
  const daily: Record<string, number> = {}
  for (const x of S.tx) if (x.type === 'expense' && !isAdjust(x) && inMonth(x.date, month)) daily[x.date] = (daily[x.date] ?? 0) + bamt(S, x)
  const pf = portfolio(S)
  const alloc = S.accounts.map(a => ({ id: a.id, name: a.name, v: Math.max(convert((bal[a.id] ?? 0) + (pf.byAcc[a.id]?.value ?? 0), a.currency || 'IDR'), 0) })).filter(a => a.v > 0).sort((a, b) => b.v - a.v)
  const allocShown = alloc.length > 5 ? [...alloc.slice(0, 5), { id: 'rest', name: t('Lainnya'), v: alloc.slice(5).reduce((s, a) => s + a.v, 0) }] : alloc
  const goalRows = S.goals.map(g => {
    const acc = S.accounts.find(a => a.id === g.acc)
    const cur = acc ? convert(val(acc, bal), acc.currency || 'IDR') : g.saved
    return { id: g.id, name: g.name, pct: g.target > 0 ? Math.min(Math.max(cur / g.target, 0), 1) : 0, left: Math.max(g.target - cur, 0), dl: g.deadline || '9' }
  }).filter(g => g.pct < 1).sort((a, b) => (a.dl < b.dl ? -1 : 1)).slice(0, 4)
  const lead = isNow ? t('Bulan ini') : monthLabel(month)
  const t0 = today()
  const upcoming = features.recurring ? S.recurring.filter(r => r.active).sort((a, b) => (a.next < b.next ? -1 : 1)).slice(0, 4) : []
  const biggest = S.tx.filter(x => x.type === 'expense' && !isAdjust(x) && inMonth(x.date, month)).sort((a, b) => bamt(S, b) - bamt(S, a)).slice(0, 3)
  const dayLabel = (d: string) => d === t0 ? t('Hari ini') : d === addDays(t0, -1) ? t('Kemarin') : dateLabel(d)

  return (
    <div className="flex flex-col gap-8">
      {header}

      <InboxCard suppressed={gsActive} />

      <GettingStarted month={month} onActive={setGsActive} />

      <p className="max-w-3xl text-2xl leading-snug font-medium tracking-tight text-balance md:text-4xl">
        <span className="text-muted-foreground">{lead}, {t('kamu menerima')}</span> <span className="text-income">{fmt(inc)}</span>{' '}
        <span className="text-muted-foreground">{t('dan mengeluarkan')}</span> <span>{fmt(exp)}</span><span className="text-muted-foreground">. </span>
        <span className="text-muted-foreground">{diff >= 0 ? t('Sisa') : t('Kurang')}</span> <span className={diff >= 0 ? 'text-brand' : 'text-expense'}>{fmt(Math.abs(diff))}</span><span className="text-muted-foreground">.</span>
      </p>

      <div>
        <div className="flex min-w-0 flex-col gap-8">
          <div className="grid gap-5 md:grid-cols-[1.15fr_1fr]">
            <section data-tour="dash-hero" className="relative flex flex-col justify-between gap-6 overflow-hidden rounded-3xl bg-[oklch(0.3_0.06_165)] p-6 text-white">
              <WalletIcon aria-hidden strokeWidth={1.25} className="pointer-events-none absolute -right-8 -bottom-10 size-64 -rotate-12 text-white/[0.07]" />
              <div className="relative flex items-start justify-between gap-3">
                <div className="flex flex-col gap-1">
                  <span className="flex items-center gap-1 text-sm text-white/65">{t('Total kekayaan')}<InfoHint className="text-white/50 hover:text-white data-popup-open:text-white" text="Jumlah saldo semua akunmu saat ini (kas, bank, e-wallet, dan investasi). Angka kecil di bawahnya membandingkan dengan akhir bulan lalu. Grafik menunjukkan perkembangan beberapa bulan terakhir. Kolom hijau di bawah adalah pemasukan dan pengeluaran bulan yang dipilih." /></span>
                  <Amount value={total} className="text-4xl font-semibold tracking-tight" />
                  {change != null && (
                    <span className="mt-1.5 inline-flex w-fit items-center gap-1.5 rounded-full bg-white/12 px-2.5 py-1 text-xs text-white/75">
                      <Amount value={change} sign className="font-medium text-white" /> {t('dari bulan lalu')}
                    </span>
                  )}
                </div>
                <button type="button" onClick={() => setHideAmounts(!hideAmounts)} aria-pressed={hideAmounts} aria-label={hideAmounts ? t('Tampilkan saldo') : t('Sembunyikan saldo')} title={hideAmounts ? t('Tampilkan saldo') : t('Sembunyikan saldo')}
                  className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-white/12 transition-colors hover:bg-white/20 focus-visible:outline-2 focus-visible:outline-white/70">
                  {hideAmounts ? <EyeOffIcon className="size-5" /> : <EyeIcon className="size-5" />}
                </button>
              </div>
              <AreaChart values={series} className="relative h-20 w-full" tone="text-emerald-200" ring="ring-[oklch(0.3_0.06_165)]" />
              <div className="relative grid grid-cols-2 gap-3 border-t border-white/15 pt-4">
                <div className="flex items-center gap-2.5">
                  <span className="flex size-8 items-center justify-center rounded-lg bg-white/12"><ArrowDownLeftIcon className="size-4 text-emerald-200" /></span>
                  <div className="flex flex-col"><span className="text-xs text-white/60">{t('Pemasukan')}</span><Amount value={inc} className="text-sm font-medium" /></div>
                </div>
                <div className="flex items-center gap-2.5">
                  <span className="flex size-8 items-center justify-center rounded-lg bg-white/12"><ArrowUpRightIcon className="size-4 text-rose-200" /></span>
                  <div className="flex flex-col"><span className="text-xs text-white/60">{t('Pengeluaran')}</span><Amount value={exp} className="text-sm font-medium" /></div>
                </div>
              </div>
            </section>
            <Block tour="dash-heat" title="Pengeluaran harian" hint="Kalender bulan yang dipilih. Satu kotak adalah satu hari: makin pekat hijaunya, makin besar pengeluaran hari itu. Arahkan kursor ke kotak untuk melihat nominal. Kotak bergaris putus-putus adalah hari yang belum terjadi, dan ring menandai hari ini."><SpendHeatmap month={month} daily={daily} todayStr={t0} /></Block>
          </div>

          <div className="grid gap-5 md:grid-cols-2">
            <Block tour="dash-cat" title="Ke mana uangmu pergi" hint="Lima kategori dengan pengeluaran terbesar di bulan yang dipilih, beserta porsinya dalam persen. Berguna untuk melihat kebiasaan yang paling banyak menghabiskan uang.">
              {topCats.length > 0 ? <StackBar items={topCats} /> : <p className="text-sm text-muted-foreground">{t('Belum ada pengeluaran')}</p>}
            </Block>
            <Block title="Uangmu ada di mana" hint="Sebaran saldomu di tiap akun. Hanya akun dengan saldo positif yang dihitung, jadi kamu tahu uangmu menumpuk di mana." action={<Button variant="ghost" size="sm" className="-my-1.5 -mr-2" onClick={() => setView('accounts')}>{t('Lihat semua')}</Button>}>
              <StackBar items={allocShown} />
            </Block>
          </div>

          {features.goals && goalRows.length > 0 && (
            <Block title="Tujuan tabungan" hint="Progres tabungan menuju target. Diurutkan dari tenggat terdekat, dan tujuan yang sudah tercapai disembunyikan." action={<Button variant="ghost" size="sm" className="-my-1.5 -mr-2" onClick={() => setView('goals')}>{t('Lihat semua')}</Button>}>
              <div className="grid gap-5 sm:grid-cols-2">
                {goalRows.map(g => (
                  <div key={g.id} className="flex flex-col gap-2">
                    <div className="flex items-baseline justify-between gap-3 text-sm">
                      <span className="truncate font-medium">{g.name}</span>
                      <span className="num text-muted-foreground">{Math.round(g.pct * 100)}%</span>
                    </div>
                    <div className="h-2 rounded-full bg-background/80"><div className="h-full rounded-full bg-brand transition-all duration-700" style={{ width: `${g.pct * 100}%` }} /></div>
                    <span className="num text-xs text-muted-foreground">{t('sisa {amount}', { amount: fmt(g.left) })}</span>
                  </div>
                ))}
              </div>
            </Block>
          )}

          {features.budget && bmode === 'kategori' && (
            <Block tour="dash-budget" title="Budget bulan ini" hint="Batas bulanan tiap kategori dibandingkan dengan pengeluaranmu. Hijau berarti aman, kuning waspada, merah berarti sudah melewati batas." action={<Button variant="ghost" size="sm" className="-my-1.5 -mr-2" onClick={() => setView('budget')}>{t('Lihat detail')}</Button>}>
              {catBudget.rows.length === 0 ? (
                <div className="flex flex-col items-start gap-3">
                  <p className="text-sm text-muted-foreground">{t('Belum ada batas kategori.')}</p>
                  <Button size="sm" onClick={() => setView('budget')}>{t('Atur batas kategori')}</Button>
                </div>
              ) : catBudget.rows.slice(0, 6).map(r => {
                const tone = catTone(r.pct)
                return (
                  <div key={r.c.id} className="flex flex-col gap-2">
                    <div className="flex items-baseline justify-between gap-3 text-sm">
                      <span>{t(r.c.name)}</span>
                      <span className="num text-muted-foreground"><Amount value={r.spent} className={tone === 'over' ? 'text-expense' : 'text-foreground'} /> / <Amount value={r.limit} /></span>
                    </div>
                    <div className="h-2 overflow-hidden rounded-full bg-background/80">
                      <div className={cn('h-full rounded-full transition-all duration-700', toneBar[tone])} style={{ width: barWidth(r.pct) }} />
                    </div>
                  </div>
                )
              })}
            </Block>
          )}

          {features.budget && bmode === 'bucket' && (
            <Block tour="dash-budget" title="Budget bulan ini" hint="Pengeluaran tiap bucket dibandingkan dengan jatahnya dari pemasukan. Garis kecil menunjukkan posisi yang seharusnya di hari ini. Hijau berarti aman, kuning waspada, merah berarti sudah melewati batas." action={<Button variant="ghost" size="sm" className="-my-1.5 -mr-2" onClick={() => setView('budget')}>{t('Lihat detail')}</Button>}>
              {calc.rows.length === 0 ? (
                <p className="text-sm text-muted-foreground">{t('Belum ada bucket budget.')}</p>
              ) : calc.rows.map(r => {
                const st = bucketStatus(r.bk.id, r.bk.name, r.spent, r.alloc)
                const fill = st.savings ? 'bg-brand' : st.tone === 'over' ? 'bg-expense' : st.tone === 'warn' ? 'bg-warn' : 'bg-brand'
                return (
                  <div key={r.bk.id} className="flex flex-col gap-2">
                    <div className="flex items-baseline justify-between gap-3 text-sm">
                      <span>{t(r.bk.name)} <span className="text-muted-foreground">{r.bk.pct}%</span></span>
                      <span className="num text-muted-foreground"><Amount value={r.spent} className="text-foreground" /> / <Amount value={r.alloc} /></span>
                    </div>
                    <div className="relative h-2 rounded-full bg-background/80">
                      <div className={cn('h-full rounded-full transition-all duration-700', fill)} style={{ width: barWidth(st.pct) }} />
                      {pace != null && !st.savings && (
                        <span title={t('Posisi seharusnya hari ini')} className="absolute -top-1 h-4 w-px bg-foreground/50" style={{ left: `${pace}%` }} />
                      )}
                    </div>
                  </div>
                )
              })}
              {pace != null && calc.rows.length > 0 && <p className="text-xs text-muted-foreground">{t('Garis kecil = posisi seharusnya di hari ke-{day} dari {total}.', { day: new Date().getDate(), total: dim })}</p>}
            </Block>
          )}

          <div className="grid items-start gap-5 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
            <section className="flex flex-col gap-4">
              <div className="flex items-center justify-between">
                <h2 className="flex items-center gap-1 font-medium">{t('Transaksi terbaru')}<InfoHint text="Transaksi terakhir di bulan yang dipilih. Klik satu baris untuk mengubahnya, atau Lihat semua untuk mencari dan memfilter." /></h2>
                <Button variant="ghost" size="sm" className="-mr-2" onClick={() => setView('transactions')}>{t('Lihat semua')}</Button>
              </div>
              {recent.length === 0 ? (
                <EmptyBox icon={InboxIcon} title="Belum ada transaksi" description="Transaksi bulan ini akan muncul di sini.">
                  <Button onClick={() => openTxForm()}><PlusIcon />{t('Tambah transaksi')}</Button>
                </EmptyBox>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow className="hover:bg-transparent">
                      <TableHead className="px-4">{t('Keterangan')}</TableHead>
                      <TableHead className="hidden px-4 sm:table-cell">{t('Tanggal')}</TableHead>
                      <TableHead className="px-4 text-right">{t('Jumlah')}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {recent.slice(0, 6).map(x => {
                      const catName = catOf(S, x.cat)?.name
                      const title = x.note || (catName ? t(catName) : '')
                        || (x.type === 'income' ? (x.itype ? t(x.itype) : t('Pemasukan')) : x.type === 'transfer' ? t('Transfer') : t('Pengeluaran'))
                      const acc = x.type === 'transfer' ? `${accName(S, x.acc)} → ${accName(S, x.to)}` : accName(S, x.acc)
                      return (
                        <TableRow key={x.id} className="cursor-pointer hover:bg-muted/40" onClick={() => openTxForm({ id: x.id })}>
                          <TableCell className="max-w-0 min-w-32 px-4 py-3 whitespace-normal">
                            <div className="truncate font-medium">{title}</div>
                            <div className="truncate text-xs text-muted-foreground">{acc}<span className="sm:hidden"> · {dayLabel(x.date)}</span></div>
                          </TableCell>
                          <TableCell className="hidden px-4 py-3 whitespace-nowrap text-muted-foreground sm:table-cell">{dayLabel(x.date)}</TableCell>
                          <TableCell className="px-4 py-3 text-right">
                            {x.type === 'income' && <Amount value={x.amount} sign tone="income" cur={accCur(S, x.acc)} />}
                            {x.type === 'expense' && <Amount value={-x.amount} tone="expense" cur={accCur(S, x.acc)} />}
                            {x.type === 'transfer' && <Amount value={x.amount} className="text-muted-foreground" cur={accCur(S, x.acc)} />}
                          </TableCell>
                        </TableRow>
                      )
                    })}
                  </TableBody>
                </Table>
              )}
            </section>

            <div className="flex flex-col gap-5">
              {features.recurring && (
                <Block title="Akan datang" hint="Tagihan dan transaksi berulang yang jatuh tempo berikutnya." action={<Button variant="ghost" size="sm" className="-my-1.5 -mr-2" onClick={() => setView('recurring')}>{t('Kelola')}</Button>}>
                  {upcoming.length === 0 ? (
                    <p className="text-sm text-muted-foreground">{t('Belum ada tagihan berulang.')}</p>
                  ) : upcoming.map(r => {
                    const d = daysBetween(t0, r.next)
                    const label = r.note || catOf(S, r.cat)?.name || r.itype || (r.type === 'income' ? t('Pemasukan') : t('Pengeluaran'))
                    return (
                      <div key={r.id} className="flex items-center justify-between gap-3 text-sm">
                        <div className="min-w-0">
                          <div className="truncate font-medium">{t(label)}</div>
                          <div className={cn('text-xs', d < 0 ? 'text-expense' : d <= 3 ? 'text-warn' : 'text-muted-foreground')}>
                            {d < 0 ? t('Terlewat') : d === 0 ? t('Hari ini') : d === 1 ? t('Besok') : t('{days} hari lagi', { days: d })} · {dateLabel(r.next)}
                          </div>
                        </div>
                        <Amount value={r.type === 'income' ? r.amount : -r.amount} tone={r.type === 'income' ? 'income' : 'none'} sign={r.type === 'income'} className="shrink-0" cur={accCur(S, r.acc)} />
                      </div>
                    )
                  })}
                </Block>
              )}
              <Block title="Pengeluaran terbesar" hint="Tiga pengeluaran terbesar di periode yang dipilih.">
                {biggest.length === 0 ? (
                  <p className="text-sm text-muted-foreground">{t('Belum ada pengeluaran')}</p>
                ) : biggest.map((x, i) => {
                  const label = x.note || catOf(S, x.cat)?.name || t('Pengeluaran')
                  return (
                    <div key={x.id} className="flex items-center gap-3 text-sm">
                      <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-background/80 text-xs text-muted-foreground">{i + 1}</span>
                      <div className="min-w-0 flex-1">
                        <div className="truncate font-medium">{t(label)}</div>
                        <div className="text-xs text-muted-foreground">{dateLabel(x.date)}</div>
                      </div>
                      <Amount value={-bamt(S, x)} tone="expense" className="shrink-0" />
                    </div>
                  )
                })}
              </Block>
            </div>
          </div>
        </div>

      </div>
    </div>
  )
}
