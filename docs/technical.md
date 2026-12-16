# Kept: technical notes

Aplikasi pencatatan keuangan multi-tenant: backend Go (stdlib `net/http`) + SQLite (modernc.org/sqlite, tanpa CGO), frontend di `web/` (di-embed lewat `go:embed`).

## Menjalankan

    go run .

Buka http://localhost:8080. Pengguna mendaftar sendiri (`POST /api/auth/register`); tiap akun punya data terpisah dan di-seed bucket 50/20/10/20, kategori, dan jenis pemasukan default.

Env:

| Var | Default | Fungsi |
|---|---|---|
| `PORT` | 8080 | port HTTP |
| `DB_PATH` | `keuangan.db` | file SQLite |
| `COOKIE_SECURE` | (kosong) | `1` = cookie sesi selalu `Secure` (wajib di produksi) |
| `TRUST_PROXY` | (kosong) | `1` = percaya `X-Forwarded-For` (entri terakhir) untuk IP rate limit dan `X-Forwarded-Proto` untuk flag Secure. Aktifkan hanya di belakang reverse proxy tepercaya |

| `APP_BASE_URL` | `http://localhost:8080` | basis tautan di email (`/?reset=<token>`, `/?verify=<token>`) |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `MAIL_FROM` | (kosong) | SMTP (port 587 = STARTTLS, 465 = TLS implisit). Bila `SMTP_HOST` kosong, email (termasuk tautan) hanya dicetak ke log server |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_WEBHOOK_SECRET`, `TELEGRAM_BOT_USERNAME` | (kosong) | bot Telegram; tanpa secret webhook mengembalikan 404 |
| `REMINDER_TZ` | `Asia/Jakarta` | zona waktu pengingat Telegram harian (lihat bagian Hutang & piutang) |
| `PLAN_FREE_MAX_ACCOUNTS`, `PLAN_FREE_MAX_TX_PER_MONTH` | 0 (tak terbatas) | batas paket free; saat ini hanya informasi di `GET /api/plan` (tanpa enforcement) |

Jika `DB_PATH` berisi schema lama single-user (tanpa `user_id`), file dipindah ke `<DB_PATH>.bak` dan DB baru dibuat (peringatan di log; data lama tidak dimigrasi).

## Auth

- Password: argon2id (m=64MiB, t=2, p=2, salt acak 16 byte), disimpan sebagai string PHC. Panjang 8-128 karakter.
- Sesi: token 32 byte acak; DB hanya menyimpan SHA-256-nya. Cookie `session` (HttpOnly, SameSite=Lax, Path=/, Secure bila HTTPS/`COOKIE_SECURE=1`), berlaku 30 hari (tidak sliding). Sesi kedaluwarsa dibersihkan tiap 10 menit.
- Login gagal selalu `401 {"error":"email atau password salah"}` dan tetap menghitung hash dummy.
- Rate limit in-memory: 10 percobaan / 15 menit per IP dan per email untuk login dan register, serta per user untuk ganti password / hapus akun; lewat batas -> 429. (State hilang saat restart, tidak dibagi antar instance.)
- Endpoint:
  - `POST /api/auth/register {email,password,name}` -> 201 `{user}` + cookie (409 jika email ada)
  - `POST /api/auth/login {email,password}` -> 200 `{user}` + cookie
  - `POST /api/auth/logout` -> 204
  - `GET /api/auth/me` -> 200 `{user}` / 401
  - `POST /api/auth/password {current,new}` -> 204; semua sesi lain user dicabut (password lama salah -> 403)
  - `DELETE /api/auth/account {password}` -> 204; menghapus user beserta seluruh datanya (hak hapus data, UU PDP)
- Semua `/api/*` selain register/login/logout wajib sesi, jika tidak `401 {"error":"unauthorized"}`.
- CSRF: method selain GET/HEAD di `/api/` wajib header `X-Requested-With: keuangan`, jika tidak 403.
- Batas body: 5 MB untuk `PUT /api/state`, 64 KB lainnya (413).
- Semua `GET /api/*` sukses membawa `ETag` + `Cache-Control: private, no-cache`; `If-None-Match` yang cocok dijawab `304` tanpa isi. Isi ≥ 1 KB dikompres gzip bila klien mendukung.
- Pengaturan per pengguna, dipisah per area: `GET /api/prefs/{scope}` -> `{data,exists}` (`exists=false` = belum pernah disimpan; dipakai klien untuk migrasi sekali dari localStorage), `PUT /api/prefs/{scope} {data}` menggabungkan kunci (nilai `null` menghapus). Scope: general, features, budget, accounts, transactions, dashboard, tour, email; kunci dan tipe divalidasi (`prefs.go`).
- Berkas: `httpx.go` (respons, error, `crud`, ETag/gzip), `main.go` (rute per area), `store.go` (state + validasi), `prefs.go`.

## Reset password, verifikasi email, paket

- `POST /api/auth/forgot {email}` -> selalu 204 (tidak membocorkan keberadaan email); token acak 32 byte (hanya SHA-256 disimpan), berlaku 1 jam, dikirim sebagai `${APP_BASE_URL}/?reset=<token>`. Rate limit 5/jam per IP+email (429).
- `POST /api/auth/reset {token,password}` -> 204; semua sesi user dicabut. Token salah/dipakai/kedaluwarsa -> 400 `tautan tidak valid atau kedaluwarsa`.
- Register mengirim email verifikasi (24 jam, `/?verify=<token>`). `POST /api/auth/verify {token}` (publik) -> 204/400. `POST /api/auth/resend-verification` (sesi) -> 204, 409 bila sudah terverifikasi, 3/jam per user. Verifikasi tidak memblokir pemakaian.
- User JSON: `{id,email,name,verified,plan}`. `GET /api/plan` -> `{plan,limits:{accounts,transactionsPerMonth},usage:{accounts,transactionsThisMonth}}` (0 = tak terbatas; belum ada enforcement).
- Endpoint ini publik tetapi tetap wajib header `X-Requested-With`.

## Bot Telegram

1. Buat bot lewat @BotFather, set `TELEGRAM_BOT_TOKEN`, `TELEGRAM_BOT_USERNAME`, dan `TELEGRAM_WEBHOOK_SECRET` (string acak panjang, huruf/angka/`_`/`-`).
2. Daftarkan webhook (URL harus HTTPS publik):

        curl -X POST "https://api.telegram.org/bot<TOKEN>/setWebhook" \
          -d "url=https://DOMAIN/api/telegram/webhook/<TELEGRAM_WEBHOOK_SECRET>"

3. Di app: `POST /api/telegram/link` (sesi) mengembalikan `{code,botUsername,configured}` (kode 8 karakter, berlaku 15 menit); kirim `/start <kode>` ke bot. `GET /api/telegram/status`, `DELETE /api/telegram/link` untuk status/putuskan.
4. Pesan bebas dicatat sebagai transaksi: `makan 25rb bca`, `gaji 12jt`, `bensin 50.000 cash`, `transfer 1jt bca ke stockbit`. Perintah: `/saldo`, `/undo` (hapus transaksi terakhir yang dibuat via bot).
- Webhook (`POST /api/telegram/webhook/{secret}`) tanpa sesi dan tanpa header CSRF; dilindungi secret di path (dibandingkan constant-time).

## Isolasi data

Semua tabel data punya `user_id` (FK `ON DELETE CASCADE`) dan primary key komposit `(user_id, id)`. Relasi antar tabel (transaksi -> akun/kategori, kategori -> bucket) memakai FK komposit, sehingga SQLite sendiri menolak referensi lintas user; semua query juga difilter `user_id`. Id seed (`need`, `cat_makan`, ...) sama untuk tiap user, aman karena unik per user.

## API data (tidak berubah)

- `GET /api/state` (memproses transaksi berulang milik user yang jatuh tempo), `PUT /api/state` (ganti seluruh data user)
- `POST /api/{accounts|transactions|recurring|buckets|categories}`, `PUT|DELETE /api/{...}/{id}`
- `PUT /api/income-types`, `PUT|DELETE /api/budget-base/{YYYY-MM}`

## Hutang & piutang

Modul terpisah dari akun (tabel `loans`, `loan_payments`). `GET /api/state` memuat `loans` (urut `date` desc):
`{id,person,dir(lent|borrowed),amount,date,due,note,acc,paid,payments:[{id,date,amount,acc,note}]}`; `paid` dihitung server, `tx_id` internal tidak diekspos. `PUT /api/state` (impor) ikut membawa `loans` (payments tertanam; transaksi terkait ikut daftar `tx`, tidak dibuat ganda).

- `POST /api/loans {id?,person,dir,amount,date?,due?,note?,acc?}` -> 201 loan. Bila `acc` terisi dibuat transaksi `itype='Pinjaman'` (lent = expense dari acc, borrowed = income ke acc) dalam transaksi DB yang sama.
- `PUT /api/loans/{id}` (`dir` tidak boleh berubah; `amount` tidak boleh < `paid`; tx terkait ikut diubah/dibuat/dihapus mengikuti `acc`)
- `DELETE /api/loans/{id}` -> 204 (menghapus payments dan semua tx terkait)
- `POST /api/loans/{id}/payments {id?,date?,amount,acc?,note?}` -> 201 loan lengkap; `amount` <= sisa, kalau tidak 400 "melebihi sisa"; `acc` terisi membuat tx (lent = income, borrowed = expense)
- `DELETE /api/loans/{id}/payments/{pid}` -> 204 (tx terkait dihapus)

Loan milik user lain -> 404. `itype` `Pinjaman` hanya untuk sistem: POST/PUT `/api/transactions`, bulk, dan recurring menolaknya (400); impor state boleh membawanya. Jenis pemasukan `Pinjaman` dan `Penyesuaian` tidak boleh ditambahkan lewat `PUT /api/income-types`. Snapshot kekayaan: `recv` = sisa piutang - sisa hutang dari `loans`, `book` = cash + invest + recv.

Akun bertipe `receivable` tidak lagi bisa dibuat (400 "gunakan menu Hutang & piutang"). Akun `receivable` yang sudah ada dimigrasi sekali saat startup (dan otomatis saat impor `PUT /api/state`) menjadi 1 loan `lent` per akun: transfer masuk ke akun piutang menjadi expense `Pinjaman` dari akun asal, transfer keluar menjadi income `Pinjaman` ke akun tujuan (saldo akun nyata tidak berubah) dan menjadi payment; saldo awal ditambahkan ke `amount`; akun, transaksi berulang yang menunjuknya, dan acuan `goal.acc` dibersihkan.

Pengingat Telegram: bila `TELEGRAM_BOT_TOKEN` ada, goroutine mengecek tiap jam dan, sekali per hari per user (dedupe tabel `reminders_sent`) saat jam lokal >= 08:00 (zona `REMINDER_TZ`), mengirim 1 pesan ke chat tertaut berisi pinjaman belum lunas yang jatuh tempo hari ini/besok/terlewat ("Tagih ..." untuk piutang, "Bayar hutang ke ..." untuk hutang) dan transaksi berulang aktif yang jatuh tempo hari ini/besok. Tanpa isi, tidak ada pesan dikirim.

Error: `{"error":"pesan"}` dengan status 400/401/403/404/409/413/429.

## Header keamanan / CSP

`X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin`, dan
`Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'`.
Frontend sudah di-build (Vite), jadi tidak ada script inline atau CDN. `style-src 'unsafe-inline'` tetap perlu karena React/Sonner memakai atribut `style`. Jika konsol menampilkan pelanggaran CSP, sesuaikan di `securityHeaders` (auth.go).

## Produksi

- Taruh di belakang reverse proxy HTTPS (Caddy/nginx) dan set `COOKIE_SECURE=1` (dan `TRUST_PROXY=1` bila proxy mengisi `X-Forwarded-For`). Jangan expose port Go langsung ke internet.
- Proxy sebaiknya menambah HSTS.
- Backup berkala file SQLite (`DB_PATH`, termasuk `-wal`), mis. dengan `sqlite3 .backup`.
- Tes: `go vet ./... && go test ./...`.


## Frontend

Source ada di `frontend/` (Vite + React + TypeScript + Tailwind v4 + shadcn/ui). Hasil build ditulis ke `web/` dan di-embed oleh Go.

```bash
cd frontend && npm install
npm run dev      # dev server :5173, proxy /api ke :8080 (jalankan `go run .` di terminal lain)
npm run build    # tulis ke ../web, lalu rebuild/restart server Go
```
