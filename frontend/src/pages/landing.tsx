import { useEffect, useRef, useState, type ReactNode } from 'react'
import { CheckIcon, ChevronDownIcon } from 'lucide-react'
import { LogoMark } from '@/components/logo'
import { Button } from '@/components/ui/button'
import { setLang, useT } from '@/lib/i18n'

/** Public routes before login: landing (default), #/masuk, #/daftar. */
export type PublicRoute = 'landing' | 'masuk' | 'daftar'

function routeFromHash(): PublicRoute {
  const h = location.hash.replace(/^#\/?/, '')
  return h === 'masuk' ? 'masuk' : h === 'daftar' ? 'daftar' : 'landing'
}

export function usePublicRoute() {
  const [route, setRoute] = useState<PublicRoute>(routeFromHash)
  useEffect(() => {
    const on = () => setRoute(routeFromHash())
    window.addEventListener('hashchange', on)
    window.addEventListener('popstate', on)
    return () => { window.removeEventListener('hashchange', on); window.removeEventListener('popstate', on) }
  }, [])
  return route
}

export const goPublic = (r: PublicRoute) => { location.hash = r === 'landing' ? '' : '#/' + r; window.scrollTo(0, 0) }

const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches

function useInView(threshold = 0.2) {
  const ref = useRef<HTMLDivElement>(null)
  const [on, setOn] = useState(false)
  useEffect(() => {
    const el = ref.current
    if (!el || reduced()) { setOn(true); return }
    const io = new IntersectionObserver(([e]) => { if (e.isIntersecting) { setOn(true); io.disconnect() } }, { threshold })
    io.observe(el)
    return () => io.disconnect()
  }, [threshold])
  return [ref, on] as const
}

/** Repeating animation steps while visible: 0..last, then hold for `hold` ticks before repeating. Without motion: jump straight to the final step. */
function useCycle(on: boolean, last: number, ms = 1300, hold = 2) {
  const [s, setS] = useState(0)
  useEffect(() => {
    if (!on || reduced()) return
    const id = setTimeout(() => setS(x => (x >= last + hold ? 0 : x + 1)), ms)
    return () => clearTimeout(id)
  }, [on, s, last, ms, hold])
  return reduced() ? last : Math.min(s, last)
}

/** Number counting up from 0 when visible. */
function CountUp({ to, start }: { to: number; start: boolean }) {
  const [v, setV] = useState(0)
  useEffect(() => {
    if (!start) return
    if (reduced()) { setV(to); return }
    const t0 = performance.now(); let raf = 0
    const tick = (now: number) => {
      const p = Math.min(1, (now - t0) / 1400)
      setV(Math.round(to * (1 - Math.pow(1 - p, 3))))
      if (p < 1) raf = requestAnimationFrame(tick)
    }
    raf = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(raf)
  }, [start, to])
  return <>{v.toLocaleString('id-ID')}</>
}

const EXAMPLES = [
  { text: 'makan siang 25rb bca', parsed: ['Rp 25.000', 'Makanan', 'BCA', 'Hari ini'] },
  { text: 'gaji 8,5jt mandiri', parsed: ['Rp 8.500.000', 'Pemasukan', 'Mandiri', 'Hari ini'] },
  { text: 'grab 32rb gopay kemarin', parsed: ['Rp 32.000', 'Transportasi', 'GoPay', 'Kemarin'] },
]

/** Typing field that types the examples one by one, then shows how they were parsed. */
function Demo() {
  const { t } = useT()
  const [i, setI] = useState(0)
  const [n, setN] = useState(0)
  const ex = EXAMPLES[i]
  const done = n >= ex.text.length
  useEffect(() => {
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) { setN(ex.text.length); return }
    const id = setTimeout(() => {
      if (!done) setN(n + 1)
      else { setI((i + 1) % EXAMPLES.length); setN(0) }
    }, done ? 2200 : 70)
    return () => clearTimeout(id)
  }, [n, done, i, ex.text.length])
  return (
    <div className="w-full max-w-xl text-foreground">
      <div className="flex h-12 items-center rounded-xl border bg-card px-4 text-base">
        <span>{ex.text.slice(0, n)}</span>
        <span className="ml-px h-5 w-px animate-pulse bg-foreground" />
        <kbd className={'ml-auto rounded border px-1.5 py-0.5 text-[11px] text-muted-foreground transition-opacity ' + (done ? 'opacity-100' : 'opacity-0')}>↵ Enter</kbd>
      </div>
      <div className="mt-3 flex min-h-8 flex-wrap gap-2">
        {done && ex.parsed.map(p => (
          <span key={p} className="num rounded-md bg-muted px-2.5 py-1 text-sm">{t(p)}</span>
        ))}
      </div>
    </div>
  )
}

const BUDGETS = [['Makanan', 78], ['Transportasi', 45], ['Hiburan', 92], ['Belanja', 30]] as const
const BUCKETS = [['Kebutuhan 50%', 62], ['Keinginan 30%', 88], ['Tabungan 20%', 40]] as const

function BudgetViz() {
  const { t } = useT()
  const [ref, on] = useInView()
  const [mode, setMode] = useState<'bucket' | 'kategori'>('kategori')
  const rows = mode === 'kategori' ? BUDGETS : BUCKETS
  return (
    <div ref={ref} className="flex flex-col gap-4">
      <div className="inline-flex w-fit gap-1 rounded-lg bg-muted p-1 text-xs font-medium">
        {([['kategori', 'Per kategori'], ['bucket', 'Bucket %']] as const).map(([m, l]) => (
          <button key={m} type="button" onClick={() => setMode(m)} className={'rounded-md px-3 py-1 transition-colors ' + (mode === m ? 'bg-background shadow-sm' : 'text-muted-foreground hover:text-foreground')}>{t(l)}</button>
        ))}
      </div>
      <div key={mode} className="flex flex-col gap-3 animate-in fade-in duration-300">
        {rows.map(([n, p], i) => (
          <div key={n}>
            <div className="mb-1 flex justify-between text-xs"><span>{t(n)}</span><span className="num text-muted-foreground">{p}%</span></div>
            <div className="h-1.5 overflow-hidden rounded-full bg-muted">
              <div className={'h-full rounded-full transition-all duration-1000 ease-out ' + (p > 85 ? 'bg-destructive' : 'bg-foreground/75')} style={{ width: on ? `${p}%` : '0%', transitionDelay: `${i * 120}ms` }} />
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

const FX_USD = 18400
const ACCS_FX = [['BCA', 12_500_000, 'IDR'], ['Wise', 320, 'USD']] as const
const money = (n: number, c: string) => new Intl.NumberFormat(c === 'IDR' ? 'id-ID' : 'en-US', { style: 'currency', currency: c, maximumFractionDigits: c === 'IDR' ? 0 : 2, currencyDisplay: 'narrowSymbol' }).format(n)

function CurrencyViz() {
  const { t } = useT()
  const [base, setBase] = useState<'IDR' | 'USD'>('IDR')
  const to = (n: number, c: string) => (c === base ? n : base === 'IDR' ? n * FX_USD : n / FX_USD)
  const total = ACCS_FX.reduce((s, [, n, c]) => s + to(n, c), 0)
  return (
    <div className="flex flex-col gap-4">
      <div className="inline-flex w-fit gap-1 rounded-lg bg-muted p-1 text-xs font-medium">
        {(['IDR', 'USD'] as const).map(c => (
          <button key={c} type="button" onClick={() => setBase(c)} className={'rounded-md px-3 py-1 transition-colors ' + (base === c ? 'bg-background shadow-sm' : 'text-muted-foreground hover:text-foreground')}>{c}</button>
        ))}
      </div>
      <ul className="flex flex-col gap-2 text-sm">
        {ACCS_FX.map(([n, v, c]) => (
          <li key={n} className="flex items-center justify-between rounded-lg border px-3 py-2">
            <span className="font-medium">{n}</span>
            <span className="num text-right">{money(v, c)}{c !== base && <span className="block text-xs text-muted-foreground">≈ {money(to(v, c), base)}</span>}</span>
          </li>
        ))}
      </ul>
      <div className="flex items-baseline justify-between">
        <span className="text-xs text-muted-foreground">{t('Total')} · 1 USD = {money(FX_USD, 'IDR')}</span>
        <span key={base} className="num animate-in fade-in text-xl font-semibold tracking-tight duration-300">{money(total, base)}</span>
      </div>
    </div>
  )
}

function GoalViz() {
  const { t } = useT()
  const [ref, on] = useInView()
  const r = 38, c = 2 * Math.PI * r
  return (
    <div ref={ref} className="flex items-center gap-5">
      <svg viewBox="0 0 100 100" className="size-24 -rotate-90">
        <circle cx="50" cy="50" r={r} fill="none" strokeWidth="9" className="stroke-muted" />
        <circle cx="50" cy="50" r={r} fill="none" strokeWidth="9" strokeLinecap="round" className="stroke-foreground transition-all duration-[1400ms] ease-out"
          strokeDasharray={c} strokeDashoffset={on ? c * 0.32 : c} />
      </svg>
      <div>
        <div className="text-sm font-medium">{t('Dana darurat')}</div>
        <div className="num text-2xl font-semibold tracking-tight"><CountUp to={68} start={on} />%</div>
        <div className="num text-xs text-muted-foreground">Rp 20,4jt / 30jt</div>
      </div>
    </div>
  )
}

function LoanViz() {
  const { t } = useT()
  return (
    <ul className="flex flex-col gap-2 text-sm">
      {[['Budi', 'Piutang', '2 hari lagi', 'Rp 500.000'], ['Cicilan HP', 'Hutang', '9 hari lagi', 'Rp 1.250.000'], ['Sari', 'Piutang', 'Terlewat 3 hari', 'Rp 300.000']].map(([n, k, d, a]) => (
        <li key={n} className="flex items-center justify-between rounded-lg border px-3 py-2">
          <div><div className="font-medium">{n}</div><div className={'text-xs ' + (d.startsWith('Terlewat') ? 'text-destructive' : 'text-muted-foreground')}>{t(k)} · {t(d)}</div></div>
          <span className="num text-xs">{a}</span>
        </li>
      ))}
    </ul>
  )
}

const NOTIF = 'Transfer berhasil Rp 85.000 ke Warung Bu Tini via BCA'

function PasteViz() {
  const { t } = useT()
  const [ref, on] = useInView()
  const step = useCycle(on, 2)
  const chips = ['Rp 85.000', 'Warung Bu Tini', 'BCA', 'Makanan']
  return (
    <div ref={ref} className="flex flex-col gap-4">
      <div className="rounded-xl border bg-muted/50 px-3 py-2.5 text-xs text-muted-foreground">
        <div className="mb-1 text-[10px] tracking-wide uppercase opacity-70">{t('Notifikasi m-banking')}</div>{NOTIF}
      </div>
      <div className="flex flex-wrap gap-2">
        {chips.map((c, i) => (
          <span key={c} className={'num rounded-md bg-muted px-2.5 py-1 text-sm transition-all duration-500 ' + (step >= 1 ? 'translate-y-0 opacity-100' : '-translate-y-2 opacity-0')} style={{ transitionDelay: step >= 1 ? i * 130 + 'ms' : '0ms' }}>{t(c)}</span>
        ))}
      </div>
      <div className={'flex items-center gap-2 text-sm transition-all duration-500 ' + (step >= 2 ? 'translate-y-0 opacity-100' : 'translate-y-1 opacity-0')}>
        <span className="grid size-5 place-items-center rounded-full bg-foreground text-background"><CheckIcon className="size-3" /></span>
        {t('Tercatat sebagai pengeluaran')}
      </div>
    </div>
  )
}

function InboxViz() {
  const { t } = useT()
  const [ref, on] = useInView()
  const step = useCycle(on, 2, 1500)
  const rows = [['Grab', 'no-reply@grab.com', '−Rp 32.000', 'bg-income'], ['Warung Bu Tini', 'notifikasi@bca.co.id', '−Rp 85.000', 'bg-income'], ['Tokopedia', 'cs@tokopedia.com', '−Rp 189.000', 'bg-warn']] as const
  return (
    <div ref={ref}>
      <div className="flex items-center justify-between pb-3 text-xs text-muted-foreground"><span>{t('Inbox email')}</span><span className="num">{step >= 2 ? 2 : 3} {t('menunggu ditinjau')}</span></div>
      <ul className="divide-y border-y">
        {rows.map(([n, f, a, c], i) => {
          const gone = i === 0 && step >= 2
          const tapped = i === 0 && step >= 1
          return (
            <li key={n} className={'flex items-center gap-3 overflow-hidden text-sm transition-all duration-500 ' + (gone ? 'max-h-0 py-0 opacity-0' : 'max-h-20 py-3 ' + (on ? 'opacity-100' : 'opacity-0'))} style={{ transitionDelay: on && !gone ? i * 150 + 'ms' : '0ms' }}>
              <span className="grid size-8 shrink-0 place-items-center rounded-full bg-muted text-xs font-medium">{n[0]}</span>
              <span className="min-w-0 flex-1"><span className="block truncate font-medium">{n}</span><span className="flex items-center gap-1.5 truncate text-xs text-muted-foreground"><span className={'size-1.5 rounded-full ' + c} />{f}</span></span>
              <span className="num text-xs">{a}</span>
              <span className={'grid size-7 place-items-center rounded-md border transition-colors duration-300 ' + (tapped ? 'border-foreground bg-foreground text-background' : 'text-muted-foreground')}><CheckIcon className="size-3.5" /></span>
            </li>
          )
        })}
      </ul>
      <p className={'mt-3 text-xs text-muted-foreground transition-opacity duration-500 ' + (step >= 2 ? 'opacity-100' : 'opacity-0')}>{t('Disetujui, masuk ke transaksi.')}</p>
    </div>
  )
}

function RecurViz() {
  const { t } = useT()
  return (
    <ul className="flex flex-col gap-2 text-sm">
      {[['Netflix', 'Tiap tgl 5'], ['Kos', 'Tiap tgl 1'], ['Gaji', 'Tiap tgl 25'], ['Listrik', 'Tiap tgl 12']].map(([n, w], i) => (
        <li key={n} className="flex items-center justify-between rounded-lg border px-3 py-2" style={{ animation: `float-y 4s ease-in-out ${i * 0.5}s infinite` }}>
          <span>{n}</span><span className="text-xs text-muted-foreground">{t(w)}</span>
        </li>
      ))}
    </ul>
  )
}

const HOLDINGS = [['BBCA', '10 lot', 'Rp 9.350', '+4,2%', true], ['TLKM', '20 lot', 'Rp 3.280', '−1,3%', false], ['GOTO', '50 lot', 'Rp 74', '+12,8%', true]] as const

/** Sample stock positions table, similar to the in-app view. */
function HoldingsTable() {
  const { t } = useT()
  return (
    <div className="overflow-hidden rounded-xl border bg-card text-sm">
      <div className="flex items-center justify-between border-b bg-muted/60 px-4 py-3">
        <span className="font-medium">Ajaib RDN</span>
        <span className="num text-muted-foreground">{t('Kas RDN')} Rp 1.005.000</span>
      </div>
      <table className="w-full">
        <thead className="text-xs text-muted-foreground">
          <tr className="border-b"><th className="px-4 py-2 text-left font-normal">{t('Saham')}</th><th className="px-4 py-2 text-right font-normal">{t('Harga')}</th><th className="px-4 py-2 text-right font-normal">{t('Untung/rugi')}</th></tr>
        </thead>
        <tbody>
          {HOLDINGS.map(([k, l, p, pl, up]) => (
            <tr key={k} className="border-b last:border-0">
              <td className="px-4 py-3"><div className="font-medium">{k}</div><div className="text-xs text-muted-foreground">{t(l)}</div></td>
              <td className="num px-4 py-3 text-right">{p}</td>
              <td className={'num px-4 py-3 text-right ' + (up ? 'text-income' : 'text-expense')}>{pl}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="flex items-center justify-between border-t px-4 py-3 text-muted-foreground">
        <span>{t('Dividen BBCA')}</span><span className="num text-income">+Rp 120.000</span>
      </div>
    </div>
  )
}

const FAQ = [
  ['Apakah Kept gratis?', 'Ya, ada paket gratis dengan batas akun dan transaksi per bulan. Paket berbayar masih disiapkan.'],
  ['Apakah Kept terhubung ke rekening bank?', 'Tidak. Kamu mencatat sendiri, atau menempel teks notifikasi bank. Kami tidak pernah minta password m-banking.'],
  ['Bisa dipakai di HP?', 'Bisa. Kept dipasang seperti aplikasi lewat browser (PWA), dan ada bot Telegram untuk mencatat dari chat.'],
  ['Apakah Kept membaca emailku?', 'Tidak membaca kotak masukmu. Fitur email (segera hadir) hanya menerima email yang kamu teruskan sendiri lewat filter, dan hasilnya selalu kamu setujui dulu sebelum jadi transaksi.'],
  ['Bagaimana kalau aku sudah punya catatan di Excel?', 'Impor CSV. Kolom dicocokkan lewat pratinjau sebelum disimpan.'],
  ['Bisa dipakai untuk rekening dolar atau mata uang lain?', 'Bisa. Tiap akun punya mata uangnya sendiri (20 pilihan, termasuk USD, EUR, SGD, dan SAR). Total, budget, dan laporan tampil dalam mata uang dasar pilihanmu, dengan kurs otomatis yang bisa kamu ubah manual.'],
  ['Bisa memantau saham dan dividen?', 'Bisa. Buat akun sekuritas (RDN), catat beli, jual, dan dividen, lalu lihat posisi, harga terkini, untung-rugi, dan dividen per saham. Harga saham IDX diperbarui dengan satu klik (tertunda, bukan realtime).'],
  ['Bulan keuanganku mulai tanggal gajian, bisa?', 'Bisa. Atur awal bulan ke tanggal 1 sampai 28, dan dashboard, transaksi, budget, serta laporan mengikuti periode gajianmu.'],
  ['Datanya aman?', 'Setiap akun terpisah, password disimpan dalam bentuk hash, dan datamu bisa diekspor atau dihapus kapan saja.'],
]

function Faq() {
  const { t } = useT()
  return (
    <div className="divide-y border-y">
      {FAQ.map(([q, a]) => (
        <details key={q} className="group py-4">
          <summary className="flex cursor-pointer list-none items-center justify-between gap-4 font-medium [&::-webkit-details-marker]:hidden">
            {t(q)}<ChevronDownIcon className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180" />
          </summary>
          <p className="mt-2 max-w-xl text-muted-foreground">{t(a)}</p>
        </details>
      ))}
    </div>
  )
}


/* ---------- foto (opsional) ---------- */

const PHOTOS = import.meta.glob('../assets/photos/*.{webp,jpg,jpeg,png}', { eager: true, query: '?url', import: 'default' }) as Record<string, string>
const photo = (name: string) => Object.entries(PHOTOS).find(([p]) => p.split('/').pop()?.replace(/\.\w+$/, '') === name)?.[1]

/** Photo slot: uses assets/photos/<name>.* if present, otherwise a plain color block. */
function PhotoSlot({ name, className = '', dark, children }: { name: string; className?: string; dark?: boolean; children?: ReactNode }) {
  const src = photo(name)
  return (
    <div className={'relative overflow-hidden ' + (dark ? 'bg-[oklch(0.3_0.06_165)] text-white ' : 'bg-muted ') + className}>
      {src && <><img src={src} alt="" loading="lazy" className="absolute inset-0 size-full object-cover" />{dark && <div className="absolute inset-0 bg-black/30" />}</>}
      {children}
    </div>
  )
}

const PROBLEMS = [
  { photo: 'card-1', title: 'Catat tanpa mikir', desc: 'Ketik satu baris. Jumlah, kategori, dan rekening terisi sendiri.' },
  { photo: 'card-2', title: 'Tujuan punya jalur', desc: 'Tentukan target, lalu lihat progresnya naik setiap kali kamu menabung.' },
  { photo: 'card-3', title: 'Langganan tidak lolos', desc: 'Tagihan berulang tercatat otomatis, jadi tidak ada kejutan di akhir bulan.' },
  { photo: 'card-4', title: 'Satu angka untuk semua saldo', desc: 'Bank dan e-wallet dalam satu layar, total kekayaan selalu terbaru.' },
] as const

function ProblemVisual({ i }: { i: number }) {
  const { t } = useT()
  const base = 'relative aspect-[5/4] overflow-hidden rounded-2xl p-5 '
  if (i === 0) return (
    <div className={base + 'bg-muted'}>
      <p className="text-sm text-muted-foreground">“makan siang 25rb”</p>
      <div className="absolute inset-x-5 bottom-5">
        <div className="num text-4xl font-light tracking-tight">−Rp 25.000</div>
        <div className="mt-3 flex flex-wrap gap-1.5 text-xs text-muted-foreground">
          {['Makanan', 'BCA', 'Hari ini'].map(c => <span key={c} className="rounded-full bg-background px-2.5 py-1">{t(c)}</span>)}
        </div>
      </div>
    </div>
  )
  if (i === 1) return (
    <div className={base + 'bg-[oklch(0.3_0.06_165)] text-white'}>
      <p className="text-sm text-white/70">{t('Dana darurat')}</p>
      <div className="absolute inset-x-5 bottom-5">
        <div className="num text-6xl font-light tracking-tight">72%</div>
        <div className="mt-4 h-1.5 rounded-full bg-white/20"><div className="h-full w-[72%] rounded-full bg-white" /></div>
      </div>
    </div>
  )
  if (i === 2) return (
    <div className={base + 'bg-muted'}>
      {[['Netflix', '186.000'], ['Spotify', '59.000'], ['iCloud', '15.000'], ['Gym', '350.000'], ['YouTube', '79.000']].map(([a, b]) => (
        <div key={a} className="flex items-center justify-between border-b border-foreground/10 py-3 text-sm first:pt-0">
          <span>{a}</span><span className="num text-muted-foreground">Rp {b}</span>
        </div>
      ))}
    </div>
  )
  return (
    <div className={base + 'bg-muted'}>
      <p className="text-sm text-muted-foreground">{t('Total kekayaan')}</p>
      <div className="num mt-1 text-3xl font-light tracking-tight">Rp 17.605.400</div>
      <div className="absolute inset-x-5 bottom-5">
        <div className="flex h-2 gap-0.5 overflow-hidden rounded-full">
          <div className="w-[71%] bg-foreground" /><div className="w-[24%] bg-foreground/45" /><div className="w-[5%] bg-foreground/20" />
        </div>
        <div className="mt-3 flex justify-between text-xs text-muted-foreground"><span>BCA</span><span>Jago</span><span>GoPay</span></div>
      </div>
    </div>
  )
}

const HOW = [
  ['Catat', 'Ketik satu baris, tempel notifikasi, atau kirim lewat Telegram.'],
  ['Tinjau', 'Kept membaca jumlah, tujuan, dan rekening. Kamu cek, lalu setujui.'],
  ['Pantau', 'Saldo, budget, dan laporan ikut diperbarui sendiri.'],
] as const

function HowItWorks() {
  const { t } = useT()
  const [ref, on] = useInView()
  const step = useCycle(on, 2, 2600, 0)
  return (
    <div ref={ref}><ol className="grid gap-3 md:grid-cols-3">
      {HOW.map(([title, desc], i) => {
        const active = step === i
        return (
          <li key={title} className={'relative flex flex-col gap-2 overflow-hidden rounded-2xl p-5 transition-colors duration-500 ' + (active ? 'bg-muted' : 'bg-muted/30')}>
            <span className={'grid size-7 place-items-center rounded-full text-xs font-medium transition-colors duration-500 ' + (active ? 'bg-foreground text-background' : 'bg-muted text-muted-foreground')}>{i + 1}</span>
            <h3 className="text-lg font-medium">{t(title)}</h3>
            <p className="text-sm text-muted-foreground">{t(desc)}</p>
            <span className="absolute inset-x-0 bottom-0 h-0.5 bg-foreground/5">
              {active && !reduced() && <span key={step} className="block h-full bg-foreground/60" style={{ animation: 'how-fill 2600ms linear forwards' }} />}
            </span>
          </li>
        )
      })}
    </ol></div>
  )
}

/* ---------- page sections ---------- */

function Section({ id, title, lead, children }: { id?: string; title: string; lead?: string; children: ReactNode }) {
  const { t } = useT()
  return (
    <section id={id} className="scroll-mt-20 border-t">
      <div className="mx-auto max-w-5xl px-5 py-20 md:py-24">
        <h2 className="max-w-2xl text-3xl font-light tracking-tight text-balance md:text-5xl">{t(title)}</h2>
        {lead && <p className="mt-4 max-w-xl text-muted-foreground">{t(lead)}</p>}
        <div className="mt-12">{children}</div>
      </div>
    </section>
  )
}

/** Feature row: text + points on one side, visual on the other (alternating). */
function Row({ title, desc, points, flip, soon, children }: { title: string; desc: string; points: string[]; flip?: boolean; soon?: boolean; children: ReactNode }) {
  const { t } = useT()
  return (
    <div className="grid items-center gap-10 md:grid-cols-2 md:gap-16">
      <div className={flip ? 'md:order-2' : ''}>
        <h3 className="text-3xl font-light tracking-tight text-balance md:text-4xl">{t(title)}</h3>
        {soon && <span className="mt-3 inline-block rounded-full border px-2.5 py-0.5 text-xs text-muted-foreground">{t('Segera hadir')}</span>}
        <p className="mt-3 text-muted-foreground">{t(desc)}</p>
        <ul className="mt-6 flex flex-col gap-2.5 text-sm">
          {points.map(p => <li key={p} className="flex items-start gap-2.5"><CheckIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />{t(p)}</li>)}
        </ul>
      </div>
      <div className="rounded-3xl bg-muted/60 p-4 md:p-8"><div className="rounded-2xl border bg-card p-5 shadow-xl shadow-black/10 md:p-6">{children}</div></div>
    </div>
  )
}

/** Static dashboard excerpt (the only color accent: a dark green card like in the app). */
function AppMock() {
  const { t } = useT()
  const rows = [['Makan siang', 'Makanan', 'BCA', '−Rp 25.000'], ['Gaji', 'Pemasukan', 'Mandiri', '+Rp 8.500.000'], ['Grab', 'Transportasi', 'GoPay', '−Rp 32.000'], ['Netflix', 'Tagihan', 'BCA', '−Rp 186.000']] as const
  const cats = [['Makanan', 1240, 78], ['Transportasi', 620, 52], ['Tagihan', 540, 100], ['Belanja', 380, 31]] as const
  return (
    <div className="relative rounded-3xl bg-muted/60 px-3 pt-3 pb-24 md:px-10 md:pt-10 md:pb-28">
      <div className="overflow-hidden rounded-2xl border bg-card shadow-xl shadow-black/10">
        <div className="flex items-center gap-1.5 border-b px-4 py-3">
          <span className="size-2.5 rounded-full bg-muted-foreground/30" /><span className="size-2.5 rounded-full bg-muted-foreground/30" /><span className="size-2.5 rounded-full bg-muted-foreground/30" />
          <span className="ml-3 rounded-md bg-muted px-3 py-0.5 text-[11px] text-muted-foreground">kept.app</span>
        </div>
        <div className="grid md:grid-cols-[11rem_1fr]">
          <nav className="hidden flex-col gap-1 border-r p-4 text-sm text-muted-foreground md:flex">
            <span className="mb-3 flex items-center gap-2 font-semibold text-foreground"><LogoMark />Kept</span>
            {['Beranda', 'Transaksi', 'Akun', 'Investasi', 'Budget', 'Tujuan', 'Laporan'].map((n, i) => (
              <span key={n} className={'rounded-md px-2 py-1.5 ' + (i === 0 ? 'bg-muted font-medium text-foreground' : '')}>{t(n)}</span>
            ))}
          </nav>
          <div className="flex flex-col gap-4 p-4 md:p-6">
            <div className="text-sm font-medium">{t('Ringkasan bulan ini')}</div>
            <div className="grid gap-4 md:grid-cols-[1.1fr_1fr]">
              <div className="relative flex min-h-52 flex-col justify-between overflow-hidden rounded-2xl bg-[oklch(0.3_0.06_165)] p-5 text-white">
                <div>
                  <div className="text-xs text-white/65">{t('Total kekayaan')}</div>
                  <div className="num mt-1 text-3xl font-semibold tracking-tight">Rp 38.420.000</div>
                  <div className="num mt-1 text-xs text-emerald-300">+Rp 5.340.000 · +16,1%</div>
                </div>
                <svg viewBox="0 0 100 40" preserveAspectRatio="none" className="absolute inset-x-0 top-1/2 h-16 w-full -translate-y-1/4 px-5 opacity-90" aria-hidden>
                  <polyline points="0,32 12,28 24,30 36,22 48,24 60,16 72,18 84,10 100,5" fill="none" stroke="white" strokeOpacity=".55" strokeWidth="1.5" vectorEffect="non-scaling-stroke" strokeLinejoin="round" />
                  <circle cx="100" cy="5" r="2" fill="white" />
                </svg>
                <div className="relative flex gap-8 text-xs text-white/65">
                  <div>{t('Pemasukan')}<div className="num mt-0.5 text-sm font-medium text-white">8.500.000</div></div>
                  <div>{t('Pengeluaran')}<div className="num mt-0.5 text-sm font-medium text-white">3.160.000</div></div>
                </div>
              </div>
              <div className="flex flex-col justify-between gap-3 rounded-2xl border p-4">
                <div className="text-xs text-muted-foreground">{t('Pengeluaran per kategori')}</div>
                {cats.map(([n, v, p]) => (
                  <div key={n}>
                    <div className="flex justify-between text-xs"><span>{t(n)}</span><span className="num text-muted-foreground">{v}rb</span></div>
                    <div className="mt-1.5 h-1.5 rounded-full bg-muted"><div className={'h-full rounded-full ' + (p >= 100 ? 'bg-expense' : 'bg-foreground/70')} style={{ width: Math.min(p, 100) + '%' }} /></div>
                  </div>
                ))}
              </div>
            </div>
            <div className="rounded-2xl border text-sm">
              {rows.map(([n, c, a, v]) => (
                <div key={n} className="flex items-center gap-3 border-b px-4 py-2.5 last:border-0">
                  <span className="grid size-8 shrink-0 place-items-center rounded-full bg-muted text-xs font-medium">{n[0]}</span>
                  <div className="min-w-0 flex-1"><div className="font-medium">{t(n)}</div><div className="text-xs text-muted-foreground">{t(c)} · {a}</div></div>
                  <span className={'num text-xs ' + (v.startsWith('+') ? 'text-income' : '')}>{v}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>

      <div className="absolute right-4 -bottom-0 w-[18.5rem] rounded-2xl border bg-card p-4 shadow-2xl shadow-black/20 md:right-16 md:bottom-6">
        <div className="text-xs text-muted-foreground">{t('Catat cepat')}</div>
        <div className="mt-2 rounded-lg border bg-background px-3 py-2 text-sm">grab ke kantor 32rb</div>
        <div className="mt-3 flex items-center justify-between text-xs">
          <div><div className="num text-sm font-medium">−Rp 32.000</div><div className="text-muted-foreground">{t('Transportasi')} · GoPay</div></div>
          <span className="rounded-full bg-foreground px-3 py-1.5 font-medium text-background">{t('Simpan')}</span>
        </div>
      </div>
      <div className="absolute bottom-6 left-4 hidden items-center gap-2 rounded-full border bg-card px-3.5 py-2 text-xs shadow-xl shadow-black/10 md:left-10 md:flex">
        <span className="size-2 rounded-full bg-expense" />{t('Budget tagihan sudah habis')}
      </div>
    </div>
  )
}

const CHIPS = [['Rp 25.000', 'makan siang'], ['78%', 'budget makanan'], ['+4,2%', 'saham BBCA'], ['US$320', 'di Wise']] as const

function Chip({ v, l }: { v: string; l: string }) {
  const { t } = useT()
  return (
    <span className="mx-0.5 inline-flex -translate-y-[0.12em] items-baseline gap-1.5 rounded-full bg-muted px-3.5 py-1 align-middle text-base font-normal tracking-normal whitespace-nowrap text-foreground md:text-lg">
      <span className="num font-medium">{v}</span><span className="text-muted-foreground">{t(l)}</span>
    </span>
  )
}

function Pricing() {
  const { t } = useT()
  const free = ['Akun dan transaksi harian', 'Budget, tujuan, dan laporan', 'Hutang & piutang, transaksi berulang', 'Portofolio saham dan multi mata uang', 'Bot Telegram dan impor CSV']
  return (
    <div className="grid gap-4 md:grid-cols-2">
      <div className="flex flex-col rounded-2xl border bg-card p-6">
        <div className="text-sm text-muted-foreground">{t('Gratis')}</div>
        <div className="mt-2 text-4xl font-semibold tracking-tight">Rp 0</div>
        <p className="mt-2 text-sm text-muted-foreground">{t('Semua fitur inti, dengan batas akun dan transaksi per bulan.')}</p>
        <ul className="mt-6 flex flex-col gap-2.5 text-sm">
          {free.map(f => <li key={f} className="flex items-start gap-2.5"><CheckIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />{t(f)}</li>)}
        </ul>
        <Button className="mt-8 h-10 w-fit px-5" onClick={() => goPublic('daftar')}>{t('Mulai gratis')}</Button>
      </div>
      <div className="flex flex-col rounded-2xl border border-dashed p-6">
        <div className="text-sm text-muted-foreground">Pro</div>
        <div className="mt-2 text-4xl font-semibold tracking-tight text-muted-foreground">{t('Segera hadir')}</div>
        <p className="mt-2 text-sm text-muted-foreground">{t('Paket berbayar masih disiapkan. Paket gratis tetap bisa dipakai penuh untuk saat ini.')}</p>
      </div>
    </div>
  )
}

const go = (id: string) => document.getElementById(id)?.scrollIntoView({ behavior: 'smooth' })

const NAV_LINKS = [['Fitur', 'fitur'], ['Harga', 'harga'], ['Tanya jawab', 'faq']] as const

function Nav() {
  const { t, lang } = useT()
  const [active, setActive] = useState('')
  const [raised, setRaised] = useState(false)
  useEffect(() => {
    const on = () => {
      setRaised(scrollY > 8)
      let cur = ''
      for (const [, id] of NAV_LINKS) {
        const el = document.getElementById(id)
        if (el && el.getBoundingClientRect().top < innerHeight * 0.4) cur = id
      }
      setActive(cur)
    }
    on()
    addEventListener('scroll', on, { passive: true })
    return () => removeEventListener('scroll', on)
  }, [])
  return (
    <header className="pointer-events-none sticky top-3 z-40 px-3">
      <div className={'pointer-events-auto mx-auto flex h-12 max-w-3xl items-center justify-between gap-3 rounded-full border bg-card pr-1.5 pl-4 transition-shadow ' + (raised ? 'shadow-lg shadow-black/10' : '')}>
        <a href="#" className="flex items-center gap-2 text-sm font-semibold"><LogoMark />Kept</a>
        <nav className="hidden items-center gap-1 text-sm sm:flex">
          {NAV_LINKS.map(([label, id]) => (
            <button key={id} type="button" onClick={() => go(id)}
              className={'rounded-full px-3 py-1.5 transition-colors ' + (active === id ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground hover:text-foreground')}>
              {t(label)}
            </button>
          ))}
        </nav>
        <div className="flex items-center gap-1">
          <button type="button" onClick={() => setLang(lang === 'id' ? 'en' : 'id')} aria-label="Language"
            className="rounded-full px-2.5 py-1.5 text-xs font-medium text-muted-foreground hover:text-foreground">{lang === 'id' ? 'ID' : 'EN'}</button>
          <button type="button" onClick={() => goPublic('masuk')} className="hidden rounded-full px-3 py-1.5 text-sm text-muted-foreground hover:text-foreground sm:block">{t('Masuk‖login')}</button>
          <Button size="sm" className="rounded-full" onClick={() => goPublic('daftar')}>{t('Daftar')}</Button>
        </div>
      </div>
    </header>
  )
}

const MORE = ['Hutang & piutang', 'Tujuan tabungan', 'Transaksi berulang', 'Bulan sesuai gajian', 'Laporan & ekspor CSV', 'Bot Telegram', 'Mode gelap', 'Bahasa Indonesia & English']

export default function Landing() {
  const { t } = useT()
  return (
    <div className="min-h-svh bg-background text-foreground">
      <Nav />
      <main>
        <section className="px-3 pt-3 md:px-4">
          <PhotoSlot name="hero" dark className="mx-auto -mt-[3.75rem] flex min-h-[34rem] max-w-[88rem] flex-col justify-end rounded-3xl p-6 pt-28 md:min-h-[40rem] md:p-12 md:pt-32">
            <div className="relative">
              <h1 className="max-w-2xl text-4xl font-light tracking-tight text-balance md:text-7xl md:leading-[1.05]">{t('Catat uang semudah kirim chat.')}</h1>
              <p className="mt-5 max-w-md text-base text-white/80 md:text-lg">{t('Ketik satu baris, Kept paham jumlah, kategori, dan rekeningnya. Budget, tagihan, hutang, dan tabungan tinggal ikut.')}</p>
              <div className="mt-7 flex flex-wrap items-center gap-4">
                <Button size="lg" variant="secondary" className="h-11 rounded-full px-6" onClick={() => goPublic('daftar')}>{t('Coba sekarang')}</Button>
                <span className="text-sm text-white/70">{t('Gratis. Tanpa kartu kredit.')}</span>
              </div>
              <div className="mt-10"><Demo /></div>
            </div>
          </PhotoSlot>
        </section>

        <section className="mx-auto max-w-5xl px-5 py-16 text-center md:py-24">
          <p className="mx-auto max-w-xl text-xl text-balance md:text-2xl">{t('Cocok dengan bank dan e-wallet favoritmu, tanpa pernah terhubung ke rekeningmu. Datamu tetap privat.')}</p>
          <div className="mt-8 flex flex-wrap items-center justify-center gap-x-8 gap-y-3 text-lg font-medium text-muted-foreground">
            {['BCA', 'Mandiri', 'BRI', 'BNI', 'Jago', 'GoPay', 'OVO', 'DANA', 'ShopeePay'].map(n => <span key={n}>{n}</span>)}
            <span className="font-normal">{t('+ lainnya')}</span>
          </div>
        </section>

        <section className="pb-20 md:pb-28">
          <div className="mx-auto flex max-w-5xl flex-col justify-between gap-4 px-5 md:flex-row md:items-end">
            <h2 className="max-w-lg text-3xl font-light tracking-tight text-balance md:text-5xl">{t('Bikin uangmu lebih terkendali.')}</h2>
            <p className="max-w-xs text-sm text-muted-foreground">{t('Empat hal kecil yang Kept bereskan, supaya kamu tidak perlu repot mengurusnya sendiri.')}</p>
          </div>
          <div className="mt-10 flex snap-x scroll-px-5 gap-4 overflow-x-auto pb-2 [scrollbar-width:none]" style={{ paddingInline: 'max(1.25rem, calc((100vw - 64rem) / 2 + 1.25rem))' }}>
            {PROBLEMS.map((p, i) => (
              <div key={p.photo} className="w-72 shrink-0 snap-start md:w-[19rem]">
                <ProblemVisual i={i} />
                <h3 className="mt-4 text-lg font-medium">{t(p.title)}</h3>
                <p className="mt-1 text-sm text-muted-foreground">{t(p.desc)}</p>
              </div>
            ))}
          </div>
        </section>

        <section className="border-t">
          <div className="mx-auto max-w-5xl px-5 py-20 md:py-24">
            <h2 className="max-w-2xl text-3xl font-light tracking-tight text-balance md:text-5xl">{t('Kept merapikan semuanya di satu tempat.')}</h2>
            <div className="mt-12"><AppMock /></div>
          </div>
        </section>

        <section className="border-t">
          <p className="mx-auto max-w-3xl px-5 py-20 text-center text-2xl font-light leading-[1.7] tracking-tight text-balance md:py-28 md:text-4xl md:leading-[1.65] [&>span:not(:first-child)]:align-middle">
            {t('Kept mencatat')} <Chip v={CHIPS[0][0]} l={CHIPS[0][1]} /> {t('menjaga')} <Chip v={CHIPS[1][0]} l={CHIPS[1][1]} /> {t('memantau')} <Chip v={CHIPS[2][0]} l={CHIPS[2][1]} /> {t('dan menjumlahkan semuanya, termasuk')} <Chip v={CHIPS[3][0]} l={CHIPS[3][1]} /> {t('dalam satu total.')}
          </p>
        </section>

        <Section id="fitur" title="Satu aplikasi untuk semua urusan uang harian." lead="Tanpa terhubung ke rekening bank. Kamu mencatat sendiri, atau menempel teks notifikasinya.">
          <div className="mb-16 md:mb-24"><HowItWorks /></div>
          <div className="flex flex-col gap-20 md:gap-28">
            <Row title="Catat dalam satu baris" desc="Ketik atau tempel notifikasi dari m-banking atau e-wallet. Jumlah, tujuan, dan rekening terisi sendiri."
              points={['Paham singkatan seperti 25rb dan 8,5jt', 'Kategori disarankan dari catatan', 'Bisa juga lewat bot Telegram']}>
              <PasteViz />
            </Row>
            <Row flip soon title="Teruskan email, tinjau di Inbox" desc="Teruskan email struk atau notifikasi dari bank dan toko ke alamat Kept-mu. Hasil bacaannya menunggu di Inbox sampai kamu setujui."
              points={['Hanya email yang kamu pilih lewat filter, bukan seluruh kotak masuk', 'Tiap transaksi ditinjau dulu sebelum tercatat', 'Tanpa memberi akses ke akun email-mu']}>
              <InboxViz />
            </Row>
            <Row title="Budget sesuai gayamu" desc="Bagi pemasukan ke bucket persentase, atau beri batas langsung ke tiap kategori. Ganti kapan saja."
              points={['Lihat kategori yang hampir habis sebelum bulan berakhir', 'Batas dalam rupiah atau persen dari pemasukan', 'Dividen tidak dihitung sebagai dasar budget']}>
              <BudgetViz />
            </Row>
            <Row flip title="Portofolio saham, per sekuritas" desc="Saldo RDN, posisi tiap saham, harga terkini, untung-rugi, dan dividen. Beli, jual, dan dividen otomatis mengubah kas RDN."
              points={['Harga saham IDX diperbarui dengan satu klik (tertunda)', 'Modal rata-rata dan untung-rugi per posisi', 'Dividen tercatat per saham']}>
              <HoldingsTable />
            </Row>
            <Row title="Multi mata uang" desc="Rekening rupiah dan dolar dalam satu tempat. Pilih mata uang dasar, kurs diperbarui otomatis atau kamu isi sendiri."
              points={['20 mata uang, termasuk USD, EUR, SGD, dan SAR', 'Transfer antar mata uang dengan jumlah terima yang bisa diubah', 'Bayar dalam dolar dari akun rupiah, nominal aslinya tersimpan']}>
              <CurrencyViz />
            </Row>
          </div>
          <div className="mt-20 grid gap-4 md:grid-cols-3">
            <div><div className="rounded-3xl bg-muted/60 p-4"><div className="rounded-xl border bg-card p-4 shadow-lg shadow-black/10"><GoalViz /></div></div><h3 className="mt-5 text-lg font-medium">{t('Tujuan tabungan')}</h3><p className="mt-1 text-sm text-muted-foreground">{t('Dana darurat, liburan, gadget. Progres naik tiap kamu menabung.')}</p></div>
            <div><div className="rounded-3xl bg-muted/60 p-4"><div className="rounded-xl border bg-card p-4 shadow-lg shadow-black/10"><LoanViz /></div></div><h3 className="mt-5 text-lg font-medium">{t('Hutang & piutang')}</h3><p className="mt-1 text-sm text-muted-foreground">{t('Tahu siapa yang harus ditagih dan apa yang harus dibayar.')}</p></div>
            <div><div className="rounded-3xl bg-muted/60 p-4"><div className="rounded-xl border bg-card p-4 shadow-lg shadow-black/10"><RecurViz /></div></div><h3 className="mt-5 text-lg font-medium">{t('Transaksi berulang')}</h3><p className="mt-1 text-sm text-muted-foreground">{t('Gaji, langganan, dan cicilan tercatat otomatis sesuai jadwal.')}</p></div>
          </div>
          <div className="mt-10 flex flex-wrap gap-2">
            {MORE.map(m => <span key={m} className="rounded-full border px-3 py-1 text-sm text-muted-foreground">{t(m)}</span>)}
          </div>
        </Section>

        <Section id="harga" title="Mulai gratis." lead="Kami masih menyiapkan paket berbayar. Sampai saat itu, semua fitur inti bisa dipakai gratis."><Pricing /></Section>

        <section id="faq" className="scroll-mt-20 border-t">
          <div className="mx-auto grid max-w-5xl gap-10 px-5 py-20 md:grid-cols-[1fr_1.6fr] md:py-24">
            <h2 className="text-3xl font-semibold tracking-tight text-balance">{t('Pertanyaan yang sering muncul')}</h2>
            <Faq />
          </div>
        </section>

        <section className="px-3 pb-3 md:px-4">
          <PhotoSlot name="cta" dark className="mx-auto max-w-[88rem] rounded-3xl px-6 py-20 text-center md:py-28">
            <div className="relative">
              <h2 className="mx-auto max-w-2xl text-3xl font-light tracking-tight text-balance md:text-5xl">{t('Mulai catat hari ini. Transaksi pertama cuma satu baris.')}</h2>
              <Button size="lg" variant="secondary" className="mt-8 h-11 rounded-full px-6" onClick={() => goPublic('daftar')}>{t('Coba sekarang')}</Button>
            </div>
          </PhotoSlot>
        </section>
      </main>

      <footer className="border-t">
        <div className="mx-auto flex max-w-5xl items-center justify-between px-5 py-6 text-sm text-muted-foreground">
          <span className="flex items-center gap-2"><LogoMark />© {new Date().getFullYear()} Kept</span>
          <button type="button" onClick={() => goPublic('masuk')} className="hover:text-foreground">{t('Masuk‖login')} →</button>
        </div>
      </footer>
    </div>
  )
}
