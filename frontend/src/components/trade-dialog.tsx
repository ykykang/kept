import { AlertCircleIcon } from 'lucide-react'
import { useState } from 'react'
import { FieldLabel, MoneyInput, MoreOptions, sheetContentClass } from '@/components/form-bits'
import { KvSelect } from '@/components/kv-select'
import { Segmented } from '@/components/segmented'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { LOT, balances } from '@/lib/calc'
import { fmt as fmtCur, num, today } from '@/lib/format'

/** IDX stocks are always in rupiah. */
const fmt = (n: number) => fmtCur(n, 'IDR')
import { tr, useT } from '@/lib/i18n'
import { useInvestments } from '@/lib/ledger'
import type { InvEvent } from '@/lib/types'

type Kind = InvEvent['kind']

/** Record a buy, sell, or dividend on a broker account (RDN). The RDN cash changes automatically. */
export function TradeDialog({ acc: accInit, ticker: tickerInit, kind: kindInit = 'buy', open, onClose }: {
  acc?: string; ticker?: string; kind?: Kind; open: boolean; onClose: () => void
}) {
  const { t } = useT()
  const { S, mutate } = useApp()
  const rdns = S.accounts.filter(a => a.type === 'investment')
  const positions = useInvestments(S).data?.positions ?? []
  const [kind, setKind] = useState<Kind>(kindInit)
  const [acc, setAcc] = useState(accInit ?? rdns[0]?.id ?? '')
  const [ticker, setTicker] = useState(tickerInit ?? '')
  const [unit, setUnit] = useState<'lot' | 'lembar'>('lot')
  const [qty, setQty] = useState('')
  const [price, setPrice] = useState('')
  const [fee, setFee] = useState('')
  const [amount, setAmount] = useState('')
  const [date, setDate] = useState(today())
  const [note, setNote] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [quoting, setQuoting] = useState(false)

  const code = ticker.trim().toUpperCase()
  const held = positions.find(p => p.acc === acc && p.ticker === code)?.qty ?? 0
  const known = [...new Set(positions.filter(p => kind === 'buy' || (p.acc === acc && (kind === 'dividend' || p.qty > 0))).map(p => p.ticker))]
  const lembar = (+qty || 0) * (unit === 'lot' ? LOT : 1)
  const gross = lembar * (+price || 0)
  const total = kind === 'buy' ? gross + (+fee || 0) : gross - (+fee || 0)
  const rdnCash = balances(S)[acc] ?? 0

  const fillPrice = async () => {
    if (!code) return setErr(tr('Isi kode saham'))
    setErr(''); setQuoting(true)
    try {
      const q = await api<{ price: number }>('GET', '/api/invest/quote/' + code)
      setPrice(String(q.price))
    } catch (e) { setErr(e instanceof Error ? e.message : tr('Gagal mengambil harga')) }
    setQuoting(false)
  }

  const save = async () => {
    if (!acc) return setErr(tr('Pilih akun sekuritas'))
    if (!code) return setErr(tr('Isi kode saham'))
    if (kind === 'dividend') { if (!(+amount > 0)) return setErr(tr('Isi jumlah dividen')) }
    else {
      if (!(lembar > 0)) return setErr(tr('Isi jumlah saham'))
      if (!(+price > 0)) return setErr(tr('Isi harga per lembar'))
      if (kind === 'sell' && lembar > held + 1e-9) return setErr(tr('Jumlah jual melebihi saham yang dipegang'))
    }
    setErr(''); setBusy(true)
    const body = kind === 'dividend'
      ? { kind, acc, ticker: code, date, amount: +amount, note: note.trim() }
      : { kind, acc, ticker: code, date, qty: lembar, price: +price, fee: +fee || 0, note: note.trim() }
    const ok = await mutate(() => api('POST', '/api/invest/events', body),
      kind === 'buy' ? tr('Pembelian dicatat') : kind === 'sell' ? tr('Penjualan dicatat') : tr('Dividen dicatat'))
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Dialog open={open} onOpenChange={o => { if (!o) onClose() }}>
      <DialogContent className={sheetContentClass}>
        <DialogHeader className="gap-1.5">
          <DialogTitle className="pr-8 text-base font-medium">{t('Catat transaksi saham')}</DialogTitle>
          <DialogDescription>{t('Kas RDN ikut berubah otomatis. Beli dan jual tidak dihitung sebagai pengeluaran atau pemasukan.')}</DialogDescription>
        </DialogHeader>
        <form className="grid grid-cols-[minmax(0,1fr)] gap-5" onSubmit={e => { e.preventDefault(); void save() }}>
          <Segmented<Kind> value={kind} onChange={setKind} className="w-full [&>button]:flex-1"
            options={[{ value: 'buy', label: t('Beli') }, { value: 'sell', label: t('Jual') }, { value: 'dividend', label: t('Dividen') }]} />

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-2">
              <FieldLabel htmlFor="tr-acc">{t('Sekuritas (RDN)')}</FieldLabel>
              <KvSelect value={acc} onChange={setAcc} options={rdns.map(a => ({ value: a.id, label: a.name }))} />
              <p className="text-xs text-muted-foreground">{t('Kas RDN')} <span className="num">{fmt(rdnCash)}</span></p>
            </div>
            <div className="grid gap-2">
              <FieldLabel htmlFor="tr-code">{t('Kode saham')}</FieldLabel>
              <Input id="tr-code" list="tr-codes" value={ticker} onChange={e => setTicker(e.target.value.toUpperCase().replace(/[^A-Z0-9.-]/g, ''))}
                placeholder="BBCA" autoComplete="off" autoFocus={!tickerInit} className="h-9 uppercase" maxLength={12} />
              <datalist id="tr-codes">{known.map(k => <option key={k} value={k} />)}</datalist>
            </div>
          </div>

          {kind === 'dividend' ? (
            <div className="grid gap-2">
              <FieldLabel htmlFor="tr-amt">{t('Dividen diterima (bersih)')}</FieldLabel>
              <MoneyInput cur="IDR" id="tr-amt" big value={amount} onChange={setAmount} />
              <p className="text-xs text-muted-foreground">{t('Masuk ke kas RDN dan dicatat sebagai pemasukan tipe Dividen.')}</p>
            </div>
          ) : (
            <>
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid gap-2">
                  <div className="flex items-center justify-between">
                    <FieldLabel htmlFor="tr-qty">{t('Jumlah')}</FieldLabel>
                    <Segmented<'lot' | 'lembar'> value={unit} onChange={setUnit} className="[&>button]:px-2 [&>button]:py-0.5 [&>button]:text-xs"
                      options={[{ value: 'lot', label: 'Lot' }, { value: 'lembar', label: t('Lembar') }]} />
                  </div>
                  <Input id="tr-qty" inputMode="decimal" value={qty} onChange={e => setQty(e.target.value.replace(/[^\d.]/g, ''))} placeholder="0" className="h-9" />
                  {kind === 'sell' && code && (
                    <p className="text-xs text-muted-foreground">
                      {t('Dipegang')} <span className="num">{num(held / LOT)}</span> lot ·{' '}
                      <button type="button" className="underline underline-offset-2 hover:text-foreground" onClick={() => setQty(String(unit === 'lot' ? held / LOT : held))}>{t('Semua')}</button>
                    </p>
                  )}
                </div>
                <div className="grid gap-2">
                  <div className="flex items-center justify-between">
                    <FieldLabel htmlFor="tr-price">{t('Harga per lembar')}</FieldLabel>
                    <button type="button" disabled={quoting || !code} onClick={() => void fillPrice()} className="text-xs text-brand underline-offset-2 hover:underline disabled:opacity-40">
                      {quoting ? t('Mengambil...') : t('Harga sekarang')}
                    </button>
                  </div>
                  <MoneyInput cur="IDR" id="tr-price" value={price} onChange={setPrice} />
                  {lembar > 0 && <p className="text-xs text-muted-foreground"><span className="num">{num(lembar)}</span> {t('lembar')}</p>}
                </div>
              </div>
              <div className="grid gap-2">
                <FieldLabel htmlFor="tr-fee">{t('Biaya (komisi + pajak)')}</FieldLabel>
                <MoneyInput cur="IDR" id="tr-fee" value={fee} onChange={setFee} placeholder="0" />
              </div>
              {gross > 0 && (
                <div className="flex items-baseline justify-between rounded-xl bg-muted/60 px-4 py-3 text-sm">
                  <span className="text-muted-foreground">{kind === 'buy' ? t('Kas RDN berkurang') : t('Kas RDN bertambah')}</span>
                  <span className="num text-lg font-medium">{fmt(Math.max(total, 0))}</span>
                </div>
              )}
              {kind === 'buy' && total > rdnCash && gross > 0 && (
                <p className="-mt-3 text-xs text-warn">{t('Melebihi kas RDN. Transfer dana ke RDN dulu supaya saldonya tidak negatif.')}</p>
              )}
            </>
          )}

          <MoreOptions>
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="grid gap-2">
                <FieldLabel htmlFor="tr-date">{t('Tanggal')}</FieldLabel>
                <Input id="tr-date" type="date" value={date} onChange={e => setDate(e.target.value)} className="h-9" />
              </div>
              <div className="grid gap-2">
                <FieldLabel htmlFor="tr-note">{t('Catatan')}</FieldLabel>
                <Input id="tr-note" value={note} onChange={e => setNote(e.target.value)} className="h-9" maxLength={200} />
              </div>
            </div>
          </MoreOptions>

          {err && <p role="alert" className="flex items-center gap-1.5 text-sm text-destructive"><AlertCircleIcon className="size-4 shrink-0" />{err}</p>}
          <Button type="submit" className="h-10 w-full" disabled={busy}>{busy ? t('Menyimpan...') : t('Simpan')}</Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
