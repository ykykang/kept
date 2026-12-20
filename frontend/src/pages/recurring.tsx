import { useState } from 'react'
import { ArrowDownLeftIcon, ArrowLeftRightIcon, ArrowUpRightIcon, MoreHorizontalIcon, PencilIcon, PlusIcon, RepeatIcon, Trash2Icon, type LucideIcon } from 'lucide-react'
import { Amount } from '@/components/amount'
import { Block } from '@/components/dashboard/widgets'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { MonthPicker } from '@/components/month-picker'
import { PageHeader } from '@/components/page-header'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { accCur, accName, advance, catOf, FREQS } from '@/lib/calc'
import { addDays, convert, dateLabel, daysBetween, parseDate, periodEnd, periodStart, today } from '@/lib/format'
import { tr, useT } from '@/lib/i18n'
import type { Freq, Recurring, TxType } from '@/lib/types'
import { cn } from '@/lib/utils'

const EXAMPLES = [
  { label: 'Gaji bulanan', preset: { type: 'income', itype: 'Gaji', freq: 'monthly' } },
  { label: 'Tagihan internet', preset: { type: 'expense', note: 'Tagihan internet', freq: 'monthly' } },
  { label: 'Cicilan', preset: { type: 'expense', note: 'Cicilan', freq: 'monthly' } },
] as const

/** Sections in display order, with the icon and soft color of each type. */
const KINDS: { type: TxType; title: string; icon: LucideIcon; chip: string }[] = [
  { type: 'income', title: 'Pemasukan', icon: ArrowDownLeftIcon, chip: 'bg-income/12 text-income' },
  { type: 'expense', title: 'Pengeluaran', icon: ArrowUpRightIcon, chip: 'bg-expense/12 text-expense' },
  { type: 'transfer', title: 'Transfer', icon: ArrowLeftRightIcon, chip: 'bg-muted text-muted-foreground' },
]

/** How many times a rule fires in an average month. */
const PER_MONTH: Record<Freq, number> = { daily: 365 / 12, weekly: 52 / 12, monthly: 1, yearly: 1 / 12 }

type Rule = Recurring

function daysUntil(date: string) {
  return daysBetween(today(), date)
}

function nextLabel(date: string) {
  const n = daysUntil(date)
  if (n < 0) return tr('Terlewat')
  if (n === 0) return tr('Hari ini')
  if (n === 1) return tr('Besok')
  if (n <= 30) return tr('Dalam {n} hari', { n })
  return dateLabel(date)
}

function recTitle(S: ReturnType<typeof useApp>['S'], r: Rule) {
  return r.type === 'income' ? r.itype ? tr(r.itype) : tr('Pemasukan') : r.type === 'expense' ? (catOf(S, r.cat)?.name ? tr(catOf(S, r.cat)!.name) : tr('Pengeluaran')) : tr('Transfer')
}

/** Every date a rule fires between from and to (inclusive). Dates before the rule's next date already became transactions. */
function occurrences(r: Rule, from: string, to: string): string[] {
  const out: string[] = []
  let d = r.next
  for (let i = 0; i < 400 && d <= to; i++) {
    if (d >= from) out.push(d)
    d = advance({ freq: r.freq, next: d, day: r.day })
  }
  return out
}

/** Edit, pause and delete actions shared by the list rows. */
function useRuleActions(r: Rule) {
  const { S, mutate, openTxForm } = useApp()
  const { t } = useT()
  const title = recTitle(S, r)
  return {
    edit: () => openTxForm({ rec: true, id: r.id }),
    toggle: () => mutate(() => api('PUT', '/api/recurring/' + r.id, { ...r, active: !r.active }), r.active ? t('Dijeda') : t('Diaktifkan')),
    del: () => {
      if (!confirm(t('Hapus transaksi berulang "{title}"?', { title }))) return
      mutate(() => api('DELETE', '/api/recurring/' + r.id), t('Dihapus'))
    },
  }
}

function RuleRow({ r, kind }: { r: Rule; kind: (typeof KINDS)[number] }) {
  const { S } = useApp()
  const { t } = useT()
  const { edit, toggle, del } = useRuleActions(r)
  const Icon = kind.icon
  const title = recTitle(S, r)
  const acc = r.type === 'transfer' ? `${accName(S, r.acc)} → ${accName(S, r.to)}` : accName(S, r.acc)
  const late = r.active && daysUntil(r.next) < 0
  const goal = r.goal ? S.goals.find(g => g.id === r.goal) : undefined
  return (
    <li role="button" tabIndex={0} onClick={edit} onKeyDown={e => { if (e.key === 'Enter') edit() }}
      className={cn('flex cursor-pointer items-center gap-3 px-2 py-3 outline-none transition-colors hover:bg-muted/40 focus-visible:ring-3 focus-visible:ring-ring/50', !r.active && 'opacity-60')}>
      <span className={cn('flex size-10 shrink-0 items-center justify-center rounded-full', kind.chip)}><Icon className="size-5" /></span>
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium">{title}{r.note && <span className="font-normal text-muted-foreground"> · {r.note}</span>}</span>
        <span className="block truncate text-xs text-muted-foreground">{t(FREQS[r.freq])} · {acc}{goal && ` · ${goal.name}`}</span>
      </span>
      <span className="flex shrink-0 flex-col items-end gap-0.5">
        <Amount value={r.amount} tone={r.type === 'transfer' ? 'none' : r.type} className="font-medium" cur={accCur(S, r.acc)} />
        <span className={cn('text-xs', late ? 'text-expense' : 'text-muted-foreground')}>
          {r.active ? `${nextLabel(r.next)}${daysUntil(r.next) > 1 && daysUntil(r.next) <= 30 ? ` · ${dateLabel(r.next)}` : ''}` : t('Dijeda')}
        </span>
      </span>
      <span className="hidden sm:block" onClick={e => e.stopPropagation()}>
        <Switch size="sm" checked={r.active} onCheckedChange={toggle} aria-label={r.active ? t('Jeda') : t('Aktifkan')} />
      </span>
      <span onClick={e => e.stopPropagation()}>
        <DropdownMenu>
          <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" className="text-muted-foreground" aria-label={t('Aksi {name}', { name: title })} />}><MoreHorizontalIcon /></DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-auto min-w-36">
            <DropdownMenuItem onClick={edit}><PencilIcon />{t('Edit')}</DropdownMenuItem>
            <DropdownMenuItem onClick={toggle}>{r.active ? t('Jeda') : t('Aktifkan')}</DropdownMenuItem>
            <DropdownMenuItem variant="destructive" onClick={del}><Trash2Icon />{t('Hapus')}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </span>
    </li>
  )
}

/** Month grid with each rule's due dates. Chips on wide screens, dots on narrow ones; the agenda below lists the same items. */
function CalendarView({ rules, month }: { rules: Rule[]; month: string }) {
  const { S, openTxForm } = useApp()
  const { t } = useT()
  const start = periodStart(month), end = periodEnd(month)
  const byDate = new Map<string, Rule[]>()
  for (const r of rules) if (r.active) for (const d of occurrences(r, start, end)) byDate.set(d, [...(byDate.get(d) ?? []), r])
  const dates = Array.from({ length: daysBetween(start, end) + 1 }, (_, i) => addDays(start, i))
  const sp = parseDate(start)
  const lead = (new Date(sp.y, sp.m - 1, sp.d).getDay() + 6) % 7 // Monday = 0
  const cells: (string | null)[] = [...Array(lead).fill(null), ...dates]
  const agenda = [...byDate.entries()].sort((a, b) => a[0].localeCompare(b[0]))
  const net = agenda.reduce((s, [, rs]) => s + rs.reduce((x, r) => x + (r.type === 'income' ? 1 : r.type === 'expense' ? -1 : 0) * convert(r.amount, accCur(S, r.acc)), 0), 0)
  const wk = Array.from({ length: 7 }, (_, i) => new Date(2024, 0, 1 + i).toLocaleDateString(undefined, { weekday: 'short' }))
  const todayStr = today()
  const kindOf = (r: Rule) => KINDS.find(k => k.type === r.type)!
  return (
    <div className="flex flex-col gap-5">
      <Block>
        <div className="grid grid-cols-7 gap-1 text-center text-xs text-muted-foreground">{wk.map(w => <span key={w}>{w}</span>)}</div>
        <div className="grid grid-cols-7 gap-1">
          {cells.map((d, i) => {
            if (d == null) return <span key={i} />
            const rs = byDate.get(d) ?? []
            return (
              <div key={d} className={cn('flex min-h-14 flex-col gap-1 rounded-xl bg-background/70 p-1.5 md:min-h-24', d === todayStr && 'ring-2 ring-foreground/60')}>
                <span className={cn('text-xs', d === todayStr ? 'font-medium' : 'text-muted-foreground')}>{parseDate(d).d}</span>
                <span className="flex flex-wrap gap-0.5 md:hidden">
                  {rs.slice(0, 4).map(r => <span key={r.id} className={cn('size-1.5 rounded-full', r.type === 'income' ? 'bg-income' : r.type === 'expense' ? 'bg-expense' : 'bg-muted-foreground')} />)}
                </span>
                <span className="hidden flex-col gap-0.5 md:flex">
                  {rs.slice(0, 2).map(r => (
                    <button key={r.id} type="button" onClick={() => openTxForm({ rec: true, id: r.id })}
                      className={cn('truncate rounded-md px-1.5 py-0.5 text-left text-[11px] leading-tight font-medium', kindOf(r).chip)}>{recTitle(S, r)}</button>
                  ))}
                  {rs.length > 2 && <span className="px-1 text-[11px] text-muted-foreground">+{rs.length - 2}</span>}
                </span>
              </div>
            )
          })}
        </div>
      </Block>

      <Block title="Jadwal bulan ini" action={agenda.length > 0 && <span className="text-xs text-muted-foreground">{t('Selisih')} <Amount value={net} sign tone="auto" className="font-medium" /></span>}>
        {agenda.length === 0 ? <p className="text-sm text-muted-foreground">{t('Tidak ada yang jatuh tempo bulan ini.')}</p> : (
          <ul className="-mx-2 divide-y divide-border/60">
            {agenda.flatMap(([d, rs]) => rs.map(r => {
              const k = kindOf(r), Icon = k.icon
              return (
                <li key={d + r.id} role="button" tabIndex={0} onClick={() => openTxForm({ rec: true, id: r.id })} onKeyDown={e => { if (e.key === 'Enter') openTxForm({ rec: true, id: r.id }) }}
                  className="flex cursor-pointer items-center gap-3 px-2 py-2.5 outline-none transition-colors hover:bg-background/60 focus-visible:ring-3 focus-visible:ring-ring/50">
                  <span className="w-14 shrink-0 text-xs text-muted-foreground">{dateLabel(d)}</span>
                  <span className={cn('flex size-8 shrink-0 items-center justify-center rounded-full', k.chip)}><Icon className="size-4" /></span>
                  <span className="min-w-0 flex-1 truncate text-sm font-medium">{recTitle(S, r)}</span>
                  <Amount value={r.amount} tone={r.type === 'transfer' ? 'none' : r.type} className="text-sm font-medium" cur={accCur(S, r.acc)} />
                </li>
              )
            }))}
          </ul>
        )}
      </Block>
    </div>
  )
}

export default function RecurringPage() {
  const { S, month, openTxForm } = useApp()
  const { t } = useT()
  const [view, setView] = useState<'list' | 'calendar'>('list')
  const rules = S.recurring

  // what the active rules add up to in an average month, in the base currency (transfers move money, they do not change it)
  const monthly = (type: TxType) => rules.filter(r => r.active && r.type === type)
    .reduce((s, r) => s + convert(r.amount, accCur(S, r.acc)) * PER_MONTH[r.freq], 0)
  const inc = monthly('income'), exp = monthly('expense')

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title={t('Tagihan & berulang')}
        description={t('Dibuat otomatis saat jatuh tempo, termasuk yang terlewat.')}
        actions={<Button onClick={() => openTxForm({ rec: true })}><PlusIcon />{t('Berulang')}</Button>}
      />

      {rules.length === 0 ? (
        <EmptyBox icon={RepeatIcon} title={t('Belum ada transaksi berulang')} description={t('Otomatiskan yang terjadi rutin, seperti gaji, tagihan, atau cicilan.')}>
          <div className="flex flex-wrap justify-center gap-2">
            <Button onClick={() => openTxForm({ rec: true })}><PlusIcon />{t('Berulang')}</Button>
            {EXAMPLES.map(e => (
              <Button key={e.label} variant="outline" onClick={() => openTxForm({ rec: true, preset: e.preset })}>{t(e.label)}</Button>
            ))}
          </div>
        </EmptyBox>
      ) : <>
        <Block>
          <div className="grid grid-cols-3 gap-4">
            {([['Pemasukan', inc, 'income'], ['Pengeluaran', exp, 'expense'], ['Selisih', inc - exp, 'auto']] as const).map(([l, v, tone]) => (
              <div key={l} className="flex flex-col gap-1.5">
                <span className="text-sm text-muted-foreground">{t(l)}</span>
                <Amount value={v} tone={tone} className="text-2xl font-semibold tracking-tight" />
                <span className="text-xs text-muted-foreground">{t('per bulan')}</span>
              </div>
            ))}
          </div>
        </Block>

        <div className="flex flex-wrap items-center justify-between gap-3">
          <Tabs value={view} onValueChange={v => setView(v as 'list' | 'calendar')}>
            <TabsList>
              <TabsTrigger value="list">{t('Daftar')}</TabsTrigger>
              <TabsTrigger value="calendar">{t('Kalender')}</TabsTrigger>
            </TabsList>
          </Tabs>
          {view === 'calendar' && <MonthPicker />}
        </div>

        {view === 'calendar' ? <CalendarView rules={rules} month={month} /> : (
          <div className="flex flex-col gap-5">
            {KINDS.map(k => {
              const list = rules.filter(r => r.type === k.type).sort((a, b) => Number(b.active) - Number(a.active) || a.next.localeCompare(b.next))
              if (list.length === 0) return null
              const sum = k.type === 'transfer' ? null : monthly(k.type)
              return (
                <Block key={k.type} className="gap-4">
                  <div className="flex items-baseline gap-2">
                    <h2 className="font-medium">{t(k.title)}</h2>
                    <span className="text-sm text-muted-foreground">{list.length}</span>
                    {sum != null && <span className="ml-auto text-sm text-muted-foreground"><Amount value={sum} className="font-medium text-foreground" /> {t('per bulan')}</span>}
                  </div>
                  <ul className="-mx-2 divide-y divide-border/60">
                    {list.map(r => <RuleRow key={r.id} r={r} kind={k} />)}
                  </ul>
                </Block>
              )
            })}
          </div>
        )}
      </>}
    </div>
  )
}
