#!/usr/bin/env python3
"""Seed data realistis: software developer, gaji 14 juta, kos di Jatinegara.

Satu tahun penuh (17 Des 2025 .. 17 Des 2026), lewat API (bukan tulis DB langsung).

Pakai (pakai DB baru supaya tidak bercampur dengan data asli):
    DB_PATH=data/seed-haidar.db PORT=8081 go run ./cmd/kept &
    python3 scripts/seed_haidar.py [http://localhost:8081]
Login:  haidar@kept.test / kept12345

Harga BBRI dan dividen di sini ILUSTRASI (mendekati rentang wajar), bukan data pasar asli.
"""
import json, math, random, sys, urllib.request, urllib.error, http.cookiejar
from datetime import date, timedelta

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8081").rstrip("/")
EMAIL, PW, NAME = "haidar@kept.test", "kept12345", "Haidar"
START, TODAY = date(2025, 12, 17), date(2026, 12, 17)
random.seed(17)

jar = http.cookiejar.CookieJar()
op = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))


def call(method, path, body=None):
    req = urllib.request.Request(
        BASE + path, method=method,
        data=json.dumps(body).encode() if body is not None else None,
        headers={"Content-Type": "application/json", "X-Requested-With": "keuangan"})
    try:
        with op.open(req) as r:
            raw = r.read()
            return json.loads(raw) if raw else None
    except urllib.error.HTTPError as e:
        sys.exit(f"{method} {path} -> {e.code}: {e.read().decode()}\nbody={body}")


try:
    call("POST", "/api/auth/register", {"email": EMAIL, "password": PW, "name": NAME})
except SystemExit:
    call("POST", "/api/auth/login", {"email": EMAIL, "password": PW})

# ---------- accounts ----------
ACCS = [
    ("bca", "BCA (Gaji)", "bank", 6_500_000),
    ("jago", "Bank Jago (Dana Darurat)", "bank", 12_000_000),
    ("gopay", "GoPay", "ewallet", 150_000),
    ("flazz", "Flazz (KRL & MRT)", "ewallet", 100_000),
    ("cash", "Dompet", "cash", 300_000),
    ("rdn", "RDN BRI Sekuritas", "investment", 0),
]
bal = {}
for i, n, t, o in ACCS:
    call("POST", "/api/accounts", {"id": i, "name": n, "type": t, "opening": o})
    bal[i] = o

# ---------- kategori tambahan ----------
for cid, name, bucket in [("cat_ortu", "Orang tua", "need"),
                          ("cat_langganan", "Langganan", "want"),
                          ("cat_pribadi", "Perawatan diri", "need")]:
    call("POST", "/api/categories", {"id": cid, "name": name, "bucket": bucket, "limit": 0})

# ---------- transaction helpers ----------
TOPUP = {"gopay": 300_000, "flazz": 200_000, "cash": 300_000}  # automatic top-up from BCA


def tx(d, typ, amt, acc, cat="", itype="", note="", to=""):
    if d < START or d > TODAY:
        return False
    call("POST", "/api/transactions", {"type": typ, "date": d.isoformat(), "amount": amt,
                                       "acc": acc, "cat": cat, "itype": itype, "note": note, "to": to})
    if typ == "income":
        bal[acc] += amt
    elif typ == "expense":
        bal[acc] -= amt
    else:
        bal[acc] -= amt
        bal[to] += amt
    return True


def pay(d, acc, amt, cat, note):
    """Bayar dari akun kecil; kalau saldo menipis, isi ulang dulu dari BCA."""
    if acc in TOPUP and bal[acc] < amt + 20_000:
        label = {"gopay": "Top up GoPay", "flazz": "Top up Flazz", "cash": "Tarik tunai ATM"}[acc]
        tx(d, "transfer", TOPUP[acc], "bca", note=label, to=acc)
    tx(d, "expense", amt, acc, cat, note=note)


def pick_acc():
    return random.choices(["gopay", "cash", "bca"], weights=[50, 30, 20])[0]


def r10(v, step=1000):
    return int(round(v / step) * step)


# ---------- BBRI investment (DCA on the 27th of each month) ----------
PRICE_PATH = [3950, 3900, 3850, 4050, 4100, 3980, 3900, 4000, 4120, 4200, 4150, 4250, 4300]  # Des25..Des26
held = 0          # lembar
spent_inv = 0


def buy_bbri(d, month_idx):
    global held, spent_inv
    price = r10(PRICE_PATH[month_idx] * random.uniform(0.99, 1.01), 10)
    tx(d, "transfer", 3_000_000, "bca", note="Top up RDN (DCA BBRI)", to="rdn")
    lots = int(bal["rdn"] // (price * 100 * 1.0016))
    if lots < 1:
        return
    qty = lots * 100
    fee = round(qty * price * 0.0015)
    call("POST", "/api/invest/events", {"kind": "buy", "acc": "rdn", "ticker": "BBRI", "date": d.isoformat(),
                                        "qty": qty, "price": price, "fee": fee})
    bal["rdn"] -= qty * price + fee
    held += qty
    spent_inv += qty * price + fee


def dividend(d, dps, note):
    amt = round(held * dps * 0.9)  # pajak dividen 10%
    if amt <= 0 or d > TODAY:
        return
    call("POST", "/api/invest/events", {"kind": "dividend", "acc": "rdn", "ticker": "BBRI",
                                        "date": d.isoformat(), "amount": amt, "note": note})
    bal["rdn"] += amt


# ---------- menu & catatan ----------
LUNCH = ["Makan siang kantin kantor", "Ayam penyet", "Nasi padang", "Warteg", "Mie ayam", "Soto ayam", "Nasi goreng"]
DINNER = ["Warteg", "Nasi goreng", "Pecel lele", "Mie ayam", "Sate ayam", "Nasi padang", "Bakso"]
LUNCH_P = [28_000, 30_000, 30_000, 30_000, 32_000, 35_000]
DINNER_P = [27_000, 30_000, 30_000, 30_000, 33_000, 35_000]
OFFICE_P = {0: .6, 1: .95, 2: .95, 3: .95, 4: .5}  # hybrid: Sel-Kam hampir selalu WFO

# ---------- per-day loop ----------
d = START
while d <= TODAY:
    wd, dom = d.weekday(), d.day
    office = wd < 5 and random.random() < OFFICE_P[wd]

    # tetap bulanan
    if dom == 1:
        tx(d, "expense", 1_300_000, "bca", "cat_tempat", note="Kos Jatinegara")
    if dom == 5:
        tx(d, "expense", 75_000, "gopay" if bal["gopay"] > 150_000 else "bca", "cat_tagihan", note="Paket data Telkomsel")
    if dom == 8:
        tx(d, "expense", 120_000, "bca", "cat_langganan", note="Netflix")
    if dom == 12:
        tx(d, "expense", 100_000, "cash" if bal["cash"] > 150_000 else "bca", "cat_donasi", note="Infaq bulanan")
    if dom == 14:
        tx(d, "expense", 335_000, "bca", "cat_langganan", note="Claude Pro")
    if dom == 25:
        tx(d, "income", 14_000_000, "bca", itype="Gaji", note="Gaji bulanan")
    if dom == 26:
        tx(d, "expense", 2_000_000, "bca", "cat_ortu", note="Bulanan orang tua")
        tx(d, "transfer", 3_000_000, "bca", note="Tabung dana darurat", to="jago")
    if dom == 27:
        buy_bbri(d, (d.year - 2025) * 12 + d.month - 12)

    # momen khusus
    if d == date(2026, 3, 12):
        tx(d, "income", 14_000_000, "bca", itype="Lainnya", note="THR")
    if d == date(2026, 3, 14):
        tx(d, "expense", 900_000, "bca", "cat_transport", note="Tiket mudik Lebaran")
    if d == date(2026, 3, 18):
        tx(d, "expense", 500_000, "cash", "cat_hadiah", note="Angpao/THR keponakan")
    if d == date(2026, 4, 8):
        dividend(d, 230, "Dividen final BBRI (ilustrasi)")
    if d == date(2026, 8, 22):
        tx(d, "expense", 250_000, "bca", "cat_hadiah", note="Kado ulang tahun teman")
    if d == date(2026, 12, 10):
        dividend(d, 100, "Dividen interim BBRI (ilustrasi)")

    # perawatan diri
    if dom in (6, 21) and random.random() < .8:
        pay(d, pick_acc(), random.choice([40_000, 50_000, 60_000]), "cat_pribadi", "Laundry kiloan")
    if dom == 18 and d.month % 2 == 0:
        pay(d, "cash", 50_000, "cat_pribadi", "Potong rambut")
    if random.random() < .03:
        pay(d, pick_acc(), random.randrange(40, 120, 10) * 1000, "cat_pribadi", "Obat & vitamin")

    # office-day transport: KRL Jatinegara -> Dukuh Atas, MRT -> Istora, Gojek to the office
    if office:
        pay(d, "flazz", 22_000, "cat_transport", "KRL + MRT PP (Jatinegara - Istora)")
        pay(d, "gopay", random.choice([11_000, 12_000, 13_000, 15_000, 16_000]), "cat_transport", "Gojek Istora - kantor")
        eve = random.choice([12_000, 14_000, 15_000, 18_000]) if random.random() > .12 else random.choice([26_000, 32_000, 35_000])
        pay(d, "gopay", eve, "cat_transport", "Gojek kantor - Istora")

    # makan siang & malam
    lunch_note = random.choice(LUNCH) if office else random.choice(["GoFood", "Warteg", "Ayam geprek", "Nasi padang"])
    lunch_amt = random.choice(LUNCH_P) if office else random.choice([35_000, 40_000, 45_000, 55_000])
    pay(d, pick_acc(), lunch_amt, "cat_makan", lunch_note)
    pay(d, pick_acc(), random.choice(DINNER_P), "cat_makan", random.choice(DINNER))
    if random.random() < (.22 if office else .3):
        pay(d, pick_acc(), random.randrange(20, 38, 2) * 1000, "cat_makan", random.choice(["Kopi", "Es teh & gorengan", "Boba"]))

    # akhir pekan & belanja
    if wd == 5 and random.random() < .4:
        pay(d, "bca", random.randrange(60, 160, 10) * 1000, "cat_makan", "Makan di luar bareng teman")
    if wd == 6 and random.random() < .2:
        pay(d, "bca", random.randrange(50, 110, 10) * 1000, "cat_hiburan", "Nonton bioskop")
    if wd == 6 and random.random() < .5:
        pay(d, pick_acc(), random.randrange(25, 70, 5) * 1000, "cat_belanja", "Indomaret/Alfamart")
    if random.random() < .06:
        pay(d, "bca", random.randrange(60, 350, 10) * 1000, "cat_belanja", random.choice(["Tokopedia", "Shopee", "Gramedia"]))

    d += timedelta(days=1)

# ---------- last BBRI price ----------
call("PUT", "/api/invest/prices/BBRI", {"price": 4280, "date": TODAY.isoformat()})

# ---------- budget & recurring ----------
for y, m in [(2025, 12)] + [(2026, k) for k in range(1, 13)]:
    call("PUT", f"/api/budget-base/{y}-{m:02d}", {"amount": 14_000_000})

for typ, amt, acc, cat, note, nxt, day, to in [
    ("income", 14_000_000, "bca", "", "Gaji bulanan", "2026-12-25", 25, ""),
    ("expense", 1_300_000, "bca", "cat_tempat", "Kos Jatinegara", "2027-01-01", 1, ""),
    ("expense", 2_000_000, "bca", "cat_ortu", "Bulanan orang tua", "2026-12-26", 26, ""),
    ("expense", 120_000, "bca", "cat_langganan", "Netflix", "2027-01-08", 8, ""),
    ("expense", 335_000, "bca", "cat_langganan", "Claude Pro", "2027-01-14", 14, ""),
    ("transfer", 3_000_000, "bca", "", "Tabung dana darurat", "2026-12-26", 26, "jago"),
]:
    call("POST", "/api/recurring", {"type": typ, "amount": amt, "acc": acc, "cat": cat,
                                    "itype": "Gaji" if note.startswith("Gaji") else "", "note": note,
                                    "freq": "monthly", "next": nxt, "day": day, "active": True, "to": to})

# ---------- tujuan ----------
call("POST", "/api/goals", {"name": "Dana darurat 6 bulan", "target": 45_000_000, "deadline": "2027-06-30",
                            "acc": "jago", "saved": r10(bal["jago"])})
call("POST", "/api/goals", {"name": "Liburan akhir tahun 2027", "target": 15_000_000, "deadline": "2027-11-30",
                            "acc": "bca", "saved": 3_000_000})

st = call("GET", "/api/state")
print("OK:", {k: len(v) for k, v in st.items() if isinstance(v, list)})
print(f"BBRI: {held // 100} lot ({held} lembar), modal ~Rp{spent_inv:,.0f}")
print("Saldo akhir:", {k: f"{v:,.0f}" for k, v in bal.items()})
print(f"Login: {EMAIL} / {PW}  @ {BASE}")
