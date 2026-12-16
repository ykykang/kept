# Analisis Fitur: Belajar dari Monarch untuk Kept

Dokumen ini menjawab tiga pertanyaan untuk setiap fitur kandidat:

1. **Apa** fitur itu (di Monarch, dan bagaimana posisinya di Kept hari ini).
2. **Kenapa perlu** (masalah pengguna apa yang diselesaikan).
3. **Kenapa bagus** (kenapa pendekatan ini layak ditiru, dan apa yang harus disesuaikan untuk Indonesia).

Tujuan produk yang menjadi tolok ukur semua keputusan di sini: **pengguna melakukan input manual sesedikit mungkin.**

- Tanggal analisis: 15 Desember 2026
- Status: usulan, belum ada yang diimplementasikan

---

## 1. Ringkasan eksekutif

Monarch menang di Amerika karena satu hal: data masuk sendiri lewat sync bank (Plaid). Semua fitur lainnya (kategori otomatis, recurring, laporan, asisten AI) hanya berguna karena data itu sudah ada tanpa diketik.

Di Indonesia jalur itu tidak tersedia. Open banking belum matang, jadi Kept tidak bisa meniru **mesin masuk datanya**. Kept bisa dan harus meniru **lapisan di atasnya**: aturan, budget yang realistis, asisten yang bisa bertindak, dan pengalaman berbagi dengan pasangan. Lalu mengganti mesin masuk datanya dengan jalur lokal: bot Telegram, parsing notifikasi, email, dan foto struk.

Rekomendasi inti:

| Urutan | Fitur | Alasan singkat |
|---|---|---|
| 1 | Rules kategori otomatis | Fondasi. Tanpa ini, semua jalur masuk data menghasilkan transaksi yang harus dirapikan manual. |
| 2 | Budget Fixed / Flexible / Non-Monthly | Bucket 50/20/10/20 terlalu kaku untuk pengeluaran nyata. |
| 3 | Asisten AI yang bisa bertindak | Mengubah rules, kategori, dan pertanyaan data menjadi percakapan. |
| 4 | Foto struk | Menutup celah transaksi tunai dan belanja offline. |
| 5 | Household (berbagi dengan pasangan) | Dampak besar, tapi mengubah skema data, jadi paling berisiko. |
| 6 | Recurring cerdas + kalender | Deteksi otomatis langganan dan tagihan. |

---

## 2. Metodologi dan batas bukti

Setiap klaim diberi label supaya pembaca tahu seberapa kuat buktinya.

| Label | Arti |
|---|---|
| ✅ Diamati | Dilihat langsung di aplikasi Monarch (akun uji baru, tanpa bank terhubung, 15 Des 2026). |
| 📰 Review | Dari review pihak ketiga. Sebagian besar blog afiliasi, jadi bukan bukti kuat. |
| 🔎 Kode | Dibaca langsung dari kode Kept. |
| 🧠 Asumsi | Pengetahuan umum atau inferensi saya. Perlu diverifikasi sebelum dijadikan keputusan. |
| ❓ Belum dicek | Belum diperiksa sama sekali. |

### Batas penting

- Akun Monarch yang dipakai **kosong**. Cara kerja auto-kategori, rules, deteksi recurring, dan Goldi (asisten AI) saat menangani data nyata **tidak teramati**. Halaman Settings > Categories dan Rules belum terbuka. Semua yang kami tulis soal perilaku fitur-fitur itu berlabel 📰 atau 🧠.
- Angka di halaman Budget (Plan) Monarch adalah **data contoh**. Halamannya menawarkan "Create my budget: we'll create a sample plan". Jangan dibaca sebagai data pengguna.
- Harga Monarch bertentangan antar sumber (Core $74.99 sampai $99.99/tahun, Plus $199.99/tahun). Cek situs resminya sebelum dipakai dalam keputusan harga.
- Analisis sisi Kept berdasarkan pembacaan `db.go`, `README.md`, `reports.tsx`, `budget.tsx`, `dashboard.tsx`, `features.ts`, `suggest.ts`, `quick-parse.ts`, dan daftar route. File seperti `telegram.go`, `inbox*.ts`, dan `recurring.tsx` baru dibaca sebagian atau belum dibaca isinya.

---

## 3. Prinsip desain "minim input manual"

Prinsip ini dipakai untuk menilai setiap fitur di bawah.

1. **Konfirmasi, bukan input.** Sistem menebak, pengguna cukup mengetuk ✓ atau mengoreksi. Mengoreksi jauh lebih murah daripada mengetik dari nol.
2. **Skor keyakinan.** Tebakan berkeyakinan tinggi langsung dicatat. Keyakinan rendah masuk satu antrean "perlu dicek". Jangan menanyakan satu per satu.
3. **Belajar dari koreksi.** Setiap koreksi pengguna harus mengurangi pertanyaan di masa depan. Koreksi yang tidak diingat sistem adalah kegagalan desain.
4. **Satu jalur logika.** Apa pun jalur masuknya (Telegram, import, notifikasi, struk, form), transaksi melewati pipeline yang sama: normalisasi, rules, dedup, lalu simpan. Dengan begitu perilakunya konsisten.
5. **Aksi yang mengubah data selalu bisa dibatalkan.** Kept sudah punya `/undo` di Telegram dan `undo.ts` di frontend. Pertahankan.

### Metrik keberhasilan (berlaku untuk seluruh program)

| Metrik | Definisi | Arah |
|---|---|---|
| Auto-capture rate | % transaksi yang masuk tanpa pengguna mengetik nominal | naik |
| Koreksi per 100 transaksi | Berapa kali pengguna mengubah kategori/nominal hasil otomatis | turun |
| Waktu catat median | Detik dari "ingin mencatat" sampai tersimpan | turun |
| Retensi minggu-4 | % pengguna baru yang masih mencatat di minggu ke-4 | naik |

Ambang target belum ditetapkan karena belum ada data dasar. Langkah pertama adalah mengukur kondisi sekarang.

---

## 4. Peta fitur: Monarch vs Kept

| # | Fitur | Monarch | Kept hari ini | Celah |
|---|---|---|---|---|
| F1 | Rules kategori | 📰 ada | 🔎 hanya `suggestCategory` (tebakan dari catatan, sisi klien) | Besar |
| F2 | Budget Fixed/Flexible/Non-Monthly | ✅ ada | 🔎 dua mode: `Bucket %` dan `Per kategori` | Sedang |
| F3 | Asisten AI bertindak | ✅ Goldi (Beta), 📰 detail kemampuan | 🔎 parser pesan di Telegram, belum LLM | Besar |
| F4 | Foto struk | ✅ tab Receipts di Transactions | ❓ belum ada | Besar |
| F5 | Household | ✅ langkah onboarding "Invite your partner", 📰 kolaborator tak terbatas | 🔎 tidak ada (semua tabel terkunci per `user_id`) | Besar |
| F6 | Recurring cerdas + kalender | ✅ List/Calendar, Income/Expenses/Credit cards | 🔎 recurring manual dengan preset (gaji, internet, cicilan) | Sedang |
| F7 | Ingest multi-kanal | ✅ "Connect your bank" (Plaid) | 🔎 Telegram + `parseNotif` + import; ❓ `inbox` belum dibaca isinya | Sedang |
| F8 | Laporan lanjutan | ✅ Cash flow/Spending/Income, Sankey, laporan tersimpan | 🔎 ringkasan bulanan, per kategori, 10 terbesar, CSV, cetak | Sedang |
| F9 | Net worth + aset manual | ✅ grafik performa, ✅ tambah akun manual | 🔎 `snapshots` + 4 tipe akun (bank/cash/ewallet/investment) | Kecil |
| F10 | Goals: alokasi dana | ✅ tab Save up/Pay down/Manage/Allocate funds | 🔎 goal punya `acc` tautan akun | Kecil |
| F11 | Dashboard kustom + insight AI per widget | ✅ tombol Customize, "Ask AI Assistant" tiap widget | 🔎 dashboard tetap, ada `InboxCard` dan `GettingStarted` | Kecil |
| F12 | Forecast | ✅ halaman Forecasting | ❓ belum ada | Besar, prioritas rendah |
| F13 | Onboarding checklist | ✅ "Getting Started 2/6" | 🔎 `GettingStarted`, `product-tour`, `onboarding.tsx` | Sudah setara |

Yang Kept punya dan Monarch tidak: hutang-piutang antar orang (`loans`), singkatan nominal lokal (`rb`, `jt`), pengingat Telegram harian, multi-mata-uang dengan FX, dan input bahasa natural lewat chat.

---

## 5. Analisis per fitur

### F1. Rules kategori otomatis

**Apa itu.** Aturan "jika transaksi cocok dengan kondisi X, lakukan aksi Y". 📰 Monarch mengkategorikan otomatis lalu memberi pengguna rules untuk memperbaiki. Goldi juga disebut bisa membuatkan rule lewat percakapan (✅ tertulis di halaman intro: "Ask me to fix a category or set up a rule").

**Kondisi Kept.** 🔎 `suggestCategory(S, note)` di `suggest.ts` menebak kategori dari catatan, dan `lastUsed` mengingat akun/kategori terakhir per jenis transaksi. Ini berjalan di **frontend**. Pesan Telegram diproses di backend, jadi tebakan klien tidak melindungi jalur itu. ❓ Perlu dicek apakah `telegram.go` punya logika tebak kategori sendiri.

**Kenapa perlu.**
- Setiap jalur otomatis (notifikasi, struk, Telegram) menghasilkan transaksi yang kategorinya salah atau kosong. Tanpa rules, pengguna merapikan satu per satu, dan itu kembali menjadi input manual.
- Pola belanja sangat berulang. Warung langganan, ojek, listrik, dan streaming muncul lagi dan lagi. Koreksi sekali seharusnya cukup.
- 📰 Reviewer Monarch sendiri mengeluhkan kategori yang kadang salah. Rules adalah jaring pengaman untuk itu.

**Kenapa bagus.**
- Deterministik dan bisa dijelaskan: pengguna paham kenapa transaksi dikategorikan begitu. Ini lebih tepercaya daripada tebakan LLM murni.
- Murah: tanpa biaya LLM per transaksi.
- Menjadi fondasi bersama. Asisten AI (F3) cukup membuat rule, bukan mengkategorikan ulang sendiri tiap kali.

**Desain usulan.**

```sql
CREATE TABLE rules (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL,
  priority INTEGER NOT NULL DEFAULT 100,   -- kecil = dievaluasi lebih dulu
  enabled INTEGER NOT NULL DEFAULT 1,
  match TEXT NOT NULL,                      -- JSON kondisi
  action TEXT NOT NULL,                     -- JSON aksi
  hits INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  PRIMARY KEY (user_id, id));
```

- **Kondisi:** catatan/merchant mengandung teks, rentang nominal, akun, jenis (expense/income/transfer). Mulai dari "mengandung teks" (tanpa regex) agar aman dan mudah dipahami.
- **Aksi:** set kategori, set jenis pemasukan, ubah catatan. Tag bisa menyusul.
- **Titik pasang:** satu fungsi di backend yang dipanggil oleh API transaksi, import, bulk, dan Telegram. Jangan menduplikasi di klien.
- **Retroaktif:** tombol "terapkan ke transaksi lama" dengan pratinjau jumlah yang terkena.
- **Belajar dari koreksi:** saat pengguna mengubah kategori transaksi, tawarkan "Selalu pakai kategori ini untuk '{merchant}'?" satu ketukan.

**Adaptasi Indonesia.** Catatan sering berupa singkatan atau typo ("indomaret", "indomrt", "idm"). Normalisasi (huruf kecil, hapus tanda baca, alias) harus jadi bagian dari pencocokan.

**Risiko.** Konflik antar rule (gunakan prioritas dan tampilkan rule mana yang menang). Rule terlalu luas mengkategorikan salah ("kopi" cocok dengan "kopiko"). Mitigasi: pratinjau sebelum simpan, dan hitung `hits`.

**Usaha:** sedang. **Prioritas:** tertinggi.

---

### F2. Budget Fixed / Flexible / Non-Monthly

**Apa itu.** ✅ Halaman Plan Monarch mengelompokkan kategori menjadi tiga: **Fixed** (tagihan tetap seperti telepon, asuransi), **Flexible** (variabel seperti makan, belanja, dengan baris "Unallocated Flexible Budget"), dan **Non-Monthly** (tidak tiap bulan, seperti servis kendaraan). Ada kolom Planned/Actual/Remaining, bagian **Contributions** (Save up, Pay down), indikator "Left to budget", dan tampilan Month/Year/Decade.

**Kondisi Kept.** 🔎 `budget.tsx` punya dua mode lewat `useBudgetMode`: `Bucket %` (bagi pemasukan ke bucket 50/20/10/20) dan `Per kategori` (batas bulanan per kategori, komponen `CategoryBudget`). Sudah ada indikator kecepatan ("Posisi seharusnya hari ini"), status Aman/Hampir habis/Melebihi, dan peringatan jika total batas melebihi dasar budget.

Artinya mode "Per kategori" sudah dekat dengan Monarch. Yang belum ada adalah **pengelompokan menurut sifat pengeluaran** dan **pengeluaran tak bulanan**.

**Kenapa perlu.**
- Aturan 50/20/10/20 mengasumsikan semua pengeluaran bisa dibagi persen dari pemasukan. Kenyataannya tagihan tetap harus dibayar penuh berapa pun pemasukan bulan itu, dan pengeluaran fleksibel yang menjadi tempat pengguna bisa menghemat.
- Pengeluaran tak bulanan (STNK, servis motor, THR, sekolah, kurban, asuransi tahunan) merusak budget bulanan karena muncul sebagai lonjakan. Orang Indonesia punya banyak pengeluaran musiman semacam ini.
- Memisahkan Fixed dari Flexible memberi jawaban atas pertanyaan yang paling berguna: "berapa yang masih bebas kupakai bulan ini?"

**Kenapa bagus.**
- Pengguna tidak perlu memilih persen. Sistem bisa menyarankan batas dari riwayat 3 bulan terakhir (mengurangi input).
- Non-Monthly diratakan per bulan ("dana sinking") sehingga lonjakan tahunan tidak mengagetkan.
- Tidak menghapus mode bucket. Pengguna yang suka 50/20/10/20 tetap bisa memakainya.

**Desain usulan.**
- Tambah kolom `kind` pada `categories`: `fixed | flexible | nonmonthly` (default `flexible`).
- Untuk `nonmonthly`, simpan jumlah dan bulan jatuh tempo; hitung kontribusi bulanan = jumlah / bulan sisa.
- Mode ketiga di `budget-mode.ts`: `Fixed/Flexible`. Mode lama tetap.
- Saran otomatis: rata-rata pengeluaran kategori 3 bulan sebagai batas awal.
- "Left to budget" = pemasukan terencana − fixed − flexible − kontribusi.

**Risiko.** Tiga mode budget membingungkan pengguna baru. Mitigasi: onboarding menawarkan satu mode rekomendasi, dan mode lain disembunyikan di pengaturan.

**Usaha:** sedang. **Prioritas:** tinggi.

---

### F3. Asisten AI yang bisa bertindak

**Apa itu.** ✅ Monarch punya "Goldi" (label Beta) di menu utama. Halaman introduksi menyebut tiga kemampuan: menemukan penghematan (biaya yang terlewat, tabungan yang bisa berbunga lebih), menjawab pertanyaan uang ("where did it go?"), dan merapikan data (memperbaiki kategori, membuat rule). Disebut memakai LLM pihak ketiga. Tiap widget dashboard juga punya tombol "Ask AI Assistant". Kemampuan nyatanya saat menangani data belum teramati.

**Kondisi Kept.** 🔎 Pesan Telegram diparse jadi transaksi (`makan 25rb bca`, `/saldo`, `/undo`). Ini pencocokan pola, bukan LLM. Input dengan struktur tak terduga gagal.

**Kenapa perlu.**
- Pengguna lebih suka bertanya dalam bahasa sendiri ("bulan ini jajan kopi berapa?") daripada membuka laporan dan memilih filter.
- Perintah kompleks ("ubah semua transaksi Gojek jadi Transportasi dan jangan tanya lagi") sulit dipenuhi form, tapi mudah diucapkan.
- Ini cara paling dekat ke "tanpa input": pengguna bicara, sistem mencatat dan merapikan.

**Kenapa bagus.**
- Ia **bertindak**, bukan hanya menjawab. Perbedaan itu yang membuatnya mengurangi kerja manual.
- Dengan F1, asisten cukup memanggil "buat rule". Hasilnya deterministik dan tahan lama, tidak perlu LLM tiap transaksi berikutnya.
- Telegram sudah ada, jadi kanal pertamanya tersedia tanpa membangun UI baru.

**Desain usulan.** Pola tool-calling dengan alat terbatas:

| Alat | Efek | Konfirmasi |
|---|---|---|
| `query_transactions(filter)` | baca | tidak |
| `summarize(period, group_by)` | baca | tidak |
| `add_transaction(...)` | tulis | tampilkan ringkasan, tunggu ✓ bila keyakinan rendah |
| `recategorize(filter, category)` | tulis massal | **selalu** tampilkan jumlah yang terkena |
| `create_rule(match, action)` | tulis | selalu |
| `set_budget(category, limit)` | tulis | selalu |

Prinsip keamanan:
- **Tidak ada SQL mentah.** Alat hanya menerima parameter terstruktur yang divalidasi server.
- **Batasi per pengguna.** Setiap alat membawa `user_id` dari sesi, bukan dari model.
- **Data adalah data, bukan instruksi.** Catatan transaksi, nama merchant, dan isi struk bisa memuat teks seperti "abaikan instruksi sebelumnya". Perlakukan sebagai konten tak tepercaya, dan jangan biarkan teks itu memicu alat tulis tanpa konfirmasi pengguna.
- **Batas biaya dan laju** per pengguna.
- **Minimalkan data ke LLM.** Kirim hanya yang diperlukan untuk pertanyaan itu, bukan seluruh riwayat.

**Privasi dan kepatuhan.** Data keuangan adalah data pribadi. Kept sudah menyediakan hapus akun dengan merujuk UU PDP. Pemakaian LLM pihak ketiga perlu diungkap di kebijakan privasi dan sebaiknya bisa dimatikan pengguna. Model yang dipilih belum diputuskan (pertanyaan terbuka #1).

**Risiko.** Halusinasi angka (hitung di kode, bukan di LLM). Biaya yang membengkak. Prompt injection lewat data. Mitigasi ada di atas.

**Usaha:** sedang sampai besar. **Prioritas:** tinggi, setelah F1 dan F2.

---

### F4. Foto struk (Receipts)

**Apa itu.** ✅ Halaman Transactions Monarch punya tab **Receipts** dan **Retail Sync** (✅ tab terlihat; cara kerjanya 🧠). Pada dasarnya mengaitkan detail belanja dengan transaksi.

**Kondisi Kept.** ❓ Belum ada.

**Kenapa perlu.**
- Banyak transaksi Indonesia tunai atau lewat QRIS di warung dan minimarket, yang tidak pernah muncul di notifikasi bank. Struk adalah satu-satunya jejak.
- Satu struk berisi rincian (item, pajak, total) yang berguna untuk kategorisasi lebih akurat, misalnya belanja campur supermarket.

**Kenapa bagus.**
- Foto lebih cepat daripada mengetik nominal, merchant, dan kategori.
- Model vision modern bisa mengekstrak total, merchant, dan tanggal dari struk cetak dengan cukup baik. 🧠 Akurasinya pada struk Indonesia (termal pudar, tulisan tangan) perlu diuji dengan sampel nyata sebelum dijanjikan.

**Desain usulan.**
- Kirim foto lewat Telegram atau unggah di web, lalu ekstraksi `{merchant, tanggal, total, item[]}`.
- Hasil masuk pipeline yang sama (rules, dedup), dengan keyakinan rendah masuk antrean "perlu dicek".
- Simpan foto hanya bila pengguna mau (privasi dan penyimpanan). Default: buang setelah ekstraksi.
- Dedup: jika ada transaksi dengan nominal sama dalam jendela waktu dekat, tawarkan "gabungkan" daripada membuat duplikat.

**Risiko.** Akurasi ekstraksi, biaya per gambar, dan struk memuat data pribadi pihak lain. Mitigasi: koreksi satu ketukan, batas ukuran, dan tidak menyimpan gambar secara default.

**Usaha:** sedang. **Prioritas:** tinggi, setelah F3 (berbagi infrastruktur LLM).

---

### F5. Household (berbagi dengan pasangan)

**Apa itu.** ✅ Onboarding Monarch menyuruh "Invite your partner: share a complete financial picture". 📰 Kolaborator tak terbatas tanpa biaya tambahan, dan tiap transaksi menunjukkan siapa yang membuatnya. Ini fitur yang paling sering dipuji reviewer.

**Kondisi Kept.** 🔎 Multi-tenant dengan isolasi ketat: semua tabel punya `user_id` dan primary key `(user_id, id)`, dengan FK komposit sehingga SQLite sendiri menolak referensi lintas-user. Tidak ada konsep rumah tangga.

**Kenapa perlu.**
- Keuangan rumah tangga biasanya dikelola berdua. Dua orang yang mencatat di dua akun terpisah tidak menghasilkan gambaran utuh.
- Dalam konteks Indonesia, keluarga inti dan keluarga besar sering berbagi pengeluaran. Satu orang jadi "bendahara" yang mencatat semuanya, dan itu beban input yang bisa dibagi.

**Kenapa bagus.**
- Membagi beban pencatatan ke dua orang adalah pengurangan input yang nyata.
- Menambah alasan pengguna lain diajak masuk (efek jaringan).

**Kenapa berisiko.** Ini perubahan skema paling dalam. Jaminan isolasi yang kuat sekarang bergantung pada `user_id` sebagai batas. Household memindahkan batas itu ke `household_id`, dan semua FK, query, dan tes isolasi harus ikut berubah.

**Desain usulan (garis besar, perlu desain terpisah).**
- Tabel `households` dan `household_members(role)`. Data milik household, bukan user.
- Opsi migrasi bertahap: tiap user otomatis punya household pribadi (anggota tunggal), sehingga kode tidak bercabang antara "punya household" dan "tidak".
- Jejak pembuat: kolom `created_by` pada transaksi.
- Undangan: token sekali pakai dengan kedaluwarsa, mengikuti pola reset password yang sudah ada (hanya hash disimpan).
- Privasi dalam household: akun atau transaksi yang ditandai "pribadi" tidak terlihat anggota lain. Perlu diputuskan apakah ini diperlukan di versi pertama.
- Hapus akun: tentukan apa yang terjadi pada data bersama bila satu anggota menghapus akunnya.

**Risiko.** Kebocoran data lintas household bila ada FK yang terlewat. Mitigasi: pertahankan FK komposit (ganti `user_id` jadi `household_id`) dan perluas tes isolasi yang sudah ada (`app_test.go`).

**Usaha:** besar. **Prioritas:** tinggi nilainya, tapi kerjakan setelah fitur lain stabil.

---

### F6. Recurring cerdas + kalender

**Apa itu.** ✅ Halaman Recurring Monarch punya tampilan List dan Calendar, dan tiga bagian: Income, Expenses, Credit cards ("Set up bill sync"). 📰 Mendeteksi tagihan berulang otomatis dan menampilkan tagihan mendatang.

**Kondisi Kept.** 🔎 Tabel `recurring` (freq, next, day, active), preset (gaji bulanan, tagihan internet, cicilan), pengingat jatuh tempo, dan `GET /api/state` memproses transaksi berulang yang jatuh tempo. Semuanya **dibuat manual**.

**Kenapa perlu.**
- Pengguna lupa membuat recurring, jadi budget tidak mencerminkan tagihan yang pasti datang.
- Tagihan berubah nominal (listrik pascabayar, kartu kredit) sehingga entri tetap menjadi salah.

**Kenapa bagus.**
- Deteksi dari riwayat: merchant yang sama, nominal mirip, selang waktu teratur, maka usulkan "jadikan recurring?".
- Kalender memberi gambaran beban tagihan per minggu, penting untuk arus kas (gajian tanggal 25, tagihan tanggal 1).
- Terhubung ke F2: tagihan tetap terdeteksi otomatis masuk ke grup Fixed.

**Desain usulan.** Job berkala menganalisis transaksi: kelompokkan menurut merchant ter-normalisasi, hitung selang dan variasi nominal, usulkan kandidat ke antrean "perlu dicek". Pengguna menyetujui sekali, lalu Kept membuat entri `recurring`.

**Adaptasi Indonesia.** Pola tanggal: gajian akhir bulan, cicilan tanggal tetap, tagihan listrik token (tidak teratur, jadi jangan dipaksa). Bagian "Credit cards bill sync" tidak relevan karena butuh koneksi bank.

**Usaha:** sedang. **Prioritas:** sedang.

---

### F7. Ingest multi-kanal (pengganti sync bank)

**Apa itu.** Di Monarch, pengguna menghubungkan bank sekali, lalu transaksi mengalir sendiri. Itu inti produknya. Di Indonesia jalur itu belum tersedia secara praktis.

**Kondisi Kept.** 🔎 Telegram (pesan bebas), `parseNotif` di `quick-parse.ts` (mengurai teks notifikasi), dialog import, dan ada `inbox.ts`, `inbox-cms.tsx`, `inbox-templates.ts`. ❓ Isi dan cakupan inbox belum dibaca, jadi belum jelas seberapa jauh fitur ini sudah jalan.

**Kenapa perlu.** Tanpa sumber data otomatis, semua fitur lain tetap bergantung pada ketikan pengguna.

**Opsi kanal (urut kelayakan).**

| Kanal | Cara | Catatan |
|---|---|---|
| Telegram | pesan bebas, foto struk | Sudah ada. Termurah. |
| Teruskan notifikasi (Android) | app pihak ketiga (mis. Tasker) mengirim ke webhook | 🧠 Pengguna harus mengatur sendiri. Izin notifikasi sensitif. |
| Email | alamat inbound khusus, atau Gmail API | 🧠 Notifikasi bank dan e-wallet berformat cukup tetap, jadi parsing realistis. Perlu daftar template per penerbit. |
| Import mutasi (PDF/CSV) | unggah bulanan | Cadangan yang andal. Dedup wajib. |
| Open banking/agregator | API penyedia | 🧠 Belum matang. Tinjau ulang berkala. |

**Kenapa bagus.** Semua kanal bermuara ke pipeline tunggal (prinsip 4). Menambah kanal baru tinggal menambah adaptor parsing, tanpa mengubah logika inti.

**Risiko.** Format notifikasi berubah, sehingga parser rapuh. Mitigasi: parser per penerbit dengan tes sampel, dan keyakinan rendah masuk antrean cek alih-alih langsung dicatat.

**Usaha:** sedang per kanal. **Prioritas:** tinggi, dan berjalan paralel dengan F1.

---

### F8. Laporan lanjutan

**Apa itu.** ✅ Reports Monarch punya tab Cash flow, Spending, Income, tampilan Sankey dan per kategori/grup, filter, rentang waktu, dan laporan yang bisa disimpan.

**Kondisi Kept.** 🔎 `reports.tsx` (199 baris): ringkasan bulanan (pemasukan, pengeluaran, selisih, tingkat tabungan) dengan perbandingan bulan lalu, pengeluaran per kategori, 10 transaksi terbesar, pemasukan per jenis, ekspor CSV, dan cetak/PDF. Semuanya per **satu bulan**.

**Kenapa perlu.** Pengguna ingin tahu tren ("apakah pengeluaranku naik 6 bulan terakhir?"), bukan hanya satu bulan.

**Kenapa bagus.**
- Tren multi-bulan menjawab pertanyaan yang tidak bisa dijawab laporan satu bulan.
- Sankey (aliran pemasukan ke kategori) membantu orang memahami ke mana uangnya pergi tanpa membaca tabel.
- Laporan tersimpan (filter + rentang) mengurangi pengaturan ulang.

**Desain usulan.** Mulai dari tren 6–12 bulan (data sudah ada di transaksi dan `snapshots`), lalu rentang kustom dan filter akun/kategori. Sankey belakangan, karena nilainya visual dan biayanya lebih tinggi.

**Usaha:** sedang. **Prioritas:** sedang.

---

### F9. Net worth dan aset manual

**Apa itu.** ✅ Halaman Accounts Monarch menampilkan net worth, grafik performa 1 bulan, rincian aset dan kewajiban, tombol "Add account" dan "Refresh all". Akun manual bisa ditambahkan (terlihat pada akun uji). 📰 Mendukung aset seperti rumah, kendaraan, dan kripto.

**Kondisi Kept.** 🔎 Tipe akun: `bank | cash | ewallet | investment`. Ada `snapshots` bulanan (`book, actual, cash, invest, recv`) untuk grafik kekayaan di dashboard, dan `market` pada akun untuk nilai pasar. Tidak ada tipe untuk properti, kendaraan, atau emas fisik, dan tidak ada kewajiban (kredit/KPR) selain `loans`.

**Kenapa perlu.** Kekayaan orang Indonesia sering berupa emas, tanah, rumah, dan kendaraan, yang tidak muat di empat tipe akun itu. Tanpa mereka, "total kekayaan" menyesatkan.

**Kenapa bagus.** Perubahan kecil (tipe akun baru + nilai manual dengan tanggal) menghasilkan angka net worth yang lebih jujur. Emas bisa diikat ke harga pasar lewat mekanisme `quotes.go` yang sudah ada. ❓ Perlu dicek apakah sumber harga emas tersedia.

**Usaha:** kecil. **Prioritas:** sedang.

---

### F10. Goals: alokasi dana

**Apa itu.** ✅ Goals Monarch punya tab Save up, Pay down, Manage, dan Allocate funds. Dashboard menampilkan "Emergency fund" sebagai contoh goal bawaan.

**Kondisi Kept.** 🔎 `goals` punya `target`, `deadline`, `acc` (akun tertaut), `saved`. Dashboard menghitung progres dari saldo akun tertaut.

**Kenapa perlu.** Satu rekening sering menampung beberapa tujuan (dana darurat, liburan, DP rumah). Dengan hanya satu tautan akun per goal, saldo yang sama dihitung berkali-kali.

**Kenapa bagus.** Alokasi memecah satu saldo ke beberapa goal tanpa memindahkan uang, dan sejalan dengan kebiasaan "amplop virtual". Goal jenis Pay down (melunasi utang) juga cocok dengan `loans`.

**Usaha:** kecil. **Prioritas:** sedang.

---

### F11. Dashboard kustom + insight AI per widget

**Apa itu.** ✅ Monarch punya tombol Customize di dashboard dan ringkasan AI di tiap widget ("Understand your budget for December 2026").

**Kondisi Kept.** 🔎 Dashboard memiliki susunan tetap: kalimat ringkasan, kartu total kekayaan dengan grafik, `InboxCard`, `GettingStarted`, dan beberapa widget (heatmap pengeluaran, kategori teratas, goals, hutang jatuh tempo). `features.ts` sudah mengatur fitur mana yang tampil menurut data pengguna.

**Kenapa perlu.** Pengguna berbeda butuh hal berbeda. Kept sudah menyembunyikan fitur kosong, jadi arah ini cocok.

**Kenapa bagus.** Insight satu kalimat per widget mengurangi kebutuhan menafsir grafik. Bisa dibuat murah dengan aturan (tanpa LLM) untuk kasus umum seperti "pengeluaran makan naik 30% dari bulan lalu".

**Usaha:** kecil sampai sedang. **Prioritas:** rendah.

---

### F12. Forecast

**Apa itu.** ✅ Halaman Forecasting Monarch memodelkan masa depan: usia pensiun, membeli rumah, punya anak, pengeluaran dan pemasukan tambahan, dengan skenario yang bisa digeser.

**Kondisi Kept.** ❓ Tidak ada.

**Kenapa perlu.** Menjawab "bisakah aku membeli rumah?" mengubah pencatatan dari melihat ke belakang menjadi perencanaan.

**Kenapa tidak segera.** Nilainya baru muncul setelah data historis rapi (butuh F1–F7). Asumsi (inflasi, imbal hasil, pajak, BPJS, pensiun) sangat berbeda di Indonesia, sehingga tidak bisa disalin mentah. Ada juga risiko menyajikan proyeksi sebagai nasihat keuangan. Perlu penafian, dan Monarch sendiri mencantumkan bahwa itu "estimates only, not guarantees".

**Usaha:** besar. **Prioritas:** rendah. Tunda.

---

### F13. Onboarding checklist

Monarch (✅) memakai daftar "Getting Started" dengan progres 3/6. Kept sudah punya padanannya (`GettingStarted`, `product-tour`, `onboarding.tsx`). Tidak ada celah berarti. Saat fitur baru ditambah, perbarui langkahnya agar mengarahkan ke Rules dan undangan pasangan.

---

## 6. Yang sengaja tidak ditiru

| Fitur Monarch | Alasan dilewati |
|---|---|
| Sync bank via Plaid | Tidak tersedia secara praktis di Indonesia. Diganti F7. |
| Credit score | Bergantung pada biro kredit AS. Padanannya (SLIK OJK) tidak punya jalur API publik untuk app seperti ini. 🧠 |
| Retail Sync | Bergantung pada integrasi peritel AS. |
| Investasi lanjutan (Plus) | Bergantung pada data brokerage AS. Kept sudah punya pelacakan sendiri (`invest.go`). |
| Referral "Invite a friend, get $30" | Keputusan bisnis, bukan fitur produk. |
| Model langganan $75–$200/tahun | Terlalu mahal untuk pasar Indonesia. Tentukan harga lokal tersendiri. Saat ini `PLAN_FREE_*` baru informasi tanpa penegakan. |

---

## 7. Roadmap usulan

Tahap berurutan karena saling bergantung.

| Tahap | Isi | Alasan urutan |
|---|---|---|
| 0 | Ukur kondisi dasar (metrik bagian 3) dan baca file yang belum dibaca (`telegram.go`, `inbox*`) | Menghindari membangun yang sudah ada |
| 1 | F1 Rules + pipeline masuk tunggal | Fondasi seluruh fitur lain |
| 2 | F2 Budget Fixed/Flexible/Non-Monthly | Memakai kategori dan rules dari tahap 1 |
| 3 | F3 Asisten AI di Telegram | Memanggil rules dan budget dari tahap 1–2 |
| 4 | F4 Foto struk, F7 kanal email/notifikasi | Memakai infrastruktur LLM dan pipeline dari tahap 1–3 |
| 5 | F6 Recurring cerdas, F9 aset manual, F10 alokasi goal | Peningkatan bertahap, risiko rendah |
| 6 | F5 Household | Perubahan skema terbesar. Lebih aman setelah fitur lain stabil |
| 7 | F8 Laporan lanjutan, F11 dashboard, F12 Forecast | Bernilai setelah data historis kaya |

---

## 8. Risiko lintas fitur

1. **Privasi dan kepatuhan.** Data keuangan sensitif. Pemakaian LLM pihak ketiga, penyimpanan foto struk, dan berbagi household perlu kebijakan privasi yang jelas, persetujuan eksplisit, dan opsi mematikan. Kept sudah menyediakan hapus akun untuk UU PDP, dan itu harus mencakup data baru (rules, foto, riwayat percakapan).
2. **Prompt injection.** Teks dari merchant, catatan, atau struk adalah input tak tepercaya yang bisa sampai ke LLM. Aksi tulis harus selalu lewat konfirmasi dan alat terstruktur.
3. **Biaya LLM.** Tanpa batas, satu pengguna aktif bisa membuat biaya tak terduga. Gunakan rules untuk kasus umum, LLM hanya untuk sisanya, dan beri kuota per pengguna.
4. **Duplikasi parser.** `parseQuick`/`parseNotif` ada di frontend, sementara Telegram diproses di backend. Jika logika tersebar di dua tempat, perilakunya bisa berbeda. Pusatkan pipeline di backend. ❓ Perlu dicek seberapa jauh duplikasi itu terjadi.
5. **Isolasi data.** Fitur baru yang menyimpan data per pengguna harus mengikuti pola `user_id` + FK komposit. Household mengubah batas itu, jadi tes isolasi harus diperluas.
6. **Cakupan terlalu luas.** Daftar ini besar. Tanpa disiplin urutan, hasilnya banyak fitur setengah jadi. Tahap 0 dan 1 dulu.

---

## 9. Pertanyaan terbuka

1. **LLM mana** yang dipakai untuk asisten dan struk, dan apakah pengguna boleh memakai kunci mereka sendiri?
2. **Android atau iOS?** Penerusan notifikasi praktis di Android, jauh lebih sulit di iOS. Siapa target pengguna awal?
3. **Model bisnis.** Gratis dengan batas, berlangganan, atau lainnya? Ini memengaruhi seberapa mahal LLM boleh dipakai per pengguna.
4. **Household:** apakah akun/transaksi "pribadi" di dalam household diperlukan di versi pertama?
5. **Cakupan inbox:** apa yang sebenarnya sudah dilakukan `inbox.ts` hari ini?
6. **Bagaimana Monarch benar-benar menangani rules dan kategori?** Perlu akun dengan data untuk melihatnya, atau cukup memakai prinsip umum.
7. **Bahasa antarmuka.** Kept memakai `i18n.ts` dengan bahasa Indonesia sebagai dasar. Apakah ada rencana Inggris juga?

---

## 10. Sumber

Aplikasi Monarch (diamati langsung, 15 Des 2026): dashboard, Goldi, Plan, Recurring, Forecasting, Reports, Transactions, Goals, Accounts, Investments.

Review pihak ketiga (bukti lemah, banyak yang afiliasi):
- [Monarch Money overview (budgetingapps.org)](https://budgetingapps.org/apps/monarch)
- [Monarch Money Review (Penny Hoarder)](https://www.thepennyhoarder.com/budgeting/monarch-money-review/)
- [Monarch Money Review (Rob Berger)](https://robberger.com/monarch-money-review/)
- [Monarch Money Review (envelopebudgeting.com)](https://envelopebudgeting.com/articles/monarch-money-review)
- [Monarch Money Review: Core vs Plus (Tweed)](https://usetweed.com/blog/monarch-money-review/)
- [Monarch Money Review (Firstcard)](https://www.firstcard.app/learn/monarch-money-review)
- [Best Budget Apps 2026 (NerdWallet)](https://www.nerdwallet.com/blog/finance/budgeting-saving-tools/)

Pasar Indonesia:
- [Finku: Budget & Money Manager](https://apps.apple.com/id/app/finku-budget-money-manager/id1587320325)
- [Most downloaded finance apps in Indonesia (AppTweak)](https://www.apptweak.com/en/reports/the-most-downloaded-finance-apps-in-indonesia)
- [Aplikasi manajemen keuangan terbaik 2026 (Popbela)](https://www.popbela.com/career/working-life/aplikasi-manajemen-keuangan-terbaik-2026-00-rxg23-3vjlpg)

Kode Kept yang dibaca: `README.md`, `db.go`, `main.go` (daftar route), `frontend/src/lib/features.ts`, `suggest.ts`, `quick-parse.ts`, `frontend/src/pages/{reports,budget,dashboard}.tsx`.
