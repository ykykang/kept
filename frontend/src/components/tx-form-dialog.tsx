import { useEffect, useMemo, useRef, useState, type RefObject } from 'react'
import {
  AlertCircleIcon, ArrowDownLeftIcon, ArrowLeftIcon, ArrowLeftRightIcon, ArrowUpDownIcon, ArrowUpRightIcon, SparklesIcon, Trash2Icon,
  type LucideIcon,
} from 'lucide-react'
import { Chip, FieldLabel, MoneyInput, MoreOptions } from '@/components/form-bits'
import { AccountPicker } from '@/components/account-picker'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { useApp, type TxFormOpts } from '@/lib/app-context'
import { FREQS, accCur, advance, uid } from '@/lib/calc'
import { convert, curDec, addDays, fmt, numStr, parseDate, today } from '@/lib/format'
import { savedFeedback } from '@/lib/feedback'
import { lastUsed, rememberUsed, shortMoney, suggestCategory } from '@/lib/suggest'
import { deleteWithUndo } from '@/lib/undo'
import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'
import type { Freq, Recurring, Tx, TxType } from '@/lib/types'

const freqEntries = Object.entries(FREQS) as [Freq, string][]

/** Type tabs: each type has its own icon and accent so the form always shows what is being recorded. */
const TYPE_TABS: { value: TxType; label: string; icon: LucideIcon; on: string; tint: string }[] = [
  { value: 'expense', label: 'Keluar', icon: ArrowUpRightIcon, on: 'border-expense/40 bg-expense/12 text-expense', tint: '[&_span]:text-expense' },
  { value: 'income', label: 'Masuk', icon: ArrowDownLeftIcon, on: 'border-income/40 bg-income/12 text-income', tint: '[&_span]:text-income' },
  { value: 'transfer', label: 'Transfer', icon: ArrowLeftRightIcon, on: 'border-foreground/30 bg-foreground/8 text-foreground', tint: '' },
]
const TOP_CATS = 8
/** One-tap amount increments, offered only for currencies without decimals. */
const QUICK_AMOUNTS = [10_000, 50_000, 100_000, 500_000]

/** Transaction form as a full page (replaces the page content while open). */
export function TxFormPage() {
  const { t } = useT()
  const { txForm, closeTxForm } = useApp()
  const amountRef = useRef<HTMLInputElement>(null)
  const edit = useEditSource(txForm)
  useEffect(() => {
    if (edit.status !== 'missing') return
    toast.error(t('Transaksi tidak ditemukan'))
    closeTxForm()
  }, [edit.status, t, closeTxForm])
  if (!txForm) return null
  return (
    <div className="mx-auto flex w-full max-w-xl flex-col gap-6 animate-in fade-in duration-300">
      <Button variant="ghost" size="sm" className="-ml-2 w-fit text-muted-foreground" onClick={closeTxForm}>
        <ArrowLeftIcon /> {t('Kembali')}
      </Button>
      {edit.status === 'ready'
        ? <TxFormBody key={JSON.stringify(txForm)} opts={txForm} src={edit.tx} amountRef={amountRef} />
        : <div aria-busy className="flex flex-col gap-4"><Skeleton className="h-10 w-full rounded-xl" /><Skeleton className="h-40 w-full rounded-3xl" /><Skeleton className="h-24 w-full rounded-3xl" /></div>}
    </div>
  )
}

/**
 * The transaction an edit form starts from. A new transaction or a recurring template needs nothing fetched; an existing
 * transaction comes with the click that opened the form, or is asked of the server by its id.
 */
function useEditSource(opts: TxFormOpts | null): { status: 'ready'; tx?: Tx } | { status: 'loading' | 'missing' } {
  const id = opts && !opts.rec && !opts.tx ? opts.id : undefined
  const [got, setGot] = useState<{ id: string; tx: Tx | null } | null>(null)
  useEffect(() => {
    if (!id) return
    let live = true
    api<Tx>('GET', '/api/v1/transactions/' + encodeURIComponent(id))
      .then(tx => { if (live) setGot({ id, tx }) })
      .catch(() => { if (live) setGot({ id, tx: null }) })
    return () => { live = false }
  }, [id])
  if (!opts) return { status: 'loading' }
  if (!id) return { status: 'ready', tx: opts.tx }
  if (got?.id !== id) return { status: 'loading' }
  return got.tx ? { status: 'ready', tx: got.tx } : { status: 'missing' }
}

/** Goals as toggle chips: tap one to tag the transaction, tap it again to untag. */
function GoalChips({ value, onChange }: { value: string; onChange: (id: string) => void }) {
  const { S } = useApp()
  return (
    <div className="flex flex-wrap gap-1.5">
      {S.goals.map(g => <Chip key={g.id} active={value === g.id} onClick={() => onChange(value === g.id ? '' : g.id)}>{g.name}</Chip>)}
    </div>
  )
}

function TxFormBody({ opts, src: srcTx, amountRef }: { opts: TxFormOpts; src?: Tx; amountRef: RefObject<HTMLInputElement | null> }) {
  const { t } = useT()
  const { S, recent, mutate, closeTxForm, setView } = useApp()
  const rec = !!opts.rec
  const src: Tx | Recurring | undefined = rec ? S.recurring.find(x => x.id === opts.id) : srcTx
  const editing = !!src
  const init = {
    type: 'expense' as TxType, date: today(), amount: '' as string | number, acc: S.accounts[0]?.id ?? '', to: '', cat: '',
    itype: S.incomeTypes[0] ?? '', note: '', freq: 'monthly' as Freq, ...(opts.preset || {}),
    ...(src ?? {}),
  } as { type: TxType; date: string; next?: string; amount: string | number; acc: string; to: string; cat: string; itype: string; note: string; freq: Freq; goal?: string; origAmount?: number; origCur?: string; toAmount?: number }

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
  const [goal, setGoal] = useState(S.goals.some(g => g.id === init.goal) ? init.goal! : '')
  const [repeat, setRepeat] = useState(false)
  const [freq, setFreq] = useState<Freq>(init.freq)
  // note and date live in the main form now; "more options" only holds the rarely used fields
  const [more, setMore] = useState((type === 'transfer' && !!cat) || (type === 'expense' && !!init.goal))
  const [allCats, setAllCats] = useState(false)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const suggestion = useMemo(() => {
    if (type === 'income' || cat || !note.trim()) return null
    const id = suggestCategory(S, note, recent)
    return S.categories.find(c => c.id === id) ?? null
  }, [S, recent, type, cat, note])

  // choosing a goal also points the form at the account that keeps its money
  const pickGoal = (id: string) => {
    const g = S.goals.find(x => x.id === id)
    setGoal(id)
    if (!g?.acc) return
    if (type === 'income') setAcc(g.acc)
    else if (type === 'transfer' && g.acc !== acc) { setTo(g.acc); setRecvTxt(null) }
  }
  const setAcc = (id: string) => { setAccRaw(id); setEntCur(accCur(S, id)); setCharged(null); setRecvTxt(null) }
  const setType = (t: TxType) => {
    setTypeRaw(t)
    if (!fresh) return
    const l = lastUsed(t)
    if (valid(l.acc)) setAcc(l.acc!)
    setCat(t !== 'income' && l.cat && S.categories.some(c => c.id === l.cat) ? l.cat : '')
    if (l.itype && S.incomeTypes.includes(l.itype)) setItype(l.itype)
  }

  // hooks must run before the early return below
  const orderedCats = useMemo(() => {
    const count: Record<string, number> = {}
    for (const t of recent) if (t.cat) count[t.cat] = (count[t.cat] || 0) + 1
    const last = lastUsed(type).cat
    return [...S.categories].sort((x, y) =>
      Number(y.id === last) - Number(x.id === last) || (count[y.id] || 0) - (count[x.id] || 0))
  }, [recent, S.categories, type])

  if (S.accounts.length === 0) {
    return (
      <>
        <h1 className="text-base font-medium">{t('Transaksi')}</h1>
        <p className="text-sm text-muted-foreground">{t('Belum ada akun. Tambah akun dulu sebelum mencatat transaksi.')}</p>
        <Button className="h-10 w-full" onClick={() => { closeTxForm(); setView('accounts') }}>{t('Ke halaman Akun')}</Button>
      </>
    )
  }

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
      itype: type === 'income' ? itype : '', note: note.trim(), goal,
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
      ok = await mutate(() => api('POST', '/api/transactions', { id: '', ...o, date, rid: '' }))
      if (ok) {
        const toastId = toast.success(t('Transaksi disimpan'))
        void savedFeedback(S, { ...o, date }).then(description => { if (description) toast.success(t('Transaksi disimpan'), { id: toastId, description }) })
      }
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

  const tab = TYPE_TABS.find(x => x.value === type)!
  const amountNum = +amount || 0
  // one-tap increments only make sense for whole-unit currencies (IDR), not for e.g. USD
  const showQuick = curDec(amtCur) === 0 && !foreign

  /** Category field, shared by expenses (main form) and transfers (more options). */
  const categoryField = (hint?: string) => (
    <div className="grid gap-2">
      <div className="flex items-center justify-between gap-3">
        <FieldLabel hint={hint}>{t('Kategori')}</FieldLabel>
        {suggestion && (
          <button type="button" onClick={() => setCat(suggestion.id)}
            className="flex min-w-0 items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-foreground">
            <SparklesIcon className="size-3.5 shrink-0" />
            <span className="shrink-0">{t('Saran:')}</span>
            <span className="truncate font-medium text-foreground">{suggestion.name}</span>
          </button>
        )}
      </div>
      <div className="flex flex-wrap gap-1.5">
        {shownCats.map(c => (
          <Chip key={c.id} active={cat === c.id} onClick={() => setCat(cat === c.id ? '' : c.id)}>{c.name}</Chip>
        ))}
        {hiddenCount > 0 && <Chip onClick={() => setAllCats(true)} className="border-dashed text-muted-foreground">{t('+ lainnya')}</Chip>}
      </div>
      {orderedCats.length === 0 && <p className="text-xs text-muted-foreground">{t('Belum ada kategori. Atur di Pengaturan.')}</p>}
    </div>
  )

  return (
    <>
      <h1 className="text-lg font-medium">{title}</h1>
      <form
        className="grid grid-cols-[minmax(0,1fr)] gap-6"
        onSubmit={e => { e.preventDefault(); save(false) }}
        // Cmd/Ctrl+Enter = save and start the next one
        onKeyDown={e => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !editing && !rec && !repeat && !busy) { e.preventDefault(); save(true) } }}
      >
        <div role="radiogroup" aria-label={t('Jenis')} className="grid grid-cols-3 gap-1.5 rounded-xl bg-muted p-1">
          {TYPE_TABS.map(o => (
            <button key={o.value} type="button" role="radio" aria-checked={type === o.value} onClick={() => setType(o.value)}
              className={cn(
                'flex h-9 items-center justify-center gap-1.5 rounded-lg border text-sm font-medium outline-none transition-colors focus-visible:ring-3 focus-visible:ring-ring/50 [&_svg]:size-4',
                type === o.value ? o.on : 'border-transparent text-muted-foreground hover:text-foreground',
              )}>
              <o.icon aria-hidden />{t(o.label)}
            </button>
          ))}
        </div>

        {/* amount: the one thing every transaction needs, so it gets the most room */}
        <div className="grid gap-3 rounded-2xl border bg-muted/30 p-4">
          <FieldLabel htmlFor="tx-amount">{t('Jumlah')}</FieldLabel>
          <div className={tab.tint}>
            <MoneyInput id="tx-amount" big value={amount} onChange={v => { setAmount(v); setCharged(null); setRecvTxt(null) }} inputRef={amountRef} autoFocus cur={amtCur} className="text-foreground" />
          </div>
          {showQuick && (
            <div className="flex flex-wrap gap-1.5">
              {QUICK_AMOUNTS.map(n => (
                <Chip key={n} onClick={() => { setAmount(String(amountNum + n)); setCharged(null); setRecvTxt(null) }}>+{shortMoney(n)}</Chip>
              ))}
            </div>
          )}
          {/* what it was for, and when: always visible, the note also drives the category suggestion */}
          <div className="grid gap-2.5 border-t pt-3">
            <label htmlFor="tx-note" className="sr-only">{t('Catatan')}</label>
            <Input id="tx-note" value={note} onChange={e => setNote(e.target.value)} placeholder={t('mis. makan siang')} className="h-10 bg-background" />
            {!rec && (
              <div className="flex flex-wrap items-center gap-2">
                <label htmlFor="tx-date" className="sr-only">{t('Tanggal')}</label>
                <Chip active={date === today()} onClick={() => setDate(today())}>{t('Hari ini')}</Chip>
                <Chip active={date === yesterday} onClick={() => setDate(yesterday)}>{t('Kemarin')}</Chip>
                <Input id="tx-date" type="date" value={date} onChange={e => setDate(e.target.value)}
                  className={cn('h-8 min-w-36 flex-1 bg-background', date !== today() && date !== yesterday && 'border-foreground')} />
              </div>
            )}
          </div>
          {foreign && (
            <div className="grid gap-1.5 rounded-xl bg-background p-3">
              <FieldLabel htmlFor="tx-charged" hint={t('kurs otomatis, bisa diubah')}>{t('Dibebankan ke akun ({cur})', { cur: accV })}</FieldLabel>
              <MoneyInput id="tx-charged" value={chargedVal} onChange={setCharged} cur={accV} />
            </div>
          )}
        </div>

        {type === 'expense' && categoryField()}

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

        {/* accounts: a transfer reads top to bottom as "from" -> "to", with the swap between them */}
        <div className="grid gap-2">
          <FieldLabel>{accLabel}</FieldLabel>
          <AccountPicker value={acc} onChange={id => { setAcc(id); if (id === to) setTo('') }} label={accLabel} />
        </div>
        {type === 'transfer' && (
          <div className="grid gap-2">
            <div className="flex items-center justify-between">
              <FieldLabel>{t('Ke')}</FieldLabel>
              <button type="button" disabled={!to} onClick={() => { const a = acc; setAcc(to); setTo(a) }}
                className="flex items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-foreground disabled:pointer-events-none disabled:opacity-40">
                <ArrowUpDownIcon className="size-3.5" />{t('Tukar')}
              </button>
            </div>
            <AccountPicker value={to} onChange={v => { setTo(v); setRecvTxt(null) }} exclude={acc} label={t('Ke')} />
          </div>
        )}
        {cross && (
          <div className="grid gap-1.5 rounded-xl bg-muted/50 p-3">
            <FieldLabel htmlFor="tx-recv" hint={t('kurs otomatis, bisa diubah')}>{t('Diterima di akun tujuan ({cur})', { cur: toV })}</FieldLabel>
            <MoneyInput id="tx-recv" value={recvVal} onChange={setRecvTxt} cur={toV} />
          </div>
        )}

        {type !== 'expense' && S.goals.length > 0 && (
          <div className="grid gap-2">
            <FieldLabel hint={t('opsional')}>{t('Untuk tujuan')}</FieldLabel>
            <GoalChips value={goal} onChange={id => (id ? pickGoal(id) : setGoal(''))} />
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

        {(type === 'transfer' || (type === 'expense' && S.goals.length > 0) || (!rec && !editing)) && (
          <MoreOptions open={more} onOpenChange={setMore}>
            {type === 'transfer' && categoryField(t('mis. Goal untuk setor investasi'))}
            {type === 'expense' && S.goals.length > 0 && (
              <div className="grid gap-2">
                <FieldLabel hint={t('mengurangi dana tujuan')}>{t('Diambil dari tujuan')}</FieldLabel>
                <GoalChips value={goal} onChange={setGoal} />
              </div>
            )}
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
        )}

        {err && (
          <p role="alert" className="flex items-center gap-1.5 text-sm text-destructive">
            <AlertCircleIcon className="size-4 shrink-0" />{err}
          </p>
        )}

        <div className="grid gap-2">
          <div className="flex items-center gap-2">
            {editing && (
              <Button type="button" variant="outline" size="icon-lg" className="size-11 text-destructive" aria-label={t('Hapus')} onClick={del} disabled={busy}>
                <Trash2Icon />
              </Button>
            )}
            <Button type="submit" className="h-11 flex-1 justify-center gap-2 text-sm" disabled={busy}>
              {busy ? t('Menyimpan...') : <>{t('Simpan')}{amountNum > 0 && <span className="num opacity-70">· {fmt(amountNum, amtCur)}</span>}</>}
            </Button>
          </div>
          {!editing && !rec && (
            <button type="button" disabled={busy || repeat} onClick={() => save(true)}
              className="mx-auto flex items-center gap-2 text-xs text-muted-foreground transition-colors hover:text-foreground disabled:opacity-50">
              {t('Simpan & tambah lagi')}
              <kbd className="hidden rounded border px-1 font-sans text-[10px] md:inline">⌘↵</kbd>
            </button>
          )}
        </div>
      </form>
    </>
  )
}
