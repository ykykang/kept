import { useEffect, useMemo, useRef, useState } from 'react'
import { SquarePenIcon } from 'lucide-react'
import { toast } from 'sonner'
import { AccountPicker } from '@/components/account-picker'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { useT } from '@/lib/i18n'
import { accCur, accName, catOf } from '@/lib/calc'
import { addDays, dateLabel, fmt, today } from '@/lib/format'
import { parseQuick } from '@/lib/quick-parse'
import { savedFeedback } from '@/lib/feedback'
import { favorites, rememberUsed } from '@/lib/suggest'
import type { Tx } from '@/lib/types'

// Indonesian keys; translated at render time
const TYPE_LABEL = { expense: 'Pengeluaran', income: 'Pemasukan', transfer: 'Transfer' } as const

/** Quick-add bar: "makan 25rb bca" then Enter. */
export function QuickAdd() {
  const { t } = useT()
  const { S, recent, mutate, openTxForm } = useApp()
  const [text, setText] = useState('')
  const [focus, setFocus] = useState(false)
  const [busy, setBusy] = useState(false)
  const ref = useRef<HTMLInputElement>(null)
  const favs = useMemo(() => favorites(S, recent), [S, recent])
  const parsedRaw = useMemo(() => (text.trim() ? parseQuick(text, S, recent) : null), [text, S, recent])
  // the account can be picked manually via cards; reset when the text mentions another account
  const [accPick, setAccPick] = useState('')
  useEffect(() => { setAccPick('') }, [parsedRaw?.acc])
  const parsed = useMemo(() => (parsedRaw && parsedRaw.type !== 'transfer' && accPick && S.accounts.some(a => a.id === accPick) ? { ...parsedRaw, acc: accPick } : parsedRaw), [parsedRaw, accPick, S.accounts])

  useEffect(() => {
    const h = (e: KeyboardEvent) => {
      if (e.key !== '/' || e.metaKey || e.ctrlKey || e.altKey) return
      const el = e.target as HTMLElement
      if (el.closest('input,textarea,select,[contenteditable],[role=dialog]')) return
      e.preventDefault(); ref.current?.focus()
    }
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [])

  const submit = async () => {
    if (!text.trim() || busy) return
    const p = parsed
    if (!p) {
      toast.error(t('Tulis nominal, mis. 25rb'))
      openTxForm({ preset: { note: text.trim() } })
      setText('')
      return
    }
    if (p.type === 'transfer' && (!p.to || p.to === p.acc)) {
      toast.error(t('Transfer perlu dua akun, mis. "transfer 500rb bca ke gopay"'))
      openTxForm({ preset: { ...p } })
      setText('')
      return
    }
    if (await record(p)) { setText(''); setAccPick('') }
  }

  const record = async (p: NonNullable<typeof parsed>) => {
    setBusy(true)
    let created: Tx | undefined
    const ok = await mutate(async () => {
      created = await api<Tx>('POST', '/api/transactions', { id: '', ...p, rid: '' })
    })
    setBusy(false)
    if (!ok) return false
    rememberUsed(p)
    const id = created?.id
    const opts = {
      duration: 8000,
      action: id ? { label: t('Urungkan'), onClick: () => { void mutate(() => api('DELETE', '/api/transactions/' + id), t('Dibatalkan')) } } : undefined,
    }
    // the toast is up at once; the month total and streak (worked out by the server) join it when they arrive
    const toastId = toast.success(t('Tercatat'), opts)
    void savedFeedback(S, p).then(description => { if (description) toast.success(t('Tercatat'), { ...opts, id: toastId, description }) })
    return true
  }

  const when = parsed ? (parsed.date === today() ? t('hari ini') : parsed.date === addDays(today(), -1) ? t('kemarin') : dateLabel(parsed.date)) : ''
  const parts = parsed ? [
    t(TYPE_LABEL[parsed.type]), fmt(parsed.amount, accCur(S, parsed.acc)),
    parsed.type === 'income' ? t(parsed.itype) : t(catOf(S, parsed.cat)?.name ?? ''),
    parsed.type === 'transfer' ? `${accName(S, parsed.acc)} → ${accName(S, parsed.to)}` : accName(S, parsed.acc),
    when,
  ].filter(Boolean) as string[] : []

  return (
    <div className="relative w-full max-w-2xl">
      <div className="flex h-10 items-center gap-2 rounded-lg border bg-background pr-1.5 pl-3.5 focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/30">
        <input
          ref={ref} value={text} onChange={e => setText(e.target.value)} disabled={busy}
          onPaste={e => {
            const t = e.clipboardData.getData('text')
            if (t.length > 30) { e.preventDefault(); setText(t.replace(/\s+/g, ' ').trim().slice(0, 300)) }
          }}
          onFocus={() => setFocus(true)} onBlur={() => setFocus(false)}
          onKeyDown={e => { if (e.key === 'Enter') { e.preventDefault(); void submit() } else if (e.key === 'Escape') { setText(''); ref.current?.blur() } }}
          placeholder={t('Catat cepat, mis. makan 25rb bca')}
          aria-label={t('Catat transaksi cepat')}
          className="min-w-0 flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
        />
        {text.trim() && <kbd className="hidden shrink-0 rounded border px-1.5 py-0.5 text-[11px] text-muted-foreground sm:block">↵ Enter</kbd>}
        <Button
          type="button" variant="ghost" size="icon-sm" className="shrink-0 text-muted-foreground"
          title={t('Form lengkap')} aria-label={t('Buka form lengkap')} onClick={() => openTxForm()}
        ><SquarePenIcon /></Button>
      </div>
      {focus && !text.trim() && favs.length > 0 && (
        <div className="absolute top-full right-0 left-0 z-30 mt-1.5 rounded-lg border bg-popover px-3 py-2 text-xs text-muted-foreground shadow-sm">
          <p className="mb-1.5">{t('Sering dicatat')}</p>
          <div className="flex flex-wrap gap-1.5">
            {favs.map(f => (
              <button
                key={f.key} type="button" disabled={busy}
                onMouseDown={e => { e.preventDefault(); void record({ ...f.tx, date: today() }) }}
                className="rounded-full border px-2.5 py-1 text-xs text-foreground hover:bg-muted disabled:opacity-50"
              >{f.label}</button>
            ))}
          </div>
        </div>
      )}
      {focus && text.trim() && (
        <div onMouseDown={e => e.preventDefault()} className="absolute top-full right-0 left-0 z-30 mt-1.5 rounded-lg border bg-popover px-3 py-2 text-xs text-muted-foreground shadow-sm">
          {parsed ? (
            <>
            <div className="flex flex-wrap items-center gap-x-1.5">
              {parts.map((x, i) => (
                <span key={i} className="flex items-center gap-1.5">
                  {i > 0 && <span aria-hidden>·</span>}
                  <span className={i === 1 ? 'num font-medium text-foreground' : i === 0 ? 'text-foreground' : ''}>{x}</span>
                </span>
              ))}
              {parsed.note && <span className="truncate">· “{parsed.note}”</span>}
              <span className="ml-auto">{t('Enter untuk simpan')}</span>
            </div>
            {parsed.type !== 'transfer' && (
              <div className="mt-2.5 border-t pt-2.5">
                <p className="mb-1.5">{parsed.type === 'income' ? t('Masuk ke akun') : t('Akun')}</p>
                <AccountPicker value={parsed.acc} onChange={setAccPick} label={t('Akun')} />
              </div>
            )}
            </>
          ) : <span>{t('Tulis nominal, mis. 25rb')}</span>}
        </div>
      )}
    </div>
  )
}
