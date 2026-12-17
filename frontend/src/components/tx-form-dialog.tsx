import { useMemo, useRef, useState, type RefObject } from 'react'
import { AlertCircleIcon, ArrowLeftIcon, ArrowUpDownIcon, Trash2Icon } from 'lucide-react'
import { Chip, FieldLabel, MoneyInput, MoreOptions } from '@/components/form-bits'
import { AccountPicker } from '@/components/account-picker'
import { Segmented } from '@/components/segmented'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { useApp, type TxFormOpts } from '@/lib/app-context'
import { FREQS, accCur, advance, uid } from '@/lib/calc'
import { convert, dateLabel, addDays, numStr, parseDate, today } from '@/lib/format'
import { savedFeedback } from '@/lib/feedback'
import { lastUsed, rememberUsed, suggestCategory } from '@/lib/suggest'
import { deleteWithUndo } from '@/lib/undo'
import { useT } from '@/lib/i18n'
import type { Freq, Recurring, Tx, TxType } from '@/lib/types'

const freqEntries = Object.entries(FREQS) as [Freq, string][]

const TYPE_TABS: { value: TxType; label: string }[] = [
  { value: 'expense', label: 'Keluar' },
  { value: 'income', label: 'Masuk' },
  { value: 'transfer', label: 'Transfer' },
]
const TOP_CATS = 8

/** Transaction form as a full page (replaces the page content while open). */
export function TxFormPage() {
  const { t } = useT()
  const { txForm, closeTxForm } = useApp()
  const amountRef = useRef<HTMLInputElement>(null)
  if (!txForm) return null
  return (
    <div className="mx-auto flex w-full max-w-xl flex-col gap-6 animate-in fade-in duration-300">
      <Button variant="ghost" size="sm" className="-ml-2 w-fit text-muted-foreground" onClick={closeTxForm}>
        <ArrowLeftIcon /> {t('Kembali')}
      </Button>
      <TxFormBody key={JSON.stringify(txForm)} opts={txForm} amountRef={amountRef} />
    </div>
  )
}

function TxFormBody({ opts, amountRef }: { opts: TxFormOpts; amountRef: RefObject<HTMLInputElement | null> }) {
  const { t } = useT()
  const { S, mutate, closeTxForm, setView } = useApp()
  const rec = !!opts.rec
  const src = (opts.id ? (rec ? S.recurring : S.tx).find(x => x.id === opts.id) : undefined) as (Tx | Recurring | undefined)
  const editing = !!src
  const init = {
    type: 'expense' as TxType, date: today(), amount: '' as string | number, acc: S.accounts[0]?.id ?? '', to: '', cat: '',
    itype: S.incomeTypes[0] ?? '', note: '', freq: 'monthly' as Freq, ...(opts.preset || {}),
    ...(src ?? {}),
  } as { type: TxType; date: string; next?: string; amount: string | number; acc: string; to: string; cat: string; itype: string; note: string; freq: Freq; origAmount?: number; origCur?: string; toAmount?: number }

  const fresh = !src && !opts.preset
  const valid = (id?: string) => !!id && S.accounts.some(a => a.id === id)
  if (fresh) {
    const l = lastUsed(init.type)
    if (valid(l.acc)) init.acc = l.acc!
    else if (valid(l.anyAcc)) init.acc = l.anyAcc!
    if (l.cat && S.categories.some(c => c.id === l.cat)) init.cat = l.cat
    if (l.itype && S.incomeTypes.includes(l.itype)) init.itype = l.itype
  }

  const [type, setTypeRaw] = useState<TxType>(init.type)
  const [date, setDate] = useState(rec && src ? (src as Recurring).next : init.date)
  // Transaction in a currency other than the account's: amount = what was typed (origAmount), "charged" = amount in the account
  const foreignInit = !rec && !!init.origCur && (init.origAmount ?? 0) > 0
  const [entCur, setEntCur] = useState(foreignInit ? init.origCur! : accCur(S, init.acc))
  const [amount, setAmount] = useState(foreignInit ? numStr(init.origAmount!, init.origCur!) : init.amount ? numStr(+init.amount, accCur(S, init.acc)) : '')
  const [charged, setCharged] = useState<string | null>(foreignInit ? numStr(+init.amount, accCur(S, init.acc)) : null)
  const [recvTxt, setRecvTxt] = useState<string | null>(init.toAmount ? numStr(init.toAmount, accCur(S, init.to)) : null)
  const [acc, setAccRaw] = useState(init.acc)
  const [to, setTo] = useState(init.to)
  const [cat, setCat] = useState(init.cat)
  const [itype, setItype] = useState(init.itype)
  const [note, setNote] = useState(init.note)
  const [repeat, setRepeat] = useState(false)
  const [freq, setFreq] = useState<Freq>(init.freq)
  const [more, setMore] = useState(!!init.note.trim() || (!rec && !!src && date !== today()) || (type === 'transfer' && !!cat))
  const [allCats, setAllCats] = useState(false)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const suggestion = useMemo(() => {
    if (type === 'income' || cat || !note.trim()) return null
    const id = suggestCategory(S, note)
    return S.categories.find(c => c.id === id) ?? null
  }, [S, type, cat, note])

  const setAcc = (id: string) => { setAccRaw(id); setEntCur(accCur(S, id)); setCharged(null); setRecvTxt(null) }
  const setType = (t: TxType) => {
    setTypeRaw(t)
    if (!fresh) return
    const l = lastUsed(t)
    if (valid(l.acc)) setAcc(l.acc!)
    setCat(t !== 'income' && l.cat && S.categories.some(c => c.id === l.cat) ? l.cat : '')
    if (l.itype && S.incomeTypes.includes(l.itype)) setItype(l.itype)
  }

  if (S.accounts.length === 0) {
    return (
      <>
        <h1 className="text-base font-medium">{t('Transaksi')}</h1>
        <p className="text-sm text-muted-foreground">{t('Belum ada akun. Tambah akun dulu sebelum mencatat transaksi.')}</p>
        <Button className="h-10 w-full" onClick={() => { closeTxForm(); setView('accounts') }}>{t('Ke halaman Akun')}</Button>
      </>
    )
  }

  const orderedCats = useMemo(() => {
    const count: Record<string, number> = {}
    for (const t of S.tx) if (t.cat) count[t.cat] = (count[t.cat] || 0) + 1
    const last = lastUsed(type).cat
    return [...S.categories].sort((x, y) =>
      Number(y.id === last) - Number(x.id === last) || (count[y.id] || 0) - (count[x.id] || 0))
  }, [S.tx, S.categories, type])
  let shownCats = allCats ? orderedCats : orderedCats.slice(0, TOP_CATS)
  const selCat = orderedCats.find(c => c.id === cat)
  if (selCat && !shownCats.includes(selCat)) shownCats = [...shownCats.slice(0, TOP_CATS - 1), selCat]
  const hiddenCount = orderedCats.length - shownCats.length
  const accV = accCur(S, acc), toV = to ? accCur(S, to) : accV
  const cross = type === 'transfer' && !!to && toV !== accV
  // the transaction currency follows the account; only old transactions already in another currency keep theirs
  const ec = foreignInit ? entCur : accV
  const foreign = !rec && type !== 'transfer' && ec !== accV
  const amtCur = type === 'transfer' || rec ? accV : ec
  const autoCharged = numStr(convert(+amount || 0, ec, accV), accV)
  const chargedVal = charged ?? autoCharged
  const autoRecv = numStr(convert(+amount || 0, accV, toV), toV)
  const recvVal = recvTxt ?? autoRecv
  const accLabel = type === 'transfer' ? t('Dari') : type === 'income' ? t('Masuk ke akun') : t('Akun')
  const title = rec ? (editing ? t('Edit transaksi berulang') : t('Tambah transaksi berulang')) : editing ? t('Edit transaksi') : t('Transaksi baru')
  const yesterday = addDays(today(), -1)
  const dateText = date === today() ? t('Hari ini') : date === yesterday ? t('Kemarin') : date ? dateLabel(date) : t('Pilih tanggal')

  const save = async (again = false) => {
    const amt = +amount
    if (!(amt > 0)) return setErr(t('Jumlah harus lebih dari 0'))
    if (!date) return setErr(t('Tanggal wajib diisi'))
    if (!S.accounts.some(a => a.id === acc)) return setErr(t('Pilih akun'))
    if (type === 'transfer') {
      if (!to) return setErr(t('Pilih akun tujuan'))
      if (to === acc) return setErr(t('Akun asal dan tujuan tidak boleh sama'))
    }
    setErr('')
    if (foreign && !(+chargedVal > 0)) return setErr(t('Isi jumlah yang dibebankan ke akun'))
    const o = {
      type, amount: foreign ? +chargedVal : amt, acc, to: type === 'transfer' ? to : '', cat: type === 'income' ? '' : cat,
      itype: type === 'income' ? itype : '', note: note.trim(),
      toAmount: cross ? +recvVal || 0 : 0, origAmount: foreign ? amt : 0, origCur: foreign ? ec : '',
    }
    const day = parseDate(date).d
    setBusy(true)
    let ok: boolean
    if (rec) {
      ok = await mutate(async () => {
        if (src) await api('PUT', '/api/recurring/' + src.id, { ...src, ...o, freq, next: date, day, active: (src as Recurring).active })
        else await api('POST', '/api/recurring', { id: '', ...o, freq, next: date, day, active: true })
      }, t('Transaksi berulang disimpan'))
    } else if (src) {
      ok = await mutate(() => api('PUT', '/api/transactions/' + src.id, { ...src, ...o, date }), t('Transaksi diperbarui'))
    } else if (repeat) {
      const rid = uid()
      const r = { id: rid, ...o, freq, day, active: true, next: advance({ freq, next: date, day }) }
      ok = await mutate(async () => {
        await api('POST', '/api/transactions', { id: '', ...o, date, rid })
        await api('POST', '/api/recurring', r)
      }, t('Transaksi berulang disimpan'))
    } else {
      let created: Tx | undefined
      ok = await mutate(async () => { created = await api<Tx>('POST', '/api/transactions', { id: '', ...o, date, rid: '' }) })
      if (ok) toast.success(t('Transaksi disimpan'), { description: savedFeedback(S, { ...o, date, id: created?.id }) || undefined })
    }
    setBusy(false)
    if (!ok) return
    rememberUsed(o)
    if (again) {
      setAmount(''); setNote(''); setErr('')
      setTimeout(() => amountRef.current?.focus(), 0)
    } else closeTxForm()
  }

  const del = async () => {
    if (!src) return
    const base = rec ? '/api/recurring' : '/api/transactions'
    setBusy(true)
    const ok = await deleteWithUndo({
      label: rec ? 'Transaksi berulang' : 'Transaksi', mutate,
      remove: () => api('DELETE', base + '/' + src.id),
      restore: () => api('POST', base, src),
    })
    setBusy(false)
    if (ok) closeTxForm()
  }

  const freqChips = (
    <div className="flex flex-wrap gap-2">
      {freqEntries.map(([v, label]) => <Chip key={v} active={freq === v} onClick={() => setFreq(v)}>{t(label)}</Chip>)}
    </div>
  )

  return (
    <>
      <h1 className="text-lg font-medium">{title}</h1>
      <form className="grid grid-cols-[minmax(0,1fr)] gap-5" onSubmit={e => { e.preventDefault(); save(false) }}>
        <Segmented<TxType> value={type} onChange={setType} options={TYPE_TABS.map(o => ({ ...o, label: t(o.label) }))} className="w-full [&>button]:flex-1" />

        {!rec && (
          <button type="button" onClick={() => setMore(true)}
            className="-mb-2 w-fit text-xs text-muted-foreground transition-colors hover:text-foreground">
            {dateText}
          </button>
        )}

        <div className="grid gap-2">
          <div className="flex items-center justify-between">
            <FieldLabel htmlFor="tx-amount">{t('Jumlah')}</FieldLabel>
          </div>
          <MoneyInput id="tx-amount" big value={amount} onChange={v => { setAmount(v); setCharged(null); setRecvTxt(null) }} inputRef={amountRef} autoFocus cur={amtCur} />
          {foreign && (
            <div className="grid gap-1.5 rounded-xl bg-muted/50 p-3">
              <FieldLabel htmlFor="tx-charged" hint={t('kurs otomatis, bisa diubah')}>{t('Dibebankan ke akun ({cur})', { cur: accV })}</FieldLabel>
              <MoneyInput id="tx-charged" value={chargedVal} onChange={setCharged} cur={accV} />
            </div>
          )}
        </div>

        {type === 'expense' && (
        <div className="grid gap-2">
          <FieldLabel>{t('Kategori')}</FieldLabel>
          <div className="flex flex-wrap gap-1.5">
            {shownCats.map(c => (
              <Chip key={c.id} active={cat === c.id} onClick={() => setCat(cat === c.id ? '' : c.id)}>{c.name}</Chip>
            ))}
            {hiddenCount > 0 && <Chip onClick={() => setAllCats(true)} className="border-dashed text-muted-foreground">{t('+ lainnya')}</Chip>}
          </div>
          {orderedCats.length === 0 && <p className="text-xs text-muted-foreground">{t('Belum ada kategori. Atur di Pengaturan.')}</p>}
        </div>
        )}

        {type === 'income' && S.incomeTypes.length > 0 && (
          <div className="grid gap-2">
            <FieldLabel>{t('Jenis pemasukan')}</FieldLabel>
            <div className="flex flex-wrap gap-1.5">
              {S.incomeTypes.map(i => (
                <Chip key={i} active={itype === i} onClick={() => setItype(i)}>{t(i)}</Chip>
              ))}
            </div>
          </div>
        )}

        <div className="grid gap-2">
          <div className="flex items-center justify-between">
            <FieldLabel>{accLabel}</FieldLabel>
            {type === 'transfer' && (
              <button type="button" disabled={!to} onClick={() => { const a = acc; setAcc(to); setTo(a) }}
                className="flex items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-foreground disabled:pointer-events-none disabled:opacity-40">
                <ArrowUpDownIcon className="size-3.5" />{t('Tukar')}
              </button>
            )}
          </div>
          <AccountPicker value={acc} onChange={id => { setAcc(id); if (id === to) setTo('') }} label={accLabel} />
        </div>
        {type === 'transfer' && (
          <div className="grid gap-2">
            <FieldLabel>{t('Ke')}</FieldLabel>
            <AccountPicker value={to} onChange={v => { setTo(v); setRecvTxt(null) }} exclude={acc} label={t('Ke')} />
          </div>
        )}
        {cross && (
          <div className="grid gap-1.5 rounded-xl bg-muted/50 p-3">
            <FieldLabel htmlFor="tx-recv" hint={t('kurs otomatis, bisa diubah')}>{t('Diterima di akun tujuan ({cur})', { cur: toV })}</FieldLabel>
            <MoneyInput id="tx-recv" value={recvVal} onChange={setRecvTxt} cur={toV} />
          </div>
        )}

        {rec && (
          <>
            <div className="grid gap-2">
              <FieldLabel>{t('Diulang')}</FieldLabel>
              {freqChips}
            </div>
            <div className="grid gap-2">
              <FieldLabel htmlFor="tx-date">{t('Mulai tanggal')}</FieldLabel>
              <Input id="tx-date" type="date" value={date} onChange={e => setDate(e.target.value)} className="h-9" />
            </div>
          </>
        )}

        <MoreOptions open={more} onOpenChange={setMore}>
          {!rec && (
            <div className="grid gap-2">
              <FieldLabel htmlFor="tx-date">{t('Tanggal')}</FieldLabel>
              <div className="flex flex-wrap items-center gap-2">
                <Chip active={date === today()} onClick={() => setDate(today())}>{t('Hari ini')}</Chip>
                <Chip active={date === yesterday} onClick={() => setDate(yesterday)}>{t('Kemarin')}</Chip>
                <Input id="tx-date" type="date" value={date} onChange={e => setDate(e.target.value)} className="h-8 min-w-36 flex-1" />
              </div>
            </div>
          )}
          {type === 'transfer' && (
          <div className="grid gap-2">
            <FieldLabel hint={t('mis. Goal untuk setor investasi')}>{t('Kategori')}</FieldLabel>
            <div className="flex flex-wrap gap-1.5">
              {shownCats.map(c => (
                <Chip key={c.id} active={cat === c.id} onClick={() => setCat(cat === c.id ? '' : c.id)}>{c.name}</Chip>
              ))}
              {hiddenCount > 0 && <Chip onClick={() => setAllCats(true)} className="border-dashed text-muted-foreground">{t('+ lainnya')}</Chip>}
            </div>
            {orderedCats.length === 0 && <p className="text-xs text-muted-foreground">{t('Belum ada kategori. Atur di Pengaturan.')}</p>}
          </div>
          )}
          <div className="grid gap-2">
            <FieldLabel htmlFor="tx-note">{t('Catatan')}</FieldLabel>
            <Input id="tx-note" value={note} onChange={e => setNote(e.target.value)} placeholder={t('mis. makan siang')} className="h-9" />
            {suggestion && (
              <button type="button" onClick={() => setCat(suggestion.id)}
                className="w-fit text-xs text-muted-foreground underline-offset-2 hover:text-foreground hover:underline">
                {t('Saran:')} <span className="font-medium text-foreground">{suggestion.name}</span>
              </button>
            )}
          </div>
          {!rec && !editing && (
            <div className="grid gap-3">
              <div className="flex items-center justify-between gap-3">
                <label htmlFor="tx-repeat" className="grid cursor-pointer gap-0.5">
                  <span className="text-sm">{t('Jadikan berulang')}</span>
                  <span className="text-xs text-muted-foreground">{t('Dicatat otomatis sesuai jadwal')}</span>
                </label>
                <Switch id="tx-repeat" checked={repeat} onCheckedChange={setRepeat} />
              </div>
              {repeat && freqChips}
            </div>
          )}
        </MoreOptions>

        {err && (
          <p role="alert" className="flex items-center gap-1.5 text-sm text-destructive">
            <AlertCircleIcon className="size-4 shrink-0" />{err}
          </p>
        )}

        <div className="grid gap-2">
          <div className="flex items-center gap-2">
            {editing && (
              <Button type="button" variant="outline" size="icon-lg" className="size-10 text-destructive" aria-label={t('Hapus')} onClick={del} disabled={busy}>
                <Trash2Icon />
              </Button>
            )}
            <Button type="submit" className="h-10 flex-1" disabled={busy}>{busy ? t('Menyimpan...') : t('Simpan')}</Button>
          </div>
          {!editing && !rec && (
            <button type="button" disabled={busy || repeat} onClick={() => save(true)}
              className="mx-auto text-xs text-muted-foreground transition-colors hover:text-foreground disabled:opacity-50">
              {t('Simpan & tambah lagi')}
            </button>
          )}
        </div>
      </form>
    </>
  )
}
