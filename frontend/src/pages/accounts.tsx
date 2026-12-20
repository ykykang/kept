import { useState } from 'react'
import { ChevronDownIcon, EllipsisIcon, PencilIcon, SlidersHorizontalIcon, WalletIcon } from 'lucide-react'
import { AccountFormDialog, AdjustDialog } from '@/components/account-dialogs'
import { Amount } from '@/components/amount'
import { AreaChart, Block, StackBar } from '@/components/dashboard/widgets'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { PageHeader } from '@/components/page-header'
import { Button } from '@/components/ui/button'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { useApp } from '@/lib/app-context'
import { ACC_TYPES, GROUPS, allocation, loanTotals, type Balances } from '@/lib/calc'
import { baseCur, convert, fmt, monthLabel } from '@/lib/format'
import { useT } from '@/lib/i18n'
import { useAccountViews, useInvestments, useNetworth, type AccountView } from '@/lib/ledger'
import { ACC_STYLE } from '@/lib/theme'
import { cn } from '@/lib/utils'

/** One account: icon, name and type on the left, balance on the right. The whole row opens the editor. */
function AccRow({ a, balance, stocks, onEdit, onAdjust }: { a: AccountView; balance: number; stocks: number; onEdit: () => void; onAdjust: () => void }) {
  const { S } = useApp()
  const { t } = useT()
  const al = allocation(S, a, balance)
  const style = ACC_STYLE[a.type]
  const Icon = style.icon
  const negative = a.type !== 'investment' && balance < 0
  const foreign = (a.currency || 'IDR') !== baseCur()
  return (
    <li role="button" tabIndex={0} onClick={onEdit} onKeyDown={e => { if (e.key === 'Enter') onEdit() }}
      className="flex cursor-pointer items-center gap-3 px-2 py-3 outline-none transition-colors hover:bg-muted/40 focus-visible:ring-3 focus-visible:ring-ring/50">
      <span className={cn('flex size-10 shrink-0 items-center justify-center rounded-full', style.chip)}><Icon className="size-5" /></span>
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium">{a.name}</span>
        <span className="block truncate text-xs text-muted-foreground">
          {t(ACC_TYPES[a.type].label)}{foreign && ` · ${a.currency}`}{a.note && ` · ${a.note}`}
        </span>
        {al.goals.length > 0 && <span className="block truncate text-xs text-muted-foreground">{t('Tujuan')}: {al.goals.map(g => g.name).join(', ')}</span>}
      </span>
      <span className="flex shrink-0 flex-col items-end gap-0.5">
        <Amount value={balance} cur={a.currency} tone={negative ? 'expense' : 'none'} className="font-medium" />
        {a.type === 'investment' && stocks > 0 && <span className="text-xs text-muted-foreground">{t('Saham')} <span className="num">{fmt(stocks, 'IDR')}</span></span>}
        {foreign && <span className="num text-xs text-muted-foreground">≈ {fmt(convert(balance + stocks, a.currency))}</span>}
        {al.goals.length > 0 && (
          <span className={cn('text-xs', al.free < 0 ? 'text-expense' : 'text-muted-foreground')}>
            {al.free < 0 ? t('Kurang untuk tujuan') : t('Bebas')} <span className="num">{fmt(Math.abs(al.free), a.currency)}</span>
          </span>
        )}
        {negative && (
          <span className="text-xs text-expense">{t('Saldo negatif')} · <button type="button" className="underline underline-offset-2" onClick={e => { e.stopPropagation(); onAdjust() }}>{t('Sesuaikan saldo')}</button></span>
        )}
      </span>
      <span onClick={e => e.stopPropagation()}>
        <DropdownMenu>
          <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={t('Aksi {name}', { name: a.name })} className="text-muted-foreground" />}><EllipsisIcon /></DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-auto min-w-36">
            <DropdownMenuItem onClick={onEdit}><PencilIcon />{t('Edit')}</DropdownMenuItem>
            <DropdownMenuItem onClick={onAdjust}><SlidersHorizontalIcon />{t('Sesuaikan saldo')}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </span>
    </li>
  )
}

export default function AccountsPage() {
  const { S } = useApp()
  const { t } = useT()
  const [form, setForm] = useState<{ acc: AccountView | null } | null>(null)
  const [adjust, setAdjust] = useState<AccountView | null>(null)
  const [closed, setClosed] = useState<Record<string, boolean>>({})
  // accounts and their balances, stock positions and net worth are all worked out by the server; S (reloaded after every change) triggers the refetch
  const { accounts, ready, failed } = useAccountViews(S)
  const b: Balances = Object.fromEntries(accounts.map(a => [a.id, a.balance]))
  const investments = useInvestments(S).data
  const stocksOf = (a: AccountView) => investments?.byAcc[a.id]?.value ?? 0
  const valueOf = (a: AccountView) => convert(b[a.id] + stocksOf(a), a.currency || 'IDR') // in the base currency

  const groups = (Object.keys(GROUPS) as (keyof typeof GROUPS)[]).map(g => {
    const list = accounts.filter(a => ACC_TYPES[a.type].group === g)
    return { g, list, sum: list.reduce((s, a) => s + valueOf(a), 0) }
  }).filter(x => x.list.length > 0)

  const { lent, borrowed } = loanTotals(S)
  const assets = groups.reduce((s, x) => s + x.sum, 0) + lent
  const worth = useNetworth(S).data
  const net = worth?.total ?? assets - borrowed // = assets - borrowed

  // change against the previous month's snapshot, as on the dashboard
  const snaps = (worth?.snapshots ?? []).slice(-12)
  const series = snaps.map(s => s.book)
  const prev = series.length >= 2 ? series[series.length - 2] : null
  const change = prev == null ? null : net - prev
  const pct = prev == null || change == null || prev === 0 ? null : (change / Math.abs(prev)) * 100

  const none = ready && !failed && accounts.length === 0
  const add = () => setForm({ acc: null })
  const bar = [...groups.map(x => ({ id: x.g, name: t(GROUPS[x.g]), v: x.sum })), { id: 'recv', name: t('Piutang'), v: lent }].filter(x => x.v > 0)

  return (
    <div className="flex flex-col gap-5">
      <PageHeader title={t('Akun')} actions={<Button onClick={add}>{t('Tambah akun')}</Button>} />

      {failed && <p className="text-sm text-muted-foreground">{t('Gagal memuat akun')}</p>}

      {none && (
        <EmptyBox icon={WalletIcon} title={t('Belum ada akun')} description={t('Mulai dengan akun bank atau dompet tunai.')}>
          <Button onClick={add}>{t('Tambah akun')}</Button>
        </EmptyBox>
      )}

      {ready && !failed && !none && <>
        <Block>
          <div className="flex flex-col gap-1.5">
            <span className="text-sm text-muted-foreground">{t('Total saldo')}</span>
            <Amount value={net} className="text-4xl font-semibold tracking-tight" />
            {change != null && (
              <span className="text-xs text-muted-foreground">
                <Amount value={change} sign tone="auto" className="font-medium" />
                {pct != null && <span className="num"> ({pct >= 0 ? '+' : '−'}{Math.abs(pct).toFixed(1)}%)</span>} {t('dari bulan lalu')}
              </span>
            )}
          </div>
          {series.length >= 2 && <div>
            <AreaChart values={series} className="relative h-36 w-full" />
            <div className="mt-2 flex justify-between text-xs text-muted-foreground">
              <span>{monthLabel(snaps[0].month)}</span><span>{monthLabel(snaps[snaps.length - 1].month)}</span>
            </div>
          </div>}
        </Block>

        <div className="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_20rem]">
          <div className="flex flex-col gap-5">
            {groups.map(({ g, list, sum }) => (
              <Collapsible key={g} open={!closed[g]} onOpenChange={o => setClosed(c => ({ ...c, [g]: !o }))}>
                <Block className="gap-4">
                  <CollapsibleTrigger className="flex w-full items-center gap-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring">
                    <ChevronDownIcon className={cn('size-4 shrink-0 text-muted-foreground transition-transform', closed[g] && '-rotate-90')} />
                    <span className="font-medium">{t(GROUPS[g])}</span>
                    <span className="text-sm text-muted-foreground">{t('{n} akun', { n: list.length })}</span>
                    <Amount value={sum} className="ml-auto text-2xl font-semibold tracking-tight" />
                  </CollapsibleTrigger>
                  <CollapsibleContent>
                    <ul className="-mx-2 divide-y divide-border/60">
                      {list.map(a => <AccRow key={a.id} a={a} balance={b[a.id]} stocks={stocksOf(a)} onEdit={() => setForm({ acc: a })} onAdjust={() => setAdjust(a)} />)}
                    </ul>
                  </CollapsibleContent>
                </Block>
              </Collapsible>
            ))}
          </div>

          <Block title="Ringkasan" className="lg:sticky lg:top-4">
            <div className="flex items-baseline justify-between">
              <span className="font-medium">{t('Aset')}</span><Amount value={assets} className="text-lg font-semibold tracking-tight" />
            </div>
            <StackBar items={bar} />
            <div className="flex items-baseline justify-between border-t pt-4">
              <span className="font-medium">{t('Kewajiban')}</span><Amount value={borrowed} className="text-lg font-semibold tracking-tight" />
            </div>
          </Block>
        </div>
      </>}

      {form && <AccountFormDialog key={form.acc?.id ?? 'new'} account={form.acc} open onClose={() => setForm(null)} />}
      {adjust && <AdjustDialog key={adjust.id} account={adjust} open onClose={() => setAdjust(null)} />}
    </div>
  )
}
