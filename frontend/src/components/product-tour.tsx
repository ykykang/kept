import { useCallback, useEffect, useLayoutEffect, useMemo, useState } from 'react'
import type { View } from '@/lib/types'
import { Button } from '@/components/ui/button'
import { useApp } from '@/lib/app-context'
import { usePref } from '@/lib/prefs'
import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'

interface Step { id: string; target?: string; title: string; body: string }

// Indonesian keys; translated at render time
const STEPS: Step[] = [
  { id: 'welcome', title: 'Selamat datang di Kept', body: 'Tur singkat satu menit: lihat di mana semuanya berada. Kamu bisa melewatinya kapan saja.' },
  { id: 'quick', target: 'quick-add', title: 'Catat dalam satu kalimat', body: 'Ketik “makan 25rb bca” lalu Enter. Kept menebak jumlah, kategori, dan akunnya. Menempel notifikasi bank juga bisa. Tekan / untuk langsung fokus ke sini.' },
  { id: 'd-hero', target: 'dash-hero', title: 'Total kekayaan', body: 'Jumlah saldo semua akunmu, dibandingkan dengan akhir bulan lalu, plus pemasukan dan pengeluaran bulan ini.' },
  { id: 'd-heat', target: 'dash-heat', title: 'Kalender pengeluaran', body: 'Satu kotak satu hari. Makin pekat hijaunya, makin besar pengeluaran hari itu. Arahkan kursor untuk melihat nominal.' },
  { id: 'd-cat', target: 'dash-cat', title: 'Ke mana uangmu pergi', body: 'Lima kategori dengan pengeluaran terbesar bulan ini, lengkap dengan persennya.' },
  { id: 'd-budget', target: 'dash-budget', title: 'Budget bulan ini', body: 'Pengeluaran tiap bucket dibanding jatahnya. Garis kecil menunjukkan posisi yang seharusnya hari ini.' },
  { id: 'dashboard', target: 'nav-dashboard', title: 'Beranda', body: 'Ringkasan bulan ini: total kekayaan, kalender pengeluaran, dan budget.' },
  { id: 'transactions', target: 'nav-transactions', title: 'Transaksi', body: 'Semua catatan uang masuk dan keluar. Cari, filter, ubah, atau ulangi transaksi.' },
  { id: 'accounts', target: 'nav-accounts', title: 'Akun', body: 'Rekening, e-wallet, dan dompet tampil sebagai kartu. Pilih desain tiap kartu sesukamu.' },
  { id: 'loans', target: 'nav-loans', title: 'Hutang & piutang', body: 'Catat siapa meminjam atau meminjamkan, lengkap dengan jatuh tempo dan cicilan.' },
  { id: 'investments', target: 'nav-investments', title: 'Investasi', body: 'Pantau nilai portofolio beserta untung-ruginya.' },
  { id: 'budget', target: 'nav-budget', title: 'Budget', body: 'Bagi pemasukan ke bucket (kebutuhan, keinginan, tabungan) dan pantau sisanya.' },
  { id: 'goals', target: 'nav-goals', title: 'Tujuan', body: 'Target tabungan dengan progres dan tenggat.' },
  { id: 'recurring', target: 'nav-recurring', title: 'Tagihan & berulang', body: 'Gaji, langganan, dan cicilan dicatat otomatis dan diingatkan sebelum jatuh tempo.' },
  { id: 'reports', target: 'nav-reports', title: 'Laporan', body: 'Lihat ke mana uangmu pergi, per bulan dan per kategori.' },
  { id: 'bell', target: 'bell', title: 'Notifikasi', body: 'Tagihan jatuh tempo, hutang, dan saldo negatif terkumpul di sini. Tandai dibaca satu per satu.' },
  { id: 'settings', target: 'nav-settings', title: 'Pengaturan', body: 'Aktifkan atau matikan fitur, ganti bahasa, hubungkan Telegram, dan ekspor datamu.' },
  { id: 'end', title: 'Siap mulai', body: 'Langkah pertama: catat satu transaksi. Daftar “Mulai dari sini” di Beranda akan memandumu.' },
]

const visible = (sel: string): HTMLElement | null => {
  const el = document.querySelector<HTMLElement>(sel.startsWith('css:') ? sel.slice(4) : `[data-tour="${sel}"]`)
  if (!el) return null
  const r = el.getBoundingClientRect()
  return r.width > 0 && r.height > 0 ? el : null
}

/** Full tour (no argument) or a single-page tour. */
export const startTour = (view?: View) => window.dispatchEvent(new CustomEvent('kept:tour', { detail: view }))

const PAGE_BODY = 'css:[data-tour="page"] > div > :last-child'
const intro = (title: string, body: string): Step => ({ id: 'p-intro', target: 'page-title', title, body })
const actions = (body: string): Step => ({ id: 'p-actions', target: 'page-actions', title: 'Tombol utama', body })
const content = (title: string, body: string): Step => ({ id: 'p-body', target: PAGE_BODY, title, body })

// Indonesian keys; translated at render time
export const PAGE_STEPS: Record<View, Step[]> = {
  dashboard: [
    intro('Beranda', 'Ringkasan keuanganmu untuk bulan yang dipilih. Ganti bulan di kanan.'),
    ...STEPS.filter(x => x.id.startsWith('d-')),
  ],
  transactions: [
    intro('Transaksi', 'Semua catatan uang masuk, keluar, dan transfer di satu tempat.'),
    actions('Tambah transaksi lewat form lengkap, impor CSV dari rekening lama, atau ekspor ke CSV.'),
    content('Daftar transaksi', 'Cari dan saring lewat kolom di atas daftar. Klik baris untuk mengubah, atau pakai menu titik tiga untuk mengulang dan menghapus.'),
  ],
  accounts: [
    intro('Akun', 'Setiap rekening, e-wallet, dan dompet tunaimu tampil sebagai kartu. Saldo dihitung dari saldo awal ditambah semua transaksi.'),
    actions('Tambah akun baru, lalu lihat saldo semua akun dan totalnya di satu halaman.'),
    content('Kartu akun', 'Klik kartu untuk mengedit. Arahkan kursor untuk melihat ikon palet (ganti desain), dan pakai menu titik tiga untuk Sesuaikan saldo kalau angkanya tidak cocok.'),
  ],
  loans: [
    intro('Hutang & piutang', 'Catat uang yang kamu pinjamkan (piutang) dan yang kamu pinjam (hutang), lengkap dengan jatuh tempo.'),
    actions('Tambah hutang atau piutang baru.'),
    content('Daftar hutang & piutang', 'Sisa tagihan dan jatuh tempo tiap orang. Pembayaran dicatat sebagai cicilan dan sisanya terhitung otomatis.'),
  ],
  investments: [
    intro('Investasi', 'Pantau tiap sekuritas: saldo RDN, posisi saham, harga, untung-rugi, dan dividen.'),
    actions('Catat pembelian, penjualan, atau dividen. Kas RDN ikut berubah otomatis.'),
    { id: 'i-hero', target: 'invest-hero', title: 'Ringkasan portofolio', body: 'Total RDN ditambah nilai saham, untung-rugi yang belum direalisasi, dan dividen tahun ini.' },
    { id: 'i-brokers', target: 'invest-brokers', title: 'Per sekuritas', body: 'Tiap sekuritas menampilkan kas RDN dan daftar posisinya: lot, harga rata-rata, harga terakhir, nilai, untung-rugi, dan dividen. Klik harga untuk memperbaruinya, atau klik kode saham untuk mencatat transaksi.' },
    { id: 'i-history', target: 'invest-history', title: 'Riwayat', body: 'Semua catatan beli, jual, dan dividen. Hapus catatan yang salah dan kas RDN otomatis dikembalikan.' },
  ],
  budget: [
    intro('Budget', 'Pilih caramu: bagi pemasukan ke bucket menurut persentase, atau beri batas bulanan langsung ke tiap kategori.'),
    actions('Ganti bulan untuk melihat budget bulan lain.'),
    { id: 'b-mode', target: 'budget-mode', title: 'Dua cara budgeting', body: 'Bucket %: pemasukan dibagi ke bucket (kebutuhan, keinginan, tabungan) menurut persentase. Per kategori: tiap kategori punya batas bulanan sendiri. Pilihanmu tersimpan, dan kamu bebas berpindah kapan saja.' },
    { id: 'b-hero', target: 'budget-hero', title: 'Ringkasan budget', body: 'Dasar budget, sisa atau kelebihan, dan seberapa banyak yang sudah terpakai. Garis tipis di bar menunjukkan posisi yang seharusnya hari ini. Merah berarti sudah melewati batas.' },
    { id: 'b-base', target: 'budget-base', title: 'Ubah dasar budget', body: 'Secara default dasarnya total pemasukan bulan ini. Klik di sini kalau mau memakai gaji yang direncanakan, atau reset ke otomatis.' },
    { id: 'b-buckets', target: 'budget-buckets', title: 'Kartu bucket', body: 'Tiap bucket menampilkan pemakaian, jatah, dan statusnya. Klik “kategori” di bawah kartu untuk melihat rinciannya.' },
    { id: 'b-cats', target: 'budget-cats', title: 'Batas per kategori', body: 'Klik nominal untuk mengubah batas. Di editor bisa memilih Rp atau %, dan % dihitung dari pemasukan bulan ini.' },
    { id: 'b-free', target: 'budget-free', title: 'Kategori tanpa batas', body: 'Pengeluaran di sini belum dihitung ke budget. Klik Atur batas untuk mulai membatasi sebuah kategori.' },
  ],
  goals: [
    intro('Tujuan', 'Target tabungan dengan progres dan tenggat.'),
    actions('Tambah tujuan baru dengan target dan tenggat.'),
    content('Daftar tujuan', 'Progres tiap tujuan. Tautkan ke satu akun supaya progresnya otomatis mengikuti saldo akun itu.'),
  ],
  recurring: [
    intro('Tagihan & berulang', 'Transaksi rutin seperti gaji, langganan, dan cicilan.'),
    actions('Tambah transaksi berulang baru.'),
    content('Jadwal berulang', 'Kept mencatatnya otomatis saat jatuh tempo, termasuk yang terlewat selagi kamu tidak membuka aplikasi.'),
  ],
  reports: [
    intro('Laporan', 'Analisis pemasukan dan pengeluaran per bulan dan per kategori.'),
    actions('Pilih bulan yang ingin dianalisis.'),
    content('Hasil analisis', 'Ringkasan dan rincian per kategori untuk bulan yang dipilih.'),
  ],
  settings: [
    intro('Pengaturan', 'Tempat mengatur aplikasi: fitur, kategori, integrasi, paket, dan datamu.'),
    content('Grup dan tab', 'Pilih grup lalu tab di atas untuk mengatur fitur, kategori, Telegram, paket, serta ekspor atau hapus data.'),
  ],
  profile: [
    intro('Pengaturan akun', 'Pengaturan akunmu sendiri.'),
    content('Profil dan keamanan', 'Ubah nama, ganti password, verifikasi email, atau hapus akun.'),
  ],
}

const NO_SEEN: Record<string, boolean> = {}

/** Product tour: the spotlight moves from feature to feature. Runs automatically once for new users. */
export function ProductTour() {
  const { t } = useT()
  const { user, S, setView, view, txForm } = useApp()
  const [done, setDone, ready] = usePref<boolean>('tour', 'done', false)
  const [seen, setSeen] = usePref<Record<string, boolean>>('tour', 'seen', NO_SEEN)
  const [open, setOpen] = useState(false)
  const [i, setI] = useState(0)
  const [rect, setRect] = useState<DOMRect | null>(null)
  const [steps, setSteps] = useState<Step[]>(STEPS)
  const [page, setPage] = useState<View | null>(null)

  const begin = useCallback((v?: View) => {
    const run = (list: Step[], pg: View | null) => {
      // skip steps whose target is not visible (feature off, sidebar closed on phones)
      const ok = list.filter(s => !s.target || visible(s.target))
      if (ok.length === 0) return
      setSteps(ok)
      setPage(pg); setI(0); setOpen(true)
    }
    if (v) { setTimeout(() => run(PAGE_STEPS[v], v), 60); return }
    setView('dashboard')
    setTimeout(() => run(STEPS, null), 450) // wait for Home to appear
  }, [setView])
  const close = useCallback(() => {
    if (page) setSeen({ ...seen, [page]: true })
    else { setDone(true); setSeen({ ...seen, dashboard: true }) } // the full tour already covers Home
    setOpen(false)
  }, [page, seen, setSeen, setDone])

  useEffect(() => {
    const on = (e: Event) => begin((e as CustomEvent<View | undefined>).detail)
    window.addEventListener('kept:tour', on)
    return () => window.removeEventListener('kept:tour', on)
  }, [begin])

  // open automatically for new users who already have an account
  useEffect(() => {
    if (!ready || !user || S.accounts.length === 0 || done) return
    const id = setTimeout(() => begin(), 900)
    return () => clearTimeout(id)
  }, [ready, user, S.accounts.length, done, begin])

  // page tour runs automatically the first time a page is opened (after the main tour is done)
  useEffect(() => {
    if (!ready || open || txForm || !user || S.accounts.length === 0) return
    if (!done || seen[view]) return
    const id = setTimeout(() => begin(view), 700)
    return () => clearTimeout(id)
  }, [ready, open, txForm, user, S.accounts.length, view, done, seen, begin])

  const step = steps[i]
  const measure = useCallback(() => {
    const el = step?.target ? visible(step.target) : null
    setRect(el ? el.getBoundingClientRect() : null)
  }, [step])

  useLayoutEffect(() => {
    if (!open) return
    visible(step?.target ?? '')?.scrollIntoView({ block: 'nearest' })
    measure()
    window.addEventListener('resize', measure)
    window.addEventListener('scroll', measure, true)
    return () => { window.removeEventListener('resize', measure); window.removeEventListener('scroll', measure, true) }
  }, [open, step, measure])

  const last = i === steps.length - 1
  const next = useCallback(() => { if (last) close(); else setI(x => x + 1) }, [last, close])
  const prev = useCallback(() => setI(x => Math.max(0, x - 1)), [])

  useEffect(() => {
    if (!open) return
    const h = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close()
      else if (e.key === 'ArrowRight' || e.key === 'Enter') { e.preventDefault(); next() }
      else if (e.key === 'ArrowLeft') prev()
    }
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [open, close, next, prev])

  const pos = useMemo(() => {
    const W = 340, vw = window.innerWidth, vh = window.innerHeight, gap = 14
    if (!rect) return { left: Math.max(12, (vw - W) / 2), top: Math.max(12, vh / 2 - 130), w: W }
    let left = rect.right + gap, top = rect.top + rect.height / 2 - 90
    if (left + W > vw - 12) { left = Math.min(Math.max(12, rect.left + rect.width / 2 - W / 2), vw - W - 12); top = rect.bottom + gap }
    if (top + 220 > vh - 12) top = Math.max(12, vh - 232)
    return { left, top: Math.max(12, top), w: W }
  }, [rect])

  if (!open || !step) return null
  const pad = 6
  return (
    <div className="fixed inset-0 z-[100]" role="dialog" aria-modal="true" aria-label={t(step.title)}>
      {/* click blocker + spotlight */}
      <div className="absolute inset-0" onClick={e => e.stopPropagation()} />
      {rect ? (
        <div aria-hidden className="pointer-events-none absolute rounded-xl ring-2 ring-white/70 transition-all duration-500 ease-out"
          style={{ left: rect.left - pad, top: rect.top - pad, width: rect.width + pad * 2, height: rect.height + pad * 2, boxShadow: '0 0 0 9999px rgb(0 0 0 / 0.6)' }} />
      ) : <div aria-hidden className="pointer-events-none absolute inset-0 bg-black/60 transition-opacity" />}

      <div key={step.id} className="absolute rounded-2xl border bg-popover p-5 text-popover-foreground shadow-2xl transition-[left,top] duration-500 ease-out animate-in fade-in slide-in-from-bottom-2"
        style={{ left: pos.left, top: pos.top, width: pos.w, maxWidth: 'calc(100vw - 24px)' }}>
        <div className="mb-3 flex items-center gap-1">
          {steps.map((s, k) => <span key={s.id} className={cn('h-1 rounded-full transition-all duration-300', k === i ? 'w-5 bg-foreground' : k < i ? 'w-2 bg-foreground/50' : 'w-2 bg-muted-foreground/25')} />)}
        </div>
        <h2 className="text-base font-semibold tracking-tight">{t(step.title)}</h2>
        <p className="mt-1.5 text-sm text-muted-foreground">{t(step.body)}</p>
        <div className="mt-5 flex items-center justify-between gap-2">
          <Button variant="ghost" size="sm" className="-ml-2 text-muted-foreground" onClick={close}>{last ? t('Tutup') : t('Lewati')}</Button>
          <div className="flex items-center gap-2">
            {i > 0 && <Button variant="outline" size="sm" onClick={prev}>{t('Kembali')}</Button>}
            <Button size="sm" onClick={next}>{last ? t('Selesai') : i === 0 ? t('Mulai tur') : t('Lanjut')}</Button>
          </div>
        </div>
        <p className="mt-3 text-[11px] text-muted-foreground/70">{i + 1} / {steps.length} · {t('← → untuk berpindah, Esc untuk menutup')}</p>
      </div>
    </div>
  )
}
