#!/usr/bin/env python3
"""Tambah volume besar ke user demo (untuk uji performa API).

Pakai: python3 scripts/seed_bulk.py [base_url] [jumlah_tx]   (default 100000)
Jalankan scripts/seed.py dulu. Transaksi disebar 2018-01 .. 2026-12-16.
"""
import json, random, sys, urllib.request, urllib.error, http.cookiejar
from datetime import date, timedelta

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8081").rstrip("/")
N = int(sys.argv[2]) if len(sys.argv) > 2 else 100_000
random.seed(7)
op = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

def call(method, path, body=None):
    req = urllib.request.Request(BASE + path, method=method,
        data=json.dumps(body).encode() if body is not None else None,
        headers={"Content-Type": "application/json", "X-Requested-With": "keuangan"})
    try:
        with op.open(req) as r:
            raw = r.read()
            return json.loads(raw) if raw else None
    except urllib.error.HTTPError as e:
        sys.exit(f"{method} {path} -> {e.code}: {e.read().decode()[:300]}")

call("POST", "/api/auth/login", {"email": "demo@keuangan.test", "password": "demo12345"})

# extra accounts
accs = ["bca", "mandiri", "jago", "cash", "gopay", "ovo"]
for i in range(1, 25):
    aid = f"x{i:02d}"
    call("POST", "/api/accounts", {"id": aid, "name": f"Rekening Tambahan {i}",
         "type": random.choice(["bank", "ewallet", "cash"]), "opening": random.randrange(0, 50) * 100_000})
    accs.append(aid)

cats = {"cat_makan": (15, 120), "cat_transport": (10, 80), "cat_tagihan": (50, 800), "cat_hiburan": (30, 400),
        "cat_belanja": (40, 1500), "cat_donasi": (20, 300), "cat_hadiah": (50, 500), "cat_tempat": (500, 3500)}
catids = list(cats)
notes = ["Warteg", "Kopi", "GoFood", "Bensin", "Listrik", "Tokopedia", "Shopee", "Bioskop", "Parkir", "Apotek", "Laundry", "Indomaret"]
start, end = date(2018, 1, 1), date(2026, 12, 16)
span = (end - start).days

batch, total = [], 0
def flush():
    global batch, total
    if batch:
        call("POST", "/api/transactions/bulk", batch)
        total += len(batch); batch = []
        print(f"\r{total}/{N}", end="", flush=True)

for _ in range(N):
    d = (start + timedelta(days=random.randint(0, span))).isoformat()
    r = random.random()
    if r < .04:
        batch.append({"type": "income", "date": d, "amount": random.randrange(5, 30) * 1_000_000, "acc": random.choice(accs), "itype": random.choice(["Gaji", "Lainnya", "Dividen"]), "note": "Pemasukan"})
    elif r < .08:
        a, b = random.sample(accs, 2)
        batch.append({"type": "transfer", "date": d, "amount": random.randrange(1, 40) * 100_000, "acc": a, "to": b, "note": "Transfer"})
    else:
        c = random.choice(catids); lo, hi = cats[c]
        batch.append({"type": "expense", "date": d, "amount": random.randrange(lo, hi + 1) * 1000, "acc": random.choice(accs), "cat": c, "note": random.choice(notes)})
    if len(batch) >= 4000: flush()
flush()

# hutang tambahan
for i in range(300):
    call("POST", "/api/loans", {"person": f"Kontak {i+1}", "dir": random.choice(["lent", "borrowed"]),
         "amount": random.randrange(1, 50) * 100_000, "date": (start + timedelta(days=random.randint(0, span))).isoformat(), "note": "bulk"})
print("\nSelesai. State:", {k: len(v) for k, v in call("GET", "/api/state").items() if isinstance(v, list)})
