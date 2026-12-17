#!/usr/bin/env python3
"""Seed data realistis lewat API Keuangan (bukan tulis DB langsung).

Pakai:  DB_PATH=data/seed.db PORT=8081 ./keuangan &
        python3 scripts/seed.py [http://localhost:8081]
Login:  demo@keuangan.test / demo12345
"""
import json, random, sys, urllib.request, urllib.error, http.cookiejar
from datetime import date, timedelta

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8081").rstrip("/")
EMAIL, PW = "demo@keuangan.test", "demo12345"
random.seed(2026)
jar = http.cookiejar.CookieJar()
op = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))

def call(method, path, body=None):
    req = urllib.request.Request(BASE + path, method=method,
        data=json.dumps(body).encode() if body is not None else None,
        headers={"Content-Type": "application/json", "X-Requested-With": "keuangan"})
    try:
        with op.open(req) as r:
            raw = r.read()
            return json.loads(raw) if raw else None
    except urllib.error.HTTPError as e:
        sys.exit(f"{method} {path} -> {e.code}: {e.read().decode()}\nbody={body}")

try:
    call("POST", "/api/auth/register", {"email": EMAIL, "password": PW, "name": "Demo Keuangan"})
except SystemExit:
    call("POST", "/api/auth/login", {"email": EMAIL, "password": PW})

# ---- accounts ----
accs = [
    ("bca", "BCA Tahapan", "bank", 18_500_000), ("mandiri", "Mandiri Tabungan", "bank", 6_200_000),
    ("jago", "Bank Jago (Dana Darurat)", "bank", 25_000_000), ("cash", "Dompet", "cash", 750_000),
    ("gopay", "GoPay", "ewallet", 320_000), ("ovo", "OVO", "ewallet", 150_000),
    ("rdn", "RDN Stockbit", "investment", 0),
]
for i, n, t, o in accs:
    call("POST", "/api/accounts", {"id": i, "name": n, "type": t, "opening": o})

# ---- 6 months of transactions (Jul–Dec 2026) ----
today = date(2026, 12, 16)
def tx(d, typ, amt, acc, cat="", itype="", note="", to=""):
    if d > today: return
    call("POST", "/api/transactions", {"type": typ, "date": d.isoformat(), "amount": amt,
        "acc": acc, "cat": cat, "itype": itype, "note": note, "to": to})

foods = ["Warteg", "Nasi goreng", "Ayam geprek", "Kopi kenangan", "Sate padang", "Soto", "GoFood", "Bakmi", "Indomaret", "Alfamart"]
for mi in range(6):
    y, m = 2026, 7 + mi
    D = lambda d: date(y, m, d)
    tx(D(25), "income", 14_500_000, "bca", itype="Gaji", note="Gaji bulanan") if m < 12 else tx(D(25), "income", 14_500_000, "bca", itype="Gaji", note="Gaji bulanan")
    if m in (9, 12): tx(D(10), "income", 3_000_000, "bca", itype="Lainnya", note="Freelance web")
    tx(D(1), "expense", 3_200_000, "bca", "cat_tempat", note="Sewa kost/kontrakan")
    tx(D(3), "expense", 450_000, "bca", "cat_tagihan", note="Listrik PLN")
    tx(D(5), "expense", 350_000, "bca", "cat_tagihan", note="Internet IndiHome")
    tx(D(6), "expense", 120_000, "gopay", "cat_tagihan", note="Pulsa & paket data")
    tx(D(26), "transfer", 2_000_000, "bca", note="Tabung dana darurat", to="jago")
    tx(D(27), "transfer", 3_000_000, "bca", note="Top up RDN", to="rdn") if m in (7, 9, 11) else None
    tx(D(7), "transfer", 500_000, "bca", note="Isi GoPay", to="gopay")
    tx(D(9), "transfer", 400_000, "bca", note="Tarik tunai", to="cash")
    for _ in range(random.randint(16, 22)):
        d = D(random.randint(1, 28))
        acc = random.choice(["gopay", "cash", "bca", "mandiri"])
        tx(d, "expense", random.randrange(15, 95) * 1000, acc, "cat_makan", note=random.choice(foods))
    for _ in range(random.randint(6, 10)):
        tx(D(random.randint(1, 28)), "expense", random.randrange(10, 60) * 1000,
           random.choice(["gopay", "ovo"]), "cat_transport", note=random.choice(["Gojek", "Grab", "KRL", "Bensin", "Parkir"]))
    for note, lo, hi, cat in [("Netflix", 186, 186, "cat_hiburan"), ("Spotify", 55, 55, "cat_hiburan"),
                              ("Nonton bioskop", 50, 120, "cat_hiburan"), ("Tokopedia", 80, 600, "cat_belanja"),
                              ("Shopee", 60, 450, "cat_belanja")]:
        if random.random() < (1 if note in ("Netflix", "Spotify") else .7):
            tx(D(random.randint(1, 28)), "expense", random.randrange(lo, hi + 1) * 1000, random.choice(["bca", "ovo"]), cat, note=note)
    tx(D(12), "expense", 200_000, "bca", "cat_donasi", note="Infaq/sedekah bulanan")
    if m in (8, 11): tx(D(14), "expense", 350_000, "cash", "cat_hadiah", note="Kado ulang tahun teman")

# ---- budget, recurring, goals ----
for m in range(7, 13):
    call("PUT", f"/api/budget-base/2026-{m:02d}", {"amount": 14_500_000})
for r in [("expense", 3_200_000, "bca", "cat_tempat", "Sewa kost", "monthly", "2027-01-01", 1),
          ("expense", 186_000, "bca", "cat_hiburan", "Netflix", "monthly", "2027-01-08", 8),
          ("income", 14_500_000, "bca", "", "Gaji bulanan", "monthly", "2026-12-25", 25),
          ("transfer", 2_000_000, "bca", "", "Tabung dana darurat", "monthly", "2026-12-26", 26)]:
    call("POST", "/api/recurring", {"type": r[0], "amount": r[1], "acc": r[2], "cat": r[3],
         "itype": "Gaji" if r[4].startswith("Gaji") else "", "note": r[4], "freq": r[5], "next": r[6], "day": r[7],
         "active": True, "to": "jago" if r[0] == "transfer" else ""})
for g in [("Dana darurat 6x", 90_000_000, "2027-12-31", "jago", 37_000_000),
          ("Liburan Jepang", 35_000_000, "2027-04-01", "mandiri", 12_500_000),
          ("DP Motor", 15_000_000, "2027-06-30", "bca", 4_000_000),
          ("Laptop baru", 20_000_000, "2027-02-14", "bca", 9_000_000)]:
    call("POST", "/api/goals", {"name": g[0], "target": g[1], "deadline": g[2], "acc": g[3], "saved": g[4]})

# ---- hutang & piutang ----
l1 = call("POST", "/api/loans", {"person": "Budi Santoso", "dir": "lent", "amount": 2_500_000, "date": "2026-10-05", "due": "2027-01-05", "note": "Pinjam darurat", "acc": "bca"})
call("POST", f"/api/loans/{l1['id']}/payments", {"date": "2026-11-20", "amount": 1_000_000, "acc": "bca", "note": "Cicilan 1"})
call("POST", "/api/loans", {"person": "Siti Rahma", "dir": "lent", "amount": 750_000, "date": "2026-11-12", "due": "2026-12-30", "note": "Patungan kado", "acc": "cash"})
l3 = call("POST", "/api/loans", {"person": "Andi (Kantor)", "dir": "borrowed", "amount": 1_800_000, "date": "2026-09-18", "due": "2026-12-18", "note": "Talangan tiket", "acc": "bca"})
call("POST", f"/api/loans/{l3['id']}/payments", {"date": "2026-11-25", "amount": 900_000, "acc": "bca", "note": "Bayar separuh"})
call("POST", "/api/loans", {"person": "Ibu", "dir": "borrowed", "amount": 5_000_000, "date": "2026-08-02", "due": "", "note": "Tanpa batas waktu"})

# ---- investasi saham ----
ev = [("buy", "BBCA", "2026-07-28", 5, 9_400), ("buy", "BBRI", "2026-07-28", 10, 4_050),
      ("buy", "TLKM", "2026-09-29", 10, 2_850), ("buy", "BBCA", "2026-11-28", 3, 9_650),
      ("buy", "ASII", "2026-11-28", 8, 4_700), ("sell", "TLKM", "2026-12-10", 4, 3_100)]
for k, t, d, lots, p in ev:
    call("POST", "/api/invest/events", {"kind": k, "acc": "rdn", "ticker": t, "date": d, "qty": lots * 100, "price": p, "fee": round(lots * 100 * p * 0.0015)})
call("POST", "/api/invest/events", {"kind": "dividend", "acc": "rdn", "ticker": "BBRI", "date": "2026-11-05", "amount": 118_000, "note": "Dividen interim"})
for t, p in [("BBCA", 9_825), ("BBRI", 4_220), ("TLKM", 3_050), ("ASII", 4_580)]:
    call("PUT", f"/api/invest/prices/{t}", {"price": p, "date": "2026-12-15"})

st = call("GET", "/api/state")
print("OK:", {k: len(v) for k, v in st.items() if isinstance(v, list)})
print(f"Login: {EMAIL} / {PW}  @ {BASE}")
