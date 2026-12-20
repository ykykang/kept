import { useEffect, useMemo, useRef, useState } from 'react'
import { FileSpreadsheetIcon } from 'lucide-react'
import { toast } from 'sonner'
import { FieldLabel, sheetContentClass } from '@/components/form-bits'
import { accountSelectGroups } from '@/lib/calc'
import { KvSelect } from '@/components/kv-select'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Switch } from '@/components/ui/switch'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { dateLabel, fmt } from '@/lib/format'
import { fetchAllTx, txQuery } from '@/lib/ledger'
import { cn } from '@/lib/utils'
import { useT } from '@/lib/i18n'
import type { TxType } from '@/lib/types'

const MAX_ROWS = 5000
const NONE = '-1'

/** CSV parser: double quotes, comma/semicolon separators, BOM. */
export function parseCsv(input: string): string[][] {
  const text = input.replace(/^﻿/, '')
  const first = text.split(/\r?\n/, 1)[0] ?? ''
  const delim = (first.match(/;/g)?.length ?? 0) > (first.match(/,/g)?.length ?? 0) ? ';' : ','
  const rows: string[][] = []
  let row: string[] = [], cell = '', q = false
  for (let i = 0; i < text.length; i++) {
    const c = text[i]
    if (q) {
      if (c === '"') { if (text[i + 1] === '"') { cell += '"'; i++ } else q = false } else cell += c
    } else if (c === '"') q = true
    else if (c === delim) { row.push(cell); cell = '' }
    else if (c === '\n' || c === '\r') {
      if (c === '\r' && text[i + 1] === '\n') i++
      row.push(cell); cell = ''
      if (row.some(x => x.trim())) rows.push(row)
      row = []
    } else cell += c
  }
  row.push(cell)
  if (row.some(x => x.trim())) rows.push(row)
  return rows
}

type DateFmt = 'auto' | 'ymd' | 'dmy' | 'mdy'
type NumFmt = 'auto' | 'id' | 'en'

const pad = (n: number) => String(n).padStart(2, '0')
function validYmd(y: number, m: number, d: number) {
  const dt = new Date(y, m - 1, d)
  return dt.getFullYear() === y && dt.getMonth() === m - 1 && dt.getDate() === d ? `${y}-${pad(m)}-${pad(d)}` : null
}
export function parseDateStr(raw: string, f: DateFmt): string | null {
  const m = raw.trim().match(/^(\d{1,4})[-/.](\d{1,2})[-/.](\d{1,4})/)
  if (!m) return null
  const a = +m[1], b = +m[2], c = +m[3]
  const kind = f === 'auto' ? (m[1].length === 4 ? 'ymd' : 'dmy') : f
  if (kind === 'ymd') return validYmd(a, b, c)
  const y = c < 100 ? 2000 + c : c
  return kind === 'dmy' ? validYmd(y, b, a) : validYmd(y, a, b)
}

export function parseNum(raw: string, f: NumFmt): number {
  let s = raw.trim()
  if (!s) return NaN
  let neg = false
  if (/^\(.*\)$/.test(s)) { neg = true; s = s.slice(1, -1) }
  if (/^-|-$/.test(s)) { neg = true }
  s = s.replace(/rp\.?/i, '').replace(/[^\d.,]/g, '')
  if (!s) return NaN
  const lastDot = s.lastIndexOf('.'), lastCom = s.lastIndexOf(',')
  let dec: '.' | ',' | '' = ''
  if (f === 'id') dec = ','
  else if (f === 'en') dec = '.'
  else if (lastDot >= 0 && lastCom >= 0) dec = lastDot > lastCom ? '.' : ','
  else if (lastDot >= 0 || lastCom >= 0) {
    const sep = lastDot >= 0 ? '.' : ','
    const parts = s.split(sep)
    dec = parts.length === 2 && parts[1].length !== 3 ? sep : ''
  }
  const norm = dec ? s.split(dec === '.' ? ',' : '.').join('').replace(dec, '.') : s.replace(/[.,]/g, '')
  const n = parseFloat(norm)
  return isNaN(n) ? NaN : neg ? -n : n
}

const guess = (header: string[], re: RegExp) => { const i = header.findIndex(h => re.test(h.trim().toLowerCase())); return i }

const TEMPLATE = 'Tanggal,Jumlah,Keterangan,Kategori,Jenis\n2025-01-05,25000,Makan siang,Makan,Keluar\n2025-01-06,5000000,Gaji Januari,,Masuk\n'
function downloadTemplate() {
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob(['﻿' + TEMPLATE], { type: 'text/csv;charset=utf-8' }))
  a.download = 'template-transaksi.csv'; a.click(); URL.revokeObjectURL(a.href)
}

interface Built { type: TxType; date: string; amount: number; cat: string; note: string; dup: boolean }

export function ImportDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className={cn(sheetContentClass, 'sm:max-w-2xl')}>
        {open && <ImportBody onClose={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function ColSelect({ label, value, onChange, headers, optional }: { label: string; value: number; onChange: (n: number) => void; headers: string[]; optional?: boolean }) {
  const { t } = useT()
  const opts = [...(optional ? [{ value: NONE, label: t('— tidak ada —') }] : []), ...headers.map((h, i) => ({ value: String(i), label: h.trim() || t('Kolom {n}', { n: i + 1 }) }))]
  return (
    <div className="grid gap-1.5">
      <FieldLabel>{t(label)}</FieldLabel>
      <KvSelect value={String(value)} onChange={v => onChange(+v)} options={opts} placeholder={t('Pilih kolom')} />
    </div>
  )
}

function ImportBody({ onClose }: { onClose: () => void }) {
  const { t } = useT()
  const { S, mutate } = useApp()
  const [step, setStep] = useState(1)
  const [fileName, setFileName] = useState('')
  const [rows, setRows] = useState<string[][]>([])
  const [truncated, setTruncated] = useState(false)
  const [acc, setAcc] = useState(S.accounts[0]?.id ?? '')
  const [map, setMap] = useState({ date: -1, amount: -1, note: -1, cat: -1, type: -1 })
  const [dateFmt, setDateFmt] = useState<DateFmt>('auto')
  const [numFmt, setNumFmt] = useState<NumFmt>('auto')
  const [skipDup, setSkipDup] = useState(true)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [drag, setDrag] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)

  const header = rows[0] ?? []
  const data = useMemo(() => rows.slice(1), [rows])

  const load = async (f: File | undefined) => {
    if (!f) return
    setErr('')
    const parsed = parseCsv(await f.text())
    if (parsed.length < 2) return setErr(t('File kosong atau tidak terbaca sebagai CSV.'))
    const h = parsed[0]
    setTruncated(parsed.length - 1 > MAX_ROWS)
    setRows(parsed.slice(0, MAX_ROWS + 1))
    setFileName(f.name)
    setMap({
      date: guess(h, /tanggal|tgl|date|waktu/), amount: guess(h, /jumlah|nominal|amount|nilai|total/),
      note: guess(h, /deskripsi|keterangan|catatan|note|description|memo|uraian/),
      cat: guess(h, /kategori|category/), type: guess(h, /jenis|tipe|type/),
    })
  }

  const parsedRows = useMemo(() => {
    const catByName = new Map(S.categories.map(c => [c.name.trim().toLowerCase(), c.id]))
    const ok: Built[] = []
    const skipped: Record<string, number> = {}
    const skip = (r: string) => { skipped[r] = (skipped[r] || 0) + 1 }
    for (const r of data) {
      const date = map.date >= 0 ? parseDateStr(r[map.date] ?? '', dateFmt) : null
      if (!date) { skip('tanggal tidak valid'); continue }
      const n = map.amount >= 0 ? parseNum(r[map.amount] ?? '', numFmt) : NaN
      if (!n || isNaN(n)) { skip('jumlah kosong/tidak valid'); continue }
      let type: TxType = n < 0 ? 'expense' : 'income'
      if (map.type >= 0) {
        const v = (r[map.type] ?? '').trim().toLowerCase()
        if (/masuk|income|pemasukan|credit|kredit|^cr$/.test(v)) type = 'income'
        else if (/keluar|expense|pengeluaran|debit|^db$/.test(v)) type = 'expense'
        else { skip('jenis tidak dikenali'); continue }
      }
      const note = map.note >= 0 ? (r[map.note] ?? '').trim() : ''
      const cat = type !== 'income' && map.cat >= 0 ? catByName.get((r[map.cat] ?? '').trim().toLowerCase()) ?? '' : ''
      const amount = Math.abs(n)
      ok.push({ type, date, amount, cat, note, dup: false })
    }
    return { ok, skipped }
  }, [data, map, dateFmt, numFmt, S])

  // Duplicates are looked for among what the user already has on the same dates, so only that stretch is fetched
  const dates = parsedRows.ok.map(x => x.date).sort()
  const from = dates[0] ?? '', to = dates[dates.length - 1] ?? ''
  const rangeKey = from && `${from}..${to}`
  const [known, setKnown] = useState<{ key: string; keys: Set<string> }>({ key: '', keys: new Set() })
  useEffect(() => {
    if (!rangeKey) return
    let live = true
    fetchAllTx(txQuery({ from, to }))
      .then(items => { if (live) setKnown({ key: rangeKey, keys: new Set(items.map(t => `${t.date}|${t.amount}|${t.note.trim().toLowerCase()}`)) }) })
      .catch(() => { if (live) setKnown({ key: rangeKey, keys: new Set() }) })
    return () => { live = false }
  }, [rangeKey, from, to])
  const checking = !!rangeKey && known.key !== rangeKey
  const result = useMemo(() => ({
    skipped: parsedRows.skipped,
    ok: parsedRows.ok.map(x => ({ ...x, dup: known.key === rangeKey && known.keys.has(`${x.date}|${x.amount}|${x.note.toLowerCase()}`) })),
  }), [parsedRows, known, rangeKey])

  const dups = result.ok.filter(x => x.dup).length
  const toSend = skipDup ? result.ok.filter(x => !x.dup) : result.ok
  const skippedTotal = Object.values(result.skipped).reduce((a, b) => a + b, 0)

  const next = () => {
    setErr('')
    if (step === 1) {
      if (!rows.length) return setErr(t('Pilih file CSV dulu.'))
      if (!acc) return setErr(t('Pilih akun tujuan.'))
    }
    if (step === 2) {
      if (map.date < 0) return setErr(t('Pilih kolom tanggal.'))
      if (map.amount < 0) return setErr(t('Pilih kolom jumlah.'))
    }
    setStep(step + 1)
  }

  const submit = async () => {
    if (!toSend.length) return setErr(t('Tidak ada baris untuk diimpor.'))
    const lain = S.incomeTypes.includes('Lainnya') ? 'Lainnya' : S.incomeTypes[0] ?? ''
    const payload = toSend.map(x => ({ type: x.type, date: x.date, amount: x.amount, acc, to: '', cat: x.cat, itype: x.type === 'income' ? lain : '', note: x.note }))
    setBusy(true)
    let created = 0
    const ok = await mutate(async () => { created = (await api<{ created: number }>('POST', '/api/transactions/bulk', payload)).created })
    setBusy(false)
    if (ok) { toast.success(t('{n} transaksi diimpor', { n: created })); onClose() }
  }

  return (
    <>
      <DialogHeader className="gap-1">
        <DialogTitle className="pr-8 text-base font-medium">{t('Impor CSV')}</DialogTitle>
        <DialogDescription>{t('Langkah {step} dari 3 · {name}', { step, name: t(['Pilih file', 'Petakan kolom', 'Pratinjau'][step - 1]) })}</DialogDescription>
      </DialogHeader>

      {step === 1 && (
        <div className="grid gap-5">
          <div
            onDragOver={e => { e.preventDefault(); setDrag(true) }} onDragLeave={() => setDrag(false)}
            onDrop={e => { e.preventDefault(); setDrag(false); void load(e.dataTransfer.files[0]) }}
            onClick={() => inputRef.current?.click()}
            className={cn('flex cursor-pointer flex-col items-center gap-2 rounded-xl border border-dashed px-4 py-10 text-center transition-colors hover:bg-muted/40', drag && 'bg-muted')}
          >
            <span className="flex size-12 items-center justify-center rounded-xl bg-muted text-muted-foreground"><FileSpreadsheetIcon className="size-5" /></span>
            {fileName
              ? <><p className="font-medium">{fileName}</p><p className="text-sm text-muted-foreground">{t('{n} baris data', { n: data.length })}{truncated && ' ' + t('(dibatasi {max})', { max: MAX_ROWS })}</p></>
              : <><p className="font-medium">{t('Tarik file CSV ke sini')}</p><p className="text-sm text-muted-foreground">{t('atau klik untuk memilih. Mendukung pemisah koma / titik-koma.')}</p></>}
            <input ref={inputRef} type="file" accept=".csv,.txt,text/csv" className="hidden" onChange={e => void load(e.target.files?.[0])} />
          </div>
          <div className="grid gap-2">
            <FieldLabel>{t('Akun tujuan')}</FieldLabel>
            <KvSelect value={acc} onChange={setAcc} groups={accountSelectGroups(S.accounts)} />
          </div>
          <button type="button" onClick={downloadTemplate} className="w-fit text-sm text-muted-foreground underline-offset-2 hover:text-foreground hover:underline">{t('Unduh template CSV')}</button>
        </div>
      )}

      {step === 2 && (
        <div className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <ColSelect label="Tanggal" value={map.date} onChange={n => setMap({ ...map, date: n })} headers={header} />
            <ColSelect label="Jumlah" value={map.amount} onChange={n => setMap({ ...map, amount: n })} headers={header} />
            <ColSelect label="Keterangan / catatan" value={map.note} onChange={n => setMap({ ...map, note: n })} headers={header} optional />
            <ColSelect label="Kategori (opsional)" value={map.cat} onChange={n => setMap({ ...map, cat: n })} headers={header} optional />
            <div className="sm:col-span-2">
              <ColSelect label="Jenis (jika tidak, ditentukan dari tanda jumlah: negatif = keluar)" value={map.type} onChange={n => setMap({ ...map, type: n })} headers={header} optional />
            </div>
            <div className="grid gap-1.5">
              <FieldLabel>{t('Format tanggal')}</FieldLabel>
              <KvSelect value={dateFmt} onChange={v => setDateFmt(v as DateFmt)} options={[
                { value: 'auto', label: t('Otomatis') }, { value: 'ymd', label: 'YYYY-MM-DD' },
                { value: 'dmy', label: 'DD/MM/YYYY atau DD-MM-YYYY' }, { value: 'mdy', label: 'MM/DD/YYYY' }]} />
            </div>
            <div className="grid gap-1.5">
              <FieldLabel>{t('Format angka')}</FieldLabel>
              <KvSelect value={numFmt} onChange={v => setNumFmt(v as NumFmt)} options={[
                { value: 'auto', label: t('Otomatis') }, { value: 'id', label: '1.234,56' }, { value: 'en', label: '1,234.56' }]} />
            </div>
          </div>
        </div>
      )}

      {step === 3 && (
        <div className="grid gap-4">
          <p className="text-sm">
            <span className="font-medium">{t('{n} baris valid', { n: result.ok.length })}</span>
            <span className="text-muted-foreground">{skippedTotal > 0 && ' · ' + t('{n} dilewati ({detail})', { n: skippedTotal, detail: Object.entries(result.skipped).map(([k, v]) => t('{n} {reason}', { n: v, reason: t(k) })).join(', ') })}</span>
          </p>
          {dups > 0 && (
            <label className="flex items-center justify-between gap-3 rounded-lg border px-3 py-2 text-sm">
              <span>{t('{n} kemungkinan duplikat (tanggal, jumlah, catatan sama)', { n: dups })}<span className="block text-xs text-muted-foreground">{t('Lewati agar tidak tercatat ganda')}</span></span>
              <Switch checked={skipDup} onCheckedChange={setSkipDup} />
            </label>
          )}
          <div className="overflow-x-auto rounded-xl border">
            <table className="w-full text-sm">
              <thead className="bg-muted/50 text-left text-muted-foreground">
                <tr><th className="px-3 py-2 font-medium">{t('Tanggal')}</th><th className="px-3 py-2 font-medium">{t('Keterangan')}</th><th className="px-3 py-2 text-right font-medium">{t('Jumlah')}</th></tr>
              </thead>
              <tbody>
                {result.ok.slice(0, 8).map((x, i) => (
                  <tr key={i} className="border-t">
                    <td className="px-3 py-2 whitespace-nowrap text-muted-foreground">{dateLabel(x.date)}</td>
                    <td className="max-w-48 truncate px-3 py-2">{x.note || (S.categories.find(c => c.id === x.cat)?.name ?? '—')}{x.dup && <span className="ml-1 text-xs text-muted-foreground">{t('(duplikat?)')}</span>}</td>
                    <td className={cn('num px-3 py-2 text-right whitespace-nowrap', x.type === 'income' ? 'text-income' : 'text-expense')}>{x.type === 'income' ? '+' : '-'}{fmt(x.amount)}</td>
                  </tr>
                ))}
                {result.ok.length === 0 && <tr><td colSpan={3} className="px-3 py-6 text-center text-muted-foreground">{t('Tidak ada baris valid. Periksa pemetaan kolom.')}</td></tr>}
              </tbody>
            </table>
          </div>
          <p className="text-xs text-muted-foreground">{t('Akan diimpor {n} transaksi ke akun {name}.', { n: toSend.length, name: S.accounts.find(a => a.id === acc)?.name ?? '' })}</p>
        </div>
      )}

      {err && <p role="alert" className="text-sm text-destructive">{err}</p>}
      <div className="flex items-center justify-between gap-2">
        {step > 1 ? <Button variant="outline" onClick={() => { setErr(''); setStep(step - 1) }} disabled={busy}>{t('Kembali')}</Button> : <span />}
        {step < 3
          ? <Button onClick={next}>{t('Lanjut')}</Button>
          : <Button onClick={submit} disabled={busy || checking || !toSend.length}>{busy ? t('Mengimpor...') : t('Impor {n} transaksi', { n: toSend.length })}</Button>}
      </div>
    </>
  )
}
