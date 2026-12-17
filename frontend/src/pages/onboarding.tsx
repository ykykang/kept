import { LogoMark } from '@/components/logo'
import { useEffect, useState, type FormEvent } from 'react'
import { CheckIcon, Loader2Icon, PlusIcon } from 'lucide-react'
import { toast } from 'sonner'
import { KvSelect } from '@/components/kv-select'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { FEATURES, type FeatureKey } from '@/lib/features'
import { Checkbox } from '@/components/ui/checkbox'
import { currentPeriod, fmt, today } from '@/lib/format'
import { useT } from '@/lib/i18n'
import type { Account, AccType, AppState } from '@/lib/types'
import { cn } from '@/lib/utils'

const TYPE_OPTS = [
  { value: 'bank', label: 'Bank' }, { value: 'cash', label: 'Cash' },
  { value: 'ewallet', label: 'E-Wallet' }, { value: 'investment', label: 'Investasi' },
]

const PRESETS = [
  { id: 'std', title: '50 / 30 / 20', desc: 'Need 50, Want 30, Goal 20', pct: { need: 50, want: 30, sosial: 0, goal: 20 } },
  { id: 'def', title: '50 / 20 / 10 / 20', desc: 'Need, Want, Sosial, Goal (bawaan)', pct: { need: 50, want: 20, sosial: 10, goal: 20 } },
  { id: 'later', title: 'Atur nanti', desc: 'Biarkan bawaan, ubah di Pengaturan', pct: null },
] as const

// quick-parse is built separately; load it when present
type QuickFn = (text: string, S: AppState) => Record<string, unknown> | null
const quickMods = import.meta.glob('/src/lib/quick-parse.ts') as Record<string, () => Promise<{ parseQuick?: QuickFn }>>

const FIELD = 'h-9 rounded-lg'

export default function OnboardingPage({ onDone }: { onDone: () => void }) {
  const { S, reload, setFeature } = useApp()
  const { t } = useT()
  const [step, setStep] = useState(0)
  const [busy, setBusy] = useState(false)

  // step 1
  const [added, setAdded] = useState<{ name: string; opening: number }[]>([])
  const [showForm, setShowForm] = useState(true)
  const [name, setName] = useState('')
  const [type, setType] = useState<AccType>('bank')
  const [balance, setBalance] = useState('')
  const [err, setErr] = useState('')

  // step 2
  const [income, setIncome] = useState('')
  const [preset, setPreset] = useState<string>('def')
  const [picked, setPicked] = useState<FeatureKey[]>([])
  const toggle = (k: FeatureKey) => setPicked(p => (p.includes(k) ? p.filter(x => x !== k) : [...p, k]))

  // step 3
  const [accounts, setAccounts] = useState<Account[]>([])
  const [text, setText] = useState('')
  const [parse, setParse] = useState<QuickFn | null>(null)
  const [logged, setLogged] = useState(false)

  useEffect(() => {
    const load = Object.values(quickMods)[0]
    load?.().then(m => { if (typeof m.parseQuick === 'function') setParse(() => m.parseQuick as QuickFn) }).catch(() => {})
  }, [])

  const finish = async () => {
    setBusy(true)
    try { await reload() } catch { /* ignore */ }
    onDone()
  }

  const addAccount = async (e: FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return setErr(t('Nama akun wajib diisi'))
    setErr(''); setBusy(true)
    const opening = Number(balance) || 0
    try {
      await api('POST', '/api/accounts', { name: name.trim(), type, opening })
      setAdded(a => [...a, { name: name.trim(), opening }])
      setName(''); setBalance(''); setShowForm(false)
    } catch (x) { setErr(x instanceof Error ? x.message : t('Gagal menambah akun')) }
    setBusy(false)
  }

  const saveBudget = async () => {
    setBusy(true)
    FEATURES.forEach(f => setFeature(f.key, picked.includes(f.key)))
    if (!picked.includes('budget')) { setBusy(false); goStep3(); return }
    try {
      const amount = Number(income)
      if (amount > 0) await api('PUT', `/api/budget-base/${currentPeriod()}`, { amount })
      const p = PRESETS.find(x => x.id === preset)
      if (p?.pct) {
        for (const b of S.buckets) {
          const v = (p.pct as Record<string, number>)[b.id]
          if (v !== undefined && v !== b.pct) await api('PUT', '/api/buckets/' + b.id, { ...b, pct: v })
        }
      }
    } catch (x) { toast.error(x instanceof Error ? x.message : t('Gagal menyimpan')); setBusy(false); return }
    setBusy(false)
    goStep3()
  }

  const goStep3 = async () => {
    try { const st = await api<AppState>('GET', '/api/state'); setAccounts(st.accounts ?? []) } catch { /* ignore */ }
    setStep(2)
  }

  const logTx = async (e: FormEvent) => {
    e.preventDefault()
    if (!text.trim() || !parse) return
    setBusy(true)
    try {
      const r = parse(text.trim(), { ...S, accounts }) as Record<string, any> | null
      const amount = Number(r?.amount)
      if (!r || !(amount > 0)) { toast.error(t('Belum bisa dibaca. Coba: makan siang 25rb')); setBusy(false); return }
      const tx = {
        id: '', type: 'expense', date: today(), acc: accounts[0]?.id ?? '', to: '', cat: '', itype: '', note: text.trim(), rid: '',
        ...r, amount,
      }
      await api('POST', '/api/transactions', tx)
      setLogged(true)
    } catch (x) { toast.error(x instanceof Error ? x.message : t('Gagal mencatat')) }
    setBusy(false)
  }

  const STEPS = ['Akun', 'Fitur', 'Transaksi']
  const canNext1 = added.length > 0

  return (
    <div className="flex min-h-svh flex-col items-center bg-background px-5 py-8">
      <div className="flex w-full max-w-md items-center justify-between text-sm">
        <span className="flex items-center gap-2 font-medium"><LogoMark />Kept</span>
        <Button variant="ghost" size="sm" className="text-muted-foreground" onClick={finish} disabled={busy}>{t('Lewati')}</Button>
      </div>

      <main className="flex w-full max-w-md flex-1 flex-col justify-center gap-8 py-8">
        <div className="flex flex-col gap-3">
          <div className="flex gap-1.5">
            {STEPS.map((_, i) => <div key={i} className={cn('h-1 flex-1 rounded-full', i <= step ? 'bg-foreground' : 'bg-muted')} />)}
          </div>
          <p className="text-xs text-muted-foreground">{t('Langkah {n} dari 3 · {name}', { n: step + 1, name: t(STEPS[step]) })}</p>
        </div>

        {step === 0 && (
          <div className="flex flex-col gap-6">
            <div className="flex flex-col gap-1">
              <h1 className="text-xl font-medium">{t('Tambahkan akun pertamamu')}</h1>
              <p className="text-sm text-muted-foreground">{t('Mulai dari satu tempat uangmu disimpan. Isi saldo saat ini.')}</p>
            </div>
            {added.length > 0 && (
              <ul className="flex flex-col divide-y border-y text-sm">
                {added.map((a, i) => (
                  <li key={i} className="flex items-center justify-between px-4 py-2.5">
                    <span className="flex items-center gap-2"><CheckIcon className="size-4 text-muted-foreground" />{a.name}</span>
                    <span className="num text-muted-foreground">{fmt(a.opening)}</span>
                  </li>
                ))}
              </ul>
            )}
            {showForm ? (
              <form onSubmit={addAccount} className="flex flex-col gap-4">
                <div className="grid gap-1.5">
                  <Label htmlFor="ob-name">{t('Nama akun')}</Label>
                  <Input id="ob-name" className={FIELD} placeholder={t('BCA, Cash, GoPay…')} value={name} autoFocus onChange={e => setName(e.target.value)} />
                </div>
                <div className="grid gap-1.5">
                  <Label>{t('Jenis')}</Label>
                  <KvSelect value={type} onChange={v => setType(v as AccType)} options={TYPE_OPTS.map(o => ({ ...o, label: t(o.label) }))} />
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="ob-bal">{t('Saldo saat ini')}</Label>
                  <Input id="ob-bal" type="number" className={cn(FIELD, 'num')} placeholder="0" value={balance} onChange={e => setBalance(e.target.value)} />
                </div>
                {err && <p className="text-xs text-destructive">{err}</p>}
                <Button type="submit" className="h-9 rounded-lg" disabled={busy}>
                  {busy && <Loader2Icon className="animate-spin" />}{t('Tambah akun')}
                </Button>
              </form>
            ) : (
              <Button variant="outline" className="h-9 self-start rounded-lg" onClick={() => setShowForm(true)}><PlusIcon />{t('Tambah akun lain')}</Button>
            )}
            <Button className="h-9 rounded-lg" disabled={!canNext1 || busy} onClick={() => setStep(1)}>{t('Lanjut')}</Button>
          </div>
        )}

        {step === 1 && (
          <div className="flex flex-col gap-6">
            <div className="flex flex-col gap-1">
              <h1 className="text-xl font-medium">{t('Apa yang ingin kamu pakai?')}</h1>
              <p className="text-sm text-muted-foreground">{t('Bisa diubah kapan saja di Pengaturan. Mencatat transaksi selalu tersedia.')}</p>
            </div>
            <div className="flex flex-col divide-y border-y">
              {FEATURES.map(f => (
                <label key={f.key} className={cn('flex cursor-pointer items-start gap-3 px-1 py-3.5 transition-colors hover:bg-muted/40')}>
                  <Checkbox className="mt-0.5" checked={picked.includes(f.key)} onCheckedChange={() => toggle(f.key)} />
                  <span className="flex flex-col">
                    <span className="text-sm font-medium">{t(f.title)}</span>
                    <span className="text-xs text-muted-foreground">{t(f.desc)}</span>
                  </span>
                </label>
              ))}
            </div>
            {picked.includes('budget') && (
              <div className="flex flex-col gap-4">
                <div className="grid gap-1.5">
                  <Label htmlFor="ob-inc">{t('Pemasukan bulanan')}</Label>
                  <Input id="ob-inc" type="number" className={cn(FIELD, 'num')} placeholder={t('mis. 8000000')} value={income} onChange={e => setIncome(e.target.value)} />
                </div>
                <div className="flex flex-col gap-2">
                  <Label>{t('Bagi budget')}</Label>
                  {PRESETS.map(p => (
                    <button key={p.id} type="button" onClick={() => setPreset(p.id)}
                      className={cn('flex flex-col items-start border-b px-1 py-3 text-left transition-colors last:border-b-0',
                        preset === p.id ? 'bg-muted' : 'hover:bg-muted/40')}>
                      <span className="text-sm font-medium">{t(p.title)}</span>
                      <span className="text-xs text-muted-foreground">{t(p.desc)}</span>
                    </button>
                  ))}
                </div>
              </div>
            )}
            <div className="flex gap-2">
              <Button variant="outline" className="h-9 rounded-lg" onClick={() => setStep(0)} disabled={busy}>{t('Kembali')}</Button>
              <Button className="h-9 flex-1 rounded-lg" onClick={saveBudget} disabled={busy}>
                {busy && <Loader2Icon className="animate-spin" />}{t('Lanjut')}
              </Button>
            </div>
          </div>
        )}

        {step === 2 && (
          <div className="flex flex-col gap-6">
            <div className="flex flex-col gap-1">
              <h1 className="text-xl font-medium">{t('Catat transaksi pertama')}</h1>
              <p className="text-sm text-muted-foreground">
                {parse ? t('Ketik seperti chat, mis. “makan siang 25rb”.') : t('Kamu bisa mencatat transaksi dari dashboard kapan saja.')}
              </p>
            </div>
            {parse && !logged && (
              <form onSubmit={logTx} className="flex flex-col gap-3">
                <Input className={FIELD} placeholder={t('makan siang 25rb')} value={text} autoFocus onChange={e => setText(e.target.value)} />
                <Button type="submit" className="h-9 rounded-lg" disabled={busy || !text.trim()}>
                  {busy && <Loader2Icon className="animate-spin" />}{t('Catat')}
                </Button>
              </form>
            )}
            {logged && <p className="flex items-center gap-2 text-sm"><CheckIcon className="size-4" />{t('Transaksi pertama tercatat.')}</p>}
            <div className="flex gap-2">
              <Button variant="outline" className="h-9 rounded-lg" onClick={() => setStep(1)} disabled={busy}>{t('Kembali')}</Button>
              <Button variant={logged ? 'default' : 'outline'} className="h-9 flex-1 rounded-lg" onClick={finish} disabled={busy}>
                {logged ? t('Selesai') : parse ? t('Catat nanti') : t('Selesai')}
              </Button>
            </div>
          </div>
        )}
      </main>
    </div>
  )
}
